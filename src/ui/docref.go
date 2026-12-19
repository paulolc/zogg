package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/text/unicode/norm"
)

// Docnotes and passage references (design B41, v2.13.0).
//
// A passage reference is stored on its own line in a
// docnote, pinned to a snapshot by its full SHA-256:
//
//	<snapshot-hash>#:~:text=[prefix-,]textStart[,textEnd][,-suffix]
//
// Matching is exact and case-sensitive after
// normalisation, over a plain-text extraction of the
// snapshot Markdown (markup stripped, link text kept,
// whitespace collapsed outside code, NFC). The extraction
// carries a span map back to source lines, which the
// selection mapping and the follow highlight both use, so
// rendered-only characters (list markers, table borders,
// sidenote marks) never enter a fragment. Resolution is
// against the snapshot found by hash only — live-file
// existence is irrelevant, so orphan references still
// link. The hash-to-snapshot index spans both notes
// backends and is rebuildable by scanning; resolution
// results cache per hash plus fragment.

// docRefSnippetCap caps textStart/textEnd at whole words
// (open implementation detail, chosen at build).
const docRefSnippetCap = 32

// docRef is one parsed passage reference.
type docRef struct {
	hash      string // full SHA-256 hex, lowercase
	prefix    string
	textStart string
	textEnd   string
	suffix    string
	raw       string // the stored line, trimmed
}

var docRefLineRe = regexp.MustCompile(
	`^([0-9a-f]{64})#:~:text=(.+)$`)

// parseDocRefLine parses an own-line passage reference.
// Snippets are percent-encoded at generation, so raw
// '-' and ',' are always delimiters.
func parseDocRefLine(line string) (docRef, bool) {
	trimmed := strings.TrimSpace(line)
	m := docRefLineRe.FindStringSubmatch(trimmed)
	if m == nil {
		return docRef{}, false
	}
	ref := docRef{hash: m[1], raw: trimmed}
	parts := strings.Split(m[2], ",")
	decode := func(s string) (string, bool) {
		d, err := url.PathUnescape(s)
		return d, err == nil
	}
	if len(parts) > 1 && strings.HasSuffix(parts[0], "-") {
		p, ok := decode(strings.TrimSuffix(parts[0], "-"))
		if !ok {
			return docRef{}, false
		}
		ref.prefix = p
		parts = parts[1:]
	}
	if len(parts) > 1 && strings.HasPrefix(parts[len(parts)-1], "-") {
		s, ok := decode(strings.TrimPrefix(parts[len(parts)-1], "-"))
		if !ok {
			return docRef{}, false
		}
		ref.suffix = s
		parts = parts[:len(parts)-1]
	}
	if len(parts) < 1 || len(parts) > 2 {
		return docRef{}, false
	}
	start, ok := decode(parts[0])
	if !ok || start == "" {
		return docRef{}, false
	}
	ref.textStart = start
	if len(parts) == 2 {
		end, ok := decode(parts[1])
		if !ok || end == "" {
			return docRef{}, false
		}
		ref.textEnd = end
	}
	return ref, true
}

// encodeDocRefSnippet percent-encodes a fragment snippet:
// delimiters and everything non-unreserved, so the stored
// line parses unambiguously and survives as a link dest.
func encodeDocRefSnippet(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// formatDocRef renders the stored line for a reference.
func formatDocRef(ref docRef) string {
	var parts []string
	if ref.prefix != "" {
		parts = append(parts, encodeDocRefSnippet(ref.prefix)+"-")
	}
	parts = append(parts, encodeDocRefSnippet(ref.textStart))
	if ref.textEnd != "" {
		parts = append(parts, encodeDocRefSnippet(ref.textEnd))
	}
	if ref.suffix != "" {
		parts = append(parts, "-"+encodeDocRefSnippet(ref.suffix))
	}
	return ref.hash + "#:~:text=" + strings.Join(parts, ",")
}

// openingWords is a reference's display opening: the first
// few words of textStart.
func (r docRef) openingWords() string {
	words := strings.Fields(r.textStart)
	if len(words) > 6 {
		words = words[:6]
	}
	return strings.Join(words, " ")
}

// --- plain-text extraction with span map ---

type plainHeading struct {
	offset int // rune offset in the plain text
	crumb  string
}

// plainDoc is a snapshot's plain-text extraction: the
// normalised text, the source line of every rune, and the
// heading breadcrumb in force at each heading.
type plainDoc struct {
	runes    []rune
	srcLine  []int
	headings []plainHeading
}

func (p *plainDoc) text() string { return string(p.runes) }

// breadcrumbAt is the heading chain governing a plain
// offset, ancestors first.
func (p *plainDoc) breadcrumbAt(offset int) string {
	crumb := ""
	for _, h := range p.headings {
		if h.offset > offset {
			break
		}
		crumb = h.crumb
	}
	return crumb
}

// srcLineRange is the source line range a plain range
// touches.
func (p *plainDoc) srcLineRange(start, end int) (int, int) {
	if len(p.srcLine) == 0 {
		return 0, 0
	}
	start = clampOffset(start, len(p.srcLine)-1)
	end = clampOffset(end-1, len(p.srcLine)-1)
	if end < start {
		end = start
	}
	lo, hi := p.srcLine[start], p.srcLine[start]
	for i := start; i <= end; i++ {
		lo = min(lo, p.srcLine[i])
		hi = max(hi, p.srcLine[i])
	}
	return lo, hi
}

type plainBuilder struct {
	doc        plainDoc
	src        []byte
	lineStarts []int
	stack      []struct {
		level int
		text  string
	}
	pendingSpace     bool
	pendingSpaceLine int
}

func (b *plainBuilder) lineOf(offset int) int {
	// First line start past offset, minus one.
	i := sort.Search(len(b.lineStarts), func(i int) bool {
		return b.lineStarts[i] > offset
	})
	return max(i-1, 0)
}

func (b *plainBuilder) appendRune(r rune, line int) {
	b.doc.runes = append(b.doc.runes, r)
	b.doc.srcLine = append(b.doc.srcLine, line)
}

// appendText adds normalised prose: NFC, whitespace runs
// collapsed to one space (never leading, never after a
// block separator).
func (b *plainBuilder) appendText(s string, line int) {
	for _, r := range norm.NFC.String(s) {
		if unicode.IsSpace(r) {
			if len(b.doc.runes) > 0 {
				last := b.doc.runes[len(b.doc.runes)-1]
				if last != ' ' && last != '\n' && !b.pendingSpace {
					b.pendingSpace = true
					b.pendingSpaceLine = line
				}
			}
			continue
		}
		if b.pendingSpace {
			b.appendRune(' ', b.pendingSpaceLine)
			b.pendingSpace = false
		}
		b.appendRune(r, line)
	}
}

// appendCode adds code verbatim (NFC only): whitespace is
// content there.
func (b *plainBuilder) appendCode(s string, line int) {
	b.pendingSpace = false
	for _, r := range norm.NFC.String(s) {
		b.appendRune(r, line)
	}
}

// blockSep ends a block: a blank line in the plain text.
func (b *plainBuilder) blockSep(line int) {
	b.pendingSpace = false
	// Trim trailing spaces and newlines, then separate.
	for len(b.doc.runes) > 0 {
		last := b.doc.runes[len(b.doc.runes)-1]
		if last != ' ' && last != '\n' {
			break
		}
		b.doc.runes = b.doc.runes[:len(b.doc.runes)-1]
		b.doc.srcLine = b.doc.srcLine[:len(b.doc.srcLine)-1]
	}
	if len(b.doc.runes) > 0 {
		b.appendRune('\n', line)
		b.appendRune('\n', line)
	}
}

var docRefTagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// inlineText collects a node's inline text pieces with
// their source lines: text and code spans verbatim, link
// and image children (alt text), autolink labels, raw
// HTML stripped of tags.
func (b *plainBuilder) inlineText(n ast.Node, blockLine int) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Text:
			b.appendText(string(t.Segment.Value(b.src)),
				b.lineOf(t.Segment.Start))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.appendText(" ", b.lineOf(t.Segment.Start))
			}
		case *ast.String:
			b.appendText(string(t.Value), blockLine)
		case *ast.CodeSpan:
			for cc := c.FirstChild(); cc != nil; cc = cc.NextSibling() {
				if t, ok := cc.(*ast.Text); ok {
					b.appendText(string(t.Segment.Value(b.src)),
						b.lineOf(t.Segment.Start))
				}
			}
		case *ast.AutoLink:
			b.appendText(string(t.URL(b.src)), blockLine)
		case *ast.RawHTML:
			for i := 0; i < t.Segments.Len(); i++ {
				seg := t.Segments.At(i)
				b.appendText(docRefTagRe.ReplaceAllString(
					string(seg.Value(b.src)), " "), b.lineOf(seg.Start))
			}
		default:
			b.inlineText(c, blockLine)
		}
	}
}

// blockLineOf is a block node's first source line.
func (b *plainBuilder) blockLineOf(n ast.Node) int {
	if lines := n.Lines(); lines != nil && lines.Len() > 0 {
		return b.lineOf(lines.At(0).Start)
	}
	return 0
}

// walkBlocks extracts blocks in document order. Headings
// maintain the breadcrumb stack; list items, blockquote
// children and table rows are blocks of their own.
func (b *plainBuilder) walkBlocks(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Heading:
			line := b.blockLineOf(c)
			b.blockSep(line)
			// Heading text first into a scratch builder
			// for the breadcrumb, then into the document.
			scratch := &plainBuilder{src: b.src, lineStarts: b.lineStarts}
			scratch.inlineText(c, line)
			headText := strings.TrimSpace(scratch.doc.text())
			for len(b.stack) > 0 && b.stack[len(b.stack)-1].level >= t.Level {
				b.stack = b.stack[:len(b.stack)-1]
			}
			b.stack = append(b.stack, struct {
				level int
				text  string
			}{t.Level, headText})
			var chain []string
			for _, f := range b.stack {
				if f.text != "" {
					chain = append(chain, f.text)
				}
			}
			b.doc.headings = append(b.doc.headings, plainHeading{
				offset: len(b.doc.runes),
				crumb:  strings.Join(chain, " › "),
			})
			b.inlineText(c, line)
			b.blockSep(line)
		case *ast.Paragraph, *ast.TextBlock:
			line := b.blockLineOf(c)
			b.inlineText(c, line)
			b.blockSep(line)
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				b.appendCode(string(seg.Value(b.src)), b.lineOf(seg.Start))
			}
			b.blockSep(b.blockLineOf(c))
		case *ast.HTMLBlock:
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				b.appendText(docRefTagRe.ReplaceAllString(
					string(seg.Value(b.src)), " "), b.lineOf(seg.Start))
			}
			b.blockSep(b.blockLineOf(c))
		case *east.Table:
			b.walkTable(c)
		case *ast.ThematicBreak:
			b.blockSep(b.blockLineOf(c))
		default:
			// List, ListItem, Blockquote, and containers:
			// their children are the blocks.
			b.walkBlocks(c)
		}
	}
}

// walkTable extracts table rows as blocks, cells joined
// by spaces.
func (b *plainBuilder) walkTable(n ast.Node) {
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		line := b.blockLineOf(row)
		first := true
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			if !first {
				b.appendText(" ", line)
			}
			first = false
			b.inlineText(cell, line)
		}
		b.blockSep(line)
	}
}

// extractPlainText builds the plain-text layer of a
// Markdown snapshot.
func extractPlainText(md string) *plainDoc {
	src := []byte(md)
	b := &plainBuilder{src: src}
	b.lineStarts = []int{0}
	for i, c := range src {
		if c == '\n' {
			b.lineStarts = append(b.lineStarts, i+1)
		}
	}
	doc := markdownParser().Parser().Parse(text.NewReader(src))
	b.walkBlocks(doc)
	// No trailing separator.
	for len(b.doc.runes) > 0 {
		last := b.doc.runes[len(b.doc.runes)-1]
		if last != ' ' && last != '\n' {
			break
		}
		b.doc.runes = b.doc.runes[:len(b.doc.runes)-1]
		b.doc.srcLine = b.doc.srcLine[:len(b.doc.srcLine)-1]
	}
	return &b.doc
}

// normalisePlain collapses a string the way extraction
// collapses prose, for comparing rendered selections
// against the plain layer.
func normalisePlain(s string) string {
	return strings.Join(strings.Fields(norm.NFC.String(s)), " ")
}

// --- matching and generation ---

// findFragment locates a reference's passage in the plain
// layer: exact, case-sensitive, prefix/suffix context
// honoured. Returns rune offsets [start, end).
func findFragment(p *plainDoc, ref docRef) (int, int, bool) {
	text := p.text()
	startNeedle := normalisePlain(ref.textStart)
	if startNeedle == "" {
		return 0, 0, false
	}
	prefix := normalisePlain(ref.prefix)
	suffix := normalisePlain(ref.suffix)
	endNeedle := normalisePlain(ref.textEnd)
	for from := 0; ; {
		i := strings.Index(text[from:], startNeedle)
		if i < 0 {
			return 0, 0, false
		}
		startByte := from + i
		endByte := startByte + len(startNeedle)
		if endNeedle != "" {
			j := strings.Index(text[endByte:], endNeedle)
			if j < 0 {
				return 0, 0, false
			}
			endByte = endByte + j + len(endNeedle)
		}
		if prefix != "" {
			before := strings.TrimRight(text[:startByte], " \n")
			if !strings.HasSuffix(before, prefix) {
				from = startByte + 1
				continue
			}
		}
		if suffix != "" {
			after := strings.TrimLeft(text[endByte:], " \n")
			if !strings.HasPrefix(after, suffix) {
				from = startByte + 1
				continue
			}
		}
		return utf8.RuneCountInString(text[:startByte]),
			utf8.RuneCountInString(text[:endByte]), true
	}
}

// countFragment counts a candidate fragment's matches, for
// generation-time disambiguation.
func countFragment(p *plainDoc, ref docRef) int {
	text := p.text()
	startNeedle := normalisePlain(ref.textStart)
	endNeedle := normalisePlain(ref.textEnd)
	prefix := normalisePlain(ref.prefix)
	suffix := normalisePlain(ref.suffix)
	count := 0
	for from := 0; ; {
		i := strings.Index(text[from:], startNeedle)
		if i < 0 {
			return count
		}
		startByte := from + i
		endByte := startByte + len(startNeedle)
		if endNeedle != "" {
			j := strings.Index(text[endByte:], endNeedle)
			if j < 0 {
				return count
			}
			endByte = endByte + j + len(endNeedle)
		}
		ok := true
		if prefix != "" &&
			!strings.HasSuffix(strings.TrimRight(text[:startByte], " \n"), prefix) {
			ok = false
		}
		if suffix != "" &&
			!strings.HasPrefix(strings.TrimLeft(text[endByte:], " \n"), suffix) {
			ok = false
		}
		if ok {
			count++
		}
		from = startByte + 1
	}
}

// wholeWordHead is the first cap runes of s, cut back to
// a word boundary.
func wholeWordHead(s string, cap int) string {
	r := []rune(s)
	if len(r) <= cap {
		return s
	}
	cut := cap
	for cut > 0 && !unicode.IsSpace(r[cut]) {
		cut--
	}
	if cut == 0 {
		cut = cap
	}
	return strings.TrimSpace(string(r[:cut]))
}

// wholeWordTail is the last cap runes of s, cut forward
// to a word boundary.
func wholeWordTail(s string, cap int) string {
	r := []rune(s)
	if len(r) <= cap {
		return s
	}
	cut := len(r) - cap
	for cut < len(r) && !unicode.IsSpace(r[cut]) {
		cut++
	}
	if cut >= len(r) {
		cut = len(r) - cap
	}
	return strings.TrimSpace(string(r[cut:]))
}

// contextWords takes up to n words from the plain text
// immediately before (dir<0) or after (dir>0) an offset.
func contextWords(p *plainDoc, offset, dir, n int) string {
	if dir < 0 {
		words := strings.Fields(string(p.runes[:clampOffset(offset, len(p.runes))]))
		if len(words) > n {
			words = words[len(words)-n:]
		}
		return strings.Join(words, " ")
	}
	words := strings.Fields(string(p.runes[clampOffset(offset, len(p.runes)):]))
	if len(words) > n {
		words = words[:n]
	}
	return strings.Join(words, " ")
}

// makeDocRef generates a reference for the plain range
// [start, end) of a snapshot: whole-word snippet caps,
// prefix/suffix added only until the match is unique.
func makeDocRef(hash string, p *plainDoc, start, end int) docRef {
	sel := strings.TrimSpace(string(p.runes[start:end]))
	ref := docRef{hash: hash}
	if len([]rune(sel)) <= 2*docRefSnippetCap {
		ref.textStart = normalisePlain(sel)
	} else {
		ref.textStart = wholeWordHead(normalisePlain(sel), docRefSnippetCap)
		ref.textEnd = wholeWordTail(normalisePlain(sel), docRefSnippetCap)
	}
	for words := 1; words <= 6 && countFragment(p, ref) > 1; words++ {
		if pre := contextWords(p, start, -1, words); pre != "" {
			ref.prefix = pre
		}
		if countFragment(p, ref) <= 1 {
			break
		}
		if suf := contextWords(p, end, 1, words); suf != "" {
			ref.suffix = suf
		}
	}
	ref.raw = formatDocRef(ref)
	return ref
}

// stripRenderedOnly removes rendered-only characters from
// selected rendered text before it is matched against
// the plain layer: table borders, list bullets, fold
// glyphs, blockquote bars, sidenote markers.
func stripRenderedOnly(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Map(func(r rune) rune {
			switch r {
			case '┃', '│', '┆', '╭', '╰', '╮', '╯', '─', '┴', '┬', '├', '┤':
				return ' '
			}
			return r
		}, line)
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "> ")
		for _, bullet := range []string{"• ", "- ", "* ", "+ ", "▸ ", "▾ "} {
			if strings.HasPrefix(line, bullet) {
				line = strings.TrimSpace(line[len(bullet):])
				break
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// selectionPlainRange maps the current rendered selection
// to a plain range of the document's snapshot text. The
// selected rendered text is normalised and located in the
// plain layer; repeated passages are disambiguated by
// the selection's source lines (the span map), and a
// word-sequence match covers rendered forms that differ
// in case or punctuation spacing (uppercased headings).
func (m *pagerModel) selectionPlainRange(p *plainDoc) (int, int, bool) {
	if !m.tsel.active {
		return 0, 0, false
	}
	selected := stripRenderedOnly(m.selectedTextExpanded())
	needle := normalisePlain(selected)
	if needle == "" {
		return 0, 0, false
	}
	// The selection's source line range, for disambiguation.
	start, end := m.tsel.ordered()
	srcLo, srcHi := -1, -1
	for ln := start.line; ln <= end.line && ln < len(m.srcMap); ln++ {
		r := m.srcMap[ln]
		if r.lo < 0 {
			continue
		}
		if srcLo < 0 || r.lo < srcLo {
			srcLo = r.lo
		}
		srcHi = max(srcHi, r.hi)
	}
	text := p.text()
	type cand struct{ start, end int }
	var cands []cand
	for from := 0; ; {
		i := strings.Index(text[from:], needle)
		if i < 0 {
			break
		}
		s := utf8.RuneCountInString(text[:from+i])
		cands = append(cands, cand{s, s + len([]rune(needle))})
		from += i + 1
	}
	if len(cands) == 0 {
		// Word-sequence match, case-insensitive.
		words := strings.Fields(needle)
		if len(words) == 0 {
			return 0, 0, false
		}
		type tok struct {
			word       string
			start, end int
		}
		var toks []tok
		for i := 0; i < len(p.runes); {
			if unicode.IsSpace(p.runes[i]) {
				i++
				continue
			}
			j := i
			for j < len(p.runes) && !unicode.IsSpace(p.runes[j]) {
				j++
			}
			toks = append(toks, tok{string(p.runes[i:j]), i, j})
			i = j
		}
		for i := 0; i+len(words) <= len(toks); i++ {
			ok := true
			for k, w := range words {
				if !strings.EqualFold(
					strings.Trim(toks[i+k].word, ".,;:!?\"'()[]"),
					strings.Trim(w, ".,;:!?\"'()[]")) {
					ok = false
					break
				}
			}
			if ok {
				cands = append(cands,
					cand{toks[i].start, toks[i+len(words)-1].end})
			}
		}
	}
	if len(cands) == 0 {
		return 0, 0, false
	}
	// Rendered context around the selection, for choosing
	// among repeated candidates on the same source lines
	// — a one-word or one-character selection repeats
	// within its own paragraph (v2.13.3).
	beforeCtx, afterCtx := "", ""
	if pl, ok := m.plainLineAt(start.line); ok {
		beforeCtx = normalisePlain(stripRenderedOnly(
			cellSlice(pl, 0, max(start.col, 0))))
	}
	if pl, ok := m.plainLineAt(end.line); ok {
		afterCtx = normalisePlain(stripRenderedOnly(
			cellSlice(pl, end.col+1, plainWidth(pl))))
	}
	best := cands[0]
	bestScore := -1 << 30
	for _, c := range cands {
		score := 0
		if srcLo >= 0 {
			lo, hi := p.srcLineRange(c.start, c.end)
			switch {
			case hi < srcLo:
				score = -(srcLo - hi)
			case lo > srcHi:
				score = -(lo - srcHi)
			default:
				score = 1000 // overlaps the selection's source
			}
		}
		if beforeCtx != "" {
			plainBefore := normalisePlain(string(
				p.runes[max(c.start-160, 0):c.start]))
			score += trailingWordMatch(beforeCtx, plainBefore)
			// The rendered line's tail should end where
			// the plain candidate begins, partial word
			// included.
			if strings.HasSuffix(beforeCtx, plainBefore) ||
				strings.HasSuffix(plainBefore, beforeCtx) {
				score += 5
			}
		}
		if afterCtx != "" {
			plainAfter := normalisePlain(string(
				p.runes[c.end:min(c.end+160, len(p.runes))]))
			score += leadingWordMatch(afterCtx, plainAfter)
			if strings.HasPrefix(afterCtx, plainAfter) ||
				strings.HasPrefix(plainAfter, afterCtx) {
				score += 5
			}
		}
		if score > bestScore {
			best, bestScore = c, score
		}
	}
	return best.start, best.end, true
}

// --- hash-to-snapshot index and resolution ---

// snapshotEntry is one indexed snapshot: where its body
// lives and which document it pins.
type snapshotEntry struct {
	hash        string // full SHA-256 hex
	body        string
	bodyLoaded  bool
	bodyMissing bool   // recorded but the file/resource is gone
	fsPath      string // filesystem snapshot file
	resourceID  string // Joplin snapshot resource
	noteID      string // Joplin docnote holding it
	identity    noteIdentity
	hasIdentity bool
	title       string
	converter   string
}

// docRefResolution is a reference resolved against its
// snapshot, or the reason it is broken.
type docRefResolution struct {
	ref    docRef
	entry  *snapshotEntry
	plain  *plainDoc
	start  int // plain rune offsets of the passage
	end    int
	crumb  string
	broken string // "" when resolved
}

// docRefCache is the session's hash-to-snapshot index
// plus per-reference resolution cache. It hangs off the
// common model so renders share it.
type docRefCache struct {
	mu       sync.Mutex
	entries  map[string]*snapshotEntry
	builtFS  bool
	builtJop bool
	jopErr   error
	resolved map[string]*docRefResolution
}

func (m *pagerModel) docRefs() *docRefCache {
	if m.common.docRefCache == nil {
		m.common.docRefCache = &docRefCache{
			entries:  map[string]*snapshotEntry{},
			resolved: map[string]*docRefResolution{},
		}
	}
	return m.common.docRefCache
}

// invalidateDocRefs drops the index after a snapshot is
// ensured or a docnote saved, so the next resolution
// rescans.
func (m *pagerModel) invalidateDocRefs() {
	if m.common == nil || m.common.docRefCache == nil {
		return
	}
	c := m.common.docRefCache
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]*snapshotEntry{}
	c.builtFS = false
	c.builtJop = false
	c.jopErr = nil
	c.resolved = map[string]*docRefResolution{}
}

// seedDocRefSnapshot records a just-ensured snapshot in
// the index, so a reference inserted before the docnote
// file lands still resolves.
func (m *pagerModel) seedDocRefSnapshot(hash, body string, id noteIdentity, title string) {
	c := m.docRefs()
	c.mu.Lock()
	defer c.mu.Unlock()
	hash = strings.TrimPrefix(hash, "sha256:")
	c.entries[hash] = &snapshotEntry{
		hash: hash, body: body, bodyLoaded: true,
		identity: id, hasIdentity: true, title: title,
		converter: snapshotConverterVersion,
	}
	delete(c.resolved, hash)
	for key := range c.resolved {
		if strings.HasPrefix(key, hash+"#") {
			delete(c.resolved, key)
		}
	}
}

// buildFSIndex scans the docnotes store: SNAPSHOT files
// by computed hash, owner identity from the sibling
// docnote's frontmatter; recorded-but-missing snapshots
// from hash histories, so their references break with
// the right reason.
func (c *docRefCache) buildFSIndex(cfg Config) {
	if c.builtFS {
		return
	}
	c.builtFS = true
	root := notesRoot(cfg)
	if root == "" {
		return
	}
	// Sibling docnote metadata by directory.
	metaByDir := map[string]noteMeta{}
	for _, nd := range scanNotes(cfg) {
		metaByDir[nd.dir] = nd.meta
		for _, h := range nd.meta.history {
			hash := strings.TrimPrefix(h.hash, "sha256:")
			if hash == "" || h.snapshot == "" {
				continue
			}
			if _, ok := c.entries[hash]; !ok {
				c.entries[hash] = &snapshotEntry{
					hash: hash, bodyMissing: true,
					fsPath:      filepath.Join(root, h.snapshot),
					identity:    nd.identity,
					hasIdentity: true,
					title:       nd.meta.title,
					converter:   h.converter,
				}
			}
		}
	}
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !isSnapshotFile(info.Name()) {
			return nil //nolint:nilerr
		}
		data, err := os.ReadFile(p) //nolint:gosec // under the docnotes root
		if err != nil {
			return nil //nolint:nilerr
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		entry := &snapshotEntry{
			hash: hash, body: string(data), bodyLoaded: true,
			fsPath: p, converter: snapshotConverterVersion,
		}
		if meta, ok := metaByDir[filepath.Dir(p)]; ok {
			entry.identity = noteIdentity{kind: meta.kind, source: meta.source}
			entry.hasIdentity = meta.source != ""
			entry.title = meta.title
			for _, h := range meta.history {
				if strings.TrimPrefix(h.hash, "sha256:") == hash &&
					h.converter != "" {
					entry.converter = h.converter
				}
			}
		}
		if existing, ok := c.entries[hash]; ok && existing.hasIdentity &&
			!entry.hasIdentity {
			// A seeded entry (reference inserted before
			// the docnote file landed) keeps its identity.
			entry.identity = existing.identity
			entry.hasIdentity = true
			entry.title = existing.title
		}
		c.entries[hash] = entry
		return nil
	})
}

// buildJoplinIndex scans Zogg/Notes metadata for snapshot
// records (the B41 snapshots list, plus the legacy single
// snapshot). Bodies load lazily from their resources.
func (c *docRefCache) buildJoplinIndex(cfg Config) {
	if c.builtJop {
		return
	}
	c.builtJop = true
	if !joplinConfigured(cfg) || cfg.ShellAnonymous {
		return
	}
	notes, err := scanZoggNotes(context.Background(), newJoplinClient(cfg))
	if err != nil {
		c.jopErr = err
		return
	}
	for _, note := range notes {
		if note.DeletedTime > 0 {
			continue
		}
		meta, _ := parseZoggNoteMetadata(note.Body)
		if meta == nil {
			continue
		}
		id := noteIdentity{kind: kindFromName(meta.Kind), source: meta.Source}
		add := func(hash, resourceID, converter string) {
			hash = strings.TrimPrefix(hash, "sha256:")
			if hash == "" || resourceID == "" {
				return
			}
			if existing, ok := c.entries[hash]; ok && existing.bodyLoaded {
				if !existing.hasIdentity {
					existing.identity = id
					existing.hasIdentity = true
					existing.title = note.Title
				}
				return
			}
			c.entries[hash] = &snapshotEntry{
				hash: hash, resourceID: resourceID, noteID: note.ID,
				identity: id, hasIdentity: meta.Source != "",
				title: note.Title, converter: converter,
			}
		}
		for _, s := range meta.Snapshots {
			add(s.Hash, s.ResourceID, s.Converter)
		}
		if meta.SnapshotID != "" {
			add(meta.SourceHash, meta.SnapshotID, "")
		}
	}
}

// loadBody fetches a Joplin snapshot resource body and
// verifies it against the pinned hash.
func (e *snapshotEntry) loadBody(cfg Config) error {
	if e.bodyLoaded {
		return nil
	}
	if e.resourceID == "" {
		e.bodyMissing = true
		return fmt.Errorf("snapshot body unavailable")
	}
	data, err := newJoplinClient(cfg).resourceFile(
		context.Background(), e.resourceID)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != e.hash {
		return fmt.Errorf("snapshot hash mismatch")
	}
	e.body = string(data)
	e.bodyLoaded = true
	e.bodyMissing = false
	return nil
}

// resolveDocRef resolves one reference against the index,
// caching per hash plus fragment.
func (m *pagerModel) resolveDocRef(ref docRef) *docRefResolution {
	c := m.docRefs()
	c.mu.Lock()
	defer c.mu.Unlock()
	if res, ok := c.resolved[ref.raw]; ok {
		return res
	}
	res := &docRefResolution{ref: ref}
	c.buildFSIndex(m.common.cfg)
	c.buildJoplinIndex(m.common.cfg)
	entry := c.entries[ref.hash]
	switch {
	case entry == nil && c.jopErr != nil:
		res.broken = "snapshot not found (Joplin unreachable)"
	case entry == nil:
		res.broken = "snapshot not found"
	case entry.bodyMissing && entry.resourceID == "":
		res.entry = entry
		res.broken = "snapshot file missing"
	default:
		res.entry = entry
		if err := entry.loadBody(m.common.cfg); err != nil {
			res.broken = err.Error()
			break
		}
		res.plain = extractPlainText(entry.body)
		start, end, ok := findFragment(res.plain, ref)
		if !ok {
			res.broken = "passage not found in snapshot"
			break
		}
		res.start, res.end = start, end
		res.crumb = res.plain.breadcrumbAt(start)
	}
	c.resolved[ref.raw] = res
	return res
}

// docRefLabel is the compact rendered form: ¶ plus the
// opening words, the derived breadcrumb, and — broken
// references render dimmed and marked, never as plain
// text — the broken reason.
func (m *pagerModel) docRefLabel(ref docRef) string {
	res := m.resolveDocRef(ref)
	label := "¶ " + ref.openingWords()
	if len(strings.Fields(ref.textStart)) > 6 || ref.textEnd != "" {
		label += "…"
	}
	if res.broken != "" {
		return label + " · broken: " + res.broken
	}
	if res.crumb != "" {
		label += " — " + res.crumb
	}
	return label
}

// transformDocRefs rewrites own-line passage references
// to Markdown links carrying the compact label, line-
// preserving like the wikilink transform. References
// inside code fences are left alone.
func (m *pagerModel) transformDocRefs(md string) string {
	if !strings.Contains(md, "#:~:text=") {
		return md
	}
	lines := strings.Split(md, "\n")
	inFence := false
	var fenceChar byte
	var fenceLen int
	for i, line := range lines {
		if c, n, ok := fenceMarker(line); ok {
			switch {
			case !inFence:
				inFence, fenceChar, fenceLen = true, c, n
			case c == fenceChar && n >= fenceLen:
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		ref, ok := parseDocRefLine(line)
		if !ok {
			continue
		}
		label := m.docRefLabel(ref)
		label = strings.NewReplacer(
			`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(label)
		if strings.Contains(label, " · broken: ") {
			// Broken references render struck through
			// (dimmed) with their reason (B41).
			label = "~~" + label + "~~"
		}
		lines[i] = "[" + label + "](<zoggref:" + ref.raw + ">)"
	}
	return strings.Join(lines, "\n")
}

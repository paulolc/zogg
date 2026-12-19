package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/paulolc/zogg/src/utils"
	"github.com/yuin/goldmark/ast"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// This file implements zogg's implicit links (design F0): a string in a
// document becomes a link when a markdown file of that name exists in the
// directory that mirrors the document's heading tree.
//
// Opening <name>.md makes the sibling directory <name>/ the link root. A
// position's section path is the chain of heading texts above it, one
// component per heading level; a level with no heading is an orphan level
// and takes the configured no-parent directory name. The candidate strings
// for a section are the markdown file names (sans extension) in the
// section's directory under the link root.

// srcLink is a link found in the markdown source, before rendering.
type srcLink struct {
	text     string // the linked text, as it appears in the document
	dest     string // destination as authored (for implicit links: path relative to the document's directory)
	start    int    // byte offset of the text in the source
	implicit bool
	refDef   bool // supplied by a reference definition (design B5)
}

// headingLine is a document-level heading's position, for section
// block computations (design B5).
type headingLine struct {
	line  int
	level int
}

// srcImage is an image found in the markdown source. Images are not
// links (GLOSSARY), but the renderer hyperlinks them and therefore reports
// them in its link map; the pager uses this list to drop those entries.
type srcImage struct {
	text string // rendered image text: the alt text, or the URL when there is none
	dest string // destination as authored
}

// headingInfo is a heading found in the markdown source.
type headingInfo struct {
	text  string
	slug  string
	start int // byte offset of the heading text in the source
	// renderText is the heading text as glamour renders it: equal to
	// text except at levels whose effective style uppercases (always
	// H1 under the pager's configuration; any level when the style
	// sets `upper` — design B1, v1.9.2). Anchor targets are located
	// by searching for this form.
	renderText string
	level      int  // the heading's level, 1-6
	section    bool // a document-level heading (its parent is the document)
}

// linkedImage records a link whose entire content is an image with
// empty alt text. The renderer substitutes the image's URL as the
// visible text, so the link map reports the construct as a link to
// the outer destination whose text is the URL — plus the image's own
// hyperlink in per-line fragments. Neither entry is a walkable link:
// the construct is an image (GLOSSARY: images are not links).
type linkedImage struct {
	outerDest string // the link's destination as authored
	imageText string // the image's URL (its empty-alt fallback text)
}

// sourceAnalysis is everything the link pipeline needs from one parse of
// the markdown source.
type sourceAnalysis struct {
	explicit     []srcLink     // authored links (inline, reference, autolink)
	images       []srcImage    // in document order; not links, used to filter the link map
	headings     []headingInfo // in document order
	linkedImages []linkedImage // links wrapping an empty-alt image; not links, used to filter the link map

	lines      []string // source split into lines (no trailing \n)
	lineStart  []int    // byte offset of each line
	lineIndent []int    // section body indent per line, for segment rendering
	headingLn  map[int]bool
	sectionLn  map[int]bool // top-level heading lines (they open sections)
	// sectionHeads are the document-level headings in order; a
	// section block runs from one heading to just before the next
	// heading of the same or a higher level (design B5).
	sectionHeads []headingLine
	codeLn       map[int]bool
	excluded     [][2]int // byte ranges never implicitly matched (explicit link text, code spans, image alt text)
	sectionOf    []string // section path key per line (components joined with \x00)
	pathOf       map[string][]string
	// paragraphs are the top-level paragraphs, for paragraph
	// folding (design B2, v2.5.1).
	paragraphs []paraInfo
	// anchorTargets are explicit fragment targets in the
	// source (v2.7.5): zogg-anchor marker comments planted
	// by native HTML conversion, and raw-HTML id/name
	// attributes an authored document may carry. They join
	// the heading slugs in the pager's anchor table, so
	// same-document hash links to non-heading targets
	// (#H4, cite notes) jump.
	anchorTargets []anchorTarget
}

// anchorTarget is one explicit fragment target: its id and
// the source line carrying it. sole reports the marker is
// alone on its line, so the target is the following
// content line, not the marker's own blank render.
type anchorTarget struct {
	id   string
	line int
	sole bool
}

var (
	anchorMarkerRe = regexp.MustCompile(`<!--\s*zogg-anchor:([^\s]+?)\s*-->`)
	anchorAttrRe   = regexp.MustCompile(
		`<[A-Za-z][^>]*?\s(?:id|name)\s*=\s*(?:"([^"]+)"|'([^']+)')`)
)

// scanAnchorTargets finds explicit fragment targets in the
// source lines, outside fenced code (v2.7.5). First
// occurrence of an id wins, as in a browser.
func scanAnchorTargets(a *sourceAnalysis) []anchorTarget {
	var out []anchorTarget
	seen := map[string]bool{}
	add := func(id string, line int, sole bool) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, anchorTarget{id: id, line: line, sole: sole})
	}
	for i, ln := range a.lines {
		if a.codeLn[i] {
			continue
		}
		trimmed := strings.TrimSpace(ln)
		// A line carrying only marker comments — an anchor
		// marker beside a borderless-table marker, as
		// conversion plants before a footnote table
		// (v2.13.4) — is sole: the target is the following
		// content, not the markers' blank render.
		markersOnly := strings.TrimSpace(borderlessMarkerRe.ReplaceAllString(
			anchorMarkerRe.ReplaceAllString(trimmed, ""), "")) == ""
		for _, m := range anchorMarkerRe.FindAllStringSubmatch(ln, -1) {
			id := m[1]
			if dec, err := url.PathUnescape(id); err == nil {
				id = dec
			}
			add(id, i, markersOnly)
		}
		for _, m := range anchorAttrRe.FindAllStringSubmatch(ln, -1) {
			id := m[1]
			if id == "" {
				id = m[2]
			}
			add(id, i, trimmed == m[0] ||
				trimmed == m[0]+">" || strings.HasPrefix(trimmed, m[0]) &&
				strings.TrimSpace(trimmed[len(m[0]):]) == "</a>")
		}
	}
	return out
}

// paraInfo is a top-level paragraph's source lines, the
// level of its governing heading (0 before any heading),
// and its opening words.
type paraInfo struct {
	lo, hi int
	level  int
	title  string
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// nodeText concatenates the plain text of an inline node's descendants.
func nodeText(src []byte, n ast.Node) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.WriteString(unescapeMarkdown(string(t.Segment.Value(src))))
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// unescapeMarkdown resolves CommonMark backslash escapes: a backslash
// before an ASCII punctuation character quotes that character and is
// itself dropped; any other backslash is literal. Goldmark's text
// segments carry the source bytes verbatim, escapes included, while
// the renderer drops the quoting backslash — so text extracted from
// the source must be unescaped before it is matched against the
// rendered page. (Anchor-only links are located by their text: the
// citation [\[1\]](#cite_note-…) never matched the rendered [1].)
func unescapeMarkdown(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// isASCIIPunct reports whether c is an ASCII punctuation character —
// the set a backslash can quote in CommonMark.
func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' ||
		c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// soleImageChild returns the link's only child when it is an image.
func soleImageChild(t *ast.Link) (*ast.Image, bool) {
	first := t.FirstChild()
	if first == nil || first != t.LastChild() {
		return nil, false
	}
	img, ok := first.(*ast.Image)
	return img, ok
}

// nodeRange returns the byte range covered by an inline node's text
// segments, or ok=false when the node carries no text.
func nodeRange(n ast.Node) (int, int, bool) {
	start, end := -1, -1
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := c.(*ast.Text); ok {
			if start < 0 || t.Segment.Start < start {
				start = t.Segment.Start
			}
			if t.Segment.Stop > end {
				end = t.Segment.Stop
			}
		}
		return ast.WalkContinue, nil
	})
	if start < 0 {
		return 0, 0, false
	}
	return start, end, true
}

// slugify converts heading text to a GitHub-style anchor slug. Duplicate
// slugs are disambiguated by githubSlugger.
func slugify(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

type slugger struct{ seen map[string]int }

func (s *slugger) slug(text string) string {
	base := slugify(text)
	if s.seen == nil {
		s.seen = map[string]int{}
	}
	n := s.seen[base]
	s.seen[base] = n + 1
	if n == 0 {
		return base
	}
	return base + "-" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// extendLinkRange extends a link text's end offset past the inline
// destination syntax "](...)" (including the <...> destination form), so
// the whole construct is excluded from implicit matching. Reference-style
// links have no such suffix and keep their original end.
func extendLinkRange(src []byte, end int) int {
	if end+1 < len(src) && src[end] == ']' && src[end+1] == '(' {
		i := end + 2
		if i < len(src) && src[i] == '<' {
			for i < len(src) && src[i] != '>' {
				i++
			}
			i++
		} else {
			for i < len(src) && src[i] != ')' {
				i++
			}
		}
		if i < len(src) && src[i] == ')' {
			return i + 1
		}
	}
	return end
}

// fenceState tracks fenced code blocks while scanning source lines.
func fenceMarker(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && line[i] == ' ' && i < 4 {
		i++
	}
	if i > 3 || i >= len(line) {
		return 0, 0, false
	}
	c := line[i]
	if c != '`' && c != '~' {
		return 0, 0, false
	}
	n := 0
	for i < len(line) && line[i] == c {
		i++
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return c, n, true
}

// analyzeSource parses the markdown source once and extracts explicit
// links, headings, and the per-line classification implicit matching needs.
// It models the pager's built-in case behaviour only: H1 renders in
// ALL CAPS (the fork's WithH1Uppercase). Callers that know the
// effective style use analyzeSourceUpper.
func analyzeSource(source string) *sourceAnalysis {
	return analyzeSourceUpper(source, [7]bool{1: true})
}

// analyzeSourceUpper is analyzeSource with the style's per-level
// uppercase flags (utils.HeadingUpperFlags, indexed by heading
// level): a level whose effective style sets `upper` renders its
// headings in ALL CAPS whatever their authored case, and the
// analysis records that rendered form so the headings can be
// located in the rendered text (design B1, v1.9.2). Before v1.9.2
// only the H1 transform was modelled, so a stylesheet uppercasing
// every level (Paulo's) made its H2–H6 headings unfindable — they
// lost both their table-of-contents entries and their anchors.
func analyzeSourceUpper(source string, upper [7]bool) *sourceAnalysis {
	src := []byte(source)
	a := &sourceAnalysis{
		headingLn: map[int]bool{},
		sectionLn: map[int]bool{},
		codeLn:    map[int]bool{},
	}
	a.lines = strings.Split(source, "\n")
	a.lineStart = make([]int, len(a.lines))
	off := 0
	for i, ln := range a.lines {
		a.lineStart[i] = off
		off += len(ln) + 1
	}
	lineOf := func(pos int) int {
		i := sort.Search(len(a.lineStart), func(i int) bool { return a.lineStart[i] > pos }) - 1
		if i < 0 {
			return 0
		}
		return i
	}

	doc := markdownParser().Parser().Parse(textReader(src))

	var stack []string // heading texts by level-1 index
	slugs := &slugger{}
	type headingAt struct {
		line  int
		path  []string
		level int
	}
	var headings []headingAt
	var sectionHeadings []headingAt // top-level headings only, for lineIndent

	// inHeading tracks the level of the heading whose children the walk is
	// currently inside, so link texts can be stored in their rendered case
	// (ALL CAPS inside a heading at an uppercased level).
	inHeading := 0
	// autoCursor locates autolinks in the source: goldmark's AutoLink node
	// carries no child Text, so the range is found by searching for the
	// link's literal form. The walk visits nodes in document order, so the
	// cursor advances monotonically.
	autoCursor := 0

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if h, ok := n.(*ast.Heading); ok && h.Level == inHeading {
				inHeading = 0
			}
			return ast.WalkContinue, nil
		}
		switch t := n.(type) {
		case *ast.Heading:
			text := nodeText(src, t)
			start, _, ok := nodeRange(t)
			if !ok {
				start = 0
			}
			ln := lineOf(start)
			a.headingLn[ln] = true
			// A setext heading's underline line is structure too.
			if ln+1 < len(a.lines) && isSetextUnderline(a.lines[ln+1]) {
				a.headingLn[ln+1] = true
			}
			for len(stack) < t.Level-1 {
				stack = append(stack, "")
			}
			stack = stack[:t.Level-1]
			stack = append(stack, text)
			path := make([]string, len(stack))
			copy(path, stack)
			headings = append(headings, headingAt{line: ln, path: path, level: t.Level})
			renderText := text
			if upper[t.Level] {
				renderText = cases.Upper(language.English).String(text)
			}
			isSection := t.Parent() != nil && t.Parent().Kind() == ast.KindDocument
			a.headings = append(a.headings, headingInfo{
				text:       text,
				slug:       slugs.slug(text),
				start:      start,
				renderText: renderText,
				level:      t.Level,
				section:    isSection,
			})
			if isSection {
				sectionHeadings = append(sectionHeadings, headingAt{line: ln, level: t.Level})
				a.sectionLn[ln] = true
			}
			inHeading = t.Level
		case *ast.Link:
			text := nodeText(src, t)
			if img, ok := soleImageChild(t); ok && nodeText(src, img) == "" {
				a.linkedImages = append(a.linkedImages, linkedImage{
					outerDest: string(t.Destination),
					imageText: string(img.Destination),
				})
			}
			if start, end, ok := nodeRange(t); ok && text != "" {
				if inHeading >= 1 && inHeading <= 6 && upper[inHeading] {
					text = cases.Upper(language.English).String(text)
				}
				a.explicit = append(a.explicit, srcLink{
					text:  text,
					dest:  string(t.Destination),
					start: start,
				})
				// Exclude the destination syntax as well as the text:
				// a destination like .../Genesis.md itself contains a
				// candidate string, which must never match implicitly.
				a.excluded = append(a.excluded, [2]int{start, extendLinkRange(src, end)})
			}
		case *ast.AutoLink:
			u := string(t.URL(src))
			if u != "" {
				start, end := autoLinkRange(src, u, autoCursor)
				autoCursor = max(end, autoCursor)
				text := u
				if inHeading == 1 {
					text = cases.Upper(language.English).String(text)
				}
				a.explicit = append(a.explicit, srcLink{
					text:  text,
					dest:  u,
					start: start,
				})
				if end > start {
					a.excluded = append(a.excluded, [2]int{start, end})
				}
			}
		case *ast.CodeSpan:
			if start, end, ok := nodeRange(t); ok {
				a.excluded = append(a.excluded, [2]int{start, end})
			}
		case *ast.Image:
			if start, end, ok := nodeRange(t); ok {
				a.excluded = append(a.excluded, [2]int{start, end})
			}
			text := nodeText(src, t)
			if text == "" {
				text = string(t.Destination)
			} else if inHeading == 1 {
				text = cases.Upper(language.English).String(text)
			}
			a.images = append(a.images, srcImage{
				text: text,
				dest: string(t.Destination),
			})
		case *ast.Paragraph:
			if t.Parent() != nil && t.Parent().Kind() == ast.KindDocument {
				if segs := t.Lines(); segs != nil && segs.Len() > 0 {
					lo := lineOf(segs.At(0).Start)
					last := segs.At(segs.Len() - 1)
					hi := lineOf(max(last.Start, last.Stop-1))
					title := nodeText(src, t)
					if len(title) > 40 {
						title = title[:40]
					}
					a.paragraphs = append(a.paragraphs, paraInfo{
						lo: lo, hi: hi, level: len(stack), title: title,
					})
				}
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if segs := t.Lines(); segs != nil {
				for i := 0; i < segs.Len(); i++ {
					seg := segs.At(i)
					for ln := lineOf(seg.Start); ln <= lineOf(max(seg.Start, seg.Stop-1)); ln++ {
						a.codeLn[ln] = true
					}
				}
			}
		}
		return ast.WalkContinue, nil
	})

	// Fenced code blocks: the AST's Lines() cover content lines only, so
	// classify fence lines (and be robust for fences the parser treated
	// differently) with a line scan.
	inFence := false
	var fenceChar byte
	var fenceLen int
	for i, ln := range a.lines {
		if c, n, ok := fenceMarker(ln); ok {
			if !inFence {
				inFence, fenceChar, fenceLen = true, c, n
				a.codeLn[i] = true
				continue
			}
			if c == fenceChar && n >= fenceLen {
				inFence = false
				a.codeLn[i] = true
				continue
			}
		}
		if inFence {
			a.codeLn[i] = true
		}
	}

	// Section path per line: the path of the most recent heading at or
	// before the line. Heading lines themselves carry the new path but are
	// excluded from matching separately.
	a.sectionOf = make([]string, len(a.lines))
	a.pathOf = map[string][]string{"": nil}
	cur := ""
	hi := 0
	for i := range a.lines {
		for hi < len(headings) && headings[hi].line <= i {
			p := headings[hi].path
			cur = strings.Join(p, "\x00")
			a.pathOf[cur] = p
			hi++
		}
		a.sectionOf[i] = cur
	}

	// Section body indent per line: a heading at level L sits
	// (level-1)*3 spaces inside the column, capped at 12, and the
	// section's body content one space deeper (1, 4, 7 at levels 1-3;
	// 13 at levels 5-6). Only top-level headings open sections — a
	// heading inside a blockquote or a list renders there and does not
	// re-indent the document.
	a.lineIndent = make([]int, len(a.lines))
	si := 0
	scur := 0
	for i := range a.lines {
		for si < len(sectionHeadings) && sectionHeadings[si].line <= i {
			scur = sectionIndent(sectionHeadings[si].level)
			si++
		}
		a.lineIndent[i] = scur
	}

	for _, h := range sectionHeadings {
		a.sectionHeads = append(a.sectionHeads, headingLine{line: h.line, level: h.level})
	}

	sort.Slice(a.excluded, func(i, j int) bool { return a.excluded[i][0] < a.excluded[j][0] })
	a.anchorTargets = scanAnchorTargets(a)
	return a
}

// autoLinkRange finds an autolink's byte range in the source at or after
// from: the bracketed form <url> first, then the bare url (GFM linkifies
// bare URLs and emails into autolinks without brackets; a linkified
// email's URL carries a mailto: scheme the source text does not).
func autoLinkRange(src []byte, u string, from int) (int, int) {
	at := min(from, len(src))
	candidates := []string{"<" + u + ">", u}
	if s := strings.TrimPrefix(u, "mailto:"); s != u {
		candidates = append(candidates, s)
	}
	for _, cand := range candidates {
		if i := strings.Index(string(src[at:]), cand); i >= 0 {
			start := at + i
			return start, start + len(cand)
		}
	}
	return from, from
}

func isSetextUnderline(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	c := t[0]
	if c != '=' && c != '-' {
		return false
	}
	for i := 1; i < len(t); i++ {
		if t[i] != c {
			return false
		}
	}
	return true
}

// sectionIndent returns the column indent of a heading's section body:
// the heading sits (level-1)*3 columns in, capped at 12, and the body
// content one column deeper (1, 4, 7 at levels 1-3; design: hanging
// section indentation). Content before the first heading is not
// indented. The indent consumes column width.
func sectionIndent(level int) int {
	if level < 1 {
		return 0
	}
	return min((level-1)*3, 12) + 1
}

// candidatesForDir returns the match strings (file name sans extension)
// and their as-authored destinations for one section directory.
func candidatesForDir(dir string, relPrefix string) map[string]string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		if ext == "" || !utils.IsMarkdownFile(name) {
			continue
		}
		stem := strings.TrimSuffix(name, ext)
		if stem == "" {
			continue
		}
		out[stem] = relPrefix + name
	}
	return out
}

// scanImplicitLinks finds implicit links in the source of the document at
// docPath ("" disables the feature: implicit links need a file on disk).
func scanImplicitLinks(a *sourceAnalysis, source, docPath string) []srcLink {
	if docPath == "" || a == nil {
		return nil
	}
	docDir := filepath.Dir(docPath)
	base := filepath.Base(docPath)
	rootName := strings.TrimSuffix(base, filepath.Ext(base))
	linkRoot := filepath.Join(docDir, rootName)
	if info, err := os.Stat(linkRoot); err != nil || !info.IsDir() {
		return nil
	}

	// Candidate sets per section path key, resolved lazily.
	candCache := map[string]map[string]string{}
	candidates := func(key string) map[string]string {
		if c, ok := candCache[key]; ok {
			return c
		}
		// Path compression: the section path is built only from
		// headings that actually exist — a skipped or missing level
		// (an empty component) contributes nothing.
		var parts []string
		for _, p := range a.pathOf[key] {
			if p != "" {
				parts = append(parts, p)
			}
		}
		dir := linkRoot
		rel := rootName
		for _, p := range parts {
			dir = filepath.Join(dir, p)
			rel += "/" + p
		}
		c := candidatesForDir(dir, rel+"/")
		candCache[key] = c
		return c
	}

	var out []srcLink
	for i, ln := range a.lines {
		if a.headingLn[i] {
			continue
		}
		cands := candidates(a.sectionOf[i])
		if len(cands) == 0 {
			continue
		}
		// Longest candidate first, so overlapping names resolve to the
		// longest match.
		names := make([]string, 0, len(cands))
		for name := range cands {
			names = append(names, name)
		}
		sort.Slice(names, func(x, y int) bool {
			if len(names[x]) != len(names[y]) {
				return len(names[x]) > len(names[y])
			}
			return names[x] < names[y]
		})

		intervals := allowedIntervals(a, i, ln)
		for _, iv := range intervals {
			text := ln[iv[0]:iv[1]]
			baseOff := a.lineStart[i] + iv[0]
			pos := 0
			for pos < len(text) {
				matched := false
				for _, name := range names {
					if !strings.HasPrefix(text[pos:], name) {
						continue
					}
					end := pos + len(name)
					if pos > 0 {
						r, _ := utf8.DecodeLastRuneInString(text[:pos])
						if isWordRune(r) {
							continue
						}
					}
					if end < len(text) {
						r, _ := utf8.DecodeRuneInString(text[end:])
						if isWordRune(r) {
							continue
						}
					}
					out = append(out, srcLink{
						text:     name,
						dest:     cands[name],
						start:    baseOff + pos,
						implicit: true,
					})
					pos = end
					matched = true
					break
				}
				if !matched {
					_, size := utf8.DecodeRuneInString(text[pos:])
					pos += size
				}
			}
		}
	}
	return out
}

// allowedIntervals returns the byte intervals of a line that implicit
// matching may scan: the whole line for code lines; for prose lines, the
// line minus excluded ranges (explicit link text, code spans, image alt).
func allowedIntervals(a *sourceAnalysis, lineIdx int, ln string) [][2]int {
	start := a.lineStart[lineIdx]
	end := start + len(ln)
	if a.codeLn[lineIdx] {
		return [][2]int{{0, len(ln)}}
	}
	var out [][2]int
	cur := start
	for _, ex := range a.excluded {
		if ex[1] <= start {
			continue
		}
		if ex[0] >= end {
			break
		}
		if ex[0] > cur {
			out = append(out, [2]int{cur - start, min(ex[0], end) - start})
		}
		cur = max(cur, ex[1])
		if cur >= end {
			break
		}
	}
	if cur < end {
		out = append(out, [2]int{cur - start, end - start})
	}
	return out
}

// collectLinks merges explicit and implicit source links in document
// order.
func collectLinks(a *sourceAnalysis, source, docPath string, implicitEnabled bool) []srcLink {
	links := make([]srcLink, 0, len(a.explicit))
	links = append(links, a.explicit...)
	if implicitEnabled {
		links = append(links, scanImplicitLinks(a, source, docPath)...)
	}
	sort.SliceStable(links, func(i, j int) bool { return links[i].start < links[j].start })
	return links
}

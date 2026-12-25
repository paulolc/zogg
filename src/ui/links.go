package ui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"charm.land/glamour/v2"
	runewidth "github.com/mattn/go-runewidth"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// This file turns glamour's rendered output into the pager's content and
// link table. Since v1.2.0 glamour (the zogg fork) reports links through
// its link map, so the pager no longer searches the rendered text for
// them: RenderWithLinkMap supplies each link's destination and its cell
// spans directly. The file still owns what the fork does not: the
// segmented render that lets code blocks run past the prose column, the
// section-context glue around those segments, and the styling of link
// fragments for the pager.

// markdownParser matches the parser family glamour itself uses, so the
// implicit links and headings extracted here line up with what glamour
// renders.
func markdownParser() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extension.GFM))
}

func textReader(src []byte) text.Reader {
	return text.NewReader(src)
}

type linkKind int

const (
	kindFile linkKind = iota
	kindAnchor
	kindExternal
	// kindFold is a fold indicator stop (design B2): not a
	// link, but a walk stop riding in the link list.
	kindFold
	// kindNote is a sidenote marker stop (design B8).
	kindNote
	// kindImage is an image placeholder stop (design B28).
	kindImage
	// kindSiteSearch is the in-page site-search panel's
	// search box stop (v2.9.8): Enter/click opens the
	// `S` dialog.
	kindSiteSearch
	// kindDocRef is a B41 passage reference rendered as
	// its compact ¶ label; kindDocRefLive is a snapshot
	// view's route back to the live document.
	// kindAnnotation is an annotation occurrence stop
	// (design B29): walkable, tooltip on walk/hover,
	// Enter expands to full body and edit.
	kindAnnotation
	kindDocRef
	kindDocRefLive
)

func classifyDest(dest string) linkKind {
	if strings.HasPrefix(dest, "zoggref:") {
		return kindDocRef
	}
	if strings.HasPrefix(dest, "zoggref-live:") {
		return kindDocRefLive
	}
	if strings.HasPrefix(dest, "#") {
		return kindAnchor
	}
	if schemeRe.MatchString(dest) {
		return kindExternal
	}
	return kindFile
}

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// spanFrag is one line's worth of a link's rendered span: byte offsets
// within that rendered line, and the cell (display-width) columns for
// mouse hit-testing.
type spanFrag struct {
	line         int
	start, end   int
	cstart, cend int
}

// docLink is a link in the rendered document, ready for the pager.
type docLink struct {
	text string
	dest string // as authored
	kind linkKind
	// foldKey names the foldable region for kindFold stops
	// (design B2); foldGlyph is its indicator character.
	foldKey   string
	foldGlyph string
	// noteIdx / imageIdx index the note/image tables for
	// kindNote / kindImage stops (designs B8/B28).
	noteIdx  int
	imageIdx int
	// annIDs are the annotations stacked on this stop
	// (design B29).
	annIDs []string
	// report marks an enabled-with-report link (v2.16.5
	// ruling 6): broken reference, shell external link.
	report bool
	frags  []spanFrag
	// line and col give the position of the link's first fragment
	// (rendered line, cell column) for positional navigation.
	line, col int
}

// firstLine returns the first rendered line the link touches, or -1.
func (l docLink) firstLine() int {
	if len(l.frags) == 0 {
		return -1
	}
	return l.frags[0].line
}

// lastLine returns the last rendered line the link touches, or -1.
func (l docLink) lastLine() int {
	if len(l.frags) == 0 {
		return -1
	}
	return l.frags[len(l.frags)-1].line
}

// visibleIn reports whether any fragment lies within [top, bottom).
func (l docLink) visibleIn(top, bottom int) bool {
	for _, f := range l.frags {
		if f.line >= top && f.line < bottom {
			return true
		}
	}
	return false
}

// plainMap maps between a rendered string and its plain text (ANSI escape
// sequences removed). rawOfPlain[i] is the raw byte offset corresponding
// to plain byte offset i; lineOfPlain[i] is the rendered line containing
// plain byte offset i.
type plainMap struct {
	plain       string
	rawOfPlain  []int
	lineOfPlain []int
}

func buildPlainMap(s string) plainMap {
	// Bulk-copy runs between escapes (v2.9.0): the
	// byte-at-a-time version dominated large-document
	// rendering, allocating two int slices per byte.
	rawOf := make([]int, 0, len(s)+1)
	lineOf := make([]int, 0, len(s)+1)
	var b strings.Builder
	b.Grow(len(s))
	line := 0
	i := 0
	for i < len(s) {
		j := strings.IndexByte(s[i:], 0x1b)
		end := len(s)
		if j >= 0 {
			end = i + j
		}
		if end > i {
			run := s[i:end]
			b.WriteString(run)
			for k := 0; k < len(run); k++ {
				rawOf = append(rawOf, i+k)
				lineOf = append(lineOf, line)
				if run[k] == '\n' {
					line++
				}
			}
			i = end
		}
		if i < len(s) {
			if nxt := skipEscape(s, i); nxt > i {
				i = nxt
			} else {
				rawOf = append(rawOf, i)
				lineOf = append(lineOf, line)
				b.WriteByte(s[i])
				i++
			}
		}
	}
	rawOf = append(rawOf, len(s))
	lineOf = append(lineOf, line)
	return plainMap{plain: b.String(), rawOfPlain: rawOf, lineOfPlain: lineOf}
}

// skipEscape returns the offset just past the escape sequence starting at
// s[i] (which is ESC), or i if it is not a recognised sequence.
func skipEscape(s string, i int) int {
	if i+1 >= len(s) {
		return i
	}
	switch s[i+1] {
	case '[': // CSI: parameters/intermediates, then a final byte 0x40-0x7E
		j := i + 2
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
			j++
		}
		if j < len(s) {
			return j + 1
		}
		return len(s)
	case ']': // OSC: terminated by BEL or ESC backslash
		j := i + 2
		for j < len(s) {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
			j++
		}
		return len(s)
	default: // two-byte sequence
		return i + 2
	}
}

// linkBuild is the result of processing one rendered document.
type linkBuild struct {
	content string
	links   []docLink
	anchors map[string]int // slug -> rendered line
	// headings are the document-level headings in rendered
	// coordinates, for the table-of-contents panel (design B1).
	headings []tocEntry
	// margin is the centring margin the content was rendered
	// with; the TOC panel's space rule reads it (design B1).
	margin int
	// srcMap maps each rendered line to the original source
	// line range it came from, and srcLines are those source
	// lines (design B10, source copy).
	srcMap   []srcRange
	srcLines []string
	// details are the <details> regions found, in canonical
	// rendered coordinates (design B2).
	details []foldable
	// paragraphs are the top-level paragraphs, likewise
	// (design B2, v2.5.1).
	paragraphs []foldable
	// notes and images are the sidenote and image tables
	// (designs B8/B28), in marker order.
	notes  []sideNote
	images []docImage
}

// --- segmented rendering (design F3; v1.2.0: section-aware segments) ---
//
// Glamour applies its word wrap to code blocks too, which destroys
// preformatted content (diagrams) at the column width. zogg renders
// prose segments at the column width and fenced code segments with
// wrapping disabled, so code lines keep their natural width; the pager
// clips them at the terminal edge instead — never wrapped, never
// clipped at the column.
//
// A segment either starts at a top-level heading, in which case the fork's
// section-indentation option applies natively (including the reduced wrap
// width), or it is a continuation (the preamble, the prose after a code
// block) whose section indent is applied here after rendering at the
// reduced width. Code segments are always rendered unwrapped and indented
// to their section's left edge.

type sourceSegment struct {
	code    bool
	heading bool // starts at a top-level heading, so the fork can set the section
	indent  int  // section indent (cells); code segments carry their section's
	text    string
	lo, hi  int // source line range covered by the segment
	// diagram marks a code segment holding an externally
	// rendered mermaid diagram (v2.4.7): it renders without
	// the stylesheet's code_block style.
	diagram bool
	// tableWidth, when positive, is a wide table's render
	// width (v2.4.7); shift/hasShift give its left shift
	// relative to the text column, which may be negative.
	tableWidth int
	shift      int
	hasShift   bool
	// prefixTrim is how much of the centring margin prefix
	// a wide table's lines omit (v2.4.7).
	prefixTrim int
	// borderless marks a layout table's segment (v2.9.10):
	// box characters render as spaces, same spacing.
	borderless bool
	// emptyHeader marks a table whose header cells are
	// all empty (v2.13.4): the rendered header row and
	// its separator are dropped, first data row first.
	emptyHeader bool
}

// splitRenderSegments splits markdown into segments at fenced code blocks
// and at section-indent transitions. Fence lines belong to the code
// segment; an indent transition opens a new segment at the heading line.
func splitRenderSegments(markdown string, a *sourceAnalysis) []sourceSegment {
	lines := strings.Split(markdown, "\n")
	var segs []sourceSegment
	var cur []string
	curCode := false
	curIndent := 0
	curLo := 0
	if len(a.lineIndent) > 0 {
		curIndent = a.lineIndent[0]
	}
	inFence := false
	var fenceMark byte
	flush := func(hi int) {
		if len(cur) == 0 {
			return
		}
		heading := !curCode && curLo >= 0 && curLo < len(a.lines) && a.sectionLn[curLo]
		segs = append(segs, sourceSegment{
			code:    curCode,
			heading: heading,
			indent:  curIndent,
			text:    strings.Join(cur, "\n"),
			lo:      curLo,
			hi:      hi,
		})
		cur = nil
	}
	for i, ln := range lines {
		trimmed := strings.TrimLeft(ln, " ")
		indent := len(ln) - len(trimmed)
		fence := indent <= 3 && len(trimmed) >= 3 &&
			(strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"))
		switch {
		case fence && !inFence:
			flush(i - 1)
			curCode = true
			inFence = true
			fenceMark = trimmed[0]
			curLo = i
			if i < len(a.lineIndent) {
				curIndent = a.lineIndent[i]
			}
			cur = append(cur, ln)
		case fence && inFence && trimmed[0] == fenceMark:
			inFence = false
			cur = append(cur, ln)
			flush(i)
			curCode = false
		default:
			if len(cur) == 0 {
				// A fresh segment starts at this line (after a fence
				// close or an indent transition).
				curLo = i
			}
			if !curCode && i < len(a.lineIndent) && a.lineIndent[i] != curIndent {
				flush(i - 1)
				curIndent = a.lineIndent[i]
				curLo = i
			}
			cur = append(cur, ln)
		}
	}
	flush(len(lines) - 1)
	return segs
}

// referenceDefinitions collects the document's link reference
// definitions so prose fragments rendered separately still resolve
// their references. Only definitions that parse as definitions are
// collected (v2.7.0): a footnote-style line such as
// "[^1]: Footnotes are ..." matches the definition shape but is not
// one, and appending it poisoned the whole collected block, making
// every definition render as visible text in every segment.
func referenceDefinitions(markdown string) string {
	a := analyzeSource(markdown)
	lines := strings.Split(markdown, "\n")
	var defs []string
	for _, b := range parseRefDefBlocks(a, nil) {
		for _, d := range b.defs {
			for ln := d.first; ln <= d.last && ln < len(lines); ln++ {
				defs = append(defs, lines[ln])
			}
		}
	}
	return strings.Join(defs, "\n")
}

// isBlankRenderedLine reports whether a rendered line has
// no printable text and no background fill. A
// background-filled blank line is code block padding
// (v2.7.3), not spacing to trim.
func isBlankRenderedLine(line string) bool {
	return strings.TrimSpace(buildPlainMap(line).plain) == "" &&
		!strings.Contains(line, "48;")
}

// trimBlankLines drops leading and trailing lines with no printable
// text from a rendered fragment.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	lo := leadingBlankLines(s)
	hi := len(lines)
	for hi > lo && isBlankRenderedLine(lines[hi-1]) {
		hi--
	}
	return strings.Join(lines[lo:hi], "\n")
}

// leadingBlankLines counts the blank rendered lines at the start of s.
func leadingBlankLines(s string) int {
	lines := strings.Split(s, "\n")
	lo := 0
	for lo < len(lines) && isBlankRenderedLine(lines[lo]) {
		lo++
	}
	return lo
}

// indentLines prefixes every line with n spaces.
func indentLines(s string, n int) string {
	if n <= 0 {
		return s
	}
	prefix := strings.Repeat(" ", n)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return strings.Join(lines, "\n")
}

// segmentRenderer builds a renderer for one segment: wrap is the word-wrap
// width, sectionIndent says whether the fork's section-indentation option
// is responsible for the segment's indentation, extra are the extra
// links (implicit and reference-definition) that occur in the segment,
// and diagram asks for the diagram style variant (v2.4.7).
// bodyWidth and wideWidth are the code_block wrap widths
// (v2.6.1): total rendered line widths for the style's
// "wrap": "body" and "wrap": "wide" modes.
type segmentRenderer func(wrap int, sectionIndent bool, extra []glamour.ExtraLink, diagram bool, bodyWidth, wideWidth int) (*glamour.TermRenderer, error)

// extraLinksForSegment returns the extra links (implicit and
// reference-definition, design B5) whose source offsets fall inside
// the segment, deduplicated by text and destination. Supplying only
// the segment's own links keeps a name that maps to different files
// in different sections resolving as it did before the fork
// ("Genesis" is a different book in two chapter directories). The
// caller orders the list so reference-definition links precede
// implicit ones: for identical texts the fork's index keeps that
// order, so a definition wins over an implicit link of the same
// text.
func extraLinksForSegment(links []srcLink, seg sourceSegment, a *sourceAnalysis) []glamour.ExtraLink {
	if len(links) == 0 || a == nil || seg.lo < 0 || seg.lo >= len(a.lineStart) || seg.hi < seg.lo || seg.hi >= len(a.lineStart) {
		return nil
	}
	lo := a.lineStart[seg.lo]
	hi := a.lineStart[seg.hi] + len(a.lines[seg.hi]) + 1
	seen := map[string]bool{}
	var out []glamour.ExtraLink
	for _, l := range links {
		if !l.implicit && !l.refDef || l.start < lo || l.start >= hi {
			continue
		}
		key := l.text + "\x00" + l.dest
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, glamour.ExtraLink{Text: l.text, Destination: l.dest})
	}
	return out
}

// codeWrapWidths computes the code_block wrap widths for a
// segment (v2.6.1): "body" wraps at the text column's right
// edge, "wide" at the terminal's right edge, both as total
// rendered line widths before the centring margin prefix is
// added — so wide subtracts that margin, and both subtract
// the segment's manual indent, which shifts the rendered
// lines right after rendering. The block's left edge stays
// aligned with the text body in every mode.
func codeWrapWidths(width, termWidth, margin, manualIndent int) (int, int) {
	body := width - manualIndent
	wide := body
	if termWidth > 0 {
		wide = termWidth - margin - manualIndent
	}
	if wide < body {
		wide = body
	}
	return body, wide
}

// renderWithSegments renders markdown segment by segment using renderers
// from newRenderer and returns the combined output plus the link map in
// final output coordinates. A single prose segment at the column's left
// edge renders in one pass, exactly as upstream; anything else renders per
// segment: heading segments at the full width (the fork indents them and
// consumes the indent from the wrap width), continuation prose at the
// reduced width followed by its indent prefix, and code unwrapped followed
// by its section's prefix.
// stripAnchorMarkers removes zogg-anchor marker comments
// (v2.7.5) before glamour renders a prose segment. The
// anchor table is scanned from the source analysis, so the
// markers have done their work by render time; left in
// place, a marker glued to the start of a line makes
// goldmark open a raw HTML block and the rest of the line
// — an MDN parameter link like [`input`](url), a heading's
// ### — renders as literal Markdown (v2.7.7). Code
// segments keep their text verbatim.
func stripAnchorMarkers(s string) string {
	s = anchorMarkerStripRe.ReplaceAllString(s, "")
	return borderlessMarkerRe.ReplaceAllString(s, "")
}

var borderlessMarkerRe = regexp.MustCompile(`<!--\s*zogg-borderless-table\s*-->`)

// borderlessTableText replaces box-drawing characters
// with spaces (v2.9.10): a layout table keeps its exact
// spacing, only the frame glyphs go.
func borderlessTableText(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '─' && r <= '╿' {
			return ' '
		}
		return r
	}, s)
}

// dropEmptyTableHeader removes an empty header row and
// its separator from a rendered table (v2.13.4): the
// lines between the top border (first line carrying a
// horizontal rule) and the header separator (the next
// such line), separator included. The top border stays,
// so a framed table keeps its frame and a borderless one
// keeps its blank spacing row. Returns the new output,
// how many lines dropped, and the separator's original
// line index (link fragments below it shift up).
func dropEmptyTableHeader(out string) (string, int, int) {
	lines := strings.Split(out, "\n")
	plain := strings.Split(buildPlainMap(out).plain, "\n")
	rule := func(i int) bool {
		return i < len(plain) &&
			(strings.Contains(plain[i], "─") ||
				strings.Contains(plain[i], "━"))
	}
	top := -1
	for i := range lines {
		if rule(i) {
			top = i
			break
		}
	}
	if top < 0 {
		return out, 0, -1
	}
	for sep := top + 1; sep < len(lines); sep++ {
		if rule(sep) {
			kept := append(append([]string{}, lines[:top+1]...),
				lines[sep+1:]...)
			return strings.Join(kept, "\n"), sep - top, sep
		}
	}
	return out, 0, -1
}

func renderWithSegments(
	newRenderer segmentRenderer,
	markdown string,
	width int,
	termWidth int,
	margin int,
	docMargin int,
	a *sourceAnalysis,
	extra []srcLink,
	artRanges [][2]int,
) (string, []glamour.Link, []renderedSegment, error) {
	segs := splitRenderSegments(markdown, a)
	// Externally rendered diagrams (v2.4.7) are the code
	// segments inside the substitution's art ranges.
	for i := range segs {
		if !segs[i].code {
			continue
		}
		for _, r := range artRanges {
			if segs[i].lo >= r[0] && segs[i].hi <= r[1] {
				segs[i].diagram = true
			}
		}
	}
	// Wide tables (v2.4.7) split out of their prose segments
	// and render at their own width, left-aligned with the
	// text body and extending right only (v2.4.8).
	lines := strings.Split(markdown, "\n")
	segs = expandBorderlessTableSegments(segs, lines)
	segs = expandEmptyHeaderTableSegments(segs, lines)
	segs = expandWideTableSegments(segs, lines,
		findWideTables(lines, a, width, termWidth, margin, docMargin),
		width, termWidth, margin, docMargin)
	single := len(segs) == 1 && !segs[0].code && segs[0].tableWidth == 0 &&
		!segs[0].borderless && !segs[0].emptyHeader &&
		(segs[0].heading || segs[0].indent == 0)
	if single {
		seg := segs[0]
		bodyWidth, wideWidth := codeWrapWidths(width, termWidth, margin, 0)
		r, err := newRenderer(width, seg.heading, extraLinksForSegment(extra, seg, a), false, bodyWidth, wideWidth)
		if err != nil {
			return "", nil, nil, fmt.Errorf("error creating glamour renderer: %w", err)
		}
		out, links, err := r.RenderWithLinkMap(stripAnchorMarkers(markdown))
		if err != nil {
			return "", nil, nil, fmt.Errorf("error rendering markdown: %w", err)
		}
		return out, links, []renderedSegment{{
			code: seg.code, srcLo: seg.lo, srcHi: seg.hi,
			renLo: 0, renHi: strings.Count(out, "\n"),
		}}, nil
	}

	refs := referenceDefinitions(markdown)
	var parts []string
	var outLinks []glamour.Link
	var renSegs []renderedSegment
	line := 1 // the combined output starts with a blank line
	for _, seg := range segs {
		wrap := width
		sectionIndent := seg.heading
		body := seg.text
		if seg.code {
			wrap = 0
			sectionIndent = false
		} else if seg.tableWidth > 0 {
			// A wide table (v2.4.7) renders at its own
			// width plus the document margins the style
			// adds around it; its shift, below, is the
			// section indent, so the frame starts where
			// an unextended table starts (v2.4.8).
			wrap = seg.tableWidth + 2*docMargin
			sectionIndent = false
		} else if !seg.heading {
			// A continuation starts mid-section. Render at the reduced
			// width and apply the section indent here, since the fork's
			// section state resets to level 0 at the start of a render.
			wrap = max(width-seg.indent, 1)
		}
		if !seg.code {
			body = stripAnchorMarkers(body)
		}
		if !seg.code && refs != "" {
			body += "\n\n" + refs
		}
		// A segment that starts at a top-level heading is indented by the
		// fork itself; everything else is indented here.
		manualIndent := seg.indent
		if seg.heading {
			manualIndent = 0
		}
		if seg.hasShift {
			manualIndent = seg.shift
		}
		bodyWidth, wideWidth := codeWrapWidths(width, termWidth, margin, manualIndent)
		r, err := newRenderer(wrap, sectionIndent, extraLinksForSegment(extra, seg, a), seg.diagram, bodyWidth, wideWidth)
		if err != nil {
			return "", nil, nil, fmt.Errorf("error creating glamour renderer: %w", err)
		}
		out, links, err := r.RenderWithLinkMap(body)
		if err != nil {
			return "", nil, nil, fmt.Errorf("error rendering markdown: %w", err)
		}
		droppedHeader, headerSepLine := 0, -1
		if seg.emptyHeader {
			out, droppedHeader, headerSepLine = dropEmptyTableHeader(out)
		}
		lead := leadingBlankLines(out)
		trimmed := trimBlankLines(out)
		if seg.borderless {
			// Frame lines become spaces but keep their
			// rows (v2.9.10 same spacing): trim only the
			// segment's outer blank lines, before the
			// box characters go.
			ls := strings.Split(out, "\n")
			for len(ls) > 0 && isBlankRenderedLine(ls[0]) {
				ls = ls[1:]
				lead++
			}
			for len(ls) > 0 && isBlankRenderedLine(ls[len(ls)-1]) {
				ls = ls[:len(ls)-1]
			}
			trimmed = borderlessTableText(strings.Join(ls, "\n"))
		}
		if trimmed == "" {
			renSegs = append(renSegs, renderedSegment{
				code: seg.code, srcLo: seg.lo, srcHi: seg.hi, renLo: -1, renHi: -1})
			continue
		}
		if manualIndent != 0 {
			trimmed = shiftLines(trimmed, manualIndent)
		}
		// Link fragments shift with the lines, less a wide
		// table's margin-prefix trim: buildLinkBuild adds
		// the full margin back, and the table's frame sits
		// prefixTrim cells left of it (v2.4.7).
		fragIndent := manualIndent - seg.prefixTrim
		for _, l := range links {
			frags := make([]glamour.LinkFragment, 0, len(l.Fragments))
			for _, f := range l.Fragments {
				if droppedHeader > 0 && f.Line > headerSepLine {
					f.Line -= droppedHeader
				}
				f.Line += line - lead
				if fragIndent != 0 {
					f.Start += fragIndent
					f.End += fragIndent
				}
				frags = append(frags, f)
			}
			if len(frags) > 0 {
				outLinks = append(outLinks, glamour.Link{Destination: l.Destination, Fragments: frags})
			}
		}
		parts = append(parts, trimmed)
		renSegs = append(renSegs, renderedSegment{
			code: seg.code, srcLo: seg.lo, srcHi: seg.hi,
			renLo: line, renHi: line + strings.Count(trimmed, "\n"),
			prefixTrim: seg.prefixTrim})
		line += strings.Count(trimmed, "\n") + 2 // lines + the joining blank line
	}
	if len(parts) == 0 {
		return "", outLinks, renSegs, nil
	}
	return "\n" + strings.Join(parts, "\n\n") + "\n", outLinks, renSegs, nil
}

// buildLinkBuild converts the fork's link map into the pager's link table
// and locates the heading anchors. content is the final rendered content
// (after the centring margin); links are in pre-margin, pre-text-sizing
// coordinates. Anchor-only links have no OSC 8 sequence, so the fork does
// not report them; the source analysis still supplies those, and they are
// located by text in the final content like heading anchors.
func buildLinkBuild(content string, links []glamour.Link, a *sourceAnalysis, margin int, extra ...[]srcLink) linkBuild {
	pm := buildPlainMap(content)
	plainLines := strings.Split(pm.plain, "\n")
	rawLines := strings.Split(content, "\n")
	rawLineStart := make([]int, len(rawLines))
	off := 0
	for i, ln := range rawLines {
		rawLineStart[i] = off
		off += len(ln) + 1
	}
	out := linkBuild{content: content, anchors: map[string]int{}, margin: margin}

	// Images are hyperlinked by the renderer and therefore appear in its
	// link map, but zogg does not walk them (GLOSSARY: images are not
	// links). Count the source images so their map entries can be
	// dropped without dropping a real link to the same destination.
	imageCounts := map[string]int{}
	if a != nil {
		for _, img := range a.images {
			imageCounts[img.dest+"\x00"+img.text]++
		}
	}

	// Map links: the fork already knows the destination and cell spans.
	for _, l := range links {
		var frags []spanFrag
		for _, f := range l.Fragments {
			if f.Line < 0 || f.Line >= len(rawLines) {
				continue
			}
			start := f.Start + margin
			end := f.End + margin
			width := runewidth.StringWidth(plainLines[f.Line])
			if start >= width || end <= start {
				continue
			}
			if end > width {
				end = width
			}
			raw := buildPlainMap(rawLines[f.Line])
			frags = append(frags, spanFrag{
				line:   f.Line,
				start:  rawLineStart[f.Line] + raw.rawOfPlain[cellOffset(raw.plain, start)],
				end:    rawLineStart[f.Line] + raw.rawOfPlain[cellOffset(raw.plain, end)],
				cstart: start,
				cend:   end,
			})
		}
		if len(frags) == 0 {
			continue
		}
		text := ""
		if first := frags[0]; first.line >= 0 && first.line < len(plainLines) {
			text = cellSlice(plainLines[first.line], first.cstart, first.cend)
		}
		if key := l.Destination + "\x00" + text; imageCounts[key] > 0 {
			imageCounts[key]--
			continue
		}
		// A wrapped no-alt image defeats the exact match above: its
		// hyperlink reaches the map as one entry per wrapped line,
		// each carrying only that line's slice of the URL, and a link
		// wrapping such an image is reported with the URL's first
		// line as its text. Drop those entries by containment.
		if trimmed := strings.TrimSpace(text); trimmed != "" && dropsAsImage(l.Destination, trimmed, a) {
			continue
		}
		out.links = append(out.links, docLink{
			text:  text,
			dest:  l.Destination,
			kind:  classifyDest(l.Destination),
			frags: frags,
			line:  frags[0].line,
			col:   frags[0].cstart,
		})
	}

	// Anchor-only links: rendered without a hyperlink in
	// prose, so they are absent from the fork's map; locate
	// their text in source order. Anchor links inside code
	// blocks do carry OSC 8 since fork v2.2.8 and arrive in
	// the map with exact fragments — count those so the
	// candidate pass does not add a second, mislocated stop
	// for the same occurrence.
	mapAnchors := map[string]int{}
	for _, l := range out.links {
		if l.kind == kindAnchor {
			mapAnchors[l.dest+"\x00"+l.text]++
		}
	}
	if a != nil {
		// Anchor candidates in source order: authored links
		// plus extra (reference-definition/implicit) links
		// whose destination is an anchor — the diagram names
		// in the philosophy showcase (v2.7.0).
		cands := append([]srcLink{}, a.explicit...)
		for _, group := range extra {
			cands = append(cands, group...)
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].start < cands[j].start })
		cursor := 0
		for _, l := range cands {
			if l.text == "" || classifyDest(l.dest) != kindAnchor {
				continue
			}
			if key := l.dest + "\x00" + l.text; mapAnchors[key] > 0 {
				mapAnchors[key]--
				continue
			}
			start, end, ok := findMatch(pm.plain, cursor, l.text)
			if !ok {
				continue
			}
			cursor = end
			frags := fragsFor(pm, start, end)
			if len(frags) == 0 {
				continue
			}
			out.links = append(out.links, docLink{
				text:  l.text,
				dest:  l.dest,
				kind:  kindAnchor,
				frags: frags,
				line:  frags[0].line,
				col:   frags[0].cstart,
			})
		}
	}

	// The fork's map is in document order; anchor links are merged in by
	// their rendered position so the walk sees one document-wide order.
	sort.SliceStable(out.links, func(i, j int) bool {
		if out.links[i].line != out.links[j].line {
			return out.links[i].line < out.links[j].line
		}
		return out.links[i].col < out.links[j].col
	})

	if a != nil {
		// Plain offsets at which each rendered line starts, for
		// the heading search below.
		lineStart := make([]int, len(plainLines)+1)
		off := 0
		for i, ln := range plainLines {
			lineStart[i] = off
			off += len(ln) + 1
		}
		lineStart[len(plainLines)] = off

		hcursor := 0
		for _, h := range a.headings {
			text := h.renderText
			if text == "" {
				text = h.text
			}
			if text == "" {
				continue
			}
			pos, end, ok := findHeading(pm, lineStart, hcursor, text)
			if !ok {
				continue
			}
			hcursor = end
			out.anchors[h.slug] = pm.lineOfPlain[pos]
			if h.section {
				// A document-level heading also becomes a
				// table-of-contents entry (design B1), at the
				// same rendered line its anchor resolved to.
				// The entry also carries the heading as
				// rendered (styled CAPS), the last line it
				// occupies, and its indentation relative to
				// the text column, for the breadcrumb bar
				// (v2.2.0).
				line := pm.lineOfPlain[pos]
				endLine := line
				if end > pos {
					endLine = pm.lineOfPlain[end-1]
				}
				indent := 0
				if line >= 0 && line < len(plainLines) {
					byteInLine := pos - lineStart[line]
					if byteInLine > len(plainLines[line]) {
						byteInLine = len(plainLines[line])
					}
					if byteInLine > 0 {
						indent = runewidth.StringWidth(plainLines[line][:byteInLine]) - margin
					}
				}
				out.headings = append(out.headings, tocEntry{
					line:       line,
					level:      h.level,
					text:       h.text,
					renderText: text,
					endLine:    endLine,
					indent:     max(0, indent),
				})
			}
		}
	}
	return out
}

// dropsAsImage reports whether a link-map entry with the given
// destination and (first-fragment) text belongs to an image
// construct rather than to a walkable link: a fragment of a no-alt
// image's own hyperlink (the image's text is its URL, which wraps
// into one map entry per line), or the entry for a link whose whole
// content is an empty-alt image (reported under the outer
// destination with the URL's first line as its text).
func dropsAsImage(dest, text string, a *sourceAnalysis) bool {
	if a == nil {
		return false
	}
	for _, img := range a.images {
		if img.dest == dest && img.text == img.dest && strings.Contains(img.text, text) {
			return true
		}
	}
	for _, li := range a.linkedImages {
		if li.outerDest == dest && strings.Contains(li.imageText, text) {
			return true
		}
	}
	return false
}

// cellOffset returns the plain byte offset at the given cell column of a
// plain-text line.
func cellOffset(plain string, cell int) int {
	if cell <= 0 {
		return 0
	}
	col := 0
	for i, r := range plain {
		if col >= cell {
			return i
		}
		w := runewidth.RuneWidth(r)
		if col+w > cell {
			return i
		}
		col += w
	}
	return len(plain)
}

// cellSlice returns the text between two cell columns of a plain line.
func cellSlice(plain string, start, end int) string {
	lo := cellOffset(plain, start)
	hi := cellOffset(plain, end)
	if lo > hi {
		return ""
	}
	return plain[lo:hi]
}

// findMatch finds needle in plain starting at or after `from`, tolerating
// wrapping: a space in the needle matches any run of whitespace in the
// text (a wrap replaces the space with a line break plus indentation).
// It returns the plain offsets of the match.
func findMatch(plain string, from int, needle string) (int, int, bool) {
	needle = strings.Join(strings.Fields(needle), " ")
	if needle == "" || from > len(plain) {
		return 0, 0, false
	}
	for start := from; start < len(plain); {
		idx := strings.IndexByte(plain[start:], needle[0])
		if idx < 0 {
			return 0, 0, false
		}
		s := start + idx
		if end, ok := matchAt(plain, s, needle); ok {
			return s, end, true
		}
		start = s + 1
	}
	return 0, 0, false
}

// findHeading locates a heading's rendered text in the plain
// content, searching from plain offset `from`. A heading's text
// can also occur in prose — a section's opening paragraph often
// names the subsections below it — and the first such occurrence
// is not the heading: a jump to it lands in the section text
// instead of on the title (v1.9.1). Candidates are therefore
// preferred in order: a match that stands as its line's whole
// content, behind nothing but the line's indent and the markdown
// '#' prefix — a heading as glamour renders it; then a match
// merely at such a line start; then the first match of any kind,
// the historical behaviour, kept as the fallback when no
// candidate looks like a heading.
func findHeading(pm plainMap, lineStart []int, from int, needle string) (int, int, bool) {
	plain := pm.plain
	var firstAny, firstStart *[2]int
	for from <= len(plain) {
		s, e, ok := findMatch(plain, from, needle)
		if !ok {
			break
		}
		if firstAny == nil {
			firstAny = &[2]int{s, e}
		}
		line := pm.lineOfPlain[s]
		prefix := strings.ReplaceAll(plain[lineStart[line]:s], " ", "")
		if prefix == "" || strings.Trim(prefix, "#") == "" {
			if firstStart == nil {
				firstStart = &[2]int{s, e}
			}
			endLine := pm.lineOfPlain[e-1]
			if strings.Trim(plain[e:lineStart[endLine+1]-1], " ") == "" {
				return s, e, true
			}
		}
		from = s + 1
	}
	if firstStart != nil {
		return firstStart[0], firstStart[1], true
	}
	if firstAny != nil {
		return firstAny[0], firstAny[1], true
	}
	return 0, 0, false
}

func matchAt(plain string, s int, needle string) (int, bool) {
	i, j := s, 0
	for j < len(needle) {
		if needle[j] == ' ' {
			if i >= len(plain) || !isSpaceByte(plain[i]) {
				return 0, false
			}
			for i < len(plain) && isSpaceByte(plain[i]) {
				i++
			}
			j++
			continue
		}
		if i >= len(plain) || plain[i] != needle[j] {
			return 0, false
		}
		i++
		j++
	}
	return i, true
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// fragsFor converts a plain byte range into per-line raw fragments.
func fragsFor(pm plainMap, start, end int) []spanFrag {
	var frags []spanFrag
	pos := start
	for pos < end {
		line := pm.lineOfPlain[pos]
		// Advance to the end of this line's portion of the range.
		next := pos
		for next < end && pm.lineOfPlain[next] == line {
			next++
		}
		// A trailing newline belongs to no fragment.
		fragEnd := next
		if fragEnd > pos && pm.plain[fragEnd-1] == '\n' {
			fragEnd--
		}
		// Whitespace at a fragment's edges is wrap indentation, not
		// link text.
		for pos < fragEnd && (pm.plain[pos] == ' ' || pm.plain[pos] == '\t') {
			pos++
		}
		for fragEnd > pos && (pm.plain[fragEnd-1] == ' ' || pm.plain[fragEnd-1] == '\t') {
			fragEnd--
		}
		if fragEnd > pos {
			ls := pos
			for ls > 0 && pm.plain[ls-1] != '\n' {
				ls--
			}
			frags = append(frags, spanFrag{
				line:   line,
				start:  pm.rawOfPlain[pos],
				end:    pm.rawOfPlain[fragEnd],
				cstart: runewidth.StringWidth(pm.plain[ls:pos]),
				cend:   runewidth.StringWidth(pm.plain[ls:fragEnd]),
			})
		}
		pos = next
	}
	return frags
}

const (
	revVideoOn  = "\x1b[7m"
	revVideoOff = "\x1b[27m"
)

// fragStyle pairs a fragment with the SGR sequences wrapping it.
type fragStyle struct {
	frag    spanFrag
	on, off string
	// replace, when set, substitutes the fragment's text
	// (the fold indicator glyph, painted only while the
	// walk selects it — design B2).
	replace string
}

// reassertAfterResets returns s with on inserted after every SGR
// reset, so a fragment's styling survives the resets in glamour's
// own rendering. The reset is spelled both \x1b[0m and \x1b[m in
// glamour's output, and occasionally leads a combined sequence
// (\x1b[0;38;5;252m), where the attributes reset before the
// parameters that follow apply; all three forms are re-asserted.
func reassertAfterResets(s, on string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	i := 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				params := s[i+2 : j]
				b.WriteString(s[i : j+1])
				if params == "" || params == "0" || strings.HasPrefix(params, "0;") {
					b.WriteString(on)
				}
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// applyFragStyles wraps each styled fragment in its on/off sequences.
// Resets inside a fragment re-assert the sequences so the styling
// survives glamour's own. Fragment offsets are byte offsets into the
// whole content string.
func applyFragStyles(content string, styled []fragStyle) string {
	if len(styled) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	lineStart := make([]int, len(lines))
	off := 0
	for i, ln := range lines {
		lineStart[i] = off
		off += len(ln) + 1
	}
	byLine := map[int][]fragStyle{}
	for _, fs := range styled {
		byLine[fs.frag.line] = append(byLine[fs.frag.line], fs)
	}
	for ln, frags := range byLine {
		if ln < 0 || ln >= len(lines) {
			continue
		}
		line := lines[ln]
		base := lineStart[ln]
		// Apply right to left so earlier offsets stay valid.
		sort.Slice(frags, func(a, b int) bool { return frags[a].frag.start > frags[b].frag.start })
		for _, fs := range frags {
			s, e := fs.frag.start-base, fs.frag.end-base
			if s < 0 || e > len(line) || s >= e {
				continue
			}
			s, e = snapOutOfEscapes(line, s, e)
			if s >= e {
				continue
			}
			frag := reassertAfterResets(line[s:e], fs.on)
			if fs.replace != "" {
				frag = fs.replace
			}
			line = line[:s] + fs.on + frag + fs.off + line[e:]
		}
		lines[ln] = line
	}
	return strings.Join(lines, "\n")
}

// snapOutOfEscapes moves the [s, e) byte range so neither boundary
// falls inside an escape sequence in line: a start inside a sequence
// moves to just past it, an end inside one moves to just before it.
// Fragment offsets are computed from the plain-text map, and a range
// that overruns its text (a wrapped image URL's fragment did) would
// otherwise splice the styling sequences into the middle of one of
// glamour's own, printing its tail (e.g. "38;5;252m") as text.
func snapOutOfEscapes(line string, s, e int) (int, int) {
	for i := 0; i < len(line); {
		if line[i] != '\x1b' {
			i++
			continue
		}
		end := escapeSeqEnd(line, i)
		if s > i && s < end {
			s = end
		}
		if e > i && e < end {
			e = i
		}
		i = end
	}
	return s, e
}

// escapeSeqEnd returns the offset just past the escape sequence
// starting at line[i] (line[i] must be ESC). CSI sequences run to a
// final byte in @–~; OSC sequences run to BEL or ESC \; anything
// else is the ESC plus one byte.
func escapeSeqEnd(line string, i int) int {
	if i+1 >= len(line) {
		return len(line)
	}
	switch line[i+1] {
	case '[':
		for j := i + 2; j < len(line); j++ {
			if line[j] >= '@' && line[j] <= '~' {
				return j + 1
			}
		}
		return len(line)
	case ']':
		for j := i + 2; j < len(line); j++ {
			if line[j] == '\a' {
				return j + 1
			}
			if line[j] == '\x1b' && j+1 < len(line) && line[j+1] == '\\' {
				return j + 2
			}
		}
		return len(line)
	default:
		return i + 2
	}
}

// highlightLink returns content with the link's fragments wrapped in
// reverse video.
func highlightLink(content string, link docLink) string {
	styled := make([]fragStyle, 0, len(link.frags))
	for _, f := range link.frags {
		styled = append(styled, fragStyle{frag: f, on: revVideoOn, off: revVideoOff})
	}
	return applyFragStyles(content, styled)
}

// styleLinks returns content with every link's fragments underlined
// (the affordance that identifies a link at rest) and the selected
// link, if any, additionally wrapped in reverse video. The underline
// is deliberately NOT coloured: the SGR 58 underline-colour sequence
// (58;5;<n>) is misparsed by terminals without support for it — the
// parameter 5 is applied on its own, which is the blink attribute, and
// the links flash. A plain underline takes the link text's colour.
func styleLinks(content string, links []docLink, sel int) string {
	return applyFragStyles(content, linkFragStyles(links, sel, true))
}

// linkFragStyles returns the styled fragments for the link
// painting in the element grammar (v2.16.5): resting links
// keep the stylesheet rest appearance (underline when the
// style allows), the walked link is bold inverse, a report
// link carries strikethrough+faint. Fold indicators and
// annotation segments paint in their overlays (invisible
// at rest when hidden); the site-search field paints its
// input background in the panel, bold inverse on walk.
func linkFragStyles(links []docLink, sel int, underline bool) []fragStyle {
	ulOn := "\x1b[4m"
	ulOff := "\x1b[24m"
	var styled []fragStyle
	for i, l := range links {
		if l.kind == kindAnnotation {
			continue // paintAnnotations owns the segment
		}
		if l.kind == kindFold {
			// Invisible at rest; bold on hover, bold
			// inverse on walk (ruling 4), painted by
			// the overlays. sel here is the walk.
			if i != sel {
				continue
			}
			for _, f := range l.frags {
				styled = append(styled, fragStyle{
					frag: f, on: gramWalkOn, off: gramWalkOff,
					replace: l.foldGlyph,
				})
			}
			continue
		}
		if l.kind == kindSiteSearch {
			if i != sel {
				continue
			}
			for _, f := range l.frags {
				f.cstart += 2
				f.cend -= 2
				if f.cend > f.cstart {
					styled = append(styled, fragStyle{
						frag: f, on: gramWalkOn, off: gramWalkOff})
				}
			}
			continue
		}
		on, off := "", ""
		switch {
		case i == sel && l.report:
			on = gramWalkOn + gramStrikeOn
			off = gramStrikeOff + gramWalkOff
			if underline {
				on += ulOn
				off = ulOff + off
			}
		case i == sel:
			on, off = gramWalkOn, gramWalkOff
			if underline {
				on += ulOn
				off = ulOff + off
			}
		case l.report:
			on, off = gramReportOn, "\x1b[22;29m"
			if underline {
				on += ulOn
				off = ulOff + off
			}
		case underline:
			on, off = ulOn, ulOff
		default:
			continue
		}
		for _, f := range l.frags {
			styled = append(styled, fragStyle{frag: f, on: on, off: off})
		}
	}
	return styled
}

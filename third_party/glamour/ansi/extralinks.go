package ansi

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// An ExtraLink supplies an implicit link: text-to-destination pairs that the
// renderer must treat as links during rendering. Every occurrence of Text in
// the document's text is rendered as a link to Destination, styled like any
// other link text (or like a broken link when Destination is marked broken,
// see [Options.BrokenDestinations]). Text inside an existing explicit link is
// never re-matched.
type ExtraLink struct {
	Text        string
	Destination string
}

// extraLinkIndex holds the caller-supplied extra links, prepared for
// matching: definitions with the longest text first, so that at any given
// position the longest match wins, and empty texts (which can never match
// anything meaningful) are skipped.
type extraLinkIndex struct {
	defs []ExtraLink
}

// newExtraLinkIndex prepares the extra links for matching. It is nil-safe:
// an empty or nil slice yields a nil index, which matches nothing.
func newExtraLinkIndex(links []ExtraLink) *extraLinkIndex {
	defs := make([]ExtraLink, 0, len(links))
	for _, l := range links {
		if l.Text == "" {
			continue
		}
		defs = append(defs, l)
	}
	if len(defs) == 0 {
		return nil
	}
	sort.SliceStable(defs, func(i, j int) bool {
		return len(defs[i].Text) > len(defs[j].Text)
	})
	return &extraLinkIndex{defs: defs}
}

// newBrokenDestinationSet builds the set of destinations marked broken.
func newBrokenDestinationSet(destinations []string) map[string]struct{} {
	if len(destinations) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(destinations))
	for _, d := range destinations {
		set[d] = struct{}{}
	}
	return set
}

// match returns the definition whose text is at the start of s, preferring
// the longest one.
func (idx *extraLinkIndex) match(s string) (ExtraLink, bool) {
	if idx == nil {
		return ExtraLink{}, false
	}
	for _, def := range idx.defs {
		if strings.HasPrefix(s, def.Text) {
			return def, true
		}
	}
	return ExtraLink{}, false
}

// splitByExtraLinks splits text into a sequence of renderers: plain
// BaseElements for the gaps between matches and LinkElements for the matched
// substrings. It returns nil when the text contains no match, so callers can
// keep rendering the text as a single element.
func (ctx RenderContext) splitByExtraLinks(text string) []ElementRenderer {
	if ctx.options.extraLinkIndex == nil {
		return nil
	}

	var elements []ElementRenderer
	var b strings.Builder
	pos := 0
	for pos < len(text) {
		if def, ok := ctx.options.extraLinkIndex.match(text[pos:]); ok {
			if b.Len() > 0 {
				elements = append(elements, &BaseElement{
					Token: b.String(),
					Style: ctx.options.Styles.Text,
				})
				b.Reset()
			}
			elements = append(elements, ctx.extraLinkElement(def))
			pos += len(def.Text)
			continue
		}
		// No match at this position; advance one rune so multibyte
		// characters are never split.
		_, size := utf8.DecodeRuneInString(text[pos:])
		if size == 0 {
			size = 1
		}
		b.WriteString(text[pos : pos+size])
		pos += size
	}
	if len(elements) == 0 {
		return nil
	}
	if b.Len() > 0 {
		elements = append(elements, &BaseElement{
			Token: b.String(),
			Style: ctx.options.Styles.Text,
		})
	}
	return elements
}

// extraLinkElement returns the renderer for one extra link occurrence: the
// link text styled (and hyperlinked) like a regular link, never followed by
// its destination. An implicit link's destination is not printed as text;
// callers retrieve it from the OSC 8 sequence or the rendered link map.
func (ctx RenderContext) extraLinkElement(def ExtraLink) ElementRenderer {
	return &LinkElement{
		BaseURL:  ctx.options.BaseURL,
		URL:      def.Destination,
		Children: []ElementRenderer{&BaseElement{Token: def.Text}},
		SkipHref: true,
	}
}

// extraLinksInCodeBlocks reports whether extra links must also be matched
// inside code blocks.
func (ctx RenderContext) extraLinksInCodeBlocks() bool {
	return ctx.options.LinksInCodeBlocks && ctx.options.extraLinkIndex != nil
}

// injectCodeLinks matches extra links in the visible text of rendered code
// (chroma-highlighted or plain) and wraps each match in an OSC 8 hyperlink
// carrying the link text style. The matched region is re-styled as a link:
// the syntax highlighting within it is replaced by the link's own style, and
// the highlighting active before the match is re-applied after it, so the
// rest of the line keeps its colors.
//
// Matching happens on the visible text of each line, so a match spanning
// two syntax tokens (with the highlighter's escape sequences in between in
// the raw bytes) is found and linked as one.
func (ctx RenderContext) injectCodeLinks(code string) string {
	if !ctx.extraLinksInCodeBlocks() {
		return code
	}

	lines := strings.SplitAfter(code, "\n")
	for i, line := range lines {
		scan := scanLine(line)
		if !containsMatch(ctx.options.extraLinkIndex, scan.visible) {
			continue
		}
		lines[i] = ctx.injectCodeLinksInLine(line, scan)
	}
	return strings.Join(lines, "")
}

// containsMatch reports whether any extra link's text occurs in s, as a
// cheap pre-check so lines without matches pay no splicing cost.
func containsMatch(idx *extraLinkIndex, s string) bool {
	for _, def := range idx.defs {
		if strings.Contains(s, def.Text) {
			return true
		}
	}
	return false
}

// injectCodeLinksInLine injects links into one rendered code line, using its
// scan.
func (ctx RenderContext) injectCodeLinksInLine(line string, scan lineScan) string {
	matches := ctx.findVisibleMatches(scan.visible)
	if len(matches) == 0 {
		return line
	}

	var b strings.Builder
	linePos := 0 // byte position in the original line
	for _, m := range matches {
		start := scan.offsets[m.start]
		end := scan.offsets[m.end-1] + 1
		b.WriteString(line[linePos:start])

		def := m.def
		link := resolveRelativeURL(ctx.options.BaseURL, def.Destination)
		hyperlink, resetHyperlink, validURL := makeHyperlink(link)
		if !validURL && strings.HasPrefix(link, "#") {
			// Anchor-only destinations get no OSC 8 from
			// makeHyperlink (upstream prose behaviour), but
			// inside a code block the hyperlink sequence is
			// the only record of the link: without it the
			// match is neither in the link map nor walkable
			// (fork v2.2.8).
			hyperlink = ansi.SetHyperlink(link, "")
			resetHyperlink = ansi.ResetHyperlink()
			validURL = true
		}
		if validURL {
			b.WriteString(hyperlink)
		}
		style := ctx.linkTextStyle(link)
		b.WriteString(styleText(style, scan.visible[m.start:m.end]))
		if validURL {
			b.WriteString(resetHyperlink)
		}
		b.WriteString(ansi.ResetStyle)
		if sgr := scan.sgrAt(m.end); sgr != "" {
			// Restore the syntax highlighting that was active at the
			// end of the match, so the rest of the line keeps its
			// colors.
			b.WriteString(sgr)
		}
		linePos = end
	}
	b.WriteString(line[linePos:])
	return b.String()
}

// visibleMatch is one extra link match in a line's visible text: the
// definition and the half-open byte range within the visible text.
type visibleMatch struct {
	def        ExtraLink
	start, end int
}

// findVisibleMatches finds non-overlapping extra link matches in the visible
// text s, scanning left to right and preferring the longest match at each
// position.
func (ctx RenderContext) findVisibleMatches(s string) []visibleMatch {
	idx := ctx.options.extraLinkIndex
	var matches []visibleMatch
	pos := 0
	for pos < len(s) {
		if def, ok := idx.match(s[pos:]); ok {
			matches = append(matches, visibleMatch{def: def, start: pos, end: pos + len(def.Text)})
			pos += len(def.Text)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[pos:])
		if size == 0 {
			size = 1
		}
		pos += size
	}
	return matches
}

package ui

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	readability "codeberg.org/readeck/go-readability/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
)

// Native HTML conversion (design B24, v2.7.0): when no
// external html_converter command is configured, zogg
// converts HTML itself — Mozilla Readability extraction
// (readeck/go-readability) feeding html-to-markdown — with
// no Node/mdream dependency. An external command, when
// configured, still wins; html_converter: "" disables HTML
// loading (links open in the browser), and "native" selects
// this converter explicitly. Readability is on by default;
// when extraction fails or yields too little, the full page
// converts instead. Frontmatter carries the readability
// metadata (title, byline, source).

func nativeConverter() *converter.Converter {
	conv := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
			// NewlineBehaviorPreserve (v2.7.3): a cell containing
			// block content (a Wikipedia infobox image +
			// caption) otherwise makes the plugin abandon
			// the whole table to run-together fallback text.
			// Minimal padding keeps converted rows short.
			table.NewTablePlugin(
				table.WithNewlineBehavior(table.NewlineBehaviorPreserve),
				table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal),
			),
			strikethrough.NewStrikethroughPlugin(),
		),
	)
	// Anchor markers (v2.7.5): preserveAnchors plants
	// <!--zogg-anchor:ID--> comments at id/name targets;
	// the converter would drop comments, so render ours
	// through as Markdown HTML comments. The pager scans
	// them back into its anchor table; glamour renders
	// them invisibly.
	// The base plugin marks comments for removal in the
	// pre-render phase; claim them back as inline so the
	// renderer below sees them. Non-marker comments still
	// render as nothing (the fallback has no children).
	conv.Register.TagType("#comment", converter.TagTypeInline,
		converter.PriorityEarly)
	conv.Register.Renderer(
		func(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
			if n.Type == html.CommentNode &&
				(strings.HasPrefix(strings.TrimSpace(n.Data), "zogg-anchor:") ||
					strings.TrimSpace(n.Data) == "zogg-borderless-table") {
				w.WriteString("<!--" + strings.TrimSpace(n.Data) + "-->")
				return converter.RenderSuccess
			}
			return converter.RenderTryNext
		}, converter.PriorityEarly)
	return conv
}

func convertHTMLNative(pageURL string, pageHTML []byte) (string, error) {
	// The base for resolving relative destinations is the
	// full final page URL, not scheme+host (v2.7.3): a
	// fragment-only citation link resolved against the host
	// alone lost the article path
	// (https://en.wikipedia.org#cite_note-…).
	domain := pageURL
	conv := nativeConverter()
	// Border evidence (v2.13.4) is marked on the original
	// page before readability extraction, which strips
	// border/style attributes: a framed table carries a
	// data-zogg-framed attribute through extraction (class
	// and border are stripped; data-* survives), where
	// isBorderlessTable reads it back.
	pageHTML = markFramedTables(pageHTML)
	// Fragment targets worth preserving (v2.7.5): every
	// fragment some link in the original page points at —
	// the table of contents may be extracted away while
	// its targets stay in the article.
	referenced := referencedFragments(pageHTML)
	convert := func(s string) (string, error) {
		return conv.ConvertString(
			preserveAnchors(fillImageAlt(markLayoutTables(s)), referenced),
			converter.WithDomain(domain))
	}

	var title, byline, articleHTML string
	if u, err := url.Parse(pageURL); err == nil {
		if art, err := readability.FromReader(bytes.NewReader(pageHTML), u); err == nil && art.Node != nil {
			var buf bytes.Buffer
			if err := art.RenderHTML(&buf); err == nil {
				articleHTML = buf.String()
				title = strings.TrimSpace(art.Title())
				byline = strings.TrimSpace(art.Byline())
			}
		}
	}
	// Too little extracted text means readability latched
	// onto a fragment; convert the full page instead.
	// The same when extraction keeps only a sliver of a
	// list-heavy page (v2.9.0: a Rosetta Code category
	// rendered its intro alone, the subcategory and page
	// lists — the page's substance — dropped): extracted
	// text and links both under a third of the page's,
	// with many links on the page, falls back to the
	// full page minus its chrome (thresholds generalised
	// v2.9.8: news.ycombinator.com came up empty).
	md := ""
	extractedText := len(strings.TrimSpace(stripTags(articleHTML)))
	listHeavy := false
	if extractedText >= 200 {
		fullText := len(strings.TrimSpace(stripTags(string(pageHTML))))
		fullLinks := strings.Count(string(pageHTML), "<a ")
		extractedLinks := strings.Count(articleHTML, "<a ")
		listHeavy = fullLinks >= 20 &&
			extractedText*3 < fullText &&
			extractedLinks*3 < fullLinks
	}
	if extractedText >= 200 && !listHeavy {
		if out, err := convert(articleHTML); err == nil {
			md = out
		}
	}
	// Whatever the extraction kept, if the converted
	// result renders only a sliver of a substantial page
	// (a table the converter dropped, say), drop
	// readability and render the full page (v2.9.8).
	if md != "" && conversionTooLittle(md, pageHTML) {
		if out, err := convert(stripPageChrome(string(pageHTML))); err == nil &&
			wordCount(out) > wordCount(md) {
			md = out
		}
	}
	if strings.TrimSpace(md) == "" {
		out, err := convert(stripPageChrome(string(pageHTML)))
		if err != nil {
			return "", fmt.Errorf("native HTML conversion failed for %s: %w", pageURL, err)
		}
		md = out
	}
	if strings.TrimSpace(md) == "" {
		return "", fmt.Errorf("native HTML conversion produced no output for %s", pageURL)
	}
	// The page H1 opens the document (v2.7.4): readability
	// extraction drops it (Wikipedia's firstHeading), leaving
	// the title only in frontmatter. Lift the page's actual
	// <h1> node into the document (v2.7.5), preserving its
	// markup and links; synthesising a heading from the
	// title metadata is only the fallback when the page has
	// no <h1> at all. Never duplicated when extraction kept
	// an H1.
	h1Node, h1Text := chooseH1(pageHTML, title)
	if title == "" {
		title = h1Text
	}
	if !hasH1Heading(md) {
		heading := ""
		if h1Node != nil {
			var buf bytes.Buffer
			if err := html.Render(&buf, h1Node); err == nil {
				if out, err := convert(buf.String()); err == nil {
					heading = strings.Join(strings.Fields(out), " ")
				}
			}
		}
		if !strings.HasPrefix(heading, "# ") {
			// No usable <h1> node: fall back to the title.
			heading = ""
			if title != "" {
				heading = "# " + strings.Join(strings.Fields(title), " ")
			}
		}
		if heading != "" {
			md = heading + "\n\n" + strings.TrimLeft(md, "\n")
		}
	}
	if title != "" || byline != "" {
		var fm strings.Builder
		fm.WriteString("---\n")
		if title != "" {
			fmt.Fprintf(&fm, "title: %q\n", title)
		}
		if byline != "" {
			fmt.Fprintf(&fm, "byline: %q\n", byline)
		}
		fmt.Fprintf(&fm, "source: %q\n---\n\n", pageURL)
		md = fm.String() + md
	}
	// Logical lines for source view (v2.15.1).
	return normalizeConvertedMarkdown(md), nil
}

// hasH1Heading reports whether the Markdown already has a
// level-1 heading outside fenced code (v2.7.4).
func hasH1Heading(md string) bool {
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(line, "# ") {
			return true
		}
	}
	return false
}

// nodeTextOf is an HTML node's text, whitespace-folded.
func nodeTextOf(n *html.Node) string {
	var b strings.Builder
	var text func(*html.Node)
	text = func(c *html.Node) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
			b.WriteString(" ")
		}
		for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
			text(ch)
		}
	}
	text(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// chooseH1 picks the page's article <h1> node and its text
// (v2.7.5). The first <h1> in document order is often the
// site title (IEP: "Internet Encyclopedia of Philosophy"
// precedes "Just War Theory"), so the readability title
// arbitrates: an exact text match wins, then an <h1> the
// title extends with a separator suffix ("Just War Theory
// | Internet Encyclopedia of Philosophy"), then the first
// <h1> with text. Nil when the page has none.
func chooseH1(pageHTML []byte, title string) (*html.Node, string) {
	doc, err := html.Parse(bytes.NewReader(pageHTML))
	if err != nil {
		return nil, ""
	}
	var h1s []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "h1" &&
			nodeTextOf(n) != "" {
			h1s = append(h1s, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if len(h1s) == 0 {
		return nil, ""
	}
	title = strings.Join(strings.Fields(title), " ")
	if title != "" {
		for _, h := range h1s {
			if nodeTextOf(h) == title {
				return h, title
			}
		}
		for _, h := range h1s {
			text := nodeTextOf(h)
			rest, ok := strings.CutPrefix(title, text)
			rest = strings.TrimSpace(rest)
			if !ok || rest == "" {
				continue
			}
			switch rest[:1] {
			case "|", "-", "—", "–":
				return h, text
			}
		}
	}
	return h1s[0], nodeTextOf(h1s[0])
}

// referencedFragments collects every fragment a link in the
// page points at, percent-decoded (v2.7.5).
func referencedFragments(pageHTML []byte) map[string]bool {
	out := map[string]bool{}
	doc, err := html.Parse(bytes.NewReader(pageHTML))
	if err != nil {
		return out
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key != "href" {
					continue
				}
				if i := strings.Index(a.Val, "#"); i >= 0 &&
					i+1 < len(a.Val) {
					frag := a.Val[i+1:]
					if dec, err := url.PathUnescape(frag); err == nil {
						frag = dec
					}
					out[frag] = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// anchorMarker is the Markdown HTML comment carrying an
// anchor target through conversion (v2.7.5). The id is
// percent-escaped where a comment or the pager's scan
// could not carry it verbatim.
func anchorMarker(id string) string {
	esc := url.PathEscape(id)
	if strings.Contains(esc, "--") {
		esc = strings.ReplaceAll(esc, "-", "%2D")
	}
	return "zogg-anchor:" + esc
}

// preserveAnchors plants an anchor marker comment at every
// fragment target worth keeping (v2.7.5): legacy <a name>
// anchors and heading ids always, other id attributes when
// some link in the page references them. Without this the
// converter drops id/name and same-document hash links
// (#H4 on IEP, Wikipedia cite notes) have no target to
// jump to. An empty <a name/id> is replaced by its marker
// — left in place it converts to an empty link to the
// page itself. On any parse failure the input returns
// unchanged.
func preserveAnchors(s string, referenced map[string]bool) string {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return s
	}
	changed := false
	seen := map[string]bool{}
	var walk func(n *html.Node, ancestors []*html.Node)
	walk = func(n *html.Node, ancestors []*html.Node) {
		// Snapshot children: the walk inserts markers and
		// removes empty anchors as it goes.
		var children []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			children = append(children, c)
		}
		for _, c := range children {
			if c.Type != html.ElementNode {
				continue
			}
			id, name := "", ""
			for _, a := range c.Attr {
				switch a.Key {
				case "id":
					id = a.Val
				case "name":
					name = a.Val
				}
			}
			target := ""
			switch {
			case c.Data == "a" && name != "":
				target = name
			case id != "" && (referenced[id] || isHeadingTag(c.Data)):
				target = id
			}
			if target != "" && !seen[target] {
				seen[target] = true
				marker := &html.Node{
					Type: html.CommentNode,
					Data: anchorMarker(target),
				}
				if c.Data == "a" && nodeTextOf(c) == "" &&
					c.FirstChild == nil {
					// Empty anchor element: the marker
					// takes its place inside the parent
					// (a heading, typically).
					n.InsertBefore(marker, c)
					n.RemoveChild(c)
					changed = true
					continue
				}
				switch c.Data {
				case "table", "thead", "tbody", "tfoot",
					"tr", "td", "th", "caption", "colgroup":
					// An anchor on a table (the Gutenberg
					// footnote tables carry id on <table>
					// itself, v2.13.4) or inside one: a
					// marker planted inside the table is
					// dropped by the table converter, so
					// it goes before the table instead,
					// where it survives as its own line
					// and targets the table's first row.
					host, parent := c, n
					if c.Data != "table" {
						for i := len(ancestors) - 1; i >= 0; i-- {
							if ancestors[i].Data == "table" {
								host = ancestors[i]
								if i > 0 {
									parent = ancestors[i-1]
								} else {
									parent = n
								}
								break
							}
						}
					}
					parent.InsertBefore(marker, host)
				default:
					if c.FirstChild != nil {
						c.InsertBefore(marker, c.FirstChild)
					} else {
						c.AppendChild(marker)
					}
				}
				changed = true
			}
			walk(c, append(ancestors, c))
		}
	}
	walk(doc, nil)
	if !changed {
		return s
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return s
	}
	return buf.String()
}

func isHeadingTag(tag string) bool {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

// fillImageAlt gives alt-less images an alt text — the
// title attribute, else the image filename — before
// conversion (v2.7.3). An empty-alt linked image renders
// in the pager as its bare URL text; with an alt it
// renders as image Markdown with a readable label. On any
// parse failure the input returns unchanged.
func fillImageAlt(s string) string {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return s
	}
	changed := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			alt, title, src := "", "", ""
			for _, a := range n.Attr {
				switch a.Key {
				case "alt":
					alt = a.Val
				case "title":
					title = a.Val
				case "src":
					src = a.Val
				}
			}
			if strings.TrimSpace(alt) == "" {
				label := strings.TrimSpace(title)
				if label == "" && src != "" {
					if u, err := url.Parse(src); err == nil {
						base := path.Base(u.Path)
						if unesc, err := url.PathUnescape(base); err == nil {
							base = unesc
						}
						label = strings.TrimSpace(strings.NewReplacer(
							"_", " ", "-", " ").Replace(
							strings.TrimSuffix(base, path.Ext(base))))
					}
				}
				if label == "" {
					label = "Image"
				}
				replaced := false
				for i, a := range n.Attr {
					if a.Key == "alt" {
						n.Attr[i].Val = label
						replaced = true
					}
				}
				if !replaced {
					n.Attr = append(n.Attr, html.Attribute{Key: "alt", Val: label})
				}
				changed = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if !changed {
		return s
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return s
	}
	return buf.String()
}

func wordCount(s string) int { return len(strings.Fields(s)) }

// conversionTooLittle reports whether converted Markdown
// renders only a sliver — under a quarter of the words —
// of a substantial page (v2.9.8). A title alone from a
// page of hundreds of words is the shape it catches
// (news.ycombinator.com empty); an article extraction
// that keeps its substance stays.
func conversionTooLittle(md string, pageHTML []byte) bool {
	pageWords := wordCount(stripTags(string(pageHTML)))
	return pageWords >= 200 && wordCount(md)*4 < pageWords
}

// fallbackTooLittleConversion re-renders a page natively
// when an external converter's output is a sliver of it
// (v2.9.8), keeping the external output unless the native
// full render carries more of the page.
func fallbackTooLittleConversion(md, pageURL string, pageHTML []byte) string {
	if !conversionTooLittle(md, pageHTML) {
		return md
	}
	if out, err := convertHTMLNative(pageURL, pageHTML); err == nil &&
		wordCount(out) > wordCount(md) {
		return out
	}
	return md
}

// stripTags is a rough text-length probe for the readability
// fallback decision; it is not a sanitiser.
func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// restoreFragmentLinks repairs external-converter output
// (v2.7.6): mdream's minimal preset strips fragment-only
// links outright — IEP's table of contents came back as a
// plain numbered list — and drops the id/name targets
// they point at, so neither the TOC entries nor a
// URL#anchor open could jump. Zogg fetched the original
// HTML itself, so it can put both back: a fragment link
// whose text survives as a whole list item is re-wrapped
// as a link to the page URL plus fragment, and a heading
// carrying an anchor target gets the same zogg-anchor
// marker native conversion plants. Conservative by
// design: only exact whole-item / whole-heading text
// matches are touched, and anything already linked or
// marked is left alone.
func restoreFragmentLinks(md string, pageHTML []byte, pageURL string) string {
	doc, err := html.Parse(bytes.NewReader(pageHTML))
	if err != nil {
		return md
	}
	type fragLink struct{ frag, text string }
	var links []fragLink
	seenLink := map[string]bool{}
	// headingTargets maps normalised heading text to the
	// anchor ids the heading carries.
	headingTargets := map[string][]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "a" {
				for _, a := range n.Attr {
					if a.Key != "href" {
						continue
					}
					frag, ok := samePageFragment(a.Val, pageURL)
					if !ok {
						continue
					}
					text := nodeTextOf(n)
					key := frag + "\x00" + text
					if text != "" && !seenLink[key] {
						seenLink[key] = true
						links = append(links, fragLink{frag, text})
					}
				}
			}
			if isHeadingTag(n.Data) {
				var ids []string
				for _, a := range n.Attr {
					if a.Key == "id" && a.Val != "" {
						ids = append(ids, a.Val)
					}
				}
				var inner func(*html.Node)
				inner = func(c *html.Node) {
					if c.Type == html.ElementNode && c.Data == "a" {
						for _, a := range c.Attr {
							if (a.Key == "name" || a.Key == "id") &&
								a.Val != "" {
								ids = append(ids, a.Val)
							}
						}
					}
					for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
						inner(ch)
					}
				}
				inner(n)
				if len(ids) > 0 {
					text := nodeTextOf(n)
					if text != "" {
						headingTargets[text] = append(
							headingTargets[text], ids...)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if len(links) == 0 && len(headingTargets) == 0 {
		return md
	}

	lines := strings.Split(md, "\n")
	usedLink := map[string]bool{}
	for i, line := range lines {
		// Heading anchor markers.
		if m := mdHeadingRe.FindStringSubmatch(line); m != nil {
			text := normaliseMdText(m[2])
			for _, id := range headingTargets[text] {
				marker := "<!--" + anchorMarker(id) + "-->"
				if !strings.Contains(line, marker) {
					line = m[1] + " " + marker + m[2]
					lines[i] = line
				}
			}
			continue
		}
		// Fragment links surviving as whole list items.
		m := mdListItemRe.FindStringSubmatch(line)
		if m == nil || strings.Contains(m[2], "](") {
			continue
		}
		text := normaliseMdText(m[2])
		for _, l := range links {
			key := l.frag + "\x00" + l.text
			if usedLink[key] || text != l.text {
				continue
			}
			if strings.Contains(md, "#"+l.frag+")") {
				usedLink[key] = true
				continue
			}
			lines[i] = m[1] + "[" + strings.TrimSpace(m[2]) +
				"](" + pageURL + "#" + l.frag + ")"
			usedLink[key] = true
			break
		}
	}
	return strings.Join(lines, "\n")
}

var (
	mdHeadingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*$`)
	mdListItemRe = regexp.MustCompile(`^(\s*(?:\d+[.)]|[-*+])\s+)(.+?)\s*$`)
	mdLinkRe     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
)

// normaliseMdText reduces a Markdown fragment to its plain
// text for comparison with HTML node text: link syntax
// unwrapped, emphasis/code markers dropped, whitespace
// folded.
func normaliseMdText(s string) string {
	s = anchorMarkerStripRe.ReplaceAllString(s, "")
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("*", "", "_", "", "`", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var anchorMarkerStripRe = regexp.MustCompile(`<!--\s*zogg-anchor:[^\s]+?\s*-->`)

// samePageFragment reports the fragment of an href that
// points into the page itself — fragment-only, or the
// page's own URL plus fragment (v2.7.6).
func samePageFragment(href, pageURL string) (string, bool) {
	i := strings.Index(href, "#")
	if i < 0 || i+1 >= len(href) {
		return "", false
	}
	if href[:i] != "" && href[:i] != pageURL {
		return "", false
	}
	frag := href[i+1:]
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	return frag, true
}

// stripPageChrome removes navigation chrome (header,
// nav, footer, aside, forms, scripts, styles) for the
// list-heavy fallback conversion (v2.9.0), keeping the
// lists that are the page's substance.
func stripPageChrome(pageHTML string) string {
	doc, err := html.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return pageHTML
	}
	var prune func(*html.Node)
	prune = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode {
				switch c.Data {
				case "header", "nav", "footer", "aside",
					"form", "script", "style", "noscript":
					n.RemoveChild(c)
					c = next
					continue
				}
			}
			prune(c)
			c = next
		}
	}
	prune(doc)
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return pageHTML
	}
	return buf.String()
}

// markLayoutTables plants a <!--zogg-borderless-table-->
// marker before every borderless table (v2.9.10; rule
// reversed v2.13.4, Paulo): an HTML table with no visible
// borders in the source renders without box borders —
// no border attribute, border="0", role=presentation/
// none, frame-void/rules-none classes and plain data
// tables alike. Only explicit border evidence earns the
// frame: a positive border attribute, visible inline
// border styling, or a wikitable/infobox class (whose
// site stylesheet draws the borders). Native Markdown
// tables are untouched and keep their frame. The pager
// renders a marked table with spaces instead of box
// characters, same spacing.
func markLayoutTables(s string) string {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return s
	}
	changed := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		var children []*html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			children = append(children, c)
		}
		for _, c := range children {
			if c.Type == html.ElementNode && c.Data == "table" &&
				isBorderlessTable(c) {
				n.InsertBefore(&html.Node{
					Type: html.CommentNode,
					Data: "zogg-borderless-table",
				}, c)
				changed = true
			}
			walk(c)
		}
	}
	walk(doc)
	if !changed {
		return s
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return s
	}
	return buf.String()
}

// hasExplicitBorder reports a table's border evidence in
// the original page (v2.13.4): a positive border
// attribute, visible inline border styling, or a
// wikitable/infobox class whose site stylesheet draws
// the borders. Everything else — no attribute,
// border="0", frame-void/rules-none, plain data tables —
// is borderless in the source and renders borderless.
func hasExplicitBorder(t *html.Node) bool {
	for _, a := range t.Attr {
		switch strings.ToLower(a.Key) {
		case "border":
			if v := strings.TrimSpace(a.Val); v != "" && v != "0" {
				return true
			}
		case "class":
			class := strings.ToLower(a.Val)
			if strings.Contains(class, "wikitable") ||
				strings.Contains(class, "infobox") {
				return true
			}
		case "data-zogg-framed":
			return true
		case "style":
			style := strings.ToLower(a.Val)
			if strings.Contains(style, "border") &&
				!strings.Contains(style, "border: none") &&
				!strings.Contains(style, "border:none") &&
				!strings.Contains(style, "border: 0") &&
				!strings.Contains(style, "border:0") &&
				!strings.Contains(style, "border-style: none") &&
				!strings.Contains(style, "border-style:none") &&
				!strings.Contains(style, "border-width: 0") &&
				!strings.Contains(style, "border-width:0") {
				return true
			}
		}
	}
	return false
}

// isBorderlessTable reports whether an HTML table carries
// no explicit border evidence (v2.13.4): borderless is
// the default, a frame must be earned.
func isBorderlessTable(t *html.Node) bool {
	return !hasExplicitBorder(t)
}

// markFramedTables adds a data-zogg-framed attribute to
// every table with explicit border evidence in the
// original page (v2.13.4), before readability extraction
// strips the border/style/class attributes that carry it
// (data-* attributes survive extraction).
func markFramedTables(pageHTML []byte) []byte {
	doc, err := html.Parse(bytes.NewReader(pageHTML))
	if err != nil {
		return pageHTML
	}
	changed := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "table" &&
			hasExplicitBorder(n) {
			found := false
			for _, a := range n.Attr {
				if strings.ToLower(a.Key) == "data-zogg-framed" {
					found = true
				}
			}
			if !found {
				n.Attr = append(n.Attr, html.Attribute{
					Key: "data-zogg-framed", Val: "1"})
				changed = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if !changed {
		return pageHTML
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return pageHTML
	}
	return buf.Bytes()
}

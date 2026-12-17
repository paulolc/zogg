package ui

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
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
	return converter.NewConverter(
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
}

func convertHTMLNative(pageURL string, pageHTML []byte) (string, error) {
	// The base for resolving relative destinations is the
	// full final page URL, not scheme+host (v2.7.3): a
	// fragment-only citation link resolved against the host
	// alone lost the article path
	// (https://en.wikipedia.org#cite_note-…).
	domain := pageURL
	conv := nativeConverter()
	convert := func(s string) (string, error) {
		return conv.ConvertString(fillImageAlt(s), converter.WithDomain(domain))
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
	md := ""
	if len(strings.TrimSpace(stripTags(articleHTML))) >= 200 {
		if out, err := convert(articleHTML); err == nil {
			md = out
		}
	}
	if strings.TrimSpace(md) == "" {
		out, err := convert(string(pageHTML))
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
	// the title only in frontmatter. Reinsert it from the
	// title metadata — or the page's own first <h1> — unless
	// the converted Markdown already carries an H1.
	if title == "" {
		title = firstH1Text(pageHTML)
	}
	if title != "" && !hasH1Heading(md) {
		heading := strings.Join(strings.Fields(title), " ")
		md = "# " + heading + "\n\n" + strings.TrimLeft(md, "\n")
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
	return md, nil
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

// firstH1Text is the text of the page's first <h1>, or ""
// (v2.7.4).
func firstH1Text(pageHTML []byte) string {
	doc, err := html.Parse(bytes.NewReader(pageHTML))
	if err != nil {
		return ""
	}
	var found string
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "h1" {
			var b strings.Builder
			var text func(*html.Node)
			text = func(c *html.Node) {
				if c.Type == html.TextNode {
					b.WriteString(c.Data)
				}
				for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
					text(ch)
				}
			}
			text(n)
			found = strings.Join(strings.Fields(b.String()), " ")
			return true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(doc)
	return found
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

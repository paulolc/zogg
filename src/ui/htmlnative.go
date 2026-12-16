package ui

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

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
			table.NewTablePlugin(),
			strikethrough.NewStrikethroughPlugin(),
		),
	)
}

func convertHTMLNative(pageURL string, html []byte) (string, error) {
	domain := ""
	if u, err := url.Parse(pageURL); err == nil {
		domain = u.Scheme + "://" + u.Host
	}
	conv := nativeConverter()
	convert := func(s string) (string, error) {
		return conv.ConvertString(s, converter.WithDomain(domain))
	}

	var title, byline, articleHTML string
	if u, err := url.Parse(pageURL); err == nil {
		if art, err := readability.FromReader(bytes.NewReader(html), u); err == nil && art.Node != nil {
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
		out, err := convert(string(html))
		if err != nil {
			return "", fmt.Errorf("native HTML conversion failed for %s: %w", pageURL, err)
		}
		md = out
	}
	if strings.TrimSpace(md) == "" {
		return "", fmt.Errorf("native HTML conversion produced no output for %s", pageURL)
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

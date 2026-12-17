package ui

import (
	"strings"
	"testing"
)

// v2.7.5 queue item 1: native conversion lifts the page's
// actual <h1> node — markup and links preserved — instead
// of synthesising a heading from title metadata. The site
// title <h1> that precedes the article <h1> (IEP) is not
// the one lifted; the readability title arbitrates.
func TestNativeConversionPreservesH1Node(t *testing.T) {
	para := strings.Repeat(
		"Just war theory deals with the justification of wars. ", 12)
	page := "<html><head><title>Just War Theory | " +
		"Internet Encyclopedia of Philosophy</title></head><body>" +
		"<h1 class=\"site-title\">Internet Encyclopedia of Philosophy</h1>" +
		"<h1>Just <a href=\"/war/\">War</a> <em>Theory</em></h1>" +
		"<article><p>" + para + "</p><p>" + para + "</p></article>" +
		"</body></html>"
	md, err := convertHTMLNative("https://iep.utm.edu/justwar/",
		[]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md,
		"# Just [War](https://iep.utm.edu/war/) *Theory*") {
		t.Errorf("original H1 node not lifted with markup:\n%s", md)
	}
	if strings.Contains(md, "# Just War Theory |") {
		t.Errorf("title metadata synthesised instead of H1 node:\n%s", md)
	}
	if strings.Contains(md, "# Internet Encyclopedia") {
		t.Errorf("site-title H1 lifted instead of article H1:\n%s", md)
	}
}

// v2.7.5 queue item 1, fallback: a page with no <h1> still
// opens with a heading synthesised from the title.
func TestNativeConversionH1TitleFallback(t *testing.T) {
	para := strings.Repeat("Some article body text for extraction. ", 12)
	page := "<html><head><title>Only A Title</title></head><body>" +
		"<article><p>" + para + "</p><p>" + para + "</p></article>" +
		"</body></html>"
	md, err := convertHTMLNative("https://example.org/only",
		[]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "# Only A Title") {
		t.Errorf("title fallback heading missing:\n%s", md)
	}
}

// v2.7.5 queue item 2: conversion preserves fragment
// targets — legacy <a name> in a heading, referenced id
// attributes — as anchor markers, and the empty anchor
// element no longer converts to an empty link.
func TestNativeConversionPreservesAnchors(t *testing.T) {
	para := strings.Repeat("Article body text for the extraction. ", 12)
	page := "<html><head><title>Just War Theory</title></head><body>" +
		"<article><h1>Just War Theory</h1>" +
		"<ol><li><a href=\"#H4\">Jus post bellum</a></li></ol>" +
		"<p>" + para + "</p>" +
		"<h2><a name=\"H4\"></a>4. Jus post bellum</h2>" +
		"<p>" + para + " <a href=\"#cite_note-1\">[1]</a></p>" +
		"<ol><li id=\"cite_note-1\">The reference.</li></ol>" +
		"</article></body></html>"
	md, err := convertHTMLNative("https://iep.utm.edu/justwar/",
		[]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<!--zogg-anchor:H4-->",
		"<!--zogg-anchor:cite_note-1-->",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("anchor marker %q missing:\n%s", want, md)
		}
	}
	if strings.Contains(md, "[](https://iep.utm.edu/justwar/)") {
		t.Errorf("empty anchor converted to empty link:\n%s", md)
	}
}

// v2.7.5 queue item 2: a same-document hash link spelled
// as the page's absolute URL jumps in place to the
// non-heading target, as an anchor history stop; heading
// slugs keep working.
func TestSameDocumentHashLinkJumps(t *testing.T) {
	body := "# Just War Theory\n\n" +
		"1. [Jus post bellum](https://iep.utm.edu/justwar/#H4)\n\n" +
		strings.Repeat("Filler paragraph text.\n\n", 20) +
		"## <!--zogg-anchor:H4-->4. Jus post bellum\n\n" +
		"Following the cessation of a war.\n\n" +
		strings.Repeat("Trailing paragraph text.\n\n", 20)
	m := renderTocPager(t, body, 100, 10)
	line, ok := m.canonAnchors["H4"]
	if !ok {
		t.Fatalf("H4 anchor missing: %v", m.canonAnchors)
	}
	lines := strings.Split(dispPlain(m), "\n")
	if !strings.Contains(lines[line], "Jus post bellum") {
		t.Errorf("H4 anchor line %d = %q", line, lines[line])
	}
	if strings.Contains(dispPlain(m), "zogg-anchor") {
		t.Error("anchor marker visible in rendered content")
	}
	m.remoteBase = "https://iep.utm.edu/justwar/"
	m.renderedPath = "https://iep.utm.edu/justwar/"
	for i, l := range m.links {
		if l.dest == "https://iep.utm.edu/justwar/#H4" {
			m.selIdx = i
		}
	}
	if m.selIdx < 0 {
		t.Fatalf("TOC link not walkable: %v", m.links)
	}
	if _, ok := m.followSelected(); !ok {
		t.Fatal("follow not handled")
	}
	if m.viewport.YOffset() != line {
		t.Errorf("YOffset = %d, want anchor line %d",
			m.viewport.YOffset(), line)
	}
	if m.histIdx < 0 || m.histIdx >= len(m.hist) ||
		!m.hist[m.histIdx].anchor ||
		m.hist[m.histIdx].anchorSlug != "H4" {
		t.Errorf("jump not recorded as anchor stop: %+v", m.hist)
	}
	// Heading slugs still resolve.
	if _, ok := m.anchorCanonLine("just-war-theory"); !ok {
		t.Error("heading slug anchor lost")
	}
}

// v2.7.5 queue item 2: raw-HTML id/name targets in an
// authored document resolve too, marker alone on its line
// landing on the following content.
func TestRawHTMLAnchorTargets(t *testing.T) {
	body := "# Doc\n\n[go](#target)\n\n" +
		strings.Repeat("Filler paragraph text.\n\n", 10) +
		"<a name=\"target\"></a>\n\n" +
		"## Section\n\nBody.\n"
	out := renderPlain(t, body)
	line, ok := out.anchors["target"]
	if !ok {
		t.Fatalf("target anchor missing: %v", out.anchors)
	}
	lines := strings.Split(plainish(out.content), "\n")
	if !strings.Contains(lines[line], "Section") {
		t.Errorf("target line %d = %q, want the Section heading",
			line, lines[line])
	}
}

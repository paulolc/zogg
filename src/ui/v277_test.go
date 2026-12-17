package ui

import (
	"strings"
	"testing"
)

// v2.7.7: a zogg-anchor marker glued to a code-span link
// (MDN parameter lists) made goldmark open a raw HTML
// block, rendering the link as literal Markdown. Markers
// are stripped at render time; the link renders, keeps its
// code styling, and is walkable. Heading markers likewise.
func TestCodeSpanLinkAfterAnchorMarker(t *testing.T) {
	src := "### <!--zogg-anchor:parameters-->[Parameters](https://example.com/p#parameters)\n\n" +
		"<!--zogg-anchor:input-->[`input`](https://example.com/p#input)\n\n" +
		"A [`TrustedHTML`](https://example.com/t) instance, and [`options` Optional](https://example.com/p#options) too.\n"
	b := renderPlain(t, src)
	plain := plainish(b.content)
	if strings.Contains(plain, "[`input`]") || strings.Contains(plain, "zogg-anchor") {
		t.Errorf("literal Markdown leaked into render:\n%s", plain)
	}
	if !strings.Contains(plain, "PARAMETERS") && !strings.Contains(plain, "Parameters") {
		t.Errorf("heading not rendered:\n%s", plain)
	}
	want := map[string]bool{
		"https://example.com/p#parameters": false,
		"https://example.com/p#input":      false,
		"https://example.com/t":            false,
		"https://example.com/p#options":    false,
	}
	for _, l := range b.links {
		if _, ok := want[l.dest]; ok {
			want[l.dest] = true
		}
		if len(l.frags) == 0 {
			t.Errorf("link %q has no fragments (not walkable)", l.dest)
		}
	}
	for dest, seen := range want {
		if !seen {
			t.Errorf("link %q missing from walk table; links=%v", dest, b.links)
		}
	}
	// Code styling survives inside the link: the dark style
	// paints code spans with background 236.
	if !strings.Contains(b.content, "48;5;236") {
		t.Errorf("code-span styling lost:\n%q", b.content)
	}
	// Anchor targets still resolve.
	for _, id := range []string{"parameters", "input"} {
		if _, ok := b.anchors[id]; !ok {
			t.Errorf("anchor %q missing; anchors=%v", id, b.anchors)
		}
	}
}

// Code blocks keep marker text verbatim.
func TestAnchorMarkerInCodeBlockKept(t *testing.T) {
	src := "```\n<!--zogg-anchor:x-->[`input`](https://example.com)\n```\n"
	b := renderPlain(t, src)
	if !strings.Contains(plainish(b.content), "zogg-anchor:x") {
		t.Errorf("code block marker stripped:\n%s", plainish(b.content))
	}
}

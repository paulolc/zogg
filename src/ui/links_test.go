package ui

import (
	"strings"
	"testing"

	"charm.land/glamour/v2"
)

func plainOf(s string) string {
	return buildPlainMap(s).plain
}

func TestBuildPlainMap(t *testing.T) {
	in := "a \x1b[1mbold\x1b[0m \x1b]8;;https://x\x07link\x1b]8;;\x07 z\nnext"
	pm := buildPlainMap(in)
	if pm.plain != "a bold link z\nnext" {
		t.Fatalf("plain = %q", pm.plain)
	}
	// Every plain offset maps back to the raw byte that produced it.
	for i := 0; i < len(pm.plain); i++ {
		if in[pm.rawOfPlain[i]] != pm.plain[i] {
			t.Fatalf("offset map broken at plain %d", i)
		}
	}
}

func TestHighlightLink(t *testing.T) {
	content := "See Jeremiah now.\n"
	link := docLink{frags: []spanFrag{{line: 0, start: 4, end: 12}}}
	got := highlightLink(content, link)
	want := "See " + revVideoOn + "Jeremiah" + revVideoOff + " now.\n"
	if got != want {
		t.Fatalf("highlight = %q, want %q", got, want)
	}
}

func TestFindMatchWhitespace(t *testing.T) {
	plain := "the John\n   Mark chronicles"
	start, end, ok := findMatch(plain, 0, "John Mark")
	if !ok || plain[start:end] != "John\n   Mark" {
		t.Fatalf("findMatch = %d,%d,%v (%q)", start, end, ok, plain[start:end])
	}
}

func TestFragsForCellColumns(t *testing.T) {
	// A box-drawing char is 3 bytes but 1 cell: fragment columns must
	// be cell-based, or mouse hit-testing drifts on diagram lines.
	pm := buildPlainMap("─ Genesis\n")
	start := strings.Index(pm.plain, "Genesis")
	frags := fragsFor(pm, start, start+len("Genesis"))
	if len(frags) != 1 {
		t.Fatalf("frags = %v, want 1", frags)
	}
	if frags[0].cstart != 2 || frags[0].cend != 9 {
		t.Fatalf("cell columns = %d..%d, want 2..9", frags[0].cstart, frags[0].cend)
	}
}

func TestBuildLinkBuildUsesLinkMap(t *testing.T) {
	// No source analysis and no searchable link syntax: the link exists
	// only because the renderer's link map says it does. This is the
	// provenance the pager relies on.
	content := "  Hello world\n"
	links := []glamour.Link{{
		Destination: "mapped.md",
		Fragments:   []glamour.LinkFragment{{Line: 0, Start: 2, End: 7}},
	}}
	got := buildLinkBuild(content, links, nil, 0)
	if len(got.links) != 1 {
		t.Fatalf("links = %v, want 1", got.links)
	}
	l := got.links[0]
	if l.dest != "mapped.md" || l.text != "Hello" || l.kind != kindFile {
		t.Fatalf("link = %+v", l)
	}
	if len(l.frags) != 1 {
		t.Fatalf("frags = %v, want 1", l.frags)
	}
	if text := content[l.frags[0].start:l.frags[0].end]; text != "Hello" {
		t.Errorf("fragment raw text = %q, want Hello", text)
	}
}

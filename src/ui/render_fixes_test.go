package ui

import (
	"testing"
)

// TestWrappedLinkFragments pins the wrapped-link fragment contract the
// selection highlight relies on: a link that wraps across lines is ONE
// link whose fragments cover every line it occupies — in prose and in
// a table cell alike. (In a table cell the fork's link map used to
// report the two pieces as two links, so the walk stopped twice and
// the highlight covered only the piece that was stopped on.)
func TestWrappedLinkFragments(t *testing.T) {
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
		},
		styles: newStyles(true),
		width:  80,
		height: 24,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md"}
	m.setSize(80, 24)

	src := "# Links\n\nSee [a very long link text that will certainly wrap across the column and keep going further](long.md) in a paragraph of ordinary prose.\n\n| Article | Notes |\n|---|---|\n| [Work Assignment Study Overview — Start Here](assign.md) | some notes text to widen the table |\n"
	out, err := glamourRender(m, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.links) != 2 {
		t.Fatalf("expected 2 links, got %d: %+v", len(out.links), out.links)
	}
	for _, l := range out.links {
		if len(l.frags) != 2 {
			t.Errorf("link %q: expected 2 fragments, got %d (%+v)", l.text, len(l.frags), l.frags)
		}
	}
}

// TestStaleWidthRenderDropped pins the width-0 startup fix: a render
// produced for a different viewport width than the pager's current one
// (the initial render runs before the first size message, at width 0)
// must not be installed; the render issued by the size message itself
// supersedes it.
func TestStaleWidthRenderDropped(t *testing.T) {
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
		},
		styles: newStyles(true),
		width:  80,
		height: 24,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md"}
	m.setSize(80, 24)

	m.onContentRendered(contentRenderedMsg{content: "STALE", width: 0})
	if m.cleanContent != "" {
		t.Errorf("stale width-0 render was installed: %q", m.cleanContent)
	}

	b, err := glamourRender(m, "# Hello\n")
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
	if m.cleanContent == "" {
		t.Error("current-width render was not installed")
	}
}

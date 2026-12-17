package ui

import (
	"strings"
	"testing"
)

// v2.7.6: external converters (mdream minimal) strip
// fragment-only links and their targets — IEP's table of
// contents arrived as a plain numbered list. Restoration
// from the fetched HTML re-wraps whole-item TOC entries
// and plants anchor markers on the target headings.
func TestRestoreFragmentLinksExternal(t *testing.T) {
	page := "<html><body><article>" +
		"<h3>Table of Contents</h3><ol>" +
		"<li><a href=\"#H1\"> Introduction </a></li>" +
		"<li><a href=\"#H4\"> <em>Jus post bellum</em> </a></li>" +
		"</ol>" +
		"<h2><a name=\"H1\"></a> 1. Introduction</h2><p>Text.</p>" +
		"<h2><a name=\"H4\"></a> 4. Jus post bellum</h2><p>Text.</p>" +
		"</article></body></html>"
	// mdream-minimal-shaped output: links and targets gone.
	md := "# Just War Theory\n\n### Table of Contents\n\n" +
		"1. Introduction\n2. *Jus post bellum*\n\n" +
		"## 1. Introduction\n\nText.\n\n" +
		"## 4. Jus post bellum\n\nText.\n"
	out := restoreFragmentLinks(md, []byte(page),
		"https://iep.utm.edu/justwar/")
	for _, want := range []string{
		"1. [Introduction](https://iep.utm.edu/justwar/#H1)",
		"2. [*Jus post bellum*](https://iep.utm.edu/justwar/#H4)",
		"## <!--zogg-anchor:H1-->1. Introduction",
		"## <!--zogg-anchor:H4-->4. Jus post bellum",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// Idempotent: a second pass changes nothing.
	if again := restoreFragmentLinks(out, []byte(page),
		"https://iep.utm.edu/justwar/"); again != out {
		t.Errorf("restoration not idempotent:\n%s", again)
	}
	// The restored document's TOC entries are walkable and
	// the anchor resolves.
	m := renderTocPager(t, out, 100, 10)
	found := false
	for _, l := range m.links {
		if l.dest == "https://iep.utm.edu/justwar/#H4" {
			found = true
		}
	}
	if !found {
		t.Errorf("restored TOC link not walkable: %v", m.links)
	}
	if _, ok := m.canonAnchors["H4"]; !ok {
		t.Errorf("H4 anchor missing: %v", m.canonAnchors)
	}
}

// v2.7.6: a URL argument with a fragment arms the pending
// anchor and loads the bare URL, so the page opens at the
// anchor instead of the top.
func TestURLArgumentFragmentArmsAnchor(t *testing.T) {
	cfg := Config{Path: "https://iep.utm.edu/justwar/#H4"}
	m := newModel(cfg, "").(model)
	if m.pager.pendingAnchor != "H4" {
		t.Errorf("pendingAnchor = %q, want H4", m.pager.pendingAnchor)
	}
	if m.pager.pendingRemoteResume != "https://iep.utm.edu/justwar/" {
		t.Errorf("pendingRemoteResume = %q",
			m.pager.pendingRemoteResume)
	}
	if m.pager.currentDocument.localPath !=
		"https://iep.utm.edu/justwar/" {
		t.Errorf("localPath = %q", m.pager.currentDocument.localPath)
	}
}

// v2.7.6: the pending anchor applies on the first render
// (startup), landing on the anchor line as an anchor stop.
func TestPendingAnchorFirstRender(t *testing.T) {
	body := "# Doc\n\n" +
		strings.Repeat("Filler paragraph text.\n\n", 20) +
		"## <!--zogg-anchor:H4-->4. Jus post bellum\n\n" +
		"Following the cessation of a war.\n\n" +
		strings.Repeat("Trailing paragraph text.\n\n", 20)
	common := &commonModel{
		cfg: Config{
			GlamourEnabled: true, GlamourStyle: "dark",
			GlamourMaxWidth: 80, MaxIndent: 50,
			ImplicitLinks: true,
		},
		styles: newStyles(true), width: 100, height: 10,
		cwd: t.TempDir(),
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{
		localPath: "https://iep.utm.edu/justwar/",
		Note:      "https://iep.utm.edu/justwar/", Body: body,
	}
	m.pendingAnchor = "H4"
	m.pendingAnchorPath = "https://iep.utm.edu/justwar/"
	m.setSize(100, 10)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, details: b.details,
		paragraphs: b.paragraphs, width: m.viewport.Width(),
	})
	line, ok := m.canonAnchors["H4"]
	if !ok {
		t.Fatalf("H4 anchor missing: %v", m.canonAnchors)
	}
	if m.viewport.YOffset() != m.canonToDisp[line] {
		t.Errorf("YOffset = %d, want anchor display line %d",
			m.viewport.YOffset(), m.canonToDisp[line])
	}
	if m.histIdx < 0 || !m.hist[m.histIdx].anchor ||
		m.hist[m.histIdx].anchorSlug != "H4" {
		t.Errorf("first stop not an anchor stop: %+v", m.hist)
	}
}

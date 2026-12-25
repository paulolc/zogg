package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.7: TOC selection focuses the body in that section,
// text selection paints as a View overlay (drag motions
// restyle nothing), PREVIOUS gains a reverse cell and a
// dim "(ESC)".

func TestTocSelectionFocusesBody(t *testing.T) {
	body := "# Title\n\n## Alpha\n\nAlpha text [a](a.md).\n\n" +
		strings.Repeat("Filler line.\n\n", 30) +
		"## Beta\n\nBeta text [b](b.md) and [c](c.md).\n\n" +
		strings.Repeat("Tail line.\n\n", 30)
	m := renderTocPager(t, body, 200, 40)
	m.hist = []histEntry{{path: "/tmp/x.md"}, {path: m.renderedPath}}
	m.histIdx = 1
	// Enter the navbar, walk to Beta, select it.
	m.enterTocPanel()
	if m.navFocus != navFocusContents {
		t.Fatalf("entry focus=%v, want contents", m.navFocus)
	}
	beta := -1
	for i, e := range m.toc {
		if e.text == "Beta" {
			beta = i
		}
	}
	if beta < 0 {
		t.Fatal("Beta not in toc")
	}
	m.tocSel = beta
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.navFocus != navFocusBody {
		t.Errorf("after TOC select focus=%v, want body", m.navFocus)
	}
	if m.tocSel != -1 {
		t.Errorf("tocSel=%d, want -1", m.tocSel)
	}
	if m.viewport.YOffset() != m.toc[beta].line {
		t.Errorf("yoff=%d, want Beta line %d", m.viewport.YOffset(), m.toc[beta].line)
	}
	// Cursor stands in Beta: first visible stop there.
	if m.selIdx < 0 || m.selIdx >= len(m.links) {
		t.Fatalf("selIdx=%d, want a body cursor", m.selIdx)
	}
	if got := m.links[m.selIdx].dest; got != "b.md" {
		t.Errorf("cursor dest=%q, want b.md (first stop in Beta)", got)
	}
	// Arrows now walk the body, not the panel.
	m.moveLink(dirRight)
	if m.navFocus != navFocusBody {
		t.Errorf("right after select: focus=%v, want body", m.navFocus)
	}
	if got := m.links[m.selIdx].dest; got != "c.md" {
		t.Errorf("right dest=%q, want c.md", got)
	}
	// Selecting the section already at the top also
	// focuses the body.
	m.enterTocPanel()
	m.tocSel = beta
	m.followTocEntry(beta)
	if m.navFocus != navFocusBody || m.links[m.selIdx].dest != "b.md" {
		t.Errorf("reselect at top: focus=%v sel=%d", m.navFocus, m.selIdx)
	}
}

func TestTextSelectionOverlayNoRestyle(t *testing.T) {
	m := selectionPager(t)
	key := m.refreshKey
	// Drag across lines 2-3.
	m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 10, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 9, Y: 4, Button: tea.MouseLeft})
	if m.refreshKey != key {
		t.Error("drag motion changed refresh inputs: selection restyles the document")
	}
	view := m.View()
	if !strings.Contains(view, revVideoOn+"alpha beta gamma"+revVideoOff) {
		t.Errorf("overlay missing on line 2: %q", view)
	}
	if !strings.Contains(view, revVideoOn+"delta ep"+revVideoOff) {
		t.Errorf("overlay missing on line 3: %q", view)
	}
	// Clearing removes the paint, still without restyle.
	m.clearTextSelection()
	if strings.Contains(m.View(), revVideoOn+"alpha") {
		t.Error("selection still painted after clear")
	}
	if m.refreshKey != key {
		t.Error("clear changed refresh inputs")
	}
}

func TestSourceSelectionOverlay(t *testing.T) {
	m := renderTocPager(t, "# Title\n\nAlpha beta gamma delta.\n", 120, 30)
	m.enterSourceView()
	if !m.sourceView {
		t.Fatal("not in source view")
	}
	// Select part of a source line directly.
	line := -1
	for i := range m.sourceViewWrap {
		if pl, ok := m.plainLineAt(i); ok && strings.Contains(pl, "Alpha beta") {
			line = i
			break
		}
	}
	if line < 0 {
		t.Fatal("source line not found")
	}
	pl, _ := m.plainLineAt(line)
	col := strings.Index(pl, "Alpha")
	m.tsel = textSel{active: true,
		anchor: textPoint{line, col}, end: textPoint{line, col + 9}}
	if view := m.View(); !strings.Contains(view, revVideoOn+"Alpha beta"+revVideoOff) {
		t.Errorf("source overlay missing: %q", view)
	}
}

func TestPreviousEscStyling297(t *testing.T) {
	m := pagerModel{hist: []histEntry{{}, {}}, histIdx: 1}
	out := m.navButtonsText()
	// Grammar: enabled resting plain, never inverse;
	// disabled FORWARD dimmed, no shortcut underline.
	if !strings.Contains(out, "< \x1b[4mB\x1b[24mACK") ||
		!strings.Contains(out, "\x1b[2m  FORWARD >") ||
		strings.Contains(out, "\x1b[2;7m") {
		t.Errorf("unselected BACK not plain-without-inverse: %q", out)
	}
	m.navFocus = navFocusBack
	out = m.navButtonsText()
	if !strings.Contains(out, "\x1b[1;7m< \x1b[4mB") {
		t.Errorf("selected BACK not bold reverse: %q", out)
	}
	if strings.Contains(out, "(ESC)") {
		t.Errorf("(ESC) remains: %q", out)
	}

}

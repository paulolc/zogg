package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// selectionPager returns a pager holding fixed rendered content, so
// selection geometry can be tested against known lines and columns.
func selectionPager(t *testing.T) pagerModel {
	t.Helper()
	common := &commonModel{width: 80, height: 24, cwd: t.TempDir(), styles: newStyles(true)}
	m := newPagerModel(common)
	m.setSize(80, 24)
	m.cleanContent = "  ## Heading\n" +
		"\n" +
		"  alpha beta gamma\n" +
		"  delta epsilon zeta\n"
	m.cleanLines = strings.Split(m.cleanContent, "\n")
	m.refreshContent()
	return m
}

func TestTextSelectionDragSelects(t *testing.T) {
	m := selectionPager(t)

	// Press on the "a" of alpha (line 2, col 2), drag to line 3
	// col 9, release there.
	m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
	if m.tsel.active {
		t.Fatal("press alone activated a selection")
	}
	m, _ = m.update(tea.MouseMotionMsg{X: 10, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 9, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 9, Y: 3, Button: tea.MouseLeft})

	if !m.tsel.active {
		t.Fatal("drag produced no selection")
	}
	start, end := m.tsel.ordered()
	if start != (textPoint{2, 2}) || end != (textPoint{3, 9}) {
		t.Fatalf("range = %v..%v, want {2 2}..{3 9}", start, end)
	}
	got := m.selectedText(buildPlainMap(m.cleanContent))
	want := "alpha beta gamma\ndelta ep"
	if got != want {
		t.Errorf("selectedText = %q, want %q", got, want)
	}
	// The painted view reverses the selected text.
	if view := m.View(); !strings.Contains(view, revVideoOn+"alpha") {
		t.Errorf("view does not reverse the selection start; view:\n%q", view)
	}
}

func TestTextSelectionBackwardDrag(t *testing.T) {
	m := selectionPager(t)
	// Press low, drag up: the range normalises.
	m, _ = m.update(tea.MouseClickMsg{X: 9, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	start, end := m.tsel.ordered()
	if start != (textPoint{2, 4}) || end != (textPoint{3, 9}) {
		t.Fatalf("range = %v..%v, want {2 4}..{3 9}", start, end)
	}
	got := m.selectedText(buildPlainMap(m.cleanContent))
	want := "pha beta gamma\ndelta ep"
	if got != want {
		t.Errorf("selectedText = %q, want %q", got, want)
	}
}

func TestTextSelectionClickSelectsNothing(t *testing.T) {
	m := selectionPager(t)
	m, _ = m.update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if m.tsel.active {
		t.Error("a plain click left a text selection active")
	}
}

func TestTextSelectionPersistsAcrossEscAndWheel(t *testing.T) {
	m := selectionPager(t)
	drag := func(m pagerModel) pagerModel {
		m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseMotionMsg{X: 8, Y: 2, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseReleaseMsg{X: 8, Y: 2, Button: tea.MouseLeft})
		return m
	}
	m = drag(m)
	if !m.tsel.active {
		t.Fatal("drag produced no selection")
	}
	// R22/R15: no selection-clear layer in the Esc ladder;
	// the selection persists for explicit copy.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.tsel.active {
		t.Error("Esc cleared the selection")
	}
	// R7/R22: wheel scrolls spatially and likewise leaves
	// the selection in place.
	m, _ = m.update(tea.MouseWheelMsg{X: 10, Y: 2, Button: tea.MouseWheelDown})
	if !m.tsel.active {
		t.Error("wheel scroll cleared the selection")
	}
	start, end := m.tsel.ordered()
	if start != (textPoint{2, 2}) || end != (textPoint{2, 8}) {
		t.Errorf("range after Esc/wheel = %v..%v, want {2 2}..{2 8}", start, end)
	}
}

// Copy-on-select is dropped (R22): release copies
// nothing and leaves the clipboard register untouched;
// the selection persists for explicit copy.
func TestTextSelectionDoesNotCopyOnRelease(t *testing.T) {
	m := selectionPager(t)
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 10, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 10, Y: 2, Button: tea.MouseLeft})
	if !m.tsel.active {
		t.Fatal("selection did not persist after release")
	}
	if lastCopy != "copied earlier" {
		t.Errorf("release overwrote the register: %q", lastCopy)
	}
	if m.statusMessage == "Copied selection" {
		t.Error("release claimed a copy")
	}
	// Explicit copy still works and records the register.
	m.copySelection()
	if lastCopy == "copied earlier" || lastCopy == "" {
		t.Errorf("explicit copy did not record: %q", lastCopy)
	}
}

func TestTextSelectionConfinedToText(t *testing.T) {
	common := &commonModel{width: 80, height: 24, cwd: t.TempDir(), styles: newStyles(true)}
	m := newPagerModel(common)
	m.setSize(80, 24)
	// Body text at indent 4; a deeper line (a quote) at indent 8.
	m.cleanContent = "    body text one\n" +
		"    body text two\n" +
		"        │ quoted line\n" +
		"    body text three\n"
	m.cleanLines = strings.Split(m.cleanContent, "\n")
	m.refreshContent()

	// Drag from the far left margin of line 0 to the end of line 3.
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 20, Y: 3, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 20, Y: 3, Button: tea.MouseLeft})
	if !m.tsel.active {
		t.Fatal("drag produced no selection")
	}

	// Highlight: no painted range covers a margin cell.
	// Line 0's text starts at cell 4; line 2's at cell 8.
	// (v2.9.7: the selection paints as a View overlay;
	// selectionCells is its per-line geometry.)
	start, end := m.tsel.ordered()
	wantCells := [][2]int{{4, 16}, {4, 16}, {8, 20}, {4, 18}}
	for line, want := range wantCells {
		pl, ok := m.plainLineAt(line)
		if !ok {
			t.Fatalf("no plain line %d", line)
		}
		c0, c1, ok := selectionCells(pl, start, end, line)
		if !ok || [2]int{c0, c1 - 1} != want {
			t.Errorf("line %d covers cells %d..%d (ok=%v), want %d..%d",
				line, c0, c1-1, ok, want[0], want[1])
		}
	}
	if view := m.View(); !strings.Contains(view, revVideoOn+"body text one"+revVideoOff) {
		t.Errorf("overlay did not paint selection: %q", view)
	}

	// Copy: the shared 4-cell margin is gone; the quote line keeps
	// its 4 extra cells of indent relative to the body lines.
	got := m.selectedText(buildPlainMap(m.cleanContent))
	want := "body text one\nbody text two\n    │ quoted line\nbody text three"
	if got != want {
		t.Errorf("selectedText = %q, want %q", got, want)
	}
}

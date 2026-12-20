package ui

import (
	"strings"
	"testing"
)

// v2.9.6 queue: dim unselected navbar tabs with the
// focus-key letter underlined; collapsed navbar a
// vertical line plus `>`, no box.

func TestNavTabDimAndKeyUnderline(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	m.navTab = navTabExplore
	row := m.navTabBoxRow(1, 40)
	// Selected EXPLORE: white bold, E underlined.
	if !strings.Contains(row,
		"\x1b[1;38;2;255;255;255m\x1b[4mE\x1b[24mXPLORE") {
		t.Errorf("selected EXPLORE styling: %q", row)
	}
	// Unselected TOC: dim, T underlined.
	if !strings.Contains(row, "\x1b[2m\x1b[4mT\x1b[24mOC") {
		t.Errorf("unselected TOC not dim/underlined: %q", row)
	}
	m.navTab = navTabContents
	row = m.navTabBoxRow(1, 40)
	if !strings.Contains(row, "\x1b[2m\x1b[4mE\x1b[24mXPLORE") {
		t.Errorf("unselected EXPLORE not dim/underlined: %q", row)
	}
	if !strings.Contains(row,
		"\x1b[1;38;2;255;255;255m\x1b[4mT\x1b[24mOC") {
		t.Errorf("selected TOC styling: %q", row)
	}
}

func TestCollapsedNavbarLineOnly(t *testing.T) {
	for _, row := range []int{0, 1, 22, 23} {
		if got := tocStripRow(row, 24); got != "\x1b[0m│  \x1b[0m" {
			t.Errorf("strip row %d = %q, want line only", row, got)
		}
	}
	mid := tocStripRow(12, 24)
	if !strings.Contains(mid, "│"+tocHandleStyleOn+">") {
		t.Errorf("strip middle = %q, want line plus `>`", mid)
	}
	if strings.ContainsAny(mid, "┌┐└┘─") {
		t.Errorf("strip middle still boxed: %q", mid)
	}
}

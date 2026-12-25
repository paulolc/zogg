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
	m.navFocus = navFocusExplore
	row := m.navTabBoxRow(1, 40)
	// Grammar (v2.16.5): showing fully underlined,
	// other plain with shortcut underlined, never dim.
	if !strings.Contains(row, gramUnderOn+"EXPLORE"+gramUnderOff) {
		t.Errorf("selected EXPLORE styling: %q", row)
	}
	if !strings.Contains(row, "\x1b[4mT\x1b[24mOC") ||
		strings.Contains(row, "\x1b[2m") {
		t.Errorf("unselected TOC not plain/shortcut: %q", row)
	}
	m.navTab = navTabContents
	m.navFocus = navFocusContents
	row = m.navTabBoxRow(1, 40)
	if !strings.Contains(row, "\x1b[4mE\x1b[24mXPLORE") ||
		strings.Contains(row, "\x1b[2m") {
		t.Errorf("unselected EXPLORE not plain/shortcut: %q", row)
	}
	if !strings.Contains(row, gramUnderOn+"TOC"+gramUnderOff) {
		t.Errorf("showing+focused TOC styling: %q", row)
	}
	m.navFocus = navFocusBody
	row = m.navTabBoxRow(1, 40)
	if !strings.Contains(row, gramUnderOn+"TOC"+gramUnderOff) {
		t.Errorf("showing unfocused TOC styling: %q", row)
	}
}

func TestCollapsedNavbarLineOnly(t *testing.T) {
	for _, row := range []int{0, 1, 22, 23} {
		if got := tocStripRow(row, 24); got != "\x1b[0m│  \x1b[0m" {
			t.Errorf("strip row %d = %q, want line only", row, got)
		}
	}
	mid := tocStripRow(12, 24)
	if !strings.Contains(mid, "│> ") || strings.Contains(mid, gramBoldOn) {
		t.Errorf("strip middle = %q, want line plus plain `>`", mid)
	}
	if strings.ContainsAny(mid, "┌┐└┘─") {
		t.Errorf("strip middle still boxed: %q", mid)
	}
}

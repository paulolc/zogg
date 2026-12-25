package ui

import (
	"strings"
	"testing"
)

// v2.9.1 queue: zoom fills screen keeping aspect,
// upscaling small images.
func TestZoomFillsScreen(t *testing.T) {
	pw, ph, rows := fillImageSize(80, 40, 160, 39, 10, 20)
	if pw != 1560 || ph != 780 || rows != 39 {
		t.Errorf("fill = %d %d %d, want 1560 780 39", pw, ph, rows)
	}
	pw, ph, _ = fillImageSize(400, 800, 160, 39, 10, 20)
	if ph != 780 || pw != 390 {
		t.Errorf("tall fill = %d %d, want 390 780", pw, ph)
	}
}

// BACK/FORWARD buttons: equal size, first letters
// underlined, dim without inverse while unselected
// (R13: inverse only for the input owner).
func TestBackButtonStyling(t *testing.T) {
	m := pagerModel{hist: []histEntry{{}, {}, {}}, histIdx: 1}
	out := m.navButtonsText()
	// Enabled resting: plain, shortcut underlined
	// (v2.16.5 grammar).
	if !strings.Contains(out, "< \x1b[4mB\x1b[24mACK") ||
		!strings.Contains(out, "  \x1b[4mF\x1b[24mORWARD >") ||
		strings.Contains(out, "\x1b[2m") {
		t.Errorf("buttons missing/plain/underline: %q", out)
	}
	if strings.Contains(out, "\x1b[2;7m") || strings.Contains(out, revVideoOn) {
		t.Errorf("unselected buttons carry inverse: %q", out)
	}
	if m.navButtonsWidth() != 2*navButtonWidth+1 { // + blank cell (v2.9.9)
		t.Errorf("width = %d", m.navButtonsWidth())
	}
	if strings.Contains(out, "(ESC)") || strings.Contains(out, "PREVIOUS") {
		t.Errorf("old label remains: %q", out)
	}
}

// v2.9.1 queue: underline touching the image dialog
// must not cross it — splice resets underline before
// the inserted box, replaying state after it.
func TestSpliceUnderlineResetBeforeBox(t *testing.T) {
	line := "\x1b[4m" + strings.Repeat("a", 30) + "\x1b[24m" +
		strings.Repeat(" ", 40)
	out := spliceCells(line, 10, 30, "│ BOX │")
	before := out[:strings.Index(out, "│ BOX")]
	if !strings.HasSuffix(before, "\x1b[24m") {
		t.Errorf("no underline reset before box: %q", before)
	}
}

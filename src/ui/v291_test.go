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

// v2.9.1 queue: PREVIOUS reverse video (BACK until v2.9.3), not underlined,
// labelled with its key.
func TestBackButtonStyling(t *testing.T) {
	var m pagerModel
	out := m.backButtonText()
	if !strings.Contains(out, revVideoOn+"< PREVIOUS "+revVideoOff+"\x1b[2m(ESC)\x1b[22m") {
		t.Errorf("label missing: %q", out)
	}
	if strings.Contains(out, "\x1b[4m") {
		t.Errorf("PREVIOUS underlined: %q", out)
	}
	if !strings.Contains(out, revVideoOn) {
		t.Errorf("PREVIOUS not reverse video: %q", out)
	}
	if backButtonWidth != len("< PREVIOUS (ESC)") {
		t.Errorf("width = %d", backButtonWidth)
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

package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// BACK/FORWARD: hidden with no stop behind them, dim
// without inverse unselected (R13), bold reverse selected.
func TestBackButtonRefinement(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	m.hist = []histEntry{{path: "/tmp/a.md"}}
	m.histIdx = 0
	// Always visible, disabled dimmed with no stop
	// (v2.16.5).
	if !strings.Contains(m.View(), "\x1b[2m< BACK") ||
		!strings.Contains(m.View(), "\x1b[2m  FORWARD >") {
		t.Error("disabled buttons not dimmed/visible")
	}
	m.hist = append(m.hist, histEntry{path: m.renderedPath}, histEntry{path: "/tmp/c.md"})
	m.histIdx = 1
	if !strings.Contains(m.View(), "< \x1b[4mB") ||
		!strings.Contains(m.View(), "  \x1b[4mF") {
		t.Error("enabled buttons not plain unselected")
	}
	if strings.Contains(m.View(), "\x1b[2;7m<") {
		t.Error("unselected BACK carries inverse")
	}
	m.navFocus = navFocusBack
	if !strings.Contains(m.View(), "\x1b[1;7m< \x1b[4mB") {
		t.Error("selected BACK not bold reverse")
	}
	backX, fwdX := m.navButtonRects()
	m.navButtonPressAt(backX + 2)
	if m.crumbPressIdx != -2 {
		t.Error("< BACK press not claimed")
	}
	m.navButtonPressAt(fwdX + 2)
	if m.crumbPressIdx != -3 {
		t.Error("FORWARD > press not claimed")
	}
	m.navButtonPressAt(backX + navButtonWidth) // the blank cell (v2.9.9)
	if m.crumbPressIdx == -2 || m.crumbPressIdx == -3 {
		t.Error("blank cell between buttons claimed as a button")
	}
}

// v2.9.2: zoom framed, image inside; exiting zoom and
// closing heal with clear + full repaint in one raw
// write (no hole).
func TestZoomFrameAndHoleHeal(t *testing.T) {
	root := rootWithImage(t)
	m := root.pager
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			img.Set(x, y, color.RGBA{40, 40, 200, 255})
		}
	}
	m.canonImages[0].decoded = img
	m.openImageOverlay(0)
	root.pager = m
	root, raw := syncNow(t, root)
	if !strings.Contains(raw, "\x1bP") {
		t.Fatal("frame sixel not painted")
	}
	// Zoom: frame around maximised image.
	m = root.pager
	m2, _ := m.update(tea.KeyPressMsg{Code: 'z'})
	m = m2
	if !m.overlayZoom {
		t.Fatal("z did not zoom")
	}
	view := plainish(m.View())
	// R25: no in-frame hint; status says Esc returns to
	// the frame while zoomed.
	if !strings.Contains(view, "╭") ||
		!strings.Contains(view, "IMAGE · Esc frame · z zoom · q quit · i info") {
		t.Errorf("zoom frame/status missing:\n%s", view)
	}
	if strings.Contains(view, "z/esc: frame") {
		t.Errorf("in-frame hint shown:\n%s", view)
	}
	zr := m.desiredSixelRects()
	box := m.imageFrameBox()
	x, y := dialogOrigin(box, m.common.width, m.common.height)
	if len(zr) != 1 || zr[0].row != y+1 || zr[0].col < x+2 ||
		zr[0].col+zr[0].cols > x+plainWidth(box[0])-2 {
		t.Errorf("zoom image not inside frame: rect=%v box at %d,%d w=%d", zr, x, y, plainWidth(box[0]))
	}
	if zr[0].cols < m.common.width-14 {
		t.Errorf("zoom not maximised: cols=%d width=%d", zr[0].cols, m.common.width)
	}
	if len(box) > m.common.height-1 {
		t.Errorf("zoom frame covers the status bar: box %d rows, height %d",
			len(box), m.common.height)
	}
	root.pager = m
	root, raw = syncNow(t, root) // clear frame + repaint + (paint next)
	if !strings.Contains(raw, "\x1b[K") || !strings.Contains(plainish(raw), "╭") {
		t.Errorf("zoom transition heal missing clear/repaint: %q", raw[:min(len(raw), 200)])
	}
	root, _ = syncNow(t, root) // paint zoom
	// Exit zoom back to overlay dialog, healed.
	m = root.pager
	m2, _ = m.update(tea.KeyPressMsg{Code: 'z'})
	m = m2
	if m.overlayZoom || m.overlayImage != 0 {
		t.Fatal("exit zoom did not return to dialog")
	}
	root.pager = m
	root, raw = syncNow(t, root)
	if !strings.Contains(plainish(raw), "╭") || !strings.Contains(raw, "\x1b[K") {
		t.Error("exit-zoom heal does not repaint dialog")
	}
	root, _ = syncNow(t, root)
	// Close dialog: heal repaints underlying text.
	m = root.pager
	m2, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = m2
	root.pager = m
	root, raw = syncNow(t, root)
	if !strings.Contains(plainish(raw), "body line") {
		t.Errorf("close heal does not repaint text underneath (hole): %q", raw[:min(len(raw), 500)])
	}
}

// Site-search panel is chrome (title + host pill); the
// `S` hint lives in the status bar only (R25), never in
// the panel or the breadcrumb line.
func TestSiteSearchPanelAndStatusHint(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\nText.\n", 160, 40)
	m.siteSearch = &siteSearchForm{Host: "example.com"}
	m.applyFolds()
	panel := plainOf(m.cleanContent)
	if !strings.Contains(panel, "Site search") ||
		!strings.Contains(panel, "example.com") {
		t.Fatalf("panel chrome missing:\n%s", panel)
	}
	if strings.Contains(panel, "'S' searches") {
		t.Error("in-panel hint remains")
	}
	view := plainOf(m.View())
	if strings.Contains(view, "Site search is available") {
		t.Error("breadcrumb message remains")
	}
	if !strings.Contains(view, "S Site search") {
		t.Errorf("status-bar S hint missing:\n%s", view)
	}
}

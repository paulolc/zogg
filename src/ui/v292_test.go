package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.2: PREVIOUS (BACK until v2.9.3) reverse normally, un-reversed selected,
// hidden with no previous page, ( ESC ) plain outside.
func TestBackButtonRefinement(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	m.hist = []histEntry{{path: "/tmp/a.md"}}
	m.histIdx = 0
	if strings.Contains(plainOf(m.View()), "< PREVIOUS") {
		t.Error("PREVIOUS shown with no previous page")
	}
	m.hist = append(m.hist, histEntry{path: m.renderedPath})
	m.histIdx = 1
	if !strings.Contains(m.View(), revVideoOn+"< PREVIOUS "+revVideoOff+"\x1b[2m(ESC)\x1b[22m") {
		t.Error("PREVIOUS not reverse with plain ( ESC ) outside")
	}
	m.navFocus = navFocusBack
	if strings.Contains(m.View(), revVideoOn+"< PREVIOUS") {
		t.Error("PREVIOUS still reverse while selected")
	}
	// Click on ( ESC ) does not press PREVIOUS; on < PREVIOUS does.
	m.crumbPressAt(12)
	if m.crumbPressIdx == -2 {
		t.Error("( ESC ) counted as button")
	}
	m.crumbPressAt(2)
	if m.crumbPressIdx != -2 {
		t.Error("< PREVIOUS press not claimed")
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
	if !strings.Contains(view, "╭") || !strings.Contains(view, "z/esc: frame") {
		t.Errorf("zoom frame missing:\n%s", view)
	}
	zr := m.desiredSixelRects()
	box := m.imageFrameBox()
	x, y := dialogOrigin(box, m.common.width, m.common.height)
	if len(zr) != 1 || zr[0].row != y+1 || zr[0].col < x+2 ||
		zr[0].col+zr[0].cols > x+plainWidth(box[0])-2 {
		t.Errorf("zoom image not inside frame: rect=%v box at %d,%d w=%d", zr, x, y, plainWidth(box[0]))
	}
	if zr[0].cols < m.common.width-10 {
		t.Errorf("zoom not maximised: cols=%d width=%d", zr[0].cols, m.common.width)
	}
	root.pager = m
	root, raw = syncNow(t, root) // clear frame + repaint + (paint next)
	if !strings.Contains(raw, "\x1b[K") || !strings.Contains(raw, "z/esc: frame") {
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
	if !strings.Contains(raw, "z: zoom") || !strings.Contains(raw, "\x1b[K") {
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

// v2.9.2: site search message in unpopulated breadcrumb
// line after load; gone once breadcrumbs populate; back
// only on reload.
func TestSiteSearchBreadcrumbMessage(t *testing.T) {
	body := "# Title\n\n" + strings.Repeat("para\n\n", 30) + "## Alpha\n\n" + strings.Repeat("more\n\n", 30)
	m := renderCrumbPager(t, body, 160, 40)
	m.siteSearch = &siteSearchForm{Host: "example.com"}
	m.siteSearchMsgArmed = true
	msg := "Site search is available. Press 'S' to enter search term(s)."
	if !strings.Contains(plainOf(m.View()), msg) {
		t.Fatalf("message missing at top:\n%s", plainOf(m.View()))
	}
	// Scroll so breadcrumbs populate; root latch clears it.
	root := newModel(m.common.cfg, "").(model)
	root.common = m.common
	root.state = stateShowDocument
	root.pager = m
	root.pager.viewport.SetYOffset(len(root.pager.cleanLines) - 5)
	if len(root.pager.crumbChain()) == 0 {
		t.Fatal("fixture: breadcrumbs not populated at bottom")
	}
	next, _ := root.Update(tea.KeyPressMsg{Code: 'j'})
	root = next.(model)
	if root.pager.siteSearchMsgArmed {
		t.Error("message still armed after breadcrumbs populated")
	}
	root.pager.viewport.SetYOffset(0)
	if strings.Contains(plainOf(root.pager.View()), msg) {
		t.Error("message returned without reload")
	}
	// Reload re-arms (pending consumed on render).
	root.pager.currentDocument.searchForm = root.pager.siteSearch
	root.pager.siteSearchMsgPending = true
	root.pager.onContentRendered(contentRenderedMsg{
		content: root.pager.canonContent, links: root.pager.canonLinks,
		anchors: root.pager.canonAnchors, headings: root.pager.canonToc,
		margin: root.pager.margin, width: root.pager.viewport.Width(),
	})
	if !root.pager.siteSearchMsgArmed {
		t.Error("reload did not re-arm message")
	}
}

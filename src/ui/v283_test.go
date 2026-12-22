package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.8.3: image overlay frame — centred bordered frame
// over the text, scrolling blocked while visible,
// Enter/Esc/click closes restoring the text, `z` zooms
// full-screen centred and `z`/Esc returns to the frame.
func TestImageOverlayFrame(t *testing.T) {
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
	if m.overlayImage != 0 || m.overlayZoom {
		t.Fatal("overlay not open in frame mode")
	}
	view := plainish(m.View())
	// R25: frame border carries no hint; the status bar
	// names the owner, Esc-next and true hints.
	if !strings.Contains(view, "╭") ||
		!strings.Contains(view, "IMAGE · Esc close · z zoom · q quit · i info") {
		t.Errorf("frame border/status hint missing:\n%s", view)
	}
	if strings.Contains(view, "z: zoom") || strings.Contains(view, "? Help") {
		t.Errorf("in-frame or false hint shown:\n%s", view)
	}
	rects := m.desiredSixelRects()
	if len(rects) != 1 || rects[0].seq == "" {
		t.Fatalf("desired rects = %v", rects)
	}
	// Scroll keys and wheel are inert while visible.
	y0 := m.viewport.YOffset()
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.KeyPressMsg{Code: 'j'},
		tea.KeyPressMsg{Code: 'd'},
		tea.MouseWheelMsg{Button: tea.MouseWheelDown},
	} {
		m2, _ := m.update(msg)
		m = m2
		if m.viewport.YOffset() != y0 || m.overlayImage != 0 {
			t.Fatalf("scroll not blocked on %T", msg)
		}
	}
	// z zooms full-screen centred; z returns to frame.
	m2, _ := m.update(tea.KeyPressMsg{Code: 'z'})
	m = m2
	if !m.overlayZoom {
		t.Fatal("z did not zoom")
	}
	zr := m.desiredSixelRects()
	if len(zr) != 1 || zr[0].col != (m.common.width-zr[0].cols)/2 {
		t.Errorf("zoom rect not centred: %v", zr)
	}
	m2, _ = m.update(tea.KeyPressMsg{Code: 'z'})
	m = m2
	if m.overlayZoom || m.overlayImage != 0 {
		t.Fatal("z did not return to frame")
	}
	// Enter closes; text restored (no frame in view).
	m2, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = m2
	if m.overlayImage != -1 {
		t.Fatal("enter did not close overlay")
	}
	if strings.Contains(plainish(m.View()), "IMAGE · Esc close") {
		t.Error("frame still in view after close")
	}
	if len(m.desiredSixelRects()) != 0 {
		t.Error("sixel still desired after close")
	}
	// Click (press+release) closes too.
	m.openImageOverlay(0)
	m2, _ = m.update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 80, Y: 20})
	m = m2
	if m.overlayImage != 0 {
		t.Fatal("press alone closed overlay")
	}
	m2, _ = m.update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 80, Y: 20})
	m = m2
	if m.overlayImage != -1 {
		t.Fatal("click did not close overlay")
	}
}

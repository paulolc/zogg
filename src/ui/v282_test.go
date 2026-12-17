package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.8.2: sixel artifacts — the root model is the sole
// painter, tracks painted rectangles, clears them when
// they move or vanish (scroll, navigation, dialog,
// off-screen), and paints the new set exactly once at
// its reserved position. No stale copies.

const testSixel = "\x1bP0;1;0q#0;2;100;0;0~-~\x1b\\"

func rootWithImage(t *testing.T) model {
	t.Helper()
	src := "# T\n\n![alt](pic.png)\n\n" + strings.Repeat("body line\n\n", 30)
	m, out := render280(t, src, nil)
	m.canonContent, m.canonLinks, m.canonImages = out.content, out.links, out.images
	m.margin = out.margin
	m.canonImages[0].expanded = true
	m.canonImages[0].thumb = testSixel
	m.canonImages[0].rows = 2
	m.canonImages[0].thumbCols = 40
	m.applyFolds()
	m.refreshContent()
	root := newModel(m.common.cfg, "").(model)
	root.common = m.common
	root.state = stateShowDocument
	root.pager = m
	return root
}

// syncNow runs one sixel sync and returns the raw
// sequences it emitted ("" for none).
func syncNow(t *testing.T, root model) (model, string) {
	t.Helper()
	next, cmd := root.sixelSync()
	root = next.(model)
	if cmd == nil {
		return root, ""
	}
	var raw strings.Builder
	var drain func(tea.Cmd)
	drain = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch v := c().(type) {
		case tea.BatchMsg:
			for _, sub := range v {
				drain(sub)
			}
		case tea.RawMsg:
			raw.WriteString(fmt.Sprint(v.Msg))
		}
	}
	drain(cmd)
	return root, raw.String()
}

func TestSixelSyncPaintClearNavigate(t *testing.T) {
	root := rootWithImage(t)
	// First sync paints exactly once, at the reserved row.
	root, raw := syncNow(t, root)
	if strings.Count(raw, "\x1bP") != 1 {
		t.Fatalf("first sync DCS count = %d, want 1: %q", strings.Count(raw, "\x1bP"), raw)
	}
	if len(root.sixelPainted) != 1 {
		t.Fatalf("painted = %v, want 1 rect", root.sixelPainted)
	}
	paintedRow := root.sixelPainted[0].row

	// Navigation to the listing: sync clears, paints none.
	root.state = stateShowStash
	root, raw = syncNow(t, root)
	if strings.Contains(raw, "\x1bP") {
		t.Errorf("navigate-away sync painted sixel: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[K") {
		t.Errorf("navigate-away sync did not clear: %q", raw)
	}
	if len(root.sixelPainted) != 0 {
		t.Errorf("painted after clear = %v, want none", root.sixelPainted)
	}
	// A further sync off-screen emits nothing.
	root, raw = syncNow(t, root)
	if raw != "" {
		t.Errorf("off-screen sync emitted %q, want nothing", raw)
	}

	// Back in the document it paints again, once.
	root.state = stateShowDocument
	root, raw = syncNow(t, root)
	if strings.Count(raw, "\x1bP") != 1 || root.sixelPainted[0].row != paintedRow {
		t.Errorf("return sync = %q painted %v", raw, root.sixelPainted)
	}

	// Dialog open: clear, no paint.
	root.exitDlg = true
	root, raw = syncNow(t, root)
	if strings.Contains(raw, "\x1bP") || !strings.Contains(raw, "\x1b[K") {
		t.Errorf("dialog sync = %q, want clear only", raw)
	}
	root.exitDlg = false
	root, _ = syncNow(t, root) // repaint

	// Scroll so the image leaves the screen: clear only,
	// then nothing while off-screen.
	root.pager.viewport.SetYOffset(50)
	root, raw = syncNow(t, root)
	if strings.Contains(raw, "\x1bP") || !strings.Contains(raw, "\x1b[K") {
		t.Errorf("scroll-away sync = %q, want clear only", raw)
	}
	root, raw = syncNow(t, root)
	if raw != "" {
		t.Errorf("off-screen sync emitted %q, want nothing", raw)
	}
}

func TestSixelSyncScrollMovesOnce(t *testing.T) {
	root := rootWithImage(t)
	root, _ = syncNow(t, root)
	row0 := root.sixelPainted[0].row
	// Scroll by one line: first sync clears the old
	// position (no DCS), the next paints once, one row up.
	root.pager.viewport.SetYOffset(root.pager.viewport.YOffset() + 1)
	root, raw := syncNow(t, root)
	if strings.Contains(raw, "\x1bP") || !strings.Contains(raw, "\x1b[K") {
		t.Fatalf("scroll sync = %q, want clear only", raw)
	}
	root, raw = syncNow(t, root)
	if strings.Count(raw, "\x1bP") != 1 {
		t.Fatalf("repaint DCS count = %d, want 1", strings.Count(raw, "\x1bP"))
	}
	if got := root.sixelPainted[0].row; got != row0-1 {
		t.Errorf("painted row = %d, want %d", got, row0-1)
	}
}

func TestFitImageSizeRealCell(t *testing.T) {
	// 8x16 cells: 80 cols = 640px, 20 rows = 320px.
	pw, ph, rows := fitImageSize(800, 400, 80, 20, 8, 16)
	if pw > 640 || ph > 320 || rows*16 < ph || (rows-1)*16 >= ph {
		t.Errorf("fit 8x16 = %dx%d rows %d", pw, ph, rows)
	}
	// Unanswered probe falls back to assumed 10x20.
	pw, ph, rows = fitImageSize(800, 400, 80, 20, 0, 0)
	if pw != 800 || ph != 400 || rows != 20 {
		t.Errorf("fit fallback = %dx%d rows %d", pw, ph, rows)
	}
}

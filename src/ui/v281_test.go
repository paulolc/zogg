package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.8.1: an expanded thumbnail's sixel is re-emitted
// after subsequent frames (keys, scroll, resize), not
// only on load — the renderer repaint otherwise clears
// it in Windows Terminal. v2.8.2: re-emission is skipped
// while the frame text at the image rows is unchanged
// (the renderer wrote nothing there), and a move clears
// before repainting; resize must still paint.
func TestSixelRepaintAfterFrames(t *testing.T) {
	m, out := render280(t, "# T\n\n![alt](pic.png)\n\nbody\n", nil)
	m.canonContent, m.canonLinks, m.canonImages = out.content, out.links, out.images
	m.margin = out.margin
	m.canonImages[0].overlay = "\x1bP0;1;0q#0;2;100;0;0~-~\x1b\\"
	m.canonImages[0].rows = 2
	m.canonImages[0].cols = 40
	m.overlayImage = 0
	m.applyFolds()
	m.refreshContent()

	root := newModel(m.common.cfg, "").(model)
	root.common = m.common
	root.state = stateShowDocument
	root.pager = m
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.WindowSizeMsg{Width: 150, Height: 38},
		tea.KeyPressMsg{Code: 'j'},
	} {
		next, cmd := root.Update(msg)
		root = next.(model)
		if cmd == nil {
			t.Fatalf("no cmd after %T", msg)
		}
		// Drain the batch: find the deferred repaint tick.
		var repaint tea.Msg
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
			case sixelRepaintMsg:
				repaint = v
			}
		}
		drain(cmd)
		if repaint == nil {
			t.Fatalf("no sixel repaint scheduled after %T", msg)
		}
		// v2.8.2: a moved image clears first, then the
		// follow-up sync paints; follow the chain.
		painted := false
		for range 3 {
			var raw tea.Cmd
			next, raw = root.Update(repaint)
			root = next.(model)
			if raw == nil {
				break
			}
			if got := fmt.Sprintf("%#v", raw()); strings.Contains(got, `\x1bP`) {
				painted = true
				break
			}
			// Clear phase: extract its follow-up tick.
			repaint = nil
			drain(raw)
			if repaint == nil {
				break
			}
		}
		if _, isResize := msg.(tea.WindowSizeMsg); isResize && !painted {
			t.Errorf("no sixel DCS painted after %T", msg)
		}
		if len(root.sixelPainted) == 0 {
			t.Errorf("image not tracked as painted after %T", msg)
		}
	}
	// Stale generations do not paint.
	if _, raw := root.Update(sixelRepaintMsg{gen: root.sixelGen - 1}); raw != nil {
		t.Error("stale repaint painted")
	}
}

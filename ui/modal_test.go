package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
)

// Tests for v2.3.3: Save As (B16) and the logoff
// confirmation (B17) as centred modal dialogs.

func TestModalBoxGeometry(t *testing.T) {
	styles := newStyles(true)
	box := modalBox(styles, 20, "Title",
		[]modalRow{"body"}, "hint")
	// Border, title, blank, body, blank, hint, border.
	if len(box) != 7 {
		t.Fatalf("box rows = %d, want 7", len(box))
	}
	for i, line := range box {
		if w := ansi.PrintableRuneWidth(line); w != 24 {
			t.Errorf("row %d width = %d, want 24 (inner 20 + padding + borders)", i, w)
		}
		// Opaque ground on every row.
		if !strings.Contains(line, styles.modalOn) {
			t.Errorf("row %d lacks the modal ground: %q", i, line)
		}
	}
	plain := plainOf(strings.Join(box, "\n"))
	for _, want := range []string{"┌", "│ Title", "│ body", "│ hint", "└"} {
		if !strings.Contains(plain, want) {
			t.Errorf("box missing %q:\n%s", want, plain)
		}
	}
	// No body: one blank row, not two.
	if got := len(modalBox(styles, 20, "T", nil, "h")); got != 5 {
		t.Errorf("bodyless box rows = %d, want 5", got)
	}
	// An exactly-fitting hint is not truncated.
	box, _ = quitModal(styles, 100, true, newQuitDialog())
	if plain := plainOf(strings.Join(box, "\n")); !strings.Contains(plain, "Quit (Log Off)?") ||
		!strings.Contains(plain, "< QUIT >") || !strings.Contains(plain, "< STAY >") {
		t.Errorf("quit dialog incomplete:\n%s", plain)
	}
}

func TestOverlayModalCentres(t *testing.T) {
	styles := newStyles(true)
	// A 100x24 frame of background text.
	frame := strings.TrimSuffix(strings.Repeat(
		strings.Repeat("x", 100)+"\n", 24), "\n")
	box, _ := quitModal(styles, 100, true, newQuitDialog())
	out := plainOf(overlayModal(frame, 100, 24, box))
	lines := strings.Split(out, "\n")
	if len(lines) != 24 {
		t.Fatalf("frame lines = %d, want 24", len(lines))
	}
	boxW := ansi.PrintableRuneWidth(box[0])
	wantX := (100 - boxW) / 2
	wantY := (24 - len(box)) / 2
	top := lines[wantY]
	if got := strings.Index(top, "┌"); got != wantX {
		t.Errorf("box left edge at cell %d, want %d (centred)", got, wantX)
	}
	// Background visible on both sides of the box, and the
	// rows above and below untouched.
	if !strings.HasPrefix(top, strings.Repeat("x", wantX)) ||
		!strings.HasSuffix(top, strings.Repeat("x", 100-wantX-boxW)) {
		t.Errorf("background not preserved around box: %q", top)
	}
	if lines[0] != strings.Repeat("x", 100) ||
		lines[23] != strings.Repeat("x", 100) {
		t.Error("rows outside the box were disturbed")
	}
	// Short background lines pad out to the box.
	short := overlayModal("hi\nthere", 40, 10, box)
	sl := strings.Split(plainOf(short), "\n")
	y := (10 - len(box)) / 2
	// The quit box is wider than 40 cells now (v2.4.1
	// buttons and hint); the origin clamps to the edge.
	if got, want := strings.Index(sl[y], "┌"), max(0, (40-boxW)/2); got != want {
		t.Errorf("short-frame box left edge = %d, want %d", got, want)
	}
}

func TestModalInnerWidthClamps(t *testing.T) {
	// Desired width wins on a wide screen, capped at 64 by
	// the caller; the screen margin caps it further.
	if got := modalInnerWidth(120, 64, "Save rendered", "hint"); got != 64 {
		t.Errorf("wide screen inner = %d, want 64", got)
	}
	if got := modalInnerWidth(60, 64, "Save rendered", "hint"); got != 54 {
		t.Errorf("60-wide inner = %d, want 54 (one cell margin each side)", got)
	}
	// Title/hint widen the box past a narrow desire.
	if got := modalInnerWidth(120, 5, "Save rendered",
		"tab: form · enter: save · esc: cancel"); got != 37 {
		t.Errorf("hint-driven inner = %d, want 37", got)
	}
	// Tiny screen: box never exceeds it.
	if got := modalInnerWidth(20, 64, "Save rendered", "hint"); got != 16 {
		t.Errorf("20-wide inner = %d, want 16", got)
	}
	if got := modalInnerWidth(3, 64, "T", "h"); got != 1 {
		t.Errorf("3-wide inner = %d, want 1", got)
	}
}

func TestSaveAsModalCentredAndOverwrite(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m, _ = m.update(key('s'))
	if m.saveAs == nil {
		t.Fatal("s did not open Save As")
	}
	view := plainOf(m.View())
	lines := strings.Split(view, "\n")
	// The box top border sits at the centred row, its left
	// edge at the centred column.
	box, _, _ := m.saveAsModal()
	wantY := (36 - len(box)) / 2
	wantX := (120 - ansi.PrintableRuneWidth(box[0])) / 2
	found := -1
	for i, ln := range lines {
		if strings.Contains(ln, "┌") && strings.Contains(ln, "┐") &&
			strings.Contains(ln, "─") && i > 0 {
			// The modal's top border, not a table frame:
			// it is the row above the title.
			if i+1 < len(lines) && strings.Contains(lines[i+1], "Save rendered") {
				found = i
			}
		}
	}
	if found != wantY {
		t.Errorf("modal top at row %d, want %d (centred in 36)", found, wantY)
	}
	if got := runewidth.StringWidth(lines[found][:strings.Index(lines[found], "┌")]); got != wantX {
		t.Errorf("modal left edge at cell %d, want %d (centred in 120)", got, wantX)
	}
	for _, want := range []string{"Save rendered", "doc.txt",
		"tab: form · enter: save · esc: cancel"} {
		if !strings.Contains(view, want) {
			t.Errorf("modal missing %q", want)
		}
	}
	// The status bar is still there underneath.
	if !strings.Contains(view, "Zogg") {
		t.Error("status bar gone under the modal")
	}
	// Enter on an existing target: overwrite prompt inside
	// the same modal. doc.txt does not exist yet; save once
	// first, reopen, and ask again.
	m, _ = m.update(kEnter)
	if m.saveAs != nil {
		t.Fatal("Enter did not save and close")
	}
	m, _ = m.update(key('s'))
	m, _ = m.update(kEnter)
	if m.saveAs == nil || !m.saveAs.overwrite {
		t.Fatal("second save did not prompt overwrite")
	}
	view = plainOf(m.View())
	for _, want := range []string{"Save rendered", "doc.txt exists",
		"overwrite? y/N", "y: overwrite"} {
		if !strings.Contains(view, want) {
			t.Errorf("overwrite modal missing %q:\n%s", want, view)
		}
	}
	// n returns to editing, Esc cancels — semantics unchanged.
	m, _ = m.update(key('n'))
	if m.saveAs == nil || m.saveAs.overwrite {
		t.Error("n did not return to editing")
	}
	m, _ = m.update(kEsc)
	if m.saveAs != nil {
		t.Error("Esc did not cancel")
	}
}

func TestSaveAsModalSmallTerminal(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 60, 18)
	m, _ = m.update(key('s'))
	view := plainOf(m.View())
	for i, ln := range strings.Split(view, "\n") {
		if w := runewidth.StringWidth(ln); w > 60 {
			t.Errorf("row %d width %d exceeds 60-cell terminal: %q", i, w, ln)
		}
	}
	if !strings.Contains(view, "Save rendered") ||
		!strings.Contains(view, "esc: cancel") {
		t.Errorf("small-terminal modal incomplete:\n%s", view)
	}
}

func TestLogoffModalOverListingAndPager(t *testing.T) {
	root, _ := shellFixture(t)
	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark",
		ShellMode: true, ShellRoot: root, Resume: false,
	}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.stash.setSize(120, 36)
	m.pager.setSize(120, 36)

	m2, _ := m.Update(key('q'))
	m = m2.(model)
	view := plainOf(m.View().Content)
	lines := strings.Split(view, "\n")
	box, _ := quitModal(m.common.styles, 120, true, newQuitDialog())
	wantY := (36 - len(box)) / 2
	if wantY >= len(lines) || !strings.Contains(lines[wantY], "┌") {
		t.Errorf("logoff modal top not at centred row %d:\n%s", wantY, view)
	}
	if !strings.Contains(view, "Quit (Log Off)?") {
		t.Error("quit title missing over listing")
	}
	// Mouse is claimed while the modal shows.
	m2, cmd := m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	if cmd != nil || m2.(model).quitDlg == nil {
		t.Error("mouse not claimed by logoff modal")
	}
	// n stays, and the modal goes.
	m2, _ = m.Update(key('n'))
	m = m2.(model)
	if strings.Contains(plainOf(m.View().Content), "Quit (Log Off)?") {
		t.Error("quit modal still showing after n")
	}
}

package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
)

// Tests for the v2.4.5 dialog design (Paulo, Dec 13, 2026;
// docs/dialog-wireframes.md "Chosen design"): rounded
// frame, title centred in CAPS in the top border, body
// left-aligned, equal-width rounded buttons splitting the
// dialog width with the default/focused in reverse video,
// shortcut letters underlined, no help text, terminal
// default colours, Esc closes — and the EXIT/STAY exit
// dialog in both modes, replacing the shell-only logoff
// confirmation. The centred-modal machinery is v2.3.3's.

func TestModalBoxGeometry(t *testing.T) {
	box := modalBox(38, "EXIT", []modalRow{"Exit Zogg?"},
		[2]dialogButton{{label: "EXIT"}, {label: "STAY"}}, 1)
	// Top border, blank, body, blank, three button rows,
	// bottom border.
	if len(box) != 8 {
		t.Fatalf("box rows = %d, want 8", len(box))
	}
	for i, line := range box {
		if w := ansi.PrintableRuneWidth(line); w != 42 {
			t.Errorf("row %d width = %d, want 42 (inner 38 + padding + borders)", i, w)
		}
		// Terminal default colours: no fg/bg colour SGR
		// anywhere in the dialog.
		if strings.Contains(line, "38;") || strings.Contains(line, "48;") {
			t.Errorf("row %d carries a colour SGR: %q", i, line)
		}
	}
	plain := strings.Split(plainOf(strings.Join(box, "\n")), "\n")
	// Title centred in CAPS in the top border.
	if !strings.HasPrefix(plain[0], "╭") || !strings.HasSuffix(plain[0], "╮") ||
		!strings.Contains(plain[0], "─ EXIT ─") {
		t.Errorf("top border = %q, want rounded with centred EXIT", plain[0])
	}
	if idx := runewidth.StringWidth(plain[0][:strings.Index(plain[0], "EXIT")]); idx != (42-4)/2 {
		t.Errorf("title starts at cell %d, want centred %d: %q",
			idx, (42-4)/2, plain[0])
	}
	// Body left-aligned.
	if want := "│ Exit Zogg?" + strings.Repeat(" ", 42-13) + "│"; plain[2] != want {
		t.Errorf("body row = %q, want %q", plain[2], want)
	}
	// Buttons: equal width splitting the inner width
	// ((38-2)/2 = 18 each), rounded, labels centred.
	if want := "│ ╭" + strings.Repeat("─", 16) + "╮  ╭" +
		strings.Repeat("─", 16) + "╮ │"; plain[4] != want {
		t.Errorf("button top row = %q, want %q", plain[4], want)
	}
	if !strings.Contains(plain[5], "EXIT") || !strings.Contains(plain[5], "STAY") {
		t.Errorf("button label row = %q", plain[5])
	}
	if !strings.HasPrefix(plain[7], "╰") || !strings.HasSuffix(plain[7], "╯") {
		t.Errorf("bottom border = %q, want rounded", plain[7])
	}
	// STAY (walk) is bold inverse, EXIT is not; shortcut
	// letters are underlined (v2.16.5 grammar).
	labelRow := box[5]
	stayAt := strings.Index(labelRow, "TAY")
	revAt := strings.Index(labelRow, gramWalkOn)
	if revAt < 0 || revAt > stayAt {
		t.Errorf("focused STAY not bold inverse: %q", labelRow)
	}
	if strings.Contains(labelRow[:revAt], gramWalkOn) {
		t.Errorf("EXIT also bold inverse: %q", labelRow)
	}
	for _, want := range []string{"\x1b[4mE\x1b[24mXIT", "\x1b[4mS\x1b[24mTAY"} {
		if !strings.Contains(labelRow, want) {
			t.Errorf("shortcut not underlined (%q): %q", want, labelRow)
		}
	}
	// No help text, no quit/logoff wording.
	joined := plainOf(strings.Join(box, "\n"))
	for _, banned := range []string{"esc", "enter", "quit", "log off", "y:"} {
		if strings.Contains(strings.ToLower(joined), banned) {
			t.Errorf("dialog contains help/quit wording %q:\n%s", banned, joined)
		}
	}
}

func TestOverlayModalCentres(t *testing.T) {
	frame := strings.TrimSuffix(strings.Repeat(
		strings.Repeat("x", 100)+"\n", 24), "\n")
	box := exitModal(100, 1, false)
	out := plainOf(overlayModal(frame, 100, 24, box))
	lines := strings.Split(out, "\n")
	if len(lines) != 24 {
		t.Fatalf("frame lines = %d, want 24", len(lines))
	}
	boxW := ansi.PrintableRuneWidth(box[0])
	wantX := (100 - boxW) / 2
	wantY := (24 - len(box)) / 2
	top := lines[wantY]
	if got := strings.Index(top, "╭"); got != wantX {
		t.Errorf("box left edge at cell %d, want %d (centred)", got, wantX)
	}
	if !strings.HasPrefix(top, strings.Repeat("x", wantX)) ||
		!strings.HasSuffix(top, strings.Repeat("x", 100-wantX-boxW)) {
		t.Errorf("background not preserved around box: %q", top)
	}
	if lines[0] != strings.Repeat("x", 100) ||
		lines[23] != strings.Repeat("x", 100) {
		t.Error("rows outside the box were disturbed")
	}
	// Short background lines pad out to the box.
	short := overlayModal("hi\nthere", 100, 10, box)
	sl := strings.Split(plainOf(short), "\n")
	y := (10 - len(box)) / 2
	if got := strings.Index(sl[y], "╭"); got != (100-boxW)/2 {
		t.Errorf("short-frame box left edge = %d, want %d", got, (100-boxW)/2)
	}
	// Narrow terminal: the box clamps to the screen.
	narrow := exitModal(24, 1, false)
	for i, line := range narrow {
		if w := ansi.PrintableRuneWidth(line); w > 24 {
			t.Errorf("narrow row %d width %d exceeds 24: %q", i, w,
				plainOf(line))
		}
	}
	if plain := plainOf(strings.Join(narrow, "\n")); !strings.Contains(plain, "EXIT") ||
		!strings.Contains(plain, "STAY") {
		t.Errorf("narrow dialog lost its buttons:\n%s", plain)
	}
}

func TestModalInnerWidthClamps(t *testing.T) {
	if got := modalInnerWidth(120, 64, "SAVE RENDERED"); got != 64 {
		t.Errorf("wide screen inner = %d, want 64", got)
	}
	if got := modalInnerWidth(60, 64, "SAVE RENDERED"); got != 54 {
		t.Errorf("60-wide inner = %d, want 54 (one cell margin each side)", got)
	}
	if got := modalInnerWidth(20, 64, "SAVE RENDERED"); got != 16 {
		t.Errorf("20-wide inner = %d, want 16", got)
	}
	if got := modalInnerWidth(3, 64, "T"); got != 1 {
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
	box := m.saveAsModal()
	wantY := (36 - len(box)) / 2
	wantX := (120 - ansi.PrintableRuneWidth(box[0])) / 2
	found := -1
	for i, ln := range lines {
		if strings.Contains(ln, "╭") && strings.Contains(ln, "SAVE RENDERED") {
			found = i
		}
	}
	if found != wantY {
		t.Errorf("modal top at row %d, want %d (centred in 36)", found, wantY)
	}
	if got := runewidth.StringWidth(lines[found][:strings.Index(lines[found], "╭")]); got != wantX {
		t.Errorf("modal left edge at cell %d, want %d (centred in 120)", got, wantX)
	}
	for _, want := range []string{"SAVE RENDERED", "doc.txt", "SAVE", "CANCEL"} {
		if !strings.Contains(view, want) {
			t.Errorf("modal missing %q", want)
		}
	}
	for _, banned := range []string{"tab: form", "esc: cancel", "Save rendered"} {
		if strings.Contains(view, banned) {
			t.Errorf("modal still shows help/old title %q", banned)
		}
	}
	// The status bar is still there underneath.
	if !strings.Contains(view, "Zogg") {
		t.Error("status bar gone under the modal")
	}
	// Enter on an existing target: the overwrite state in
	// the same modal, CANCEL the default. Save once first,
	// reopen, and ask again.
	m, _ = m.update(kEnter)
	if m.saveAs != nil {
		t.Fatal("Enter did not save and close")
	}
	m, _ = m.update(key('s'))
	m, _ = m.update(kEnter)
	if m.saveAs == nil || !m.saveAs.overwrite {
		t.Fatal("second save did not prompt overwrite")
	}
	if m.saveAs.button != 1 || !m.saveAs.buttonsFocused {
		t.Error("overwrite state: CANCEL should be the focused default")
	}
	view = plainOf(m.View())
	for _, want := range []string{"SAVE RENDERED", "doc.txt exists",
		"OVERWRITE", "CANCEL"} {
		if !strings.Contains(view, want) {
			t.Errorf("overwrite modal missing %q:\n%s", want, view)
		}
	}
	// Enter activates the CANCEL default: back to editing,
	// nothing overwritten. Esc then cancels the dialog.
	m, _ = m.update(kEnter)
	if m.saveAs == nil || m.saveAs.overwrite || m.saveAs.buttonsFocused {
		t.Error("Enter on CANCEL default did not return to editing")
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
	if !strings.Contains(view, "SAVE RENDERED") ||
		!strings.Contains(view, "CANCEL") {
		t.Errorf("small-terminal modal incomplete:\n%s", view)
	}
}

// exitFixture is a model over an empty listing, sized.
func exitFixture(t *testing.T, shell bool) model {
	t.Helper()
	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark", Resume: false,
	}
	if shell {
		root, _ := shellFixture(t)
		cfg.ShellMode, cfg.ShellRoot = true, root
	} else {
		cfg.Path = t.TempDir()
	}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.pager.setSize(120, 36)
	return m
}

func TestExitDialogBothModes(t *testing.T) {
	for _, shell := range []bool{false, true} {
		m := exitFixture(t, shell)
		// q opens the dialog; it never exits directly.
		m2, cmd := m.Update(key('q'))
		m = m2.(model)
		if !m.exitDlg || cmd != nil {
			t.Fatalf("shell=%v: q did not open the exit dialog", shell)
		}
		// STAY is the default: index 1 normally, 2 in
		// shell mode where RESTART sits between (v2.9.3).
		wantDefault := 1
		if shell {
			wantDefault = 2
		}
		if m.exitButton != wantDefault {
			t.Errorf("shell=%v: default button = %d, want STAY (%d)",
				shell, m.exitButton, wantDefault)
		}
		view := plainOf(m.View().Content)
		for _, want := range []string{"EXIT", "Exit Zogg?", "STAY"} {
			if !strings.Contains(view, want) {
				t.Errorf("shell=%v: dialog missing %q:\n%s", shell, want, view)
			}
		}
		for _, banned := range []string{"Log off", "quit", "y:"} {
			if strings.Contains(view, banned) {
				t.Errorf("shell=%v: dialog shows %q", shell, banned)
			}
		}
		// Enter on the STAY default stays.
		m2, cmd = m.Update(kEnter)
		m = m2.(model)
		if m.exitDlg || cmd != nil {
			t.Errorf("shell=%v: Enter on STAY did not stay", shell)
		}
		// Esc in the listing with no last document stays
		// there (v2.9.0); it no longer opens the dialog.
		m2, _ = m.Update(kEsc)
		m = m2.(model)
		if m.exitDlg {
			t.Fatalf("shell=%v: Esc from listing opened the dialog", shell)
		}
		// S stays, E exits.
		m2, _ = m.Update(key('q'))
		m = m2.(model)
		m2, cmd = m.Update(key('s'))
		m = m2.(model)
		if m.exitDlg || cmd != nil {
			t.Errorf("shell=%v: S did not stay", shell)
		}
		m2, _ = m.Update(key('q'))
		m = m2.(model)
		if _, cmd = m.Update(key('e')); cmd == nil {
			t.Errorf("shell=%v: E did not exit", shell)
		}
		// Arrow to EXIT, Enter exits (Left cycles:
		// STAY -> RESTART -> EXIT in shell mode).
		m2, _ = m.Update(key('q'))
		m = m2.(model)
		m2, _ = m.Update(kLeft)
		m = m2.(model)
		if shell {
			m2, _ = m.Update(kLeft)
			m = m2.(model)
		}
		if m.exitButton != 0 {
			t.Errorf("shell=%v: Left did not focus EXIT", shell)
		}
		if _, cmd = m.Update(kEnter); cmd == nil {
			t.Errorf("shell=%v: Enter on EXIT did not exit", shell)
		}
		// Ctrl+C opens it too.
		m2, _ = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		m = m2.(model)
		if !m.exitDlg {
			t.Errorf("shell=%v: Ctrl+C did not open the dialog", shell)
		}
		// A click on STAY stays; the dialog claims the mouse.
		box := exitModal(m.common.width, m.exitButton, shell)
		boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
		bw := dialogButtonWidth(ansi.PrintableRuneWidth(box[0]) - 4)
		m2, cmd = m.Update(tea.MouseClickMsg{
			X: boxX + 2 + bw + 2 + bw/2, Y: boxY + len(box) - 3,
			Button: tea.MouseLeft,
		})
		m = m2.(model)
		if m.exitDlg || cmd != nil {
			t.Errorf("shell=%v: click on STAY did not stay", shell)
		}
		// A click on EXIT exits.
		m2, _ = m.Update(key('q'))
		m = m2.(model)
		if _, cmd = m.Update(tea.MouseClickMsg{
			X: boxX + 2 + bw/2, Y: boxY + len(box) - 3,
			Button: tea.MouseLeft,
		}); cmd == nil {
			t.Errorf("shell=%v: click on EXIT did not exit", shell)
		}
	}
}

func TestExitDialogEscFindFirst(t *testing.T) {
	m := exitFixture(t, false)
	// Startup lands in EXPLORE (v2.12.1). While its
	// find input is open, Esc cancels the find first
	// (B37: `/` is find everywhere).
	if m.pager.navFocus != navFocusExplore {
		t.Fatalf("startup focus = %v, want EXPLORE", m.pager.navFocus)
	}
	m.pager.explore.find = &exploreFindState{
		section: m.pager.explore.section, query: "x", cursor: 1}
	m2, _ := m.Update(kEsc)
	m = m2.(model)
	if m.exitDlg {
		t.Error("Esc while finding opened the exit dialog")
	}
	if m.pager.explore.find != nil {
		t.Error("Esc while finding did not clear the find")
	}
	// A second Esc leaves the navbar for the body; no dialog.
	m2, _ = m.Update(kEsc)
	m = m2.(model)
	if m.exitDlg || m.pager.navFocus != navFocusBody {
		t.Error("Esc after find clear opened the dialog or stayed in navbar")
	}
}

// TestDialogButtonFocusSaveOpen (v2.4.5; R18 grammar
// v2.16.0): Tab rings field -> form -> buttons, Down/Up
// move between fields, Left/Right move between buttons,
// Space toggles the form and activates buttons, shortcut
// letters activate while buttons are focused, and button
// clicks activate.
func TestDialogButtonFocusSaveOpen(t *testing.T) {
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}

	// Save As.
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.openSaveAs()
	if m.saveAs.buttonsFocused {
		t.Fatal("Save As should start with the input focused")
	}
	m, _ = m.update(down) // form control
	if m.saveAs.focus != saveFocusForm {
		t.Fatalf("Down: focus=%d, want form", m.saveAs.focus)
	}
	m, _ = m.update(down) // buttons
	if !m.saveAs.buttonsFocused || m.saveAs.button != 0 {
		t.Fatalf("Down Down: buttonsFocused=%v button=%d, want buttons/SAVE",
			m.saveAs.buttonsFocused, m.saveAs.button)
	}
	m, _ = m.update(kRight)
	if m.saveAs.button != 1 {
		t.Error("Right did not move to CANCEL")
	}
	m, _ = m.update(up) // form
	m, _ = m.update(up) // input
	if m.saveAs.buttonsFocused || m.saveAs.focus != saveFocusInput {
		t.Error("Up Up did not return to the input")
	}
	// Tab focuses the form; Space toggles it.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.saveAs.focus != saveFocusForm || !m.saveAs.rendered {
		t.Error("Tab did not focus the form only")
	}
	m, _ = m.update(key(' '))
	if m.saveAs.rendered {
		t.Error("Space did not toggle the form to source")
	}
	m, _ = m.update(key(' '))
	// Tab to SAVE, shortcut letter C cancels (clean).
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(key('c'))
	if m.saveAs != nil {
		t.Error("C while buttons focused did not cancel")
	}
	// Clicking CANCEL closes; clicking SAVE saves.
	m.openSaveAs()
	box := m.saveAsModal()
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	bw := dialogButtonWidth(ansi.PrintableRuneWidth(box[0]) - 4)
	m, _ = m.update(tea.MouseClickMsg{
		X: boxX + 2 + bw + 2 + bw/2, Y: boxY + len(box) - 3,
		Button: tea.MouseLeft,
	})
	if m.saveAs != nil {
		t.Error("click on CANCEL did not close Save As")
	}
	m.openSaveAs()
	m, _ = m.update(tea.MouseClickMsg{
		X: boxX + 2 + bw/2, Y: boxY + len(box) - 3,
		Button: tea.MouseLeft,
	})
	if m.saveAs != nil {
		t.Error("click on SAVE did not save and close")
	}

	// Open: empty input has no dropdown, Down goes straight
	// to the buttons; O submits (rejected empty, dialog
	// stays with the reason), C cancels.
	om := exitFixture(t, false)
	om.openOpenDialog()
	if plain := plainOf(strings.Join(om.openDialogModal(), "\n")); !strings.Contains(plain, "OPEN") ||
		!strings.Contains(plain, "CANCEL") || strings.Contains(plain, "tab:") {
		t.Errorf("Open dialog frame/buttons/help wrong:\n%s", plain)
	}
	om.openDialogKey(down)
	if !om.openDlg.buttonsFocused || om.openDlg.button != 0 {
		t.Fatal("Open Down with no dropdown did not focus OPEN")
	}
	om.openDialogKey(up)
	if om.openDlg.buttonsFocused {
		t.Error("Open Up did not return to the input")
	}
	om.openDialogKey(down)
	om.openDialogKey(key('c'))
	if om.openDlg != nil {
		t.Error("C while buttons focused did not cancel Open")
	}
	// Clicking CANCEL closes Open too.
	om.openOpenDialog()
	obox := om.openDialogModal()
	oboxX, oboxY := dialogOrigin(obox, om.common.width, om.common.height)
	obw := dialogButtonWidth(ansi.PrintableRuneWidth(obox[0]) - 4)
	om2, _ := om.Update(tea.MouseClickMsg{
		X: oboxX + 2 + obw + 2 + obw/2, Y: oboxY + len(obox) - 3,
		Button: tea.MouseLeft,
	})
	if om2.(model).openDlg != nil {
		t.Error("click on CANCEL did not close Open")
	}
}

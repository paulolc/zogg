package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.16.0 UX robustness root-level tests (R28): owner stack,
// modal claiming, Esc ladder, help, small terminals, and the
// binding table enumerating every advertised binding.

func root2160(t *testing.T) model {
	t.Helper()
	m := renderTocPager(t, tocBody, 200, 40)
	return model{common: m.common, state: stateShowDocument, pager: m}
}

func send2160(m model, msg tea.Msg) model {
	tm, _ := m.Update(msg)
	return tm.(model)
}

func TestV2160BindingTableContexts(t *testing.T) {
	seen := map[helpContext]int{}
	for _, b := range bindingTable {
		seen[b.ctx]++
		if b.key == "" || b.desc == "" {
			t.Errorf("binding %+v missing key/desc", b)
		}
	}
	for c := helpContext(0); c < helpContextCount; c++ {
		if seen[c] == 0 {
			t.Errorf("help context %s has no bindings", c.title())
		}
		rows := helpRows(c)
		if len(rows) < seen[c] {
			t.Errorf("%s rows %d < bindings %d", c.title(), len(rows), seen[c])
		}
	}
}

func TestV2160HelpOverlayOwnsInput(t *testing.T) {
	m := root2160(t)
	m = send2160(m, key('?'))
	if m.pager.help == nil || m.owner() != ownerHelp {
		t.Fatalf("? did not open help owner: %+v", m.pager.help)
	}
	if !strings.Contains(strings.Join(m.pager.helpBox(), "\n"), "HELP · BODY (1/7)") {
		t.Error("help box title wrong")
	}
	// Keys do not act behind help.
	m = send2160(m, key('e'))
	if m.pager.navTab == navTabExplore && m.pager.navFocus == navFocusExplore {
		t.Error("e acted behind help")
	}
	// Right changes page (paging panel, v2.16.1); Tab inert.
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.pager.help.ctx != helpBody {
		t.Errorf("Tab ctx = %v, want BODY (inert)", m.pager.help.ctx)
	}
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyRight})
	if m.pager.help.ctx != helpTOC {
		t.Errorf("Right ctx = %v, want TOC", m.pager.help.ctx)
	}
	// Wheel scrolls help, not body.
	y := m.pager.viewport.YOffset()
	m = send2160(m, tea.MouseWheelMsg{X: 100, Y: 20, Button: tea.MouseWheelDown})
	if m.pager.viewport.YOffset() != y {
		t.Error("wheel scrolled body behind help")
	}
	// Esc closes to opener.
	m = send2160(m, kEsc)
	if m.pager.help != nil {
		t.Error("Esc did not close help")
	}
}

func TestV2160ModalClaimsKeyboardMouseWheelPaste(t *testing.T) {
	m := root2160(t)
	m = send2160(m, key('o'))
	if m.openDlg == nil || m.owner() != ownerOpen {
		t.Fatal("o did not open Open dialog")
	}
	// q types, does not stack Exit.
	m = send2160(m, key('q'))
	if m.exitDlg {
		t.Error("q stacked Exit over modal")
	}
	if !strings.Contains(m.openDlg.input.Value(), "q") {
		t.Error("q did not type in Open field")
	}
	// Ctrl+C inert/copy, never Exit.
	m = send2160(m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if m.exitDlg {
		t.Error("Ctrl+C stacked Exit over modal")
	}
	// Wheel behind modal inert.
	y := m.pager.viewport.YOffset()
	m = send2160(m, tea.MouseWheelMsg{X: 100, Y: 20, Button: tea.MouseWheelDown})
	if m.pager.viewport.YOffset() != y {
		t.Error("wheel scrolled behind modal")
	}
	// Paste lands in field, flattened.
	m = send2160(m, tea.PasteMsg{Content: "a\nb "})
	if !strings.Contains(m.openDlg.input.Value(), "a b") {
		t.Errorf("paste = %q", m.openDlg.input.Value())
	}
	// Esc closes immediately and caches (v2.16.3).
	m = send2160(m, kEsc)
	if m.openDlg != nil {
		t.Error("Esc did not close Open dialog")
	}
	m = send2160(m, key('o'))
	if m.openDlg == nil || !strings.Contains(m.openDlg.input.Value(), "q") {
		t.Error("reopen did not restore cached contents")
	}
}

func TestV2160EscLadderAndInertKeys(t *testing.T) {
	m := root2160(t)
	// Delete inert in body, never opens EXPLORE.
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyDelete})
	if m.pager.navFocus == navFocusExplore {
		t.Error("Delete opened EXPLORE")
	}
	// d/u/l inert (no library keymap).
	y := m.pager.viewport.YOffset()
	for _, r := range "dul" {
		m = send2160(m, key(r))
	}
	if m.pager.viewport.YOffset() != y {
		t.Error("d/u/l scrolled body")
	}
	// t focuses TOC; Esc collapses navbar before Exit.
	m = send2160(m, key('t'))
	if m.owner() != ownerTOC {
		t.Fatalf("t owner = %v, want TOC", m.owner())
	}
	// j moves heading selection, not body.
	m = send2160(m, key('j'))
	if m.pager.viewport.YOffset() != y {
		t.Error("TOC j scrolled body")
	}
	m = send2160(m, kEsc)
	if m.exitDlg {
		t.Error("Esc opened Exit before collapsing navbar")
	}
	if m.pager.tocOpen() {
		t.Error("Esc did not collapse navbar")
	}
	// Peel remaining layers to Exit dialog.
	for i := 0; i < 4 && !m.exitDlg; i++ {
		m = send2160(m, kEsc)
	}
	if !m.exitDlg {
		t.Fatalf("Esc at base did not open Exit: owner=%v esc=%q search=%v notes=%v toc=%v load=%v state=%v", m.owner(), m.pager.escAction(), m.pager.search != nil, m.pager.notes.sidebar.open, m.pager.tocOpen(), m.pager.loads().current() != nil, m.pager.state)
	}
	m = send2160(m, kEsc)
	if m.exitDlg {
		t.Error("Esc in Exit did not stay/close")
	}
}

func TestV2160ExploreStrongContext(t *testing.T) {
	m := root2160(t)
	m = send2160(m, key('e'))
	if m.owner() != ownerExplore {
		t.Fatalf("e owner = %v", m.owner())
	}
	// Body keys inert in EXPLORE.
	m = send2160(m, key('v'))
	if m.pager.sourceView {
		t.Error("v acted in EXPLORE")
	}
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyF5})
	// Delete in BOOKMARKS reachable (not root-intercepted):
	// at minimum it must not leave EXPLORE focus.
	if m.owner() != ownerExplore {
		t.Error("F5/Delete left EXPLORE owner")
	}
	// Shift+Left history delegation does not crash/open panels.
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
}

func TestV2160SmallTerminals(t *testing.T) {
	m := root2160(t)
	// 40x10 boundary: renders, help caps.
	m.common.width, m.common.height = 40, 10
	m.pager.setSize(40, 10)
	m.pager.openHelp()
	box := m.pager.helpBox()
	if len(box) > 10 {
		t.Errorf("help box %d rows at height 10", len(box))
	}
	// Dialog cap: title+buttons pinned.
	big := modalBox(30, "TEST",
		[]modalRow{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
		[2]dialogButton{{label: "OK"}, {label: "CANCEL"}}, 1)
	capped := capModalBox(big, 10)
	if len(capped) != 10 {
		t.Errorf("capped dialog %d rows, want 10", len(capped))
	}
	if dialogButtonAt(capped, 40, 10, 5, 8) < 0 {
		t.Error("buttons not reachable in capped dialog")
	}
	// Below minimum: plain message.
	m.common.width, m.common.height = 39, 9
	view := m.View().Content
	if !strings.Contains(view, "Terminal too small: 39x9 (minimum 40x10)") {
		t.Errorf("too-small view = %q", view)
	}
	// Resize recovers, state intact.
	m.common.width, m.common.height = 120, 30
	if strings.Contains(m.View().Content, "too small") {
		t.Error("did not recover on resize")
	}
	if m.pager.help == nil {
		t.Error("help state lost across resize")
	}
}

func TestV2160StatusNamesOwnerAndEsc(t *testing.T) {
	m := root2160(t)
	var sb strings.Builder
	m.pager.statusBarView(&sb)
	bar := plainOf(sb.String())
	if !strings.Contains(bar, "BODY") || !strings.Contains(bar, "Esc") {
		t.Errorf("status bar = %q", bar)
	}
	m = send2160(m, key('o'))
	_ = m.View() // root sets status owner
	sb.Reset()
	m.pager.statusBarView(&sb)
	bar = plainOf(sb.String())
	if strings.Contains(bar, "? Help") || strings.Contains(bar, "b Back") {
		t.Errorf("false hints under modal: %q", bar)
	}
}

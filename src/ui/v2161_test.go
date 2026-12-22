package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.16.1 Robustness II root-level tests: state-conditional
// status hints, help as a paging panel, Tab group cycle.

var (
	keyTab2161   = tea.KeyPressMsg{Code: tea.KeyTab}
	keySTab2161  = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	keyRight2161 = tea.KeyPressMsg{Code: tea.KeyRight}
	keyLeft2161  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyDown2161  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyEnter2161 = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyPgDn2161  = tea.KeyPressMsg{Code: tea.KeyPgDown}
	keyPgUp2161  = tea.KeyPressMsg{Code: tea.KeyPgUp}
)

func TestV2161SelectionStatusHintsAndEsc(t *testing.T) {
	m := root2160(t)
	hint := m.pager.statusHintText(ownerBody)
	if !strings.Contains(hint, "b Back · f Forward") ||
		!strings.Contains(hint, "q quit · o open · i info") {
		t.Errorf("body hint = %q", hint)
	}
	m.pager.tsel.active = true
	hint = m.pager.statusHintText(ownerBody)
	for _, want := range []string{
		"Esc clear selection",
		"Ctrl+C/y copy source · Y copy rendered",
		"a annotate · Ctrl+r reference",
		"q quit · o open · i info",
	} {
		if !strings.Contains(hint, want) {
			t.Errorf("selection hint %q missing %q", hint, want)
		}
	}
	if strings.Contains(hint, "b Back") {
		t.Errorf("selection hint kept b/f: %q", hint)
	}
	// Esc clears the selection before panels/Exit.
	m = send2160(m, kEsc)
	if m.pager.tsel.active {
		t.Error("Esc did not clear body selection")
	}
	if m.exitDlg {
		t.Error("Esc opened Exit over selection")
	}
}

func TestV2161TextSelectionHintsNoGlobals(t *testing.T) {
	m := root2160(t)
	// Editor selection.
	m.pager.notes.selActive = true
	hint := m.pager.statusHintText(ownerEditor)
	if !strings.Contains(hint, "Ctrl+C copy · Ctrl+X cut") ||
		strings.Contains(hint, "q quit") {
		t.Errorf("editor hint = %q", hint)
	}
	// Dialog-field selection.
	m.pager.saveAs = &saveAsState{}
	m.pager.saveAs.fe.sel = true
	hint = m.pager.statusHintText(ownerSaveAs)
	if !strings.Contains(hint, "Ctrl+C copy · Ctrl+X cut") ||
		strings.Contains(hint, "q quit") {
		t.Errorf("dialog hint = %q", hint)
	}
	// Buttons focused: the field selection is not live.
	m.pager.saveAs.buttonsFocused = true
	hint = m.pager.statusHintText(ownerSaveAs)
	if strings.Contains(hint, "Ctrl+C copy") {
		t.Errorf("buttons-focused hint advertises copy: %q", hint)
	}
	// Root Open dialog selection, fed via statusSelection.
	m.pager.statusSelection = true
	hint = m.pager.statusHintText(ownerOpen)
	if !strings.Contains(hint, "Ctrl+C copy · Ctrl+X cut") ||
		strings.Contains(hint, "q quit") ||
		!strings.Contains(hint, "Esc cancel") {
		t.Errorf("open hint = %q", hint)
	}
	// Overlays show only the globals that act there.
	hint = m.pager.statusHintText(ownerHelp)
	if !strings.Contains(hint, "←/→ page · ↑/↓ scroll") ||
		!strings.Contains(hint, "q quit") ||
		strings.Contains(hint, "o open") ||
		strings.Contains(hint, "Tab") {
		t.Errorf("help hint = %q", hint)
	}
	hint = m.pager.statusHintText(ownerImage)
	if !strings.Contains(hint, "q quit · i info") ||
		strings.Contains(hint, "o open") {
		t.Errorf("image hint = %q", hint)
	}
}

func TestV2161HelpPagingPanel(t *testing.T) {
	m := root2160(t)
	m = send2160(m, key('?'))
	if m.pager.help == nil || m.pager.help.ctx != helpBody {
		t.Fatalf("help ctx = %+v", m.pager.help)
	}
	// Tab/Shift+Tab inert: nothing is focusable in help.
	m = send2160(m, keyTab2161)
	m = send2160(m, keySTab2161)
	if m.pager.help.ctx != helpBody {
		t.Errorf("Tab changed help page to %v", m.pager.help.ctx)
	}
	// Left/Right and PgUp/PgDn change pages, wrapping.
	m = send2160(m, keyRight2161)
	if m.pager.help.ctx != helpTOC {
		t.Errorf("Right ctx = %v, want TOC", m.pager.help.ctx)
	}
	m = send2160(m, keyPgDn2161)
	if m.pager.help.ctx != helpExplore {
		t.Errorf("PgDn ctx = %v, want EXPLORE", m.pager.help.ctx)
	}
	m = send2160(m, keyLeft2161)
	if m.pager.help.ctx != helpTOC {
		t.Errorf("Left ctx = %v, want TOC", m.pager.help.ctx)
	}
	m = send2160(m, keyPgUp2161)
	if m.pager.help.ctx != helpBody {
		t.Errorf("PgUp ctx = %v, want BODY", m.pager.help.ctx)
	}
	m = send2160(m, keyLeft2161)
	if m.pager.help.ctx != helpGlobal {
		t.Errorf("Left wrap ctx = %v, want GLOBAL", m.pager.help.ctx)
	}
	// Up/Down scroll within the page.
	m = send2160(m, keyRight2161) // back to BODY
	m = send2160(m, keyDown2161)
	if m.pager.help.scroll != 1 {
		t.Errorf("Down scroll = %d, want 1", m.pager.help.scroll)
	}
}

func TestV2161TabGroupCycleSections(t *testing.T) {
	m := root2160(t)
	m.pager.navTab = navTabExplore
	m.pager.hist = []histEntry{{path: "a.md"}, {path: "b.md"}}
	m.pager.histIdx = 1
	// From MAIN: DOCNOTE title, then wrap to BACK/FORWARD,
	// then each section in order, then MAIN.
	m = send2160(m, keyTab2161)
	if m.owner() != ownerDocnoteTitle {
		t.Fatalf("Tab from MAIN owner = %v, want DOCNOTE title", m.owner())
	}
	if m.pager.notesFocused() {
		t.Error("Tab entered the docnote editor")
	}
	if !m.pager.notes.sidebar.open {
		t.Error("Tab did not open the docnote panel")
	}
	m = send2160(m, keyTab2161)
	if m.owner() != ownerBackForward {
		t.Fatalf("Tab wrap owner = %v, want BACK/FORWARD", m.owner())
	}
	for _, sec := range []string{
		sectionBookmarks, sectionFiles,
		sectionAnnotations, sectionHistory,
	} {
		m = send2160(m, keyTab2161)
		if m.owner() != ownerExplore ||
			m.pager.explore.section != sec {
			t.Fatalf("Tab section = %v/%q, want EXPLORE/%q",
				m.owner(), m.pager.explore.section, sec)
		}
		if !m.pager.tocOpen() {
			t.Error("Tab did not open the navbar panel")
		}
	}
	// v2.16.2: TOC is its own stop after HISTORY,
	// whichever navbar tab was showing.
	m = send2160(m, keyTab2161)
	if m.owner() != ownerTOC || m.pager.navTab != navTabContents {
		t.Fatalf("Tab after HISTORY owner/tab = %v/%v, want TOC",
			m.owner(), m.pager.navTab)
	}
	m = send2160(m, keyTab2161)
	if m.owner() != ownerBody {
		t.Fatalf("Tab after TOC owner = %v, want BODY", m.owner())
	}
	// Shift+Tab walks the cycle backwards.
	m = send2160(m, keySTab2161)
	if m.owner() != ownerTOC {
		t.Errorf("Shift+Tab owner = %v, want TOC", m.owner())
	}
}

func TestV2161TabSectionLastPosition(t *testing.T) {
	m := root2160(t)
	m.pager.navTab = navTabExplore
	// Enter BOOKMARKS, move within it, leave, return.
	m.pager.enterFocusGroup(focusGroup{kind: "section", section: sectionBookmarks})
	n := m.pager.exploreSelected()
	if n == nil {
		t.Fatal("no BOOKMARKS row selected")
	}
	wantID := n.id
	m = send2160(m, keyTab2161) // FILES
	if m.pager.explore.section != sectionFiles {
		t.Fatalf("section = %q, want files", m.pager.explore.section)
	}
	m = send2160(m, keySTab2161) // back to BOOKMARKS
	if got := m.pager.exploreSelected(); got == nil || got.id != wantID {
		t.Errorf("BOOKMARKS last position = %v, want %q", got, wantID)
	}
}

func TestV2161DocnoteTitleStop(t *testing.T) {
	m := root2160(t)
	m = send2160(m, keyTab2161) // MAIN -> DOCNOTE title
	if m.owner() != ownerDocnoteTitle || m.pager.notesFocused() {
		t.Fatalf("owner = %v focused=%v", m.owner(), m.pager.notesFocused())
	}
	// Enter toggles Info, still on the title.
	was := m.pager.notes.infoExpanded
	m = send2160(m, keyEnter2161)
	if m.pager.notes.infoExpanded == was || m.pager.notesFocused() {
		t.Error("Enter on title did not toggle Info in place")
	}
	// Down is the explicit step into the editor.
	m = send2160(m, keyDown2161)
	if !m.pager.notesFocused() {
		t.Error("Down from title did not enter editor")
	}
	// Tab in the editor indents; it never cycles groups.
	before := m.pager.notes.editor.Value()
	m = send2160(m, keyTab2161)
	if !m.pager.notesFocused() {
		t.Error("Tab in editor left the editor")
	}
	if m.pager.notes.editor.Value() == before &&
		!strings.Contains(m.pager.notes.editor.Value(), "    ") {
		t.Error("Tab in editor did not indent")
	}
}

func TestV2161BreadcrumbGroupWalk(t *testing.T) {
	p := renderCrumbPager(t, crumbBody, 200, 24)
	// Scroll until the deep heading has scrolled away so
	// the chain has ancestors to walk.
	for p.viewport.YOffset() < 30 && len(p.crumbChain()) < 3 {
		p.viewport.ScrollDown(1)
	}
	chain := p.crumbChain()
	if len(chain) < 2 {
		t.Fatalf("chain = %v, want ancestors", chain)
	}
	m := model{common: p.common, state: stateShowDocument, pager: p}
	// Tab until BREADCRUMBS (cycle: TOC, BREADCRUMBS,
	// MAIN, DOCNOTE — from MAIN, Shift+Tab reaches it).
	m = send2160(m, keySTab2161)
	if m.owner() != ownerBreadcrumbs {
		t.Fatalf("Shift+Tab from MAIN owner = %v, want BREADCRUMBS",
			m.owner())
	}
	if m.pager.crumbSel != chain[0] {
		t.Errorf("crumbSel = %d, want nearest %d",
			m.pager.crumbSel, chain[0])
	}
	m = send2160(m, keyRight2161)
	if m.pager.crumbSel != chain[1] {
		t.Errorf("Right crumbSel = %d, want %d",
			m.pager.crumbSel, chain[1])
	}
	m = send2160(m, keyLeft2161)
	if m.pager.crumbSel != chain[0] {
		t.Errorf("Left crumbSel = %d, want %d",
			m.pager.crumbSel, chain[0])
	}
	// Enter jumps as click does and lands in MAIN.
	m = send2160(m, keyRight2161)
	m = send2160(m, keyEnter2161)
	if m.owner() != ownerBody {
		t.Errorf("Enter owner = %v, want BODY", m.owner())
	}
}

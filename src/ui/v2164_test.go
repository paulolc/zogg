package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.16.4 Robustness III item 1: a panel covering part of
// the main text area closes as soon as BREADCRUMBS or MAIN
// gains focus (any route), or a resize creates the overlap
// while either is focused. A panel beside the text stays.

func overlap2164(t *testing.T, width int) model {
	t.Helper()
	m := root2160(t)
	m.pager.common.cfg.Breadcrumb = true
	m.pager.common.width = width
	m.pager.setSize(width, 40)
	m.pager.tocOverride = tocOvrClosed
	m.pager.navTab = navTabContents
	m.pager.navFocus = navFocusBody
	m.pager.notes.hasIdentity = true
	return m
}

func openNavbar2164(m *model) {
	m.pager.tocOverride = tocOvrOpen
	m.pager.navFocus = navFocusContents
	m.pager.tocSel = 1
}

func openDocnote2164(m *model, width int) {
	m.pager.notes.sidebar.open = true
	m.pager.notes.sidebar.width = width
	m.pager.notes.sidebar.manualWidth = true
	m.pager.notes.rememberedOpen = true
}

// Width 120: text margin 20, navbar box 50 wide covering
// the text, yet 70 cells remain right of it — the v2.16.2
// 40-cell remainder test let it stay.
func TestV2164NavbarOverlapClosesOnTabToBreadcrumbs(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	m = send2160(m, keyTab2161) // TOC -> BREADCRUMBS
	if m.owner() != ownerBreadcrumbs {
		t.Fatalf("owner = %v, want BREADCRUMBS", m.owner())
	}
	if m.pager.tocOpen() {
		t.Error("overlapping navbar still open on BREADCRUMBS")
	}
}

func TestV2164NavbarOverlapClosesOnTabToMain(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	m.pager.navFocus = navFocusBreadcrumbs
	m = send2160(m, keyTab2161) // BREADCRUMBS -> MAIN
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.tocOpen() {
		t.Error("overlapping navbar still open on MAIN")
	}
}

// Dragged wider than the margin on a wide terminal: the
// box covers text although tocOverlay() is false.
func TestV2164DraggedNavbarOverlapClosesOnMain(t *testing.T) {
	m := overlap2164(t, 200)
	openNavbar2164(&m)
	m.pager.navWidth = 60 // margin is 50
	if m.pager.tocOverlay() {
		t.Fatal("setup: tocOverlay true, want dragged-only overlap")
	}
	m.pager.focusBody()
	if m.pager.tocOpen() {
		t.Error("dragged overlapping navbar still open on MAIN")
	}
	if m.pager.navWidth != 60 {
		t.Errorf("remembered navbar width overwritten: %d",
			m.pager.navWidth)
	}
}

// Width 100, docnote 70: overlaying the text. Overlap
// closes outright — no v2.16.2 shrink-to-fit.
func TestV2164DocnoteOverlapClosesNotShrinksOnMain(t *testing.T) {
	m := overlap2164(t, 100)
	openDocnote2164(&m, 70)
	m.pager.focusBody()
	if m.pager.notes.sidebar.open {
		t.Error("overlapping docnote still open (shrunk?) on MAIN")
	}
	if m.pager.notes.sidebar.width != 70 ||
		!m.pager.notes.rememberedOpen {
		t.Errorf("remembered docnote state lost: width %d open %v",
			m.pager.notes.sidebar.width,
			m.pager.notes.rememberedOpen)
	}
}

func TestV2164DocnoteOverlapClosesOnBreadcrumbs(t *testing.T) {
	m := overlap2164(t, 100)
	openDocnote2164(&m, 70)
	m.pager.navFocus = navFocusContents
	m.pager.tocOverride = tocOvrClosed
	// Arrive from TOC would need the navbar open; arrive
	// from MAIN backwards instead.
	m.pager.navFocus = navFocusBody
	m = send2160(m, keySTab2161) // MAIN -> BREADCRUMBS
	if m.owner() != ownerBreadcrumbs {
		t.Fatalf("owner = %v, want BREADCRUMBS", m.owner())
	}
	if m.pager.notes.sidebar.open {
		t.Error("overlapping docnote still open on BREADCRUMBS")
	}
}

func TestV2164BothOverlappingCloseTogether(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	openDocnote2164(&m, 90)
	m = send2160(m, keyTab2161) // TOC -> BREADCRUMBS
	if m.pager.tocOpen() {
		t.Error("navbar still open")
	}
	if m.pager.notes.sidebar.open {
		t.Error("docnote still open")
	}
	if m.owner() != ownerBreadcrumbs {
		t.Errorf("owner = %v, want BREADCRUMBS (focus stays)",
			m.owner())
	}
}

func TestV2164BesidePanelsStayOpen(t *testing.T) {
	m := overlap2164(t, 200)
	openNavbar2164(&m) // box 49 in margin 50
	openDocnote2164(&m, 42)
	m = send2160(m, keyTab2161) // TOC -> BREADCRUMBS
	if !m.pager.tocOpen() || !m.pager.notes.sidebar.open {
		t.Fatal("beside panels closed on BREADCRUMBS")
	}
	m = send2160(m, keyTab2161) // BREADCRUMBS -> MAIN
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if !m.pager.tocOpen() || !m.pager.notes.sidebar.open {
		t.Error("beside panels closed on MAIN")
	}
}

// Non-overlap squeeze keeps v2.16.2 fitting: text width
// 30 at terminal 100, navbar and docnote both beside the
// column, remainder 32 < 40, so the navbar closes first
// and the docnote stays at its width instead of closing.
// (The pre-v2.16.5 form of this scenario relied on the
// docnote reflowing the text narrower, which item 2 of
// Robustness III superseded with overlap.)
func TestV2164NonOverlapSqueezeStillFits(t *testing.T) {
	m := overlap2164(t, 100)
	m.pager.common.cfg.GlamourMaxWidth = 30
	openNavbar2164(&m)
	openDocnote2164(&m, 33)
	m.pager.focusBody()
	if m.pager.tocOpen() {
		t.Error("navbar still open, want v2.16.2 close-first")
	}
	if !m.pager.notes.sidebar.open {
		t.Fatal("beside docnote closed, want it to stay")
	}
	if got := m.pager.notesPanelWidth(); got != 33 {
		t.Errorf("docnote width = %d, want 33", got)
	}
	if m.pager.notes.sidebar.width != 33 {
		t.Errorf("remembered width overwritten: %d",
			m.pager.notes.sidebar.width)
	}
}

func TestV2164EscFromEditorClosesOverlappingDocnote(t *testing.T) {
	m := overlap2164(t, 100)
	openDocnote2164(&m, 70)
	m.pager.focusNotesEditor()
	m = send2160(m, kEsc)
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.notes.sidebar.open {
		t.Error("Esc to MAIN left overlapping docnote open")
	}
}

func TestV2164EscFromNavbarClosesOverlappingPanels(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m) // TOC focused
	openDocnote2164(&m, 90)
	m = send2160(m, kEsc)
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.tocOpen() || m.pager.notes.sidebar.open {
		t.Error("Esc to MAIN left an overlapping panel open")
	}
}

func TestV2164ToggleKeyClosesOtherOverlappingPanel(t *testing.T) {
	// m collapses the docnote; the overlapping navbar
	// must close as MAIN gains focus.
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	openDocnote2164(&m, 42)
	m.pager.navFocus = navFocusBody
	m = send2160(m, key('m'))
	if m.pager.notes.sidebar.open {
		t.Error("m did not collapse docnote")
	}
	if m.pager.tocOpen() {
		t.Error("overlapping navbar still open after m to MAIN")
	}
}

func TestV2164ClickMainClosesOverlappingNavbar(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	// Click plain text right of the panel (breadcrumb row
	// is y=0, blank row y=1, text from y=2).
	m = send2160(m, tea.MouseClickMsg{
		X: 100, Y: 4, Button: tea.MouseLeft,
	})
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.tocOpen() {
		t.Error("overlapping navbar still open after click")
	}
}

func TestV2164SpatialRightClosesOverlappingPanels(t *testing.T) {
	m := overlap2164(t, 120)
	openNavbar2164(&m)
	openDocnote2164(&m, 90)
	m = send2160(m, keyRight2161) // TOC -> MAIN spatially
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.tocOpen() || m.pager.notes.sidebar.open {
		t.Error("overlapping panel still open after Right")
	}
}

func TestV2164BreadcrumbEnterClosesOverlappingDocnote(t *testing.T) {
	m := overlap2164(t, 100)
	openDocnote2164(&m, 70)
	m.pager.navFocus = navFocusBreadcrumbs
	m.pager.crumbSel = m.pager.crumbWalkChain()[0]
	m = send2160(m, keyEnter2161)
	if m.owner() != ownerBody {
		t.Fatalf("owner = %v, want BODY", m.owner())
	}
	if m.pager.notes.sidebar.open {
		t.Error("overlapping docnote still open after Enter")
	}
}

func TestV2164ResizeIntoOverlapClosesOnMain(t *testing.T) {
	m := overlap2164(t, 200)
	openNavbar2164(&m)
	m.pager.navFocus = navFocusBody
	m = send2160(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.pager.tocOpen() {
		t.Error("resize into overlap left navbar open on MAIN")
	}
}

func TestV2164ResizeIntoOverlapClosesOnBreadcrumbs(t *testing.T) {
	m := overlap2164(t, 200)
	openDocnote2164(&m, 42)
	m.pager.navFocus = navFocusBreadcrumbs
	m = send2160(m, tea.WindowSizeMsg{Width: 80, Height: 40})
	if m.pager.notes.sidebar.open {
		t.Error("resize into overlap left docnote open on BREADCRUMBS")
	}
}

func TestV2164ResizeIntoOverlapKeepsPanelFocused(t *testing.T) {
	m := overlap2164(t, 200)
	openNavbar2164(&m) // TOC focused
	m = send2160(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if !m.pager.tocOpen() {
		t.Error("resize closed navbar while it held focus")
	}
	if m.owner() != ownerTOC {
		t.Errorf("owner = %v, want TOC", m.owner())
	}
}

func TestV2164TabReopensAtRememberedWidthAndSelection(t *testing.T) {
	m := overlap2164(t, 200)
	openNavbar2164(&m)
	m.pager.navWidth = 60
	m.pager.focusBody() // closes overlapping navbar
	if m.pager.tocOpen() {
		t.Fatal("setup: navbar not closed")
	}
	m.pager.navFocus = navFocusBreadcrumbs
	m = send2160(m, keySTab2161) // BREADCRUMBS -> TOC
	if m.owner() != ownerTOC || !m.pager.tocOpen() {
		t.Fatalf("Shift+Tab owner = %v open = %v, want TOC open",
			m.owner(), m.pager.tocOpen())
	}
	if m.pager.navWidth != 60 {
		t.Errorf("navbar width = %d, want remembered 60",
			m.pager.navWidth)
	}
	if m.pager.tocSel != 1 {
		t.Errorf("tocSel = %d, want remembered 1", m.pager.tocSel)
	}
}

func TestV2164TabReopensDocnoteAtRememberedWidth(t *testing.T) {
	m := overlap2164(t, 100)
	openDocnote2164(&m, 70)
	m.pager.focusBody()
	if m.pager.notes.sidebar.open {
		t.Fatal("setup: docnote not closed")
	}
	m = send2160(m, keyTab2161) // MAIN -> DOCNOTE title
	if m.owner() != ownerDocnoteTitle {
		t.Fatalf("owner = %v, want DOCNOTE title", m.owner())
	}
	if !m.pager.notes.sidebar.open {
		t.Fatal("docnote did not reopen")
	}
	if got := m.pager.notesPanelWidth(); got != 70 {
		t.Errorf("docnote width = %d, want remembered 70", got)
	}
	if m.pager.notesFocused() {
		t.Error("Tab entered the editor")
	}
}

// Geometry close flushes dirty docnote edits first.
func TestV2164GeometryCloseFlushesDocnote(t *testing.T) {
	p, dir := notesPager(t, tocBody, 200, 40)
	m := model{common: p.common, state: stateShowDocument, pager: p}
	m = send2160(m, key('m')) // open + focus editor
	m.pager = typeNotesKeys(m.pager, "flush me")
	if !m.pager.notes.dirty {
		t.Fatal("setup: note not dirty")
	}
	// Narrow into overlap while the editor holds focus:
	// panel stays; Esc to MAIN then closes it, flushed.
	m = send2160(m, tea.WindowSizeMsg{Width: 100, Height: 40})
	m.pager.notes.sidebar.width = 70
	m.pager.notes.sidebar.manualWidth = true
	if !m.pager.notes.sidebar.open {
		t.Fatal("resize closed docnote under editor focus")
	}
	m = send2160(m, kEsc)
	if m.pager.notes.sidebar.open {
		t.Fatal("overlapping docnote still open after Esc")
	}
	found := false
	_ = filepath.Walk(filepath.Join(dir, "notes"),
		func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				b, _ := os.ReadFile(path)
				if strings.Contains(string(b), "flush me") {
					found = true
				}
			}
			return nil
		})
	if !found {
		t.Error("dirty docnote text not flushed on geometry close")
	}
}

// The full Tab cycle order is unchanged with panels closed
// by this rule: every stop still reached, panels reopening
// on their stops and closing again at BREADCRUMBS/MAIN.
func TestV2164TabCycleUnchangedWithOverlapClose(t *testing.T) {
	m := overlap2164(t, 120)
	m.pager.common.cfg.JoplinToken = "x"
	m.pager.hist = []histEntry{{path: "a.md"}, {path: "b.md"}}
	m.pager.histIdx = 1
	openDocnote2164(&m, 90)
	want := []ownerKind{
		ownerDocnoteTitle, ownerBackForward,
		ownerExplore, ownerExplore, ownerExplore,
		ownerExplore, ownerExplore, ownerTOC,
		ownerBreadcrumbs, ownerBody,
	}
	for i, w := range want {
		m = send2160(m, keyTab2161)
		if m.owner() != w {
			t.Fatalf("stop %d owner = %v, want %v", i, m.owner(), w)
		}
		if w == ownerBreadcrumbs || w == ownerBody {
			if m.pager.tocOpen() || m.pager.notes.sidebar.open {
				t.Errorf("stop %d: overlapping panel open", i)
			}
		}
	}
}

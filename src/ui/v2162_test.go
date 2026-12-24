package ui

import (
	"strings"
	"testing"
)

// v2.16.2 Robustness II correction tests: the full Tab
// cycle independent of the selected navbar tab, and
// MAIN-focus panel geometry.

func fullCycle2162(t *testing.T, startTab navTabKind) {
	t.Helper()
	m := root2160(t)
	m.pager.common.cfg.Breadcrumb = true
	m.pager.common.cfg.JoplinToken = "x" // NOTES section enabled
	m.pager.hist = []histEntry{{path: "a.md"}, {path: "b.md"}}
	m.pager.histIdx = 1
	m.pager.navTab = startTab
	m.pager.tocOverride = tocOvrClosed // Tab opens it

	type stop struct {
		owner   ownerKind
		section string
		tab     navTabKind
	}
	want := []stop{
		{ownerDocnoteTitle, "", startTab},
		{ownerBackForward, "", startTab},
		{ownerExplore, sectionBookmarks, navTabExplore},
		{ownerExplore, sectionFiles, navTabExplore},
		{ownerExplore, sectionNotes, navTabExplore},
		{ownerExplore, sectionAnnotations, navTabExplore},
		{ownerExplore, sectionHistory, navTabExplore},
		{ownerTOC, "", navTabContents},
		{ownerBreadcrumbs, "", navTabContents},
		{ownerBody, "", navTabContents},
	}
	for i, w := range want {
		m = send2160(m, keyTab2161)
		if m.owner() != w.owner {
			t.Fatalf("startTab %v stop %d owner = %v, want %v",
				startTab, i, m.owner(), w.owner)
		}
		if w.section != "" && m.pager.explore.section != w.section {
			t.Fatalf("startTab %v stop %d section = %q, want %q",
				startTab, i, m.pager.explore.section, w.section)
		}
		if m.pager.navTab != w.tab {
			t.Fatalf("startTab %v stop %d navTab = %v, want %v",
				startTab, i, m.pager.navTab, w.tab)
		}
		if w.owner == ownerExplore || w.owner == ownerTOC {
			if !m.pager.tocOpen() {
				t.Fatalf("startTab %v stop %d: navbar not open",
					startTab, i)
			}
		}
	}
	if m.pager.notesFocused() {
		t.Error("Tab cycle entered the docnote editor")
	}
}

func TestV2162FullTabCycleFromTOCTab(t *testing.T) {
	fullCycle2162(t, navTabContents)
}

func TestV2162FullTabCycleFromExploreTab(t *testing.T) {
	fullCycle2162(t, navTabExplore)
}

func TestV2162BreadcrumbStopAtDocumentTop(t *testing.T) {
	p := renderCrumbPager(t, crumbBody, 200, 24)
	if len(p.crumbChain()) != 0 {
		t.Fatalf("chain at top = %v, want empty", p.crumbChain())
	}
	m := model{common: p.common, state: stateShowDocument, pager: p}
	m = send2160(m, keySTab2161) // MAIN -> BREADCRUMBS
	if m.owner() != ownerBreadcrumbs {
		t.Fatalf("Shift+Tab owner = %v, want BREADCRUMBS", m.owner())
	}
	if len(m.pager.crumbWalkChain()) == 0 ||
		m.pager.crumbSel != m.pager.crumbWalkChain()[0] {
		t.Fatalf("crumbSel = %d, walk chain = %v",
			m.pager.crumbSel, m.pager.crumbWalkChain())
	}
	line, _ := m.pager.breadcrumbView()
	if !strings.Contains(line, "COMPLETE GUIDE") {
		t.Errorf("focused breadcrumb segment not shown: %q", line)
	}
	// Enter jumps to that heading and lands in MAIN.
	m = send2160(m, keyEnter2161)
	if m.owner() != ownerBody {
		t.Errorf("Enter owner = %v, want BODY", m.owner())
	}
}

func geometry2162(t *testing.T, width int) model {
	t.Helper()
	m := root2160(t)
	m.pager.common.width = width
	m.pager.setSize(width, 40)
	m.pager.tocOverride = tocOvrOpen
	m.pager.navWidth = 30
	m.pager.notes.sidebar.open = true
	m.pager.notes.sidebar.width = 42
	m.pager.notes.sidebar.manualWidth = true
	m.pager.notes.rememberedOpen = true
	return m
}

// At width 80 both panels cover the text, so MAIN focus
// closes them outright (v2.16.4 overlap rule superseding
// the v2.16.2 shrink in this scenario; the shrink still
// applies to a non-overlap squeeze, covered in
// v2164_test.go).
func TestV2162MainFocusGeometryShrinksDocnote(t *testing.T) {
	m := geometry2162(t, 80)
	// Tab-route entry into MAIN.
	m.pager.enterFocusGroup(focusGroup{kind: "main"})
	if m.pager.tocOpen() {
		t.Error("navbar still open after MAIN focus at width 80")
	}
	if m.pager.notes.sidebar.open {
		t.Fatal("overlapping docnote still open, want closed")
	}
	if m.pager.notes.sidebar.width != 42 {
		t.Errorf("remembered width overwritten: %d",
			m.pager.notes.sidebar.width)
	}
	// Reopening/focusing the docnote restores its width.
	m.pager.focusDocnoteTitle()
	if got := m.pager.notesPanelWidth(); got != 42 {
		t.Errorf("restored docnote width = %d, want 42", got)
	}
}

func TestV2162MainFocusGeometryClosesDocnote(t *testing.T) {
	m := geometry2162(t, 60)
	m.pager.focusBody()
	if m.pager.tocOpen() {
		t.Error("navbar still open after MAIN focus at width 60")
	}
	if m.pager.notes.sidebar.open {
		t.Error("docnote still open below minimum width")
	}
	if m.pager.notes.sidebar.width != 42 ||
		!m.pager.notes.rememberedOpen {
		t.Errorf("remembered docnote state lost: width %d open %v",
			m.pager.notes.sidebar.width,
			m.pager.notes.rememberedOpen)
	}
}

func TestV2162MainFocusGeometryFits(t *testing.T) {
	m := geometry2162(t, 200)
	m.pager.focusBody()
	if !m.pager.tocOpen() || !m.pager.notes.sidebar.open {
		t.Error("panels closed although everything fits")
	}
	if got := m.pager.notesPanelWidth(); got != 42 {
		t.Errorf("docnote width = %d, want 42", got)
	}
}

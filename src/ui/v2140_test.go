package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.14.0 (B37): Bookmarks + accordion EXPLORE navigation.

func TestBookmarkStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bookmarks.md")
	seed := "- [Root](</tmp/root.md>)\n\n# Study\n\n" +
		"- [Republic](<https://example.com/republic?x=1#book-1>)\n" +
		"a hand-written note line\n\n## Rust\n\n- [Book](</tmp/rust book.md>)\n\n" +
		"# Empty\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{BookmarksFile: path}
	s := loadBookmarkStore(cfg)
	if !s.isBookmarked("https://example.com/republic?x=1#book-1") {
		t.Error("web bookmark with query+fragment not found")
	}
	if s.isBookmarked("https://example.com/republic?x=1#book-2") {
		t.Error("fragment-insensitive match; anchor must be kept")
	}
	folders := s.folderPaths()
	for _, want := range []string{"", "Study", "Study › Rust", "Empty"} {
		found := false
		for _, f := range folders {
			if f == want {
				found = true
			}
		}
		if !found {
			t.Errorf("folderPaths missing %q: %v", want, folders)
		}
	}
	// Same document in another folder allowed; twice in one
	// folder edits instead of duplicating.
	rust, err := s.ensureFolderPath("Study › Rust")
	if err != nil {
		t.Fatal(err)
	}
	s.addOrEdit(rust, "Republic again",
		"https://example.com/republic?x=1#book-1")
	s.addOrEdit(s.folderByPath("Study"), "Republic renamed",
		"https://example.com/republic?x=1#book-1")
	count := len(s.searchBookmarks("republic"))
	if count != 2 {
		t.Errorf("republic bookmarks = %d, want 2 (one per folder)", count)
	}
	// Sibling folder names unique case-insensitively.
	if !siblingFolderExists(s.root, "study", nil) {
		t.Error("sibling folder check missed case-insensitive duplicate")
	}
	// Save preserves the unrecognised line verbatim.
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "a hand-written note line") {
		t.Errorf("raw line lost:\n%s", data)
	}
	if !strings.Contains(string(data), "- [Republic renamed](<https://example.com/republic?x=1#book-1>)") {
		t.Errorf("edited bookmark not saved:\n%s", data)
	}
	// Broken: missing local file; web never probed.
	if bookmarkBroken(cfg, "/tmp/definitely-missing-zogg.md") == "" {
		t.Error("missing file not broken")
	}
	if bookmarkBroken(cfg, "https://example.com/") != "" {
		t.Error("web bookmark marked broken")
	}
	// Move + reorder + delete count.
	study := s.folderByPath("Study")
	if study == nil || len(study.children) == 0 {
		t.Fatal("Study folder empty")
	}
	var bm *bmItem
	for _, c := range study.children {
		if c.kind == bmBookmark {
			bm = c
		}
	}
	if err := s.moveBMItem(bm, s.folderByPath("Empty")); err != nil {
		t.Fatal(err)
	}
	if got := s.findBookmark(bm.dest, s.folderByPath("Empty")); got == nil {
		t.Error("moved bookmark not in Empty")
	}
	if n := s.folderByPath("Empty").countBookmarks(); n != 1 {
		t.Errorf("Empty count = %d, want 1", n)
	}
	removeBMItem(s.folderByPath("Empty"))
	if s.folderByPath("Empty") != nil {
		t.Error("folder not deleted with contents")
	}
}

func bookmarksPager(t *testing.T) (pagerModel, string) {
	t.Helper()
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	path := filepath.Join(t.TempDir(), "bookmarks.md")
	m.common.cfg.BookmarksFile = path
	m.explore.bookmarks = nil
	m.ensureBookmarks()
	return m, path
}

func TestAccordionPaintAndKeys(t *testing.T) {
	m, path := bookmarksPager(t)
	seed := "- [Root Doc](</tmp/root.md>)\n\n# Study\n\n" +
		"- [Republic](<https://example.com/republic>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	// B opens EXPLORE at BOOKMARKS.
	m, _ = m.update(key('B'))
	if m.navTab != navTabExplore || m.explore.section != sectionBookmarks {
		t.Fatalf("B: tab=%v section=%q", m.navTab, m.explore.section)
	}
	view := plainOf(m.View())
	for _, want := range []string{"│⏷ BOOKMARKS", "│⏷ Study", "│  · Republic ↗",
		"│· Root Doc", "│⏵ FILES", "│⏵ HISTORY"} {
		if !strings.Contains(view, want) {
			t.Errorf("accordion missing %q:\n%s", want, view)
		}
	}
	// No top line over BOOKMARKS: the junction row sits
	// directly above its title.
	lines := strings.Split(view, "\n")
	for i, ln := range lines {
		if strings.Contains(ln, "⏷ BOOKMARKS") {
			if strings.Contains(lines[i-1], "├") {
				t.Errorf("rule above BOOKMARKS: %q", lines[i-1])
			}
		}
	}
	// j/k walk crosses headers; Enter on FILES header
	// expands it and collapses BOOKMARKS.
	for m.exploreSelected() == nil ||
		m.exploreSelected().section != sectionFiles ||
		m.exploreSelected().kind != exploreSection {
		m, _ = m.update(key('j'))
		if m.tocSel >= len(m.explore.rows)-1 {
			t.Fatal("walk never reached FILES header")
		}
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.explore.section != sectionFiles {
		t.Errorf("Enter on FILES header: section=%q", m.explore.section)
	}
	if !strings.Contains(plainOf(m.View()), "⏵ BOOKMARKS") {
		t.Error("BOOKMARKS did not collapse")
	}
	// e reopens at last-used section; h at HISTORY.
	m, _ = m.update(key('e'))
	m, _ = m.update(key('e'))
	if m.explore.section != sectionFiles {
		t.Errorf("e last-used: section=%q", m.explore.section)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	m, _ = m.update(key('h'))
	if m.explore.section != sectionHistory {
		t.Errorf("h: section=%q", m.explore.section)
	}
	// ? is help in EXPLORE.
	m, _ = m.update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if m.help == nil {
		t.Error("? in EXPLORE did not open help")
	}
}

func TestCtrlBDialogAddEditRemove(t *testing.T) {
	m, path := bookmarksPager(t)
	m.navFocus = navFocusBody
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	if m.bookmarkDlg == nil {
		t.Fatal("Ctrl+B did not open the bookmark dialog")
	}
	if m.bookmarkDlg.title.Value() == "" {
		t.Error("title not prefilled")
	}
	// Type a folder path inline, then Save with Enter from
	// the buttons.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	for _, r := range "Study" {
		m, _ = m.update(key(r))
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.bookmarkDlg != nil {
		t.Fatalf("dialog still open: %+v", m.bookmarkDlg.err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "# Study") ||
		!strings.Contains(string(data), m.renderedPath) {
		t.Errorf("bookmark not saved:\n%s", data)
	}
	if !m.currentBookmarked() {
		t.Error("current document not bookmarked after save")
	}
	// v2.15.1: the star stands left of the breadcrumb
	// bar, not in the status bar.
	viewLines := strings.Split(plainOf(m.View()), "\n")
	if len(viewLines) == 0 || !strings.Contains(viewLines[0], "★") {
		t.Errorf("breadcrumb-row star missing: %q", viewLines[0])
	}
	if strings.Contains(viewLines[len(viewLines)-1], "★") {
		t.Error("status-bar star still present")
	}
	// Ctrl+B again edits; Remove deletes.
	m.navFocus = navFocusBody
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	if m.bookmarkDlg == nil || m.bookmarkDlg.existing == nil {
		t.Fatal("Ctrl+B on bookmarked doc did not open edit dialog")
	}
	// Tab to buttons, Right to REMOVE, Enter: R24
	// confirmation first, CANCEL the default — a stray
	// Enter there removes nothing.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.bookmarkDlg == nil || !m.bookmarkDlg.confirmRemove {
		t.Fatal("REMOVE did not ask for confirmation")
	}
	if m.bookmarkDlg.removeButton != 1 {
		t.Errorf("confirmation default = %d, want CANCEL (1)",
			m.bookmarkDlg.removeButton)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.currentBookmarked() || m.bookmarkDlg == nil {
		t.Error("Enter on CANCEL default removed the bookmark or closed")
	}
	// REMOVE again, Left to REMOVE in the confirmation,
	// Enter: removed.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.bookmarkDlg == nil || !m.bookmarkDlg.confirmRemove {
		t.Fatal("second REMOVE did not confirm")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.currentBookmarked() {
		t.Error("bookmark not removed")
	}
	if strings.Contains(plainOf(m.View()), "★") {
		t.Error("star still shown after remove")
	}
}

func TestBookmarkFindAndManagement(t *testing.T) {
	m, path := bookmarksPager(t)
	seed := "# Study\n\n- [Republic](<https://example.com/republic>)\n" +
		"- [Meditations](<https://example.com/meditations>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	m, _ = m.update(key('B'))
	// / find across folders, breadcrumb result, Esc restores.
	m, _ = m.update(key('/'))
	for _, r := range "republic" {
		m, _ = m.update(key(r))
	}
	if m.explore.find == nil || len(m.explore.find.results) != 1 {
		t.Fatalf("find results = %+v", m.explore.find)
	}
	if !strings.Contains(plainOf(m.View()), "Study › Republic") {
		t.Error("breadcrumb result missing")
	}
	m, _ = m.update(kEsc)
	if m.explore.find != nil {
		t.Error("Esc did not clear find")
	}
	// n new folder at root selection (BOOKMARKS header).
	m.tocSel = 0
	m, _ = m.update(key('n'))
	if m.bookmarkDlg == nil || m.bookmarkDlg.mode != bmDlgNewFolder {
		t.Fatal("n did not open new-folder dialog")
	}
	for _, r := range "Later" {
		m, _ = m.update(key(r))
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "# Later") {
		t.Errorf("new folder not saved:\n%s", data)
	}
	// s cycles sort and remembers.
	m, _ = m.update(key('s'))
	if m.explore.sortBookmarks != "title" {
		t.Errorf("sort = %q, want title", m.explore.sortBookmarks)
	}
	// R9: Alt+←/→ pan is removed — inert in EXPLORE.
	m.explore.pan = 0
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt})
	if m.explore.pan != 0 {
		t.Errorf("Alt+arrows panned EXPLORE: pan=%d", m.explore.pan)
	}
	// R26: Shift+wheel over the panel pans it spatially.
	m, _ = m.update(tea.MouseWheelMsg{X: 5, Y: 10,
		Button: tea.MouseWheelDown, Mod: tea.ModShift})
	if m.explore.pan == 0 {
		t.Error("Shift+wheel did not pan EXPLORE")
	}
}

func TestAnonymousHidesBookmarks(t *testing.T) {
	m, _ := bookmarksPager(t)
	m.common.cfg.ShellMode = true
	m.common.cfg.ShellAnonymous = true
	m.explore.bookmarks = nil
	for _, sec := range m.visibleSections() {
		if sec == sectionBookmarks || sec == sectionNotes {
			t.Errorf("anonymous section %q visible", sec)
		}
	}
	m.navFocus = navFocusBody
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	if m.bookmarkDlg != nil {
		t.Error("anonymous Ctrl+B opened dialog")
	}
	if m.currentBookmarked() {
		t.Error("anonymous currentBookmarked true")
	}
	m, _ = m.update(key('B'))
	if m.explore.section == sectionBookmarks {
		t.Error("anonymous B opened BOOKMARKS")
	}
}

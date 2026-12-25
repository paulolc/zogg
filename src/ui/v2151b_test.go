package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.15.1 part B (quirks, approved Dec 21,
// 2026): breadcrumb star, single-click EXPLORE, text
// gutter, Left-to-TOC, editor Left, source-default
// copy, logical source lines.

func starCol(line string) int {
	return strings.Index(line, "★")
}

func TestBookmarkStarBreadcrumb2151(t *testing.T) {
	m, path := bookmarksPager(t)
	m.common.cfg.Breadcrumb = true
	m.applyBreadcrumbSize()
	seed := "- [Title](<" + m.renderedPath + ">)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	lines := strings.Split(plainOf(m.View()), "\n")
	if got := starCol(lines[0]); got != m.margin {
		t.Errorf("star column = %d, want gutter at margin %d: %q",
			got, m.margin, lines[0])
	}
	if strings.Contains(lines[len(lines)-1], "★") {
		t.Error("star in status bar")
	}
	// Anchor identity: the base bookmark does not star
	// an anchor stop, and vice versa.
	m.hist = []histEntry{{path: m.renderedPath, anchor: true,
		anchorSlug: "alpha"}}
	m.histIdx = 0
	if strings.Contains(plainOf(m.View()), "★") {
		t.Error("base bookmark starred an anchor stop")
	}
	seed = "- [Alpha](<" + m.renderedPath + "#alpha>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	if !strings.Contains(plainOf(m.View()), "★") {
		t.Error("anchor bookmark did not star its anchor stop")
	}
	m.hist = []histEntry{{path: m.renderedPath}}
	if strings.Contains(plainOf(m.View()), "★") {
		t.Error("anchor bookmark starred the base document")
	}
	// Unbookmarked: no star anywhere.
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	if strings.Contains(plainOf(m.View()), "★") {
		t.Error("star without a bookmark")
	}
}

func TestBookmarkStarHeadingless2151(t *testing.T) {
	m := renderTocPager(t, "Just prose, no headings.\n", 200, 30)
	path := m.common.cwd + "/bookmarks.md"
	m.common.cfg.BookmarksFile = path
	seed := "- [Doc](<" + m.renderedPath + ">)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	view := plainOf(m.View())
	if !strings.Contains(view, "★") {
		t.Errorf("headingless bookmarked doc has no star:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	if strings.Contains(lines[len(lines)-1], "★") {
		t.Error("star fell back to the status bar")
	}
	// Source view carries no star.
	m.enterSourceView()
	if strings.Contains(plainOf(m.View()), "★") {
		t.Error("star in source view")
	}
}

// clickExploreRow single-clicks the first explore row
// matching pred, through the press/release path.
func clickExploreRow(t *testing.T, m pagerModel,
	pred func(*exploreNode) bool) (pagerModel, tea.Cmd) {
	t.Helper()
	for i, row := range m.explore.rows {
		if pred(row) {
			screenRow := -1
			for j, lr := range m.exploreLayout() {
				if lr.row == i {
					screenRow = j + 3
				}
			}
			if screenRow < 0 {
				t.Fatalf("row %d not in layout", i)
			}
			m.tocPress = tocPressEntry
			m.tocPressRow = screenRow
			cmd, ok := m.tocReleaseAt(5, screenRow)
			if !ok {
				t.Fatal("click not consumed")
			}
			return m, cmd
		}
	}
	t.Fatal("no explore row matched")
	return m, nil
}

func TestExploreSingleClick2151(t *testing.T) {
	m, path := bookmarksPager(t)
	seed := "# Study\n\n- [Republic](<https://example.com/republic>)\n" +
		"\n# Other\n\n- [Meditations](<https://example.com/meditations>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	m, _ = m.update(key('B'))
	// Clicking a folder toggles it in one click.
	m, _ = clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreBookmarkFolder && n.label == "Study"
	})
	if strings.Contains(plainOf(m.View()), "Republic") {
		t.Error("folder click did not collapse Study")
	}
	m, _ = clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreBookmarkFolder && n.label == "Study"
	})
	if !strings.Contains(plainOf(m.View()), "Republic") {
		t.Error("second folder click did not expand Study")
	}
	// Clicking a section header expands that section.
	m, _ = clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreSection && n.section == sectionFiles
	})
	if m.explore.section != sectionFiles {
		t.Errorf("header click: section = %q, want files", m.explore.section)
	}
	// Clicking a leaf loads it and focuses the body.
	m, _ = m.update(key('B'))
	m, cmd := clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreBookmark && n.label == "Republic"
	})
	if cmd == nil {
		t.Fatal("leaf click produced no load command")
	}
	if m.navFocus != navFocusBody {
		t.Error("leaf click did not focus body")
	}
}

func TestExploreSingleClickFindAndKeyboard2151(t *testing.T) {
	m, path := bookmarksPager(t)
	seed := "# Study\n\n- [Republic](<https://example.com/republic>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	m, _ = m.update(key('B'))
	// Keyboard walk selects only.
	before := m.renderedPath
	selBefore := m.tocSel
	m, _ = m.update(key('j'))
	if m.tocSel == selBefore || m.renderedPath != before ||
		m.navFocus != navFocusExplore {
		t.Error("j did more than select")
	}
	// Find results: one click loads the leaf.
	m, _ = m.update(key('/'))
	for _, r := range "republic" {
		m, _ = m.update(key(r))
	}
	m, cmd := clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreBookmark
	})
	if cmd == nil || m.navFocus != navFocusBody {
		t.Error("find-result click did not load+focus body")
	}
	if m.explore.find != nil {
		t.Error("find still active after leaf click")
	}
}

func TestBookmarkDialogFieldClick2151(t *testing.T) {
	m, path := bookmarksPager(t)
	seed := "# Study\n\n- [A](<https://example.com/a>)\n" +
		"\n# Other\n\n- [B](<https://example.com/b>)\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	m.explore.bookmarks = nil
	m.navFocus = navFocusBody
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	if m.bookmarkDlg == nil {
		t.Fatal("dialog did not open")
	}
	m.bookmarkDlg.second.SetValue("Study")
	box := m.bookmarkModal()
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	// R19: click the folder pill focuses it and places
	// the cursor; it never cycles the value.
	m.bookmarkDialogClick(boxX+5, boxY+8)
	if m.bookmarkDlg.focus != 1 {
		t.Errorf("folder click focus = %d, want 1", m.bookmarkDlg.focus)
	}
	if got := m.bookmarkDlg.second.Value(); got != "Study" {
		t.Errorf("folder click changed the value: %q", got)
	}
	if pos := m.bookmarkDlg.second.Position(); pos != 1 {
		t.Errorf("folder click cursor = %d, want 1 (placed by click)", pos)
	}
	// Click the title pill: focus only.
	titleBefore := m.bookmarkDlg.title.Value()
	m.bookmarkDialogClick(boxX+5, boxY+4)
	if m.bookmarkDlg.focus != 0 ||
		m.bookmarkDlg.title.Value() != titleBefore {
		t.Error("title click did not focus cleanly")
	}
}

func TestTextGutter2151(t *testing.T) {
	body := "Preamble paragraph.\n\n# Title\n\nBody text.\n\n## Alpha\n\nAlpha body.\n" +
		strings.Repeat("\nFiller paragraph.\n", 30)
	m := renderCrumbPager(t, body, 100, 30)
	if m.margin != 10 {
		t.Fatalf("margin = %d, want 10", m.margin)
	}
	plain := strings.Split(buildPlainMap(m.cleanContent).plain, "\n")
	for _, tc := range []struct {
		needle string
		col    int
	}{
		{"Preamble paragraph.", 14}, // margin+gutter+docMargin
		{"TITLE", 15},               // + H1 style skew
		{"Body text.", 15},          // + H1 body indent
	} {
		i := findLine(plain, tc.needle)
		if i < 0 {
			t.Fatalf("%q not rendered", tc.needle)
		}
		if got := leadingSpacesOf(plain[i]); got != tc.col {
			t.Errorf("%q at column %d, want %d", tc.needle, got, tc.col)
		}
	}
	// Breadcrumb chain aligns with the text column.
	m.viewport.SetYOffset(m.toc[1].line + 2)
	bar := plainOf(strings.Split(m.View(), "\n")[0])
	// Chain shifts right past both fixed buttons
	// (v2.16.5): at least cell 24.
	want := max(m.textColumnLeft()+m.toc[1].indent, 24)
	if got := strings.Index(bar, "Alpha"); got != want {
		t.Errorf("breadcrumb chain at %d, want %d: %q", got, want, bar)
	}
	// Collapsed fold indicator sits in the gutter,
	// right of the corner frame column (margin-1).
	m2 := renderCrumbPager(t, body, 100, 30)
	m2.navFocus = navFocusBody
	m2, _ = m2.update(key('C'))
	plain2 := strings.Split(buildPlainMap(m2.cleanContent).plain, "\n")
	found := false
	for _, ln := range plain2 {
		if i := strings.Index(ln, "+"); i >= 0 {
			found = true
			if i < m2.margin {
				t.Errorf("fold + at column %d, under frame (margin %d)",
					i, m2.margin)
			}
		}
	}
	if !found {
		t.Error("no collapsed fold indicator at rest")
	}
	// Narrow terminal keeps the gutter, column shrinks.
	m3 := renderCrumbPager(t, body, 80, 30)
	if m3.margin != 0 {
		t.Fatalf("narrow margin = %d, want 0", m3.margin)
	}
	plain3 := strings.Split(buildPlainMap(m3.cleanContent).plain, "\n")
	i := findLine(plain3, "Preamble paragraph.")
	if got := leadingSpacesOf(plain3[i]); got != 4 {
		t.Errorf("narrow preamble at %d, want 4 (gutter+docMargin)", got)
	}
	// Source view unchanged: lines start at column 0.
	m3.enterSourceView()
	if !strings.HasPrefix(m3.sourceContent, "Preamble paragraph.") {
		t.Errorf("source view indented: %q", m3.sourceContent[:40])
	}
}

func TestLeftToTOC2151(t *testing.T) {
	body := "# Title\n\nIntro [first](a.md) link.\n\n## Alpha\n\nAlpha body.\n"
	m := renderTocPager(t, body, 200, 40)
	m.hist = []histEntry{{path: "/tmp/a.md", title: "First"},
		{path: m.renderedPath, title: "Title"}}
	m.histIdx = 1
	// Arrive from EXPLORE, Left before walking: back to
	// the EXPLORE section came from.
	m, _ = m.update(key('B'))
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.navFocus != navFocusBody {
		t.Fatal("Right did not leave EXPLORE for body")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore ||
		m.explore.section != sectionBookmarks {
		t.Fatalf("immediate Left: tab=%v focus=%v section=%q, want EXPLORE/bookmarks",
			m.navTab, m.navFocus, m.explore.section)
	}
	// Arrive again, walk one step (commits), Left: TOC.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.selIdx = -1
	m.hoff = 0
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.navTab != navTabContents || m.navFocus != navFocusContents {
		t.Errorf("committed Left: tab=%v focus=%v, want TOC",
			m.navTab, m.navFocus)
	}
	// Committed body with the panel closed: Left opens
	// the panel on the TOC, whatever tab showed before.
	m.navTab = navTabExplore
	m.explore.section = sectionHistory
	m.tocOverride = tocOvrClosed
	m.navFocus = navFocusBody
	m.selIdx = -1
	m.hoff = 0
	m.commitBodyWalk()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.navTab != navTabContents || !m.tocOpen() ||
		m.navFocus != navFocusContents {
		t.Errorf("closed-panel Left: tab=%v open=%v focus=%v, want TOC open",
			m.navTab, m.tocOpen(), m.navFocus)
	}
}

func TestLeftExploreLeafArrival2151(t *testing.T) {
	body := "# Title\n\nIntro text.\n\n## Alpha\n\nAlpha body.\n"
	m := renderTocPager(t, body, 200, 40)
	m.hist = []histEntry{{path: m.renderedPath, title: "Title"},
		{path: m.renderedPath, title: "Title again"}}
	m.histIdx = 1
	m, _ = m.update(key('h'))
	if m.explore.section != sectionHistory {
		t.Fatalf("section = %q, want history", m.explore.section)
	}
	// Enter on a history leaf arrives in the body
	// uncommitted; immediate Left returns to HISTORY.
	m, _ = clickExploreRow(t, m, func(n *exploreNode) bool {
		return n.kind == exploreHistory
	})
	if m.navFocus != navFocusBody {
		t.Fatal("history leaf click did not focus body")
	}
	m.selIdx = -1
	m.hoff = 0
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.navTab != navTabExplore || m.explore.section != sectionHistory {
		t.Errorf("Left after leaf arrival: tab=%v section=%q, want EXPLORE/history",
			m.navTab, m.explore.section)
	}
}

func TestCopySourceDefault2151(t *testing.T) {
	m := renderCrumbPager(t, "# T\n\nSome **bold** text.\n", 100, 24)
	// c copies the document source contents.
	m.navFocus = navFocusBody
	m, cmd := m.update(key('c'))
	if cmd == nil || m.statusMessage != "Copied contents" {
		t.Errorf("c: cmd=%v status=%q", cmd, m.statusMessage)
	}
	if src := m.documentSource(); !strings.Contains(src, "**bold**") {
		t.Errorf("document source = %q", src)
	}
	// Help states the swapped forms.
	m.openHelp()
	help := strings.Join(m.helpBox(), "\n")
	for _, want := range []string{"copy selection source / rendered"} {
		if !strings.Contains(help, want) {
			t.Errorf("help missing %q", want)
		}
	}
	// Help is a transient overlay claiming keys (R4):
	// Esc closes it before c can act again.
	m, _ = m.update(kEsc)
	if m.help != nil {
		t.Fatal("Esc did not close help")
	}
	// c works in source view too.
	m.enterSourceView()
	m, cmd = m.update(key('c'))
	if cmd == nil || m.statusMessage != "Copied contents" {
		t.Errorf("source c: cmd=%v status=%q", cmd, m.statusMessage)
	}
}

func TestSourceLogicalAuthored2151(t *testing.T) {
	// Authored hard wraps, alignment and trailing
	// spaces show exactly, unwrapped.
	body := "# T\n\nA hard-wrapped\nparagraph line.  \n\n" +
		"| A   | B   |\n| --- | --- |\n| 1   | 2   |\n\n" +
		strings.Repeat("longword ", 30) + "end\n"
	m := renderCrumbPager(t, body, 100, 30)
	m.enterSourceView()
	if m.sourceContent != strings.TrimSuffix(body, "\n")+"\n" &&
		m.sourceContent != body {
		// documentSource reads the file; compare lines.
		if strings.Join(m.sourceViewLines, "\n") != body &&
			strings.Join(m.sourceViewLines, "\n")+"\n" != body {
			t.Errorf("source lines altered:\n%q", m.sourceViewLines)
		}
	}
	// Selection copy keeps trailing spaces (hard break)
	// and inserts no wrap breaks.
	m.tsel = textSel{active: true,
		anchor: textPoint{line: 3, col: 0},
		end:    textPoint{line: 4, col: 5}}
	if got, want := m.selectedSourceText(),
		"paragraph line.  \n"; got != want {
		t.Errorf("copy = %q, want %q", got, want)
	}
}

func TestNormalizeConvertedMarkdown2151(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"wrapped paragraph",
			"First line of a\nwrapped paragraph\ncontinues here.\n\nNext.\n",
			"First line of a wrapped paragraph continues here.\n\nNext.\n"},
		{"padded table",
			"| Name   | Longer heading |\n| :----- | -------------: |\n| a      | b              |\n",
			"| Name | Longer heading |\n|:---|---:|\n| a | b |\n"},
		{"list continuation",
			"- first item\n  wrapped onto\n  another line\n- second\n",
			"- first item wrapped onto another line\n- second\n"},
		{"blockquote",
			"> quoted text\n> wrapped here\n>\n> second para\n",
			"> quoted text wrapped here\n>\n> second para\n"},
		{"hard break kept",
			"line one  \nline two\n",
			"line one  \nline two\n"},
		{"fenced code verbatim",
			"```\n  aligned   code\n    more\n```\n\nText\nwrapped.\n",
			"```\n  aligned   code\n    more\n```\n\nText wrapped.\n"},
		{"front matter verbatim",
			"---\ntitle: \"A  B\"\nsource: \"https://example.com\"\n---\n\nBody\nwrapped.\n",
			"---\ntitle: \"A  B\"\nsource: \"https://example.com\"\n---\n\nBody wrapped.\n"},
		{"blank collapse",
			"One.\n\n\n\nTwo.\n",
			"One.\n\nTwo.\n"},
		{"heading and anchor marker",
			"# Title\n\n<!--zogg-anchor:sec-->\n\n## Sec\n\nText\nwrapped.\n",
			"# Title\n\n<!--zogg-anchor:sec-->\n\n## Sec\n\nText wrapped.\n"},
		{"escaped pipe in table",
			"| A | B |\n|---|---|\n| x \\| y | z |\n",
			"| A | B |\n|---|---|\n| x \\| y | z |\n"},
	} {
		if got := normalizeConvertedMarkdown(tc.in); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

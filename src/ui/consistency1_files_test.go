package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Consistency I, second queue (Paulo, Dec 25, 2026):
// FILES directories faint, full path in Page Info,
// medium triangles ▶/▼, ~ for home, middle-truncated
// root path line, and the ".." re-root line.

func TestConsistency1DisplayPathHome(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "paulo")
	cases := []struct{ in, want string }{
		{home, "~"},
		{filepath.Join(home, "dev", "docs"), "~/dev/docs"},
		{filepath.Join(home, "dev"), "~/dev"},
		{"/home/paulo2/dev", "/home/paulo2/dev"},
		{"/etc/zogg", "/etc/zogg"},
		{"relative/path", "relative/path"},
		{"", ""},
	}
	for _, c := range cases {
		if got := displayPathHome(c.in, home); got != c.want {
			t.Errorf("displayPathHome(%q) = %q, want %q",
				c.in, got, c.want)
		}
	}
	t.Setenv("HOME", home)
	if got := displayDirPath(filepath.Join(home, "dev", "docs")); got != "~/dev/docs/" {
		t.Errorf("displayDirPath = %q, want ~/dev/docs/", got)
	}
	if got := displayDirPath(string(filepath.Separator)); got != "/" {
		t.Errorf("displayDirPath(root) = %q, want /", got)
	}
}

func TestConsistency1MiddleTruncatePath(t *testing.T) {
	path := "~/dev/00_GDRIVE_O/dev/tfig/docs/"
	if got := middleTruncatePath(path, 60); got != path {
		t.Errorf("fits: %q, want unchanged", got)
	}
	got := middleTruncatePath(path, 30)
	if uiCellWidth(got) > 30 || !strings.Contains(got, "…") ||
		!strings.HasPrefix(got, "~/dev/") ||
		!strings.HasSuffix(got, "docs/") {
		t.Errorf("middle truncation = %q (ui width %d)",
			got, uiCellWidth(got))
	}
	// Narrow: last segment in full, head shrinks first.
	if got := middleTruncatePath(path, 10); got != "~/d…docs/" {
		t.Errorf("w=10: %q, want ~/d…docs/", got)
	}
	if got := middleTruncatePath(path, 7); got != "…docs/" {
		t.Errorf("w=7: %q, want …docs/", got)
	}
	if got := middleTruncatePath(path, 5); got != "docs/" {
		t.Errorf("w=5: %q, want docs/", got)
	}
	if got := middleTruncatePath(path, 2); got != "s/" {
		t.Errorf("w=2: %q, want s/", got)
	}
}

func TestConsistency1FaintDirectories(t *testing.T) {
	m := renderTocPager(t, "# T\n\nText.\n", 200, 40)
	m.navTab = navTabExplore
	m.navFocus = navFocusBody
	m.tocSel, m.tocHover = -1, -1
	m.explore.rows = []*exploreNode{
		{kind: exploreDir, label: "sub", section: sectionFiles,
			provider: "files", depth: 1, expandable: true,
			expanded: true},
		{kind: exploreFile, label: "a.md", section: sectionFiles,
			provider: "files", depth: 1},
		{kind: exploreNotebook, label: "nb", section: sectionNotes,
			provider: "joplin", expandable: true},
	}
	// Directory rests faint, exact SGR; file plain.
	dir := m.exploreEntryText(0, 30)
	wantDir := gramDimOn + panelPanSlice("  ▼ sub", 0, 30) + gramDimOff
	if dir != wantDir {
		t.Errorf("directory rest = %q, want %q", dir, wantDir)
	}
	if got := m.exploreEntryText(1, 30); strings.Contains(got, "\x1b[") {
		t.Errorf("file rest styled: %q", got)
	}
	// Notebooks are not FILES directories: plain.
	if got := m.exploreEntryText(2, 30); strings.Contains(got, gramDimOn) {
		t.Errorf("notebook faint: %q", got)
	}
	// Hover bolds (no faint), walk inverse, remembered
	// underlined: faint is the resting mark only.
	m.tocHover = 0
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramBoldOn) ||
		strings.Contains(got, gramDimOn) {
		t.Errorf("directory hover = %q, want bold only", got)
	}
	m.tocHover, m.tocSel, m.navFocus = -1, 0, navFocusExplore
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramWalkOn) {
		t.Errorf("directory walk = %q, want bold inverse", got)
	}
	m.navFocus = navFocusBody
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramUnderOn) ||
		strings.Contains(got, gramDimOn) {
		t.Errorf("directory remembered = %q, want underline only", got)
	}
}

func TestConsistency1MediumTriangles(t *testing.T) {
	m := renderTocPager(t, "# T\n\nText.\n", 200, 40)
	m.navTab = navTabExplore
	m.navFocus = navFocusBody
	m.tocSel, m.tocHover = -1, -1
	m.explore.rows = []*exploreNode{
		{kind: exploreSection, label: "FILES", section: sectionFiles,
			expanded: true},
		{kind: exploreSection, label: "HISTORY", section: sectionHistory},
		{kind: exploreDir, label: "sub", section: sectionFiles,
			provider: "files", depth: 1, expandable: true},
		{kind: exploreAnnLayer, label: "[✓] layer",
			section: sectionAnnotations, expandable: true,
			expanded: true},
	}
	for i, want := range []string{"▼ FILES", "▶ HISTORY",
		"▶ sub", "[✓] ▼ layer"} {
		got := plainOf(m.exploreEntryText(i, 30))
		if !strings.Contains(got, want) {
			t.Errorf("row %d = %q, want %q", i, got, want)
		}
		if strings.ContainsAny(got, "▸▾") {
			t.Errorf("row %d keeps small triangle: %q", i, got)
		}
		// Width budgeted in UI cells (▶/▼ two cells):
		// the plain row fills exactly the panel width.
		if uiCellWidth(got) != 30 {
			t.Errorf("row %d ui width = %d, want 30 (%q)",
				i, uiCellWidth(got), got)
		}
	}
	// DOCNOTE frame title arrow, both states, budgeted.
	m.notes.title = "Title"
	m.notes.infoExpanded = false
	if got := m.docnoteFrameTitle(40); !strings.Contains(got, "▶ DOCNOTE:") ||
		strings.ContainsAny(got, "▸▾") {
		t.Errorf("collapsed docnote title = %q", got)
	}
	m.notes.infoExpanded = true
	if got := m.docnoteFrameTitle(40); !strings.Contains(got, "▼ DOCNOTE:") {
		t.Errorf("expanded docnote title = %q", got)
	}
	if frameTitleWidth("─ ▼ DOCNOTE: x ") !=
		len([]rune("─ ▼ DOCNOTE: x "))+1 {
		t.Errorf("frameTitleWidth does not budget ▼ wide")
	}
	// Pan slice budgets ▶/… wide and stays in width.
	if got := panelPanSlice("▼ abcdefghijklmnop", 0, 8); uiCellWidth(got) != 8 ||
		!strings.HasSuffix(got, "…") {
		t.Errorf("panelPanSlice = %q (ui width %d)", got, uiCellWidth(got))
	}
}

func TestConsistency1PageInfoFullPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	m := exitFixture(t, false)
	path := filepath.Join(home, "dev", "note.md")
	m.pager.currentDocument = markdown{
		localPath: path, Note: "note.md", Body: "# N\n\nWords.\n",
	}
	st := m.pagerPageInfo()
	if st.rows[1].value != "~/dev/note.md" {
		t.Errorf("personal source = %q, want ~/dev/note.md",
			st.rows[1].value)
	}
	// Copy copies the displayed value, ~ form included.
	if st.copyValue != "~/dev/note.md" {
		t.Errorf("copyValue = %q, want displayed ~/dev/note.md",
			st.copyValue)
	}

	// Shell mode stays root-relative: no full path, no ~.
	sm := exitFixture(t, true)
	root := sm.common.cfg.ShellRoot
	spath := filepath.Join(root, "sub", "note.md")
	sm.pager.currentDocument = markdown{
		localPath: spath, Note: "note.md", Body: "# N\n\nWords.\n",
	}
	sst := sm.pagerPageInfo()
	if sst.rows[1].value != filepath.Join("sub", "note.md") {
		t.Errorf("shell source = %q, want root-relative",
			sst.rows[1].value)
	}
	if strings.Contains(sst.copyValue, root) ||
		strings.HasPrefix(sst.copyValue, "~") {
		t.Errorf("shell copyValue leaks: %q", sst.copyValue)
	}
}

// filesPager builds a pager whose FILES tree is rooted
// at child (parent/child, with a subdir and a file),
// children loaded.
func filesPager(t *testing.T) (pagerModel, string, string) {
	t.Helper()
	parent := t.TempDir()
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(filepath.Join(child, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "a.md"),
		[]byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := renderTocPager(t, "# T\n\nText.\n", 200, 40)
	m.common.cwd = child
	m.currentDocument.localPath = filepath.Join(child, "a.md")
	m.navTab = navTabExplore
	m.navFocus = navFocusExplore
	m.explore.section = sectionFiles
	m.explore.lastSection = sectionFiles
	cmd := m.ensureExplorer()
	if cmd != nil {
		if msg, ok := cmd().(exploreChildrenMsg); ok {
			m.onExploreChildren(msg)
		}
	}
	m.rebuildExploreRows()
	return m, parent, child
}

func exploreRowOf(m pagerModel, pred func(*exploreNode) bool) int {
	for i, row := range m.explore.rows {
		if pred(row) {
			return i
		}
	}
	return -1
}

func TestConsistency1ParentRowAndRerootEnter(t *testing.T) {
	m, parent, child := filesPager(t)
	pi := exploreRowOf(m, func(n *exploreNode) bool {
		return n.kind == exploreParent
	})
	if pi < 0 {
		t.Fatal("no .. row")
	}
	root := m.mainFilesRoot()
	if root == nil || root.path != child {
		t.Fatalf("main root = %+v, want %s", root, child)
	}
	if pi+1 >= len(m.explore.rows) || m.explore.rows[pi+1] != root {
		t.Fatal(".. row not directly above the root path line")
	}
	if got := plainOf(m.exploreEntryText(pi, 40)); !strings.HasPrefix(got, "..") {
		t.Errorf(".. row = %q", got)
	}
	rootText := plainOf(m.exploreEntryText(pi+1, 200))
	if !strings.Contains(rootText, "▼ "+displayDirPath(child)) ||
		strings.Contains(rootText, "Files") {
		t.Errorf("root path line = %q", rootText)
	}
	// Find scope from .. is the current root.
	m.tocSel = pi
	if scope := m.filesFindScope(); scope != child {
		t.Errorf("find scope from .. = %q, want %q", scope, child)
	}
	// Enter re-roots at the parent; selection lands on
	// the previous directory once children load.
	cmd := m.loadExploreSelection()
	if root.path != parent || !root.expanded {
		t.Fatalf("after ..: root path %q expanded %v",
			root.path, root.expanded)
	}
	if cmd != nil {
		if msg, ok := cmd().(exploreChildrenMsg); ok {
			m.onExploreChildren(msg)
		}
	}
	sel := m.exploreSelected()
	if sel == nil || sel.path != child || sel.kind != exploreDir {
		t.Fatalf("selection after re-root = %+v, want child dir", sel)
	}
	// The new .. points one level further up.
	pi = exploreRowOf(m, func(n *exploreNode) bool {
		return n.kind == exploreParent
	})
	if pi < 0 || m.explore.rows[pi].path != filepath.Dir(parent) {
		t.Errorf("new .. row = %+v", m.explore.rows[pi])
	}
}

func TestConsistency1ParentRowClick(t *testing.T) {
	m, parent, child := filesPager(t)
	m.tocOverride = tocOvrOpen
	m.syncTocPanel()
	m.rebuildExploreRows()
	pi := exploreRowOf(m, func(n *exploreNode) bool {
		return n.kind == exploreParent
	})
	if pi < 0 {
		t.Fatal("no .. row")
	}
	// Screen row through the accordion layout mapping.
	y := -1
	for i, lr := range m.exploreLayout() {
		if lr.kind == "content" && lr.row == pi {
			y = i + 3
		}
	}
	if y < 0 {
		t.Fatal(".. row not in layout")
	}
	// Hover lands on it; press+release re-roots.
	m.tocHoverAt(2, y)
	if m.tocHover != pi {
		t.Errorf("hover = %d, want .. row %d", m.tocHover, pi)
	}
	if !m.tocPressAt(2, y) {
		t.Fatal("press on .. not claimed")
	}
	cmd, claimed := m.tocReleaseAt(2, y)
	if !claimed {
		t.Fatal("release on .. not claimed")
	}
	if cmd != nil {
		if msg, ok := cmd().(exploreChildrenMsg); ok {
			m.onExploreChildren(msg)
		}
	}
	if m.mainFilesRoot().path != parent {
		t.Errorf("click re-root: root = %q, want %q",
			m.mainFilesRoot().path, parent)
	}
	if sel := m.exploreSelected(); sel == nil || sel.path != child {
		t.Errorf("selection after click = %+v, want child", sel)
	}
}

func TestConsistency1ParentRowAtRoots(t *testing.T) {
	m, _, _ := filesPager(t)
	// Filesystem root: empty, inert, reserved.
	root := &exploreNode{provider: "files", kind: exploreRoot,
		path: string(filepath.Separator), rootPath: string(filepath.Separator),
		mainRoot: true}
	n := m.filesParentNode(root)
	if n.label != "" || n.path != "" {
		t.Errorf("root .. = label %q path %q, want empty", n.label, n.path)
	}
	m.explore.rows = []*exploreNode{n}
	if m.exploreWalkable(0) {
		t.Error("empty .. row walkable")
	}
	if got := plainOf(m.exploreEntryText(0, 20)); strings.TrimSpace(got) != "" {
		t.Errorf("empty .. renders %q", got)
	}
	// Shell root: inert; below it, active within the root.
	shellRoot := t.TempDir()
	m.common.cfg.ShellMode = true
	m.common.cfg.ShellRoot = shellRoot
	root.path, root.rootPath = shellRoot, shellRoot
	if n := m.filesParentNode(root); n.path != "" {
		t.Errorf("shell root .. path = %q, want inert", n.path)
	}
	below := filepath.Join(shellRoot, "sub")
	root.path, root.rootPath = below, below
	if n := m.filesParentNode(root); n.path != shellRoot {
		t.Errorf("below shell root .. = %q, want %q", n.path, shellRoot)
	}
}

func TestConsistency1ExtraRootsKeepNames(t *testing.T) {
	m, _, child := filesPager(t)
	extra := t.TempDir()
	m.explore.roots = append(m.explore.roots, &exploreNode{
		id: "files:" + extra, provider: "files",
		section: sectionFiles, kind: exploreRoot,
		label: "Docs", detail: extra, path: extra,
		rootPath: extra, expandable: true,
	})
	m.rebuildExploreRows()
	parents := 0
	for _, row := range m.explore.rows {
		if row.kind == exploreParent {
			parents++
		}
	}
	if parents != 1 {
		t.Errorf(".. rows = %d, want exactly 1 (main root only)", parents)
	}
	ei := exploreRowOf(m, func(n *exploreNode) bool {
		return n.label == "Docs"
	})
	if ei < 0 {
		t.Fatal("extra root row missing")
	}
	if got := plainOf(m.exploreEntryText(ei, 80)); !strings.Contains(got, "▶ Docs") ||
		!strings.Contains(got, displayPath(extra)) {
		t.Errorf("extra root row = %q", got)
	}
	_ = child
}

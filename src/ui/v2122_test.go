package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// v2.12.2: TOC corner, no "..", walkable context +
// EXPLORE reveal, BACK/FORWARD on the breadcrumb line,
// explorer input owns the keyboard, snapshot resource
// attachment, folder/tag scan, /tmp FIFO listing.

func TestJunctionCornersAllTabsWidths(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	for _, pw := range []int{20, 26, 27, 28, 39, 50, 60} {
		for _, tab := range []navTabKind{navTabExplore, navTabContents} {
			m.navTab = tab
			junction := []rune(plainOf(m.navTabBoxRow(2, pw)))
			if len(junction) != pw {
				t.Fatalf("pw %d tab %v junction width %d", pw, tab, len(junction))
			}
			// No vertical stub below a closed tab's wall:
			// ┤ only at exactly tab width (panel border
			// continuing down) with TOC closed.
			if pw > navTabsWidth && junction[navTabsWidth-1] == '┤' {
				t.Errorf("pw %d tab %v junction has ┤ stub: %q",
					pw, tab, string(junction))
			}
			if pw > navTabsWidth && tab != navTabContents &&
				junction[navTabsWidth-1] != '┴' {
				t.Errorf("pw %d tab %v closed TOC wall = %q, want ┴",
					pw, tab, junction[navTabsWidth-1])
			}
			if pw > navTabsWidth && tab == navTabContents &&
				junction[navTabsWidth-1] != '└' {
				t.Errorf("pw %d TOC showing wall = %q, want └",
					pw, junction[navTabsWidth-1])
			}
			if pw == navTabsWidth && tab == navTabContents &&
				junction[pw-1] != '│' {
				t.Errorf("exact width TOC showing ends %q, want │", junction[pw-1])
			}
			if pw == navTabsWidth && tab != navTabContents &&
				junction[pw-1] != '┤' {
				t.Errorf("exact width TOC closed ends %q, want ┤", junction[pw-1])
			}
			// Panel right edge closes on every row.
			for row := 0; row < 3; row++ {
				cells := []rune(plainOf(m.navTabBoxRow(row, pw)))
				if len(cells) != pw {
					t.Fatalf("pw %d row %d width %d", pw, row, len(cells))
				}
			}
			if pw > navTabsWidth && junction[pw-1] != '┐' {
				t.Errorf("pw %d tab %v junction ends %q, want ┐",
					pw, tab, junction[pw-1])
			}
		}
	}
}

func TestExploreNoDotDotAndFifoListing(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.md"), []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A FIFO with no extension: sniffing it would block
	// forever (the /tmp stuck-loading defect).
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	root := &exploreNode{id: "files:" + dir, provider: "files",
		kind: exploreRoot, label: "Files", path: dir, rootPath: dir,
		expandable: true, expanded: true}
	done := make(chan struct{})
	var children []*exploreNode
	var err error
	go func() {
		children, err = listExploreDir(Config{}, root, "name", false, false)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("listing blocked (FIFO sniff?)")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range children {
		if c.label == ".." {
			t.Error(".. entry still listed")
		}
		if c.label == "pipe" {
			t.Error("FIFO listed as supported")
		}
	}
	// Subdirectory listing has no .. either: root is top.
	subNode := &exploreNode{id: "files:" + sub, provider: "files",
		kind: exploreDir, label: "sub", path: sub, rootPath: dir,
		expandable: true}
	children, err = listExploreDir(Config{}, subNode, "name", false, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range children {
		if c.label == ".." {
			t.Error(".. entry in subdirectory listing")
		}
	}
}

func TestExploreRevealCurrentDocument(t *testing.T) {
	m := renderTocPager(t, "# Title\n\nText.\n", 200, 40)
	dir := m.common.cwd
	deep := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(deep, "deep.md")
	if err := os.WriteFile(doc, []byte("# Deep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Current document is the deep file; explorer built
	// at dir (cwd), tree collapsed.
	m.renderedPath = doc
	m.currentDocument.localPath = doc
	_ = m.ensureExplorer()
	root := m.explore.roots[0]
	root.path, root.rootPath, root.id = dir, dir, "files:"+dir
	children, err := loadExploreChildren(m.common.cfg, root,
		"name", "updated", false, false)
	if err != nil {
		t.Fatal(err)
	}
	m.onExploreChildren(exploreChildrenMsg{nodeID: root.id, children: children})
	// Collapse everything below root, select root.
	for _, row := range m.explore.rows {
		if row.kind == exploreDir {
			row.expanded = false
		}
	}
	m.rebuildExploreRows()
	m.tocSel = 0
	// Reveal: async loads advance until deep.md selected.
	cmd := m.revealCurrentInExplore()
	for cmd != nil {
		msg := cmd()
		childrenMsg, ok := msg.(exploreChildrenMsg)
		if !ok {
			t.Fatalf("reveal cmd produced %T", msg)
		}
		cmd = m.onExploreChildren(childrenMsg)
	}
	sel := m.exploreSelected()
	if sel == nil || sel.path != doc {
		t.Fatalf("reveal selection = %+v, want %s", sel, doc)
	}
	if m.explore.pendingReveal {
		t.Error("pendingReveal stuck")
	}
}

func TestNavContextAndTabSelectionMemory(t *testing.T) {
	m := renderTocPager(t,
		"# Title\n\n## Alpha\n\nText.\n\n## Beta\n\nMore.\n", 200, 40)
	m.hist = []histEntry{
		{path: "/tmp/a.md", title: "A"},
		{path: "/tmp/b.md", title: "B"},
		{path: m.renderedPath, title: "Title"},
	}
	m.histIdx = 2
	// Walk TOC to Beta, Tab to EXPLORE, Tab back: TOC
	// selection kept (B37: two tabs).
	_ = m.switchNavTab(navTabContents)
	beta := -1
	for i, e := range m.toc {
		if e.text == "Beta" {
			beta = i
		}
	}
	m.tocSel = beta
	_ = m.cycleNavTab(1) // EXPLORE
	if m.navTab != navTabExplore {
		t.Fatalf("cycle to %v, want EXPLORE", m.navTab)
	}
	_ = m.cycleNavTab(1) // TOC
	if m.navTab != navTabContents || m.tocSel != beta {
		t.Errorf("back on TOC sel=%d, want Beta %d", m.tocSel, beta)
	}
	// HISTORY section selection: h lands on the current
	// stop; walking to the oldest is kept across a tab
	// cycle through EXPLORE's other sections.
	_ = m.openHistoryTab()
	if m.explore.section != sectionHistory {
		t.Fatalf("section = %q, want HISTORY", m.explore.section)
	}
	cur := m.explore.rows[m.tocSel]
	if cur.kind != exploreHistory || cur.histIdx != m.histIdx {
		t.Errorf("HISTORY sel = %+v, want current stop", cur)
	}
	// Walk to the oldest stop (last history row).
	for i, row := range m.explore.rows {
		if row.kind == exploreHistory {
			m.tocSel = i
		}
	}
	_ = m.cycleNavTab(1)  // TOC
	_ = m.cycleNavTab(-1) // EXPLORE, HISTORY section kept
	if m.navTab != navTabExplore || m.explore.section != sectionHistory {
		t.Errorf("back: tab %v section %q", m.navTab, m.explore.section)
	}
	// Leaving body to the left lands on the last-used
	// section context.
	m.leaveTocPanel()
	m.enterTocPanel()
	if m.navTab != navTabExplore || m.explore.section != sectionHistory {
		t.Errorf("Left entry tab %v section %q, want EXPLORE/HISTORY",
			m.navTab, m.explore.section)
	}
}

func TestButtonsOnBreadcrumbLine(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	m.hist = []histEntry{{path: "/tmp/a.md"}, {path: m.renderedPath}, {path: "/tmp/c.md"}}
	m.histIdx = 1
	m.applyBreadcrumbSize()
	if m.navButtonsRowHeight() != 0 {
		t.Error("buttons take a row despite breadcrumb bar")
	}
	line0 := plainOf(strings.Split(m.View(), "\n")[0])
	if !strings.HasPrefix(line0, "< BACK") ||
		!strings.Contains(line0, "FORWARD >") {
		t.Errorf("breadcrumb line = %q, want BACK/FORWARD at left edge", line0)
	}
	// Press on BACK claims the button, not a crumb.
	m.crumbPressAt(2)
	if m.crumbPressIdx != -2 {
		t.Errorf("press BACK idx=%d, want -2", m.crumbPressIdx)
	}
	m.crumbPress = false
	// Headingless: buttons keep their own row.
	n := renderCrumbPager(t, "Prose.\n", 160, 40)
	n.hist = []histEntry{{path: "/tmp/a.md"}, {path: n.renderedPath}}
	n.histIdx = 1
	n.applyBreadcrumbSize()
	if n.navButtonsRowHeight() != 1 {
		t.Error("headingless buttons lost their row")
	}
}

func TestExploreInputOwnsKeyboardAtModelLevel(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	mdl := model{common: m.common, state: stateShowDocument, pager: m}
	_ = mdl.pager.switchNavTab(navTabExplore)
	// Open find input (B37 `/`), type a query full of global keys.
	var tm tea.Model
	tm, _ = mdl.Update(tea.KeyPressMsg{Text: "/"})
	mdl = tm.(model)
	for _, r := range "annotations oiqehtmM[]" {
		tm, _ = mdl.Update(tea.KeyPressMsg{Text: string(r)})
		mdl = tm.(model)
		if mdl.openDlg != nil {
			t.Fatalf("typing %q opened the Open dialog", r)
		}
		if mdl.exitDlg {
			t.Fatalf("typing %q opened the exit dialog", r)
		}
	}
	if mdl.pager.explore.find == nil ||
		mdl.pager.explore.find.query != "annotations oiqehtmM[]" {
		t.Errorf("find input = %+v", mdl.pager.explore.find)
	}
	// Paste lands in the input too, flattened and
	// end-trimmed (R23): the leading space and the
	// newline do not survive as typed.
	tm, _ = mdl.Update(tea.PasteMsg{Content: " pasted\nmore "})
	mdl = tm.(model)
	if mdl.pager.explore.find == nil ||
		!strings.HasSuffix(mdl.pager.explore.find.query, "[]pasted more") {
		t.Errorf("paste missing/flattened wrong: %+v", mdl.pager.explore.find)
	}
}

func TestSnapshotReferenceAndScan(t *testing.T) {
	meta := &zoggNoteMeta{Version: 1, Kind: "web",
		Source: "https://example.com/", SnapshotID: "abc123"}
	body := formatZoggNoteBody("my note", meta)
	if !strings.Contains(body, "[snapshot](:/abc123)") {
		t.Errorf("snapshot link missing: %q", body)
	}
	gotMeta, user := parseZoggNoteMetadata(body)
	if gotMeta == nil || gotMeta.SnapshotID != "abc123" || user != "my note" {
		t.Errorf("round trip meta=%+v user=%q", gotMeta, user)
	}
	// Scan finds a just-created note via folder/tag
	// endpoints, no search involved.
	fake, cfg := newFakeJoplin(t)
	client := newJoplinClient(cfg)
	ctx := context.Background()
	id := noteIdentity{kind: noteSourceWeb, source: "https://example.com/x"}
	saved, err := saveZoggNote(ctx, cfg, client, joplinSaveRequest{
		identity: id, title: "Example", userBody: "note text",
		sourceBody: "# Example", sourceHash: "h1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Stored body carries the snapshot reference; the
	// fake's resources endpoint associates by :/<id>.
	fake.mu.Lock()
	var storedBody string
	for _, n := range fake.notes {
		if n.ID == saved.noteID {
			storedBody = n.Body
		}
	}
	fake.mu.Unlock()
	if !strings.Contains(storedBody, ":/"+saved.meta.SnapshotID) {
		t.Errorf("stored body lacks snapshot reference: %q", storedBody)
	}
	resources, err := client.noteResources(ctx, saved.noteID)
	if err != nil || len(resources) != 1 ||
		resources[0].ID != saved.meta.SnapshotID {
		t.Errorf("note resources = %+v err %v", resources, err)
	}
	// Cache loss: scan (folder/tag) still finds it.
	_ = os.Remove(joplinCachePath(cfg))
	found, err := findZoggNote(ctx, cfg, client, id)
	if err != nil || !found.exists || found.body != "note text" {
		t.Errorf("scan find = %+v err %v", found, err)
	}
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.12.1: one navbar semantics, lowercase e, no editor
// shortcut, old listing disabled. v2.14.0 (B37): tabs are
// EXPLORE|TOC; HISTORY is an accordion section.

func TestNavTabOrderAndJunction(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	// Tops and labels: EXPLORE | TOC.
	if got := plainOf(m.navTabBoxRow(0, 60)); !strings.HasPrefix(got,
		"┌─────────┬─────┐") {
		t.Errorf("tops = %q", got)
	}
	if got := plainOf(m.navTabBoxRow(1, 60)); !strings.HasPrefix(got,
		"│ EXPLORE │ TOC │") {
		t.Errorf("labels = %q", got)
	}
	// Shortcut letters underlined (e/t).
	labels := m.navTabBoxRow(1, 60)
	for _, want := range []string{"\x1b[4mE\x1b[24m", "\x1b[4mT\x1b[24m"} {
		if !strings.Contains(labels, want) {
			t.Errorf("labels missing underline %q: %q", want, labels)
		}
	}
	// Junction per showing tab, panel wider than tabs:
	// the showing tab is open, its right wall closes into
	// the panel top border in an aligned corner.
	for tab, want := range map[navTabKind]string{
		navTabExplore:  "│         └─────┴",
		navTabContents: "├─────────┘     └",
	} {
		m.navTab = tab
		if got := plainOf(m.navTabBoxRow(2, 60)); !strings.HasPrefix(got, want) {
			t.Errorf("junction tab %v = %q, want prefix %q", tab, got, want)
		}
		if got := plainOf(m.navTabBoxRow(2, 60)); !strings.HasSuffix(got, "┐") {
			t.Errorf("junction tab %v does not end in corner: %q", tab, got)
		}
	}
	// Panel exactly tab width: right wall is the border.
	m.navTab = navTabContents
	if got := plainOf(m.navTabBoxRow(2, navTabsWidth)); got !=
		"├─────────┘     │" {
		t.Errorf("junction exact width = %q", got)
	}
	// Narrower than the tabs: right edge still closes.
	for _, pw := range []int{10, 14, 17} {
		for row := 0; row < 3; row++ {
			got := []rune(plainOf(m.navTabBoxRow(row, pw)))
			if len(got) != pw {
				t.Fatalf("row %d pw %d width %d", row, pw, len(got))
			}
			switch row {
			case 0:
				if got[pw-1] != '┐' {
					t.Errorf("narrow tops pw %d ends %q", pw, got[pw-1])
				}
			case 1:
				if got[pw-1] != '│' {
					t.Errorf("narrow labels pw %d ends %q", pw, got[pw-1])
				}
			default:
				if got[pw-1] != '│' && got[pw-1] != '┤' {
					t.Errorf("narrow junction pw %d ends %q", pw, got[pw-1])
				}
			}
		}
	}
	// Mouse tab mapping follows the order.
	if m.navTabAtX(2, 60) != int(navTabExplore) ||
		m.navTabAtX(13, 60) != int(navTabContents) {
		t.Error("navTabAtX order wrong")
	}
}

func TestExploreShortcutAndNoEditor(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	// e opens EXPLORE.
	m, _ = m.update(key('e'))
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore {
		t.Fatalf("e: tab=%v focus=%v, want EXPLORE", m.navTab, m.navFocus)
	}
	// e again collapses back to the body.
	m, _ = m.update(key('e'))
	if m.navFocus != navFocusBody || m.tocOpen() {
		t.Errorf("e again: focus=%v open=%v, want body/closed",
			m.navFocus, m.tocOpen())
	}
	// Uppercase E is still expand-all-folds, not EXPLORE.
	m, _ = m.update(key('E'))
	if m.navTab == navTabExplore && m.navFocus == navFocusExplore {
		t.Error("E opened EXPLORE; it is expand-all-folds")
	}
	// Help names e as explore, never edit.
	help := plainOf(m.helpView())
	if !strings.Contains(help, "e       explore panel") ||
		strings.Contains(help, "edit this document") {
		t.Errorf("help still offers editor:\n%s", help)
	}
}

func TestStartupExploreEmptyBody(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"),
		[]byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newModel(Config{
		GlamourEnabled: true, GlamourStyle: "dark", Path: dir,
	}, "").(model)
	if m.state != stateShowDocument || m.pager.navTab != navTabExplore ||
		m.pager.navFocus != navFocusExplore ||
		m.pager.currentDocument.localPath != "" {
		t.Fatalf("startup = state %v tab %v focus %v doc %q",
			m.state, m.pager.navTab, m.pager.navFocus,
			m.pager.currentDocument.localPath)
	}
	if m.common.cwd != dir {
		t.Errorf("cwd = %q, want start dir %q", m.common.cwd, dir)
	}
	// Init builds the explorer roots (Files at the dir).
	m.common.width, m.common.height = 160, 40
	m.pager.setSize(160, 40)
	cmd := m.Init()
	// Execute batch until the Files children land.
	msgs := []tea.Msg{}
	var exec func(c tea.Cmd)
	exec = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				exec(sub)
			}
		case nil:
		default:
			msgs = append(msgs, msg)
		}
	}
	exec(cmd)
	for _, msg := range msgs {
		tm, _ := m.Update(msg)
		m = tm.(model)
	}
	if len(m.pager.explore.roots) == 0 ||
		m.pager.explore.roots[0].label != "Files" ||
		m.pager.explore.roots[0].path != dir {
		t.Fatalf("explore roots = %+v", m.pager.explore.roots)
	}
	found := false
	for _, row := range m.pager.explore.rows {
		if row.label == "a.md" {
			found = true
		}
	}
	if !found {
		t.Error("a.md not in EXPLORE rows after startup")
	}
	if m.state == stateShowStash {
		t.Error("startup reached the disabled listing")
	}
	// The first WindowSizeMsg must not collapse EXPLORE
	// via the TOC space rule (v2.12.1 PTY finding).
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 45})
	m = tm.(model)
	if !m.pager.tocOpen() {
		t.Error("resize collapsed EXPLORE at startup")
	}
	if view := plainOf(m.View().Content); !strings.Contains(view, "HISTORY") ||
		!strings.Contains(view, "Files") {
		t.Errorf("startup view missing tabs/Files:\n%s", view)
	}
}

func TestExploreMouseSelectOnlyDoubleLoads(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	dir := m.common.cwd
	other := filepath.Join(dir, "other.md")
	if err := os.WriteFile(other, []byte("# Other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = m.switchNavTab(navTabExplore)
	root := m.explore.roots[0]
	children, err := loadExploreChildren(m.common.cfg, root,
		"name", "updated", false, false)
	if err != nil {
		t.Fatal(err)
	}
	m.onExploreChildren(exploreChildrenMsg{nodeID: root.id, children: children})
	idx := -1
	for i, row := range m.explore.rows {
		if row.path == other {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("other.md not in rows")
	}
	rendered := m.renderedPath
	screenRow := -1
	for i, lr := range m.exploreLayout() {
		if lr.row == idx {
			screenRow = i + 3
		}
	}
	if screenRow < 0 {
		t.Fatal("other.md not in accordion layout")
	}
	// Single click: select only, body untouched.
	m.tocPress = tocPressEntry
	m.tocPressRow = screenRow
	cmd, ok := m.tocReleaseAt(5, screenRow)
	if !ok || cmd != nil {
		t.Errorf("single click cmd=%v ok=%v, want select only", cmd, ok)
	}
	if m.tocSel != idx || m.renderedPath != rendered {
		t.Error("single click loaded or did not select")
	}
	// Double click: loads like Enter.
	m.tocPress = tocPressEntry
	m.tocPressRow = screenRow
	cmd, ok = m.tocReleaseAt(5, screenRow)
	if !ok || cmd == nil {
		t.Fatal("double click did not load")
	}
	if _, isOpen := cmd().(openDocMsg); !isOpen {
		t.Error("double click did not produce openDocMsg")
	}
	if m.navFocus != navFocusBody {
		t.Error("double click did not focus body")
	}
}

func TestExploreLeftTowardBack(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	m.hist = []histEntry{
		{path: "/tmp/a.md", title: "First"},
		{path: m.renderedPath, title: "Title"},
	}
	m.histIdx = 1
	_ = m.switchNavTab(navTabExplore)
	if _, ok := m.exploreKey(tea.KeyPressMsg{Code: tea.KeyLeft}); !ok {
		t.Fatal("left not consumed")
	}
	if m.navFocus != navFocusBack {
		t.Errorf("left from EXPLORE: focus=%v, want BACK", m.navFocus)
	}
	// l/h still walk the tree.
	m.navFocus = navFocusExplore
	root := m.explore.roots[0]
	children, err := loadExploreChildren(m.common.cfg, root,
		"name", "updated", false, false)
	if err != nil {
		t.Fatal(err)
	}
	m.onExploreChildren(exploreChildrenMsg{nodeID: root.id, children: children})
	m.tocSel = 0
	m.exploreKey(key('h'))
	if m.explore.roots[0].expanded {
		// h on a root does not collapse it (parent walk).
	} else {
		t.Error("h collapsed the Files root")
	}
}

package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.8: history across sessions, in-page site-search
// panel, readability empty fallback, BACK/FORWARD buttons
// with b/f, Esc as the exit key.

func writeState(t *testing.T, path string, stops []sessionStop, idx int) {
	t.Helper()
	data, err := json.Marshal(sessionState{Version: 1, Stops: stops, Index: idx})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderModelDoc(t *testing.T, m *model) {
	t.Helper()
	m.common.width, m.common.height = 100, 40
	m.pager.setSize(100, 40)
	b, err := glamourRender(m.pager, m.pager.currentDocument.Body)
	if err != nil {
		t.Fatal(err)
	}
	m.pager.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, srcMap: b.srcMap, margin: b.margin,
		width: m.pager.viewport.Width(),
	})
}

func TestHistoryAppendExplicitStart(t *testing.T) {
	dir := t.TempDir()
	names := []string{"a.md", "b.md", "c.md", "d.md"}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n),
			[]byte("# "+n+"\n\nText.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.Join(dir, "state.json")
	stops := []sessionStop{
		{Path: filepath.Join(dir, "a.md"), Note: "a.md"},
		{Path: filepath.Join(dir, "b.md"), Note: "b.md"},
		{Path: filepath.Join(dir, "c.md"), Note: "c.md"},
	}
	// Explicit file, resume off: saved stack loads, forward
	// truncates, the loaded document appends.
	writeState(t, state, stops, 1)
	m := newModel(Config{Path: filepath.Join(dir, "d.md"),
		StateFile: state, GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	if !m.pager.pendingAppend {
		t.Fatal("explicit start did not arm history append")
	}
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 3 || m.pager.histIdx != 2 ||
		filepath.Base(m.pager.hist[2].path) != "d.md" ||
		filepath.Base(m.pager.hist[1].path) != "b.md" {
		t.Fatalf("hist = %+v idx %d, want a,b,d at 2", m.pager.hist, m.pager.histIdx)
	}
	if sess := loadSession(state); sess == nil || len(sess.Stops) != 3 {
		t.Errorf("saved stack = %+v, want 3 stops", sess)
	}

	// Reopening the saved current document: no duplicate.
	writeState(t, state, stops, 1)
	m = newModel(Config{Path: filepath.Join(dir, "b.md"),
		StateFile: state, GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 2 || m.pager.histIdx != 1 {
		t.Fatalf("duplicate reopen hist = %d stops idx %d, want 2/1",
			len(m.pager.hist), m.pager.histIdx)
	}

	// Memory persistence reads nothing.
	writeState(t, state, stops, 1)
	m = newModel(Config{Path: filepath.Join(dir, "d.md"), StateFile: state,
		SessionPersistence: "memory",
		GlamourEnabled:     true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	if m.pager.pendingAppend || m.pager.pendingSession != nil {
		t.Error("memory mode armed history append")
	}
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 1 {
		t.Errorf("memory hist = %d stops, want 1", len(m.pager.hist))
	}
	if sess := loadSession(state); sess == nil || len(sess.Stops) != 3 {
		t.Error("memory mode touched the state file")
	}

	// Piped input: no stop, no clobber.
	m = newModel(Config{StateFile: state,
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "# Piped\n").(model)
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 0 {
		t.Errorf("piped hist = %d stops, want 0", len(m.pager.hist))
	}
	if sess := loadSession(state); sess == nil || len(sess.Stops) != 3 {
		t.Error("piped input clobbered the state file")
	}

	// Directory root appends.
	if err := os.WriteFile(filepath.Join(dir, "index.md"),
		[]byte("# Index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeState(t, state, stops, 1)
	m = newModel(Config{Path: dir, StateFile: state,
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	if !m.pager.pendingAppend {
		t.Fatal("directory root did not arm history append")
	}
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 3 ||
		filepath.Base(m.pager.hist[2].path) != "index.md" {
		t.Fatalf("dir root hist = %+v, want index appended", m.pager.hist)
	}
}

func TestHistoryAppendURLFragmentAndFailure(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state.json")
	stops := []sessionStop{
		{Path: "https://example.com/a", Note: "https://example.com/a"},
		{Path: "https://example.com/b", Note: "https://example.com/b"},
	}
	// Fragment on the saved current URL appends an anchor stop.
	writeState(t, state, stops, 1)
	m := newModel(Config{Path: "https://example.com/b#part",
		StateFile: state, GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	if !m.pager.pendingAppend || m.pager.pendingAnchor != "part" {
		t.Fatalf("append=%v anchor=%q", m.pager.pendingAppend, m.pager.pendingAnchor)
	}
	m.pager.currentDocument.Body = "# B\n\n## Part\n\nText.\n"
	renderModelDoc(t, &m)
	if len(m.pager.hist) != 3 || !m.pager.hist[2].anchor ||
		m.pager.hist[2].anchorSlug != "part" {
		t.Fatalf("hist = %+v, want anchor stop appended", m.pager.hist)
	}

	// A failed explicit load leaves the saved stack untouched.
	writeState(t, state, stops, 1)
	before, _ := os.ReadFile(state)
	m = newModel(Config{Path: "https://example.com/dead",
		StateFile: state, GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	m.pager.handleWebLoadFailure(webLoadFailedMsg{
		url: "https://example.com/dead", err: fmt.Errorf("boom")})
	after, _ := os.ReadFile(state)
	if string(before) != string(after) {
		t.Error("failed load touched the state file")
	}
	if m.pager.pendingSession != nil || m.pager.pendingAppend {
		t.Error("failed load left append armed")
	}
}

func TestSiteSearchPanelInPage(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\nText [x](b.md).\n", 160, 40)
	m.siteSearch = &siteSearchForm{Host: "example.com", Action: "https://example.com/search", Param: "q"}
	m.siteQueries = map[string]string{"example.com": "last query"}
	m.applyFolds()
	plain := plainOf(m.cleanContent)
	// No hint row in the panel (R20/R25): hints live
	// in the status bar only.
	for _, want := range []string{"Site search", "last query"} {
		if !strings.Contains(plain, want) {
			t.Errorf("panel missing %q:\n%s", want, plain)
		}
	}
	if strings.Index(plain, "Site search") > strings.Index(plain, "TITLE") &&
		strings.Index(plain, "Title") >= 0 &&
		strings.Index(plain, "Site search") > strings.Index(plain, "Title") {
		t.Error("panel not above the top header")
	}
	// The box is a walk stop; Enter focuses it for
	// inline typing (v2.9.9), `S` opens the dialog.
	idx := -1
	for i, l := range m.links {
		if l.kind == kindSiteSearch {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no site-search walk stop")
	}
	m.selIdx = idx
	if _, ok := m.followSelected(); !ok || m.sitePanelEdit == nil {
		t.Error("Enter on the panel box did not focus it for typing")
	}
	m.sitePanelEdit = nil
	// Chrome is excluded from search and copy.
	if occ := findOccurrences(m.searchPlainText(), "last query"); len(occ) != 0 {
		t.Error("panel text is searchable")
	}
	m.tsel = textSel{active: true,
		anchor: textPoint{0, 0}, end: textPoint{len(m.cleanLines) - 1, 10}}
	if copied := m.selectedTextExpanded(); strings.Contains(copied, "last query") ||
		strings.Contains(copied, "Site search") {
		t.Errorf("panel text copied: %q", copied)
	}
	// POST-only: no panel.
	m.siteSearch.Post = true
	m.applyFolds()
	if strings.Contains(plainOf(m.cleanContent), "Site search") {
		t.Error("panel shown for POST-only form")
	}
}

func TestReadabilityEmptyFallbackHN(t *testing.T) {
	// Hacker News shape: a table of story links, no article
	// prose. Native conversion must render the stories.
	var b strings.Builder
	b.WriteString("<html><head><title>Hacker News</title></head><body><center><table>")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "<tr><td>%d.</td><td><a href=\"https://example.com/%d\">Story number %d with a reasonably long title</a> (example.com)</td></tr>"+
			"<tr><td></td><td>%d points by user%d 1 hour ago | %d comments</td></tr>",
			i, i, i, i*7, i, i*3)
	}
	b.WriteString("</table></center></body></html>")
	md, err := convertHTMLNative("https://news.ycombinator.com/", []byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Story number 30") || strings.Count(md, "](") < 30 {
		t.Errorf("HN conversion lost the stories (%d links):\n%.500s",
			strings.Count(md, "]("), md)
	}
	// An external converter returning a title alone falls
	// back to the native full render.
	out := fallbackTooLittleConversion("# Hacker News\n",
		"https://news.ycombinator.com/", []byte(b.String()))
	if !strings.Contains(out, "Story number 30") {
		t.Error("too-little external output not replaced by full render")
	}
	// A substantial extraction is left alone.
	full := strings.Repeat("word ", 400)
	if got := fallbackTooLittleConversion(full,
		"https://news.ycombinator.com/", []byte(b.String())); got != full {
		t.Error("substantial conversion replaced")
	}
}

func TestEscOpensExitDialogAndCloses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	if err := os.WriteFile(path, []byte("# A\n\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := newModel(Config{Path: path,
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	renderModelDoc(t, &root)
	next, cmd := root.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	root = next.(model)
	if cmd != nil {
		next, _ = root.Update(cmd())
		root = next.(model)
	}
	if !root.exitDlg {
		t.Fatal("Esc did not open the exit dialog")
	}
	next, _ = root.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	root = next.(model)
	if root.exitDlg {
		t.Error("Esc in the exit dialog did not close it")
	}
}

package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.0: B30 navbar history tab + BACK, B32 site search,
// list-heavy readability fallback, Esc-in-listing return,
// large-document refresh cache.

func TestHistoryTabAndBackWalk(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText [x](b.md).\n\n## Beta\n\nMore.\n", 200, 40)
	m.hist = []histEntry{
		{path: "/tmp/a.md", title: "First Doc"},
		{path: m.renderedPath, title: "Title", anchor: true, anchorSlug: "alpha"},
		{path: "/tmp/c.md", title: "Forward Doc"},
	}
	m.histIdx = 1
	// h opens history, current stop selected, newest first.
	m, _ = m.update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore ||
		m.explore.section != sectionHistory {
		t.Fatalf("h: tab=%v focus=%v section=%q", m.navTab, m.navFocus,
			m.explore.section)
	}
	view := plainOf(m.View())
	for _, want := range []string{"│ EXPLORE │ TOC │", "▾ HISTORY", "Forward Doc", "Title › alpha", "First Doc", "< BACK", "FORWARD >"} {
		if !strings.Contains(view, want) {
			t.Errorf("history view missing %q", want)
		}
	}
	if strings.Index(view, "Forward Doc") > strings.Index(view, "First Doc") {
		t.Error("history not newest first")
	}
	// Walk order (v2.9.8): HISTORY entries -Left->
	// FORWARD -Left-> BACK -Right-> FORWARD -Right->
	// HISTORY entries -Right-> body.
	m.moveLink(dirLeft)
	if m.navFocus != navFocusForward {
		t.Fatalf("left from history: focus=%v, want FORWARD", m.navFocus)
	}
	m.moveLink(dirLeft)
	if m.navFocus != navFocusBack {
		t.Fatalf("left from FORWARD: focus=%v, want BACK", m.navFocus)
	}
	if !strings.Contains(m.View(), "\x1b[1;7m< \x1b[4mB") {
		t.Error("selected BACK not bold reverse (v2.9.8)")
	}
	m.moveLink(dirRight)
	m.moveLink(dirRight)
	if m.navFocus != navFocusExplore || m.navTab != navTabExplore {
		t.Fatalf("right from buttons: focus=%v tab=%v", m.navFocus, m.navTab)
	}
	m.moveLink(dirRight)
	if m.navFocus != navFocusBody {
		t.Fatalf("right from history entries: focus=%v, want body", m.navFocus)
	}
	// v2.16.2: Tab cycles focusable groups in one fixed
	// order independent of the selected navbar tab,
	// selecting each group's tab as it enters. Walk the
	// cycle to BACK, then to HISTORY.
	for i := 0; i < 10 && m.navFocus != navFocusBack &&
		m.navFocus != navFocusForward; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	if (m.navFocus != navFocusBack && m.navFocus != navFocusForward) ||
		m.navTab != navTabExplore {
		t.Fatalf("tab cycle to BACK/FORWARD: focus=%v tab=%v", m.navFocus, m.navTab)
	}
	for i := 0; i < 10 && !(m.navFocus == navFocusExplore &&
		m.explore.section == sectionHistory); i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	if m.navFocus != navFocusExplore || m.navTab != navTabExplore ||
		m.explore.section != sectionHistory {
		t.Fatalf("tab cycle to HISTORY: focus=%v tab=%v section=%q",
			m.navFocus, m.navTab, m.explore.section)
	}
	// [/] switch the navbar tab only while navbar focused.
	m, _ = m.update(tea.KeyPressMsg{Code: ']', Text: "]"})
	if m.navTab != navTabContents || m.navFocus != navFocusContents {
		t.Error("] did not switch to TOC")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: '[', Text: "["})
	if m.navTab != navTabExplore || m.explore.section != sectionHistory {
		t.Error("[ did not switch back to EXPLORE/HISTORY")
	}
	// Tab onward: TOC is its own stop, then body;
	// [ inert there.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.navFocus != navFocusContents || m.navTab != navTabContents {
		t.Fatalf("tab to TOC: focus=%v tab=%v", m.navFocus, m.navTab)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.navFocus != navFocusBody {
		t.Fatalf("tab to body: focus=%v", m.navFocus)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: '[', Text: "["})
	if m.navTab != navTabContents || m.navFocus != navFocusBody {
		t.Error("[ in body was not inert")
	}
	// Shift+Tab back through TOC to HISTORY for the
	// entry walk.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.navFocus != navFocusExplore || m.explore.section != sectionHistory {
		t.Fatalf("shift+tab to HISTORY: focus=%v section=%q",
			m.navFocus, m.explore.section)
	}
	// Down/up navigate history entries from the current
	// stop (newest first: forward, current, oldest).
	sel := m.tocSel
	m.moveLink(dirDown)
	if m.tocSel != sel+1 {
		t.Errorf("down in history: sel=%d, want %d (oldest)", m.tocSel, sel+1)
	}
	m.moveLink(dirUp)
	if m.tocSel != sel {
		t.Errorf("up in history: sel=%d, want %d", m.tocSel, sel)
	}
}

func TestSiteSearchDetectionAndDialog(t *testing.T) {
	page := `<html><head><title>Wiki</title></head><body>
<form action="/w/index.php" role="search"><input type="search" name="search"></form>
<form action="/login" method="post"><input type="text" name="user"></form>
</body></html>`
	form := detectSiteSearch([]byte(page), "https://en.wikipedia.org/wiki/X")
	if form == nil || form.Param != "search" || form.Post {
		t.Fatalf("form = %+v", form)
	}
	if got := form.searchURL("ada lovelace"); got !=
		"https://en.wikipedia.org/w/index.php?search=ada+lovelace" {
		t.Errorf("searchURL = %q", got)
	}
	post := detectSiteSearch([]byte(
		`<form action="/search" method="post"><input type="text" name="q"></form>`),
		"https://example.com/")
	if post == nil || !post.Post {
		t.Fatalf("post form = %+v", post)
	}
	if f := detectSiteSearch([]byte(
		`<form action="/login"><input type="text" name="user"></form>`),
		"https://example.com/"); f != nil {
		t.Errorf("login form detected as search: %+v", f)
	}
	// Templates.
	if got := expandSearchTemplate(Config{}, "w: ada lovelace"); !strings.Contains(got, "en.wikipedia.org") ||
		!strings.Contains(got, "ada+lovelace") {
		t.Errorf("w: template = %q", got)
	}
	if got := expandSearchTemplate(Config{}, "r: sorting"); !strings.Contains(got, "rosettacode.org") {
		t.Errorf("r: template = %q", got)
	}
	if got := expandSearchTemplate(Config{
		SearchTemplates: map[string]string{"g": "https://example.com/?q=%s"},
	}, "g: x"); got != "https://example.com/?q=x" {
		t.Errorf("custom template = %q", got)
	}
	if got := expandSearchTemplate(Config{}, "notes.md"); got != "" {
		t.Errorf("path expanded as template: %q", got)
	}
	// Dialog: S opens, query remembered per site.
	m := renderTocPager(t, "# Title\n\nText.\n", 160, 40)
	m.siteSearch = form
	m.siteQueries = map[string]string{form.Host: "previous"}
	// Body status advertises S while it is true (R25).
	if !strings.Contains(plainOf(m.View()), "S Site search") {
		t.Error("body status S hint missing")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: 'S', Text: "S"})
	if m.siteSearchDlg == nil {
		t.Fatal("S did not open site search dialog")
	}
	if m.siteSearchDlg.input.Value() != "previous" {
		t.Errorf("prefill = %q, want remembered query", m.siteSearchDlg.input.Value())
	}
	if !strings.Contains(plainOf(m.View()), "SITE SEARCH") {
		t.Error("dialog not in view")
	}
	// In the dialog the status names the owner and true
	// dialog hints; S/? hints would be false there.
	view := plainOf(m.View())
	if !strings.Contains(view, "SITE SEARCH · Esc cancel") ||
		!strings.Contains(view, "SEARCH") ||
		!strings.Contains(view, "CANCEL") {
		t.Errorf("dialog/status missing:\n%s", view)
	}
	if strings.Contains(view, "S Site search") ||
		strings.Contains(view, "? Help") {
		t.Errorf("false hint in dialog status:\n%s", view)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.siteSearchDlg != nil {
		t.Error("Esc did not close dialog")
	}
}

func TestListHeavyReadabilityFallback(t *testing.T) {
	var b strings.Builder
	b.WriteString("<html><head><title>Category</title></head><body>")
	b.WriteString("<header><nav>nav links</nav></header>")
	b.WriteString("<h1>Category:Tasks</h1><p>Click on a task and you can see solutions in many languages. If you want an unsorted list see all tasks.</p>")
	b.WriteString("<h2>Subcategories</h2><ul>")
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, `<li><a href="/wiki/Category:Topic_%d">Topic %d</a> (%d P)</li>`, i, i, i)
	}
	b.WriteString("</ul></body></html>")
	md, err := convertHTMLNative("https://rosettacode.org/wiki/Category:Tasks", []byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Subcategories") || !strings.Contains(md, "Topic 79") {
		t.Errorf("list-heavy page lost its lists:\n%s", md[:min(len(md), 600)])
	}
}

// v2.12.1: startup lands in EXPLORE over an empty body;
// Esc leaves the navbar for the body, no dialog, and no
// route reaches the old listing.
func TestEscExploreLeavesToBody(t *testing.T) {
	m := exitFixture(t, false)
	if m.state != stateShowDocument || m.pager.navTab != navTabExplore ||
		m.pager.navFocus != navFocusExplore {
		t.Fatalf("startup = state %v tab %v focus %v, want EXPLORE",
			m.state, m.pager.navTab, m.pager.navFocus)
	}
	m2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = m2.(model)
	if m.exitDlg || m.state != stateShowDocument ||
		m.pager.navFocus != navFocusBody {
		t.Fatal("Esc in EXPLORE opened dialog or stayed in navbar")
	}
	// Back at the oldest stop opens EXPLORE, not a listing.
	m.pager.hist = []histEntry{{path: "/tmp/a.md", note: "a.md"}}
	m.pager.histIdx = 0
	cmd, ok := m.pager.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("back at oldest stop not consumed")
	}
	if _, isExplore := cmd().(openExploreMsg); !isExplore {
		t.Fatalf("back at oldest stop produced %T, want openExploreMsg", cmd())
	}
}

func TestRefreshCacheSelectionOverlay(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n[a](a.md) and [b](b.md).\n", 160, 40)
	if len(m.links) < 2 {
		t.Fatalf("links = %v", m.links)
	}
	m.selIdx = 0
	m.refreshContent()
	before := m.viewport.View()
	m.selIdx = 1
	m.refreshContent()
	// Base content untouched by a selection move (the
	// overlay paints in View); no SetContent re-wrap.
	if m.viewport.View() != before {
		t.Error("selection move restyled base content")
	}
	if !strings.Contains(m.View(), gramWalkOn) {
		t.Error("selection overlay missing from View")
	}
}

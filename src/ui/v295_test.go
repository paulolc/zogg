package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.5 queue: code-block bottom-left background notch,
// selected tab title full white, navbar entry on the
// last-used tab with t=TOC / h=HISTORY, generalised
// search-form detection.

func TestCodeBackgroundBottomCorner(t *testing.T) {
	out := renderPlain(t, "# Doc\n\n```python\ndef example():\n"+
		"    return None\n```\n\nAfter.\n")
	for _, ln := range strings.Split(out.content, "\n") {
		if strings.Contains(ln, "48;") &&
			strings.Contains(ln, "\x1b[0m ") {
			t.Errorf("reset leaves a cell off the code ground: %q", ln)
		}
	}
}

// R13: tab emphasis follows focus — showing tab full
// white, bold only while the navbar owns input.
func TestShowingTabTitleEmphasisFollowsFocus(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	// Grammar (v2.16.5): showing tab fully underlined
	// focused or not; other plain, shortcut underlined.
	m.navTab = navTabExplore
	m.navFocus = navFocusExplore
	if row := m.navTabBoxRow(1, 40); !strings.Contains(row,
		gramUnderOn+"EXPLORE"+gramUnderOff) ||
		!strings.Contains(row, "\x1b[4mT\x1b[24mOC") {
		t.Errorf("showing EXPLORE label wrong: %q", row)
	}
	m.navTab = navTabContents
	m.navFocus = navFocusContents
	if row := m.navTabBoxRow(1, 40); !strings.Contains(row,
		gramUnderOn+"TOC"+gramUnderOff) ||
		!strings.Contains(row, "\x1b[4mE\x1b[24mXPLORE") {
		t.Errorf("showing TOC label wrong: %q", row)
	}
	m.navFocus = navFocusBody
	row := m.navTabBoxRow(1, 40)
	if !strings.Contains(row, gramUnderOn+"TOC"+gramUnderOff) {
		t.Errorf("unfocused showing TOC label wrong: %q", row)
	}
}

func TestNavbarEntryLastUsedTab(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText [x](b.md).\n\n## Beta\n\nMore.\n", 200, 40)
	m.hist = []histEntry{
		{path: "/tmp/a.md", title: "First"},
		{path: m.renderedPath, title: "Title"},
	}
	m.histIdx = 1
	// h opens EXPLORE at HISTORY; collapse; committed
	// body entry (Left) lands TOC (v2.15.1, superseding
	// last-used-tab entry).
	m, _ = m.update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.navTab != navTabExplore || m.explore.section != sectionHistory {
		t.Fatalf("h: tab=%v section=%q", m.navTab, m.explore.section)
	}
	m.collapseTocPanel()
	m.enterTocPanel()
	if m.navTab != navTabContents || m.navFocus != navFocusContents {
		t.Errorf("body entry after HISTORY: tab=%v focus=%v section=%q",
			m.navTab, m.navFocus, m.explore.section)
	}
	// t closes the TOC; body entry lands TOC again.
	m, _ = m.update(tea.KeyPressMsg{Code: 't', Text: "t"})
	if m.tocOpen() {
		t.Fatal("t on TOC did not close")
	}
	m.enterTocPanel()
	if m.navTab != navTabContents || m.navFocus != navFocusContents {
		t.Errorf("body entry after TOC: tab=%v focus=%v", m.navTab, m.navFocus)
	}
	// h from TOC showing switches to EXPLORE/HISTORY.
	m, _ = m.update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore ||
		m.explore.section != sectionHistory {
		t.Errorf("h from TOC: tab=%v focus=%v section=%q",
			m.navTab, m.navFocus, m.explore.section)
	}
}

// The real gutenberg.org Quick search form (fetched
// Dec 18, 2026), verbatim in the parts that matter.
const gutenbergForm = `<form class="search-form" method="get"
  action="/ebooks/search/" accept-charset="utf-8">
  <input type="text" class="search-input" name="query"
    placeholder="Quick search" aria-label="Search books">
  <button type="submit" class="search-button">Go!</button>
</form>`

func TestSearchFormDetectionGeneralised(t *testing.T) {
	form := detectSiteSearch([]byte("<html><body>"+gutenbergForm+
		"</body></html>"), "https://www.gutenberg.org/")
	if form == nil || form.Param != "query" ||
		form.Action != "https://www.gutenberg.org/ebooks/search/" {
		t.Fatalf("gutenberg form = %+v", form)
	}
	if got := form.searchURL("ada lovelace"); got !=
		"https://www.gutenberg.org/ebooks/search/?query=ada+lovelace" {
		t.Errorf("searchURL = %q", got)
	}
	cases := []struct{ name, page, param string }{
		{"placeholder only", `<form action="/go"><input type="text" name="term" placeholder="Search the site"></form>`, "term"},
		{"aria label", `<form action="/go"><input type="text" name="x" aria-label="Search"></form>`, "x"},
		{"form class", `<form class="site-search" action="/go"><input type="text" name="x"></form>`, "x"},
		{"button text", `<form action="/go"><input type="text" name="x"><button>Search</button></form>`, "x"},
		{"keyword param", `<form action="/catalog"><input type="text" name="keyword"></form>`, "keyword"},
		{"results action", `<form action="/results"><input type="text" name="x"></form>`, "x"},
		{"hidden kept", `<form action="/search"><input type="hidden" name="lang" value="en"><input type="search" name="q"></form>`, "q"},
	}
	for _, c := range cases {
		f := detectSiteSearch([]byte(c.page), "https://example.com/")
		if f == nil || f.Param != c.param {
			t.Errorf("%s: form = %+v", c.name, f)
		}
	}
	if f := detectSiteSearch([]byte(cases[6].page),
		"https://example.com/"); f == nil ||
		!strings.Contains(f.searchURL("x"), "lang=en") {
		t.Errorf("hidden field dropped: %+v", f)
	}
	rejects := []string{
		`<form action="/login"><input type="text" name="user"><input type="password" name="pw"></form>`,
		`<form action="/subscribe"><input type="text" name="q" placeholder="Search"></form>`,
		`<form action="/newsletter"><input type="email" name="q"></form>`,
		`<form action="/comment"><input type="text" name="body"></form>`,
	}
	for _, page := range rejects {
		if f := detectSiteSearch([]byte(page), "https://example.com/"); f != nil {
			t.Errorf("rejected form detected: %s -> %+v", page, f)
		}
	}
}

// A page cached before B32 has no search sidecar: the
// loader refetches once for detection, then the sidecar
// (form or negative marker) makes it cache-first again.
func TestStaleCacheSearchDetection(t *testing.T) {
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fetches++
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><head><title>G</title></head><body>" +
				gutenbergForm + "<h1>Books</h1><p>Text.</p></body></html>"))
		}))
	defer srv.Close()
	cfg := Config{HTMLConverter: "native", WebCacheDir: t.TempDir()}
	cache := newWebCache()
	cache.put(cfg, srv.URL+"/", "# Cached\n") // pre-B32: no sidecar
	res := loadRemoteDocumentCtx(context.Background(), cfg, cache, srv.URL+"/", false)
	if res.err != nil || res.md.searchForm == nil ||
		res.md.searchForm.Param != "query" {
		t.Fatalf("stale cache load: err=%v form=%+v", res.err, res.md.searchForm)
	}
	if fetches != 1 {
		t.Fatalf("fetches = %d, want 1 detection refetch", fetches)
	}
	res = loadRemoteDocumentCtx(context.Background(), cfg, newWebCache(), srv.URL+"/", false)
	if res.md.searchForm == nil || fetches != 1 {
		t.Errorf("second load: form=%+v fetches=%d, want cached form, no fetch",
			res.md.searchForm, fetches)
	}
}

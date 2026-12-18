package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.10: BACK/FORWARD left pair, panel typing inline,
// stale near-empty cache, reverse bleed, --no-cache,
// layout tables borderless.

func TestSitePanelTypingStartsInline2910(t *testing.T) {
	m := sitePanelPager(t)
	for i := range m.links {
		if m.links[i].kind == kindSiteSearch {
			m.selIdx = i
		}
	}
	// Typing with the box selected types inline; `S`
	// must not open the dialog.
	for _, r := range "Sof" {
		m, _ = m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if m.siteSearchDlg != nil {
		t.Fatal("typing opened the S dialog")
	}
	if m.sitePanelEdit == nil || m.sitePanelEdit.input.Value() != "Sof" {
		t.Fatalf("panel edit = %+v, want value Sof", m.sitePanelEdit)
	}
}

func TestSitePanelSelectionNoFrameBleed2910(t *testing.T) {
	m := sitePanelPager(t)
	for i := range m.links {
		if m.links[i].kind == kindSiteSearch {
			m.selIdx = i
		}
	}
	view := m.View()
	// The pill frame cells carry no reverse video: the
	// selection reverse starts inside the frame.
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(plainOf(line), "example.com") {
			if strings.Contains(line, "\x1b[7m│") ||
				strings.Contains(line, "\x1b[7m │") {
				t.Errorf("reverse bleeds into pill frame: %q", line)
			}
			return
		}
	}
	t.Fatal("panel pill line not found")
}

const hnLikePage = `<html><head><title>Hacker News</title></head><body>
<table border="0" cellpadding="0" cellspacing="0"><tr><td>
<table border="0" cellpadding="0" cellspacing="0">
<tr><td>1.</td><td><a href="https://example.com/a">First story title here</a></td></tr>
<tr><td>2.</td><td><a href="https://example.com/b">Second story title here</a></td></tr>
<tr><td>3.</td><td><a href="https://example.com/c">Third story title here</a></td></tr>
</table></td></tr></table>
<p>` + "word " + `</p></body></html>`

func TestStaleNearEmptyCacheRefetched2910(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(hnLikePage))
		}))
	defer srv.Close()
	cfg := Config{HTMLConverter: "native", WebCacheDir: t.TempDir()}
	cache := newWebCache()
	// The stale HN entry: 28 bytes, title only, with a
	// search sidecar so the old code served it as-is.
	cache.put(cfg, srv.URL+"/", "---\ntitle: \"Hacker News\"\n---\n")
	cache.putSearchForm(cfg, srv.URL+"/", nil)
	res := loadRemoteDocument(cfg, cache, srv.URL+"/", false)
	if res.err != nil {
		t.Fatal(res.err)
	}
	if !strings.Contains(res.md.Body, "First story") {
		t.Errorf("stale cache served, body = %q", res.md.Body)
	}
	if !strings.Contains(res.md.Body, "zogg-borderless-table") {
		t.Errorf("layout table not marked: %q", res.md.Body)
	}
}

func TestNoCache2910(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(hnLikePage))
		}))
	defer srv.Close()
	dir := t.TempDir()
	cfg := Config{HTMLConverter: "native", WebCacheDir: dir, NoCache: true}
	cache := newWebCache()
	cache.put(cfg, srv.URL+"/", "cached")
	if _, ok := cache.get(cfg, srv.URL+"/"); ok {
		t.Error("no-cache get returned an entry")
	}
	res := loadRemoteDocument(cfg, cache, srv.URL+"/", false)
	if res.err != nil || !strings.Contains(res.md.Body, "First story") {
		t.Fatalf("no-cache load = %+v, %v", res.md.Body, res.err)
	}
	entries, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(entries) != 0 {
		if _, err := os.Stat(filepath.Join(dir, "v2")); err == nil {
			t.Error("no-cache wrote cache files")
		}
	}
}

func TestLayoutTableBorderlessRender2910(t *testing.T) {
	src := "# T\n\n<!--zogg-borderless-table-->\n" +
		"| 1. | [First](https://example.com/a) |\n" +
		"| --- | --- |\n" +
		"| 2. | [Second](https://example.com/b) |\n"
	build := renderPlain(t, src)
	plain := plainOf(build.content)
	if !strings.Contains(plain, "First") {
		t.Fatalf("table missing: %q", plain)
	}
	for _, r := range plain {
		if r >= '─' && r <= '╿' {
			t.Errorf("box char %q in borderless render:\n%s", r, plain)
		}
	}
	// Same spacing as the framed render: row lines keep
	// their width, frame rows stay as blank rows.
	framed := plainOf(renderPlain(t,
		strings.Replace(src, "<!--zogg-borderless-table-->\n", "", 1)).content)
	rowWidth := func(doc, needle string) int {
		for _, ln := range strings.Split(doc, "\n") {
			if strings.Contains(ln, needle) {
				return len([]rune(ln))
			}
		}
		return -1
	}
	if rowWidth(plain, "First") != rowWidth(framed, "First") ||
		rowWidth(plain, "Second") != rowWidth(framed, "Second") {
		t.Errorf("row widths differ:\n%s\n---\n%s", framed, plain)
	}
	lines := strings.Split(plain, "\n")
	for i, ln := range lines {
		if strings.Contains(ln, "First") {
			if i == 0 || strings.TrimSpace(lines[i-1]) != "" ||
				i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) != "" {
				t.Errorf("frame rows not kept as blank rows:\n%s", plain)
			}
		}
	}

}

func TestDataTableKeepsFrame2910(t *testing.T) {
	md, err := convertHTMLNative("https://example.com/", []byte(
		`<html><body><table class="wikitable"><tr><th>Name</th></tr>`+
			`<tr><td>Alpha beta gamma delta epsilon zeta eta theta</td></tr></table></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(md, "zogg-borderless-table") {
		t.Errorf("data table marked borderless: %q", md)
	}
}

package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Tests for design B3: http(s) links load into the pager, with
// HTML converted by an external command, using httptest servers
// and a stub converter.

func webCfg() Config {
	return Config{
		GlamourEnabled:  true,
		GlamourStyle:    "dark",
		GlamourMaxWidth: 80,
		MaxIndent:       50,
		ImplicitLinks:   true,
		WebCache:        "memory",
	}
}

func webPager(t *testing.T, cfg Config, w, h int) pagerModel {
	t.Helper()
	common := &commonModel{cfg: cfg, styles: newStyles(true), width: w, height: h}
	m := newPagerModel(common)
	m.setSize(w, h)
	return m
}

// installWebDoc renders md through the pager pipeline, as the
// openDocMsg path does.
func installWebDoc(t *testing.T, m pagerModel, md markdown) pagerModel {
	t.Helper()
	m.currentDocument = md
	if isRemoteURL(md.localPath) {
		m.remoteBase = md.localPath
	}
	b, err := glamourRender(m, md.Body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
	return m
}

// writeStubConverter creates an executable stub that records its
// argument and its stdin, then prints fixed Markdown — or fails,
// when fail is set.
func writeStubConverter(t *testing.T, fail bool) (cmd, argsFile, stdinFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	stdinFile = filepath.Join(dir, "stdin")
	cmd = filepath.Join(dir, "stub-converter")
	script := "#!/bin/sh\nprintf '%s' \"$1\" > " + argsFile + "\ncat > " + stdinFile + "\n"
	if fail {
		script += "exit 1\n"
	} else {
		script += "printf '# Converted\\n\\nconverted body\\n'\n"
	}
	if err := os.WriteFile(cmd, []byte(script), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	return cmd, argsFile, stdinFile
}

func TestWebRedirectFinalIdentity(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# New Doc\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res := loadRemoteDocument(webCfg(), newWebCache(), srv.URL+"/old", false)
	if res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}
	if res.md.localPath != srv.URL+"/new" {
		t.Errorf("identity = %q, want the final URL %q", res.md.localPath, srv.URL+"/new")
	}
	if res.md.Note != srv.URL+"/new" {
		t.Errorf("note = %q, want the final URL", res.md.Note)
	}
	if !strings.Contains(res.md.Body, "# New Doc") {
		t.Errorf("body = %q, want the redirected page", res.md.Body)
	}
}

func TestWebClassification(t *testing.T) {
	cases := []struct {
		contentType, url string
		want             webTargetKind
	}{
		{"text/html; charset=utf-8", "http://h/x.md", webHTML},           // type wins over extension
		{"application/xhtml+xml", "http://h/x", webHTML},                 // XHTML converts
		{"text/markdown", "http://h/x.html", webMarkdown},                // type wins
		{"text/x-markdown", "http://h/x", webMarkdown},                   // type wins
		{"text/plain", "http://h/x.html", webMarkdown},                   // type wins
		{"application/octet-stream", "http://h/x.md", webMarkdown},       // generic: extension
		{"application/octet-stream", "http://h/x.markdown", webMarkdown}, // generic: extension
		{"application/octet-stream", "http://h/x.html", webHTML},         // generic: extension
		{"", "http://h/page", webHTML},                                   // absent: extension, defaulting to HTML
		{"", "http://h/doc.md?x=1", webMarkdown},                         // query does not hide the extension
	}
	for _, c := range cases {
		if got := classifyWebTarget(c.contentType, c.url); got != c.want {
			t.Errorf("classify(%q, %q) = %v, want %v", c.contentType, c.url, got, c.want)
		}
	}
}

func TestWebFetchLimitsAndErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write(make([]byte, webMaxBodyBytes+1))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res := loadRemoteDocument(webCfg(), newWebCache(), srv.URL+"/big", false)
	if res.err == nil {
		t.Error("an over-cap response loaded without error")
	}
	res = loadRemoteDocument(webCfg(), newWebCache(), srv.URL+"/missing", false)
	if res.err == nil {
		t.Error("a 404 response loaded without error")
	}
	res = loadRemoteDocument(webCfg(), newWebCache(), "http://127.0.0.1:1/nope", false)
	if res.err == nil {
		t.Error("a refused connection loaded without error")
	}
}

func TestWebConverterContract(t *testing.T) {
	stub, argsFile, stdinFile := writeStubConverter(t, false)
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body><p>hello</p></body></html>")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := webCfg()
	cfg.HTMLConverter = stub
	res := loadRemoteDocument(cfg, newWebCache(), srv.URL+"/old", false)
	if res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}
	if !strings.Contains(res.md.Body, "# Converted") {
		t.Errorf("body = %q, want the converter's output", res.md.Body)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(args) != srv.URL+"/page" {
		t.Errorf("converter argument = %q, want the final URL %q", args, srv.URL+"/page")
	}
	stdin, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stdin), "<p>hello</p>") {
		t.Errorf("converter stdin = %q, want the fetched HTML", stdin)
	}
}

func TestWebConverterFailure(t *testing.T) {
	stub, _, _ := writeStubConverter(t, true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html></html>")
	}))
	defer srv.Close()

	cfg := webCfg()
	cfg.HTMLConverter = stub
	if res := loadRemoteDocument(cfg, newWebCache(), srv.URL, false); res.err == nil {
		t.Error("a failing converter loaded without error")
	}
	cfg.HTMLConverter = filepath.Join(t.TempDir(), "no-such-converter")
	if res := loadRemoteDocument(cfg, newWebCache(), srv.URL, false); res.err == nil {
		t.Error("a missing converter loaded without error")
	}
}

func TestWebNoConverterOpensExternal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html></html>")
	}))
	defer srv.Close()

	res := loadRemoteDocument(webCfg(), newWebCache(), srv.URL+"/page", false)
	if res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}
	if res.external != srv.URL+"/page" {
		t.Errorf("external = %q, want the followed URL handed to the OS opener", res.external)
	}
}

func TestWebUserAgent(t *testing.T) {
	var got atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.Store(r.UserAgent())
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Hi\n")
	}))
	defer srv.Close()

	cfg := webCfg()
	cfg.UserAgent = "zogg/1.8.0"
	if res := loadRemoteDocument(cfg, newWebCache(), srv.URL, false); res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}
	if got.Load() != "zogg/1.8.0" {
		t.Errorf("User-Agent = %v, want zogg/1.8.0", got.Load())
	}
}

func TestWebDiskCacheLayoutAndHits(t *testing.T) {
	stub, _, _ := writeStubConverter(t, false)
	var hits atomic.Int32
	mux := http.NewServeMux()
	serve := func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body>x</body></html>")
	}
	mux.HandleFunc("/a/b/page", serve)
	mux.HandleFunc("/", serve)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := webCfg()
	cfg.WebCache = "disk"
	cfg.WebCacheDir = t.TempDir()
	cfg.HTMLConverter = stub
	cache := newWebCache()

	host := strings.ReplaceAll(strings.TrimPrefix(srv.URL, "http://"), ":", "_")

	page := srv.URL + "/a/b/page"
	if res := loadRemoteDocument(cfg, cache, page, false); res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}
	want := filepath.Join(cfg.WebCacheDir, "v2", host, "a", "b", "page.md")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("cache file missing at the wget-style path %q: %v", want, err)
	}
	if res := loadRemoteDocument(cfg, cache, page, false); res.err != nil {
		t.Fatalf("second load failed: %v", res.err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("server hits = %d after two loads, want 1 (cache-first)", got)
	}

	if res := loadRemoteDocument(cfg, cache, srv.URL+"/", false); res.err != nil {
		t.Fatalf("directory load failed: %v", res.err)
	}
	if _, err := os.Stat(filepath.Join(cfg.WebCacheDir, "v2", host, "index.md")); err != nil {
		t.Errorf("directory URL did not take the index leaf: %v", err)
	}

	if res := loadRemoteDocument(cfg, cache, page+"?x=1&y=2", false); res.err != nil {
		t.Fatalf("query load failed: %v", res.err)
	}
	entries, err := os.ReadDir(filepath.Join(cfg.WebCacheDir, "v2", host, "a", "b"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "page@") {
			found = true
		}
	}
	if !found {
		t.Errorf("query URL produced no @-suffixed leaf in %v", entries)
	}
}

func TestWebMemoryCacheWritesNothing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Mem\n")
	}))
	defer srv.Close()

	cfg := webCfg()
	cfg.WebCacheDir = t.TempDir()
	cache := newWebCache()
	for i := 0; i < 2; i++ {
		if res := loadRemoteDocument(cfg, cache, srv.URL+"/doc.md", false); res.err != nil {
			t.Fatalf("load %d failed: %v", i, res.err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("server hits = %d, want 1 (memory cache hit)", got)
	}
	walked := 0
	_ = filepath.Walk(cfg.WebCacheDir, func(_ string, info os.FileInfo, _ error) error {
		if info != nil && !info.IsDir() {
			walked++
		}
		return nil
	})
	if walked != 0 {
		t.Errorf("memory mode wrote %d files to disk, want 0", walked)
	}
}

func TestWebReloadBypassesAndRefreshesCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprintf(w, "# V%d\n", n)
	}))
	defer srv.Close()

	cfg := webCfg()
	cache := newWebCache()
	url := srv.URL + "/doc.md"
	if res := loadRemoteDocument(cfg, cache, url, false); !strings.Contains(res.md.Body, "# V1") {
		t.Fatalf("first load body = %q, want V1", res.md.Body)
	}
	if res := loadRemoteDocument(cfg, cache, url, false); !strings.Contains(res.md.Body, "# V1") {
		t.Fatalf("cached load body = %q, want V1", res.md.Body)
	}
	res := loadRemoteDocument(cfg, cache, url, true)
	if res.err != nil || !strings.Contains(res.md.Body, "# V2") {
		t.Fatalf("reload body = %q err = %v, want V2", res.md.Body, res.err)
	}
	if res := loadRemoteDocument(cfg, cache, url, false); !strings.Contains(res.md.Body, "# V2") {
		t.Fatalf("post-reload load body = %q, want the refreshed V2 entry", res.md.Body)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("server hits = %d, want 2 (initial + reload)", got)
	}
}

func TestWebCachePathCannotEscape(t *testing.T) {
	cfg := webCfg()
	cfg.WebCacheDir = t.TempDir()
	for _, raw := range []string{
		"http://h/../../etc/passwd",
		"http://h/%2e%2e/%2e%2e/etc/passwd",
		"http://h/a/../../../b",
		"http://h/..",
	} {
		p, err := webCachePath(cfg, raw)
		if err != nil {
			t.Fatalf("webCachePath(%q): %v", raw, err)
		}
		if !strings.HasPrefix(p, cfg.WebCacheDir+string(os.PathSeparator)) {
			t.Errorf("webCachePath(%q) = %q, escapes the cache root", raw, p)
		}
	}
}

func TestWebFollowExternalFromLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Remote Doc\n\nremote body text\n")
	}))
	defer srv.Close()

	dir := t.TempDir()
	local := filepath.Join(dir, "local.md")
	if err := os.WriteFile(local, []byte("# Local\n\n[web]("+srv.URL+"/doc.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: local, Note: "local.md", Body: string(data)})
	m = followDest(t, m, srv.URL+"/doc.md")
	if m.currentDocument.localPath != srv.URL+"/doc.md" {
		t.Fatalf("landed on %q, want the remote document", m.currentDocument.localPath)
	}
	if m.remoteBase != srv.URL+"/doc.md" {
		t.Errorf("remoteBase = %q, want the final URL", m.remoteBase)
	}
	if !strings.Contains(plainOf(m.cleanContent), "remote body text") {
		t.Error("the remote document did not render")
	}
}

func TestWebFollowRelativeFromRemote(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/dir/other.md", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Other\n")
	})
	mux.HandleFunc("/top.md", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Top\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	base := srv.URL + "/dir/"
	home := markdown{localPath: base, Note: base, Body: "# Home\n\n[next](other.md)\n\n[top](/top.md)\n"}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, home)

	m = followDest(t, m, "other.md")
	if m.currentDocument.localPath != srv.URL+"/dir/other.md" {
		t.Fatalf("relative follow landed on %q, want %q", m.currentDocument.localPath, srv.URL+"/dir/other.md")
	}

	m = installWebDoc(t, webPager(t, webCfg(), 80, 24), home)
	m = followDest(t, m, "/top.md")
	if m.currentDocument.localPath != srv.URL+"/top.md" {
		t.Fatalf("root-relative follow landed on %q, want %q", m.currentDocument.localPath, srv.URL+"/top.md")
	}
}

func TestWebFileLinkFromRemoteIsInert(t *testing.T) {
	// A local file whose content must never be reached from a
	// remote document.
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.md")
	if err := os.WriteFile(secret, []byte("# LOCAL SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	base := srv.URL + "/dir/"
	body := "# Home\n\n[file](file://" + secret + ")\n\n[abs](" + secret + ")\n"
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: base, Note: base, Body: body})

	for _, dest := range []string{"file://" + secret, secret} {
		idx := -1
		for i, l := range m.links {
			if l.dest == dest {
				idx = i
			}
		}
		if idx < 0 {
			t.Fatalf("link %q not in the table", dest)
		}
		m.selIdx = idx
		cmd, ok := m.followSelected()
		if !ok {
			t.Fatalf("follow of %q not consumed", dest)
		}
		// The file: destination reports itself inert without a
		// load. The absolute local path resolves against the
		// remote base (a root-relative reference), so its load
		// runs — against the server, which 404s — and fails
		// there. Neither reaches the local file.
		if cmd != nil && dest != "file://"+secret {
			if failed, isFail := runCmd(t, cmd).(webLoadFailedMsg); isFail {
				m, _ = m.update(failed)
			} else {
				t.Fatalf("follow of %q produced a non-failure message", dest)
			}
		}
		if m.renderedPath != base {
			t.Errorf("follow of %q navigated to %q", dest, m.renderedPath)
		}
		if strings.Contains(plainOf(m.cleanContent), "LOCAL SECRET") {
			t.Errorf("follow of %q opened the local file", dest)
		}
		if dest == "file://"+secret {
			if m.state != pagerStateStatusMessage || !strings.Contains(m.statusMessage, "from a remote document") {
				t.Errorf("file: follow state = %v message = %q, want the inert report", m.state, m.statusMessage)
			}
			m.state = pagerStateBrowse
		}
	}
}

func TestWebFollowFailureNoNavigation(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local.md")
	body := "# Local\n\n[dead](http://127.0.0.1:1/nope.md)\n"
	if err := os.WriteFile(local, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: local, Note: "local.md", Body: body})
	histLen := len(m.hist)

	idx := -1
	for i, l := range m.links {
		if l.dest == "http://127.0.0.1:1/nope.md" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("the dead link is not in the table")
	}
	m.selIdx = idx
	cmd, ok := m.followSelected()
	if !ok || cmd == nil {
		t.Fatal("the follow was not consumed as a load command")
	}
	msg := runCmd(t, cmd)
	failed, isFail := msg.(webLoadFailedMsg)
	if !isFail {
		t.Fatalf("command produced %T, want webLoadFailedMsg", msg)
	}
	m, _ = m.update(failed)
	if m.state != pagerStateStatusMessage {
		t.Errorf("state = %v, want a status message", m.state)
	}
	if m.renderedPath != local || len(m.hist) != histLen {
		t.Errorf("the failure navigated: renderedPath = %q, history = %d stops", m.renderedPath, len(m.hist))
	}
}

func TestWebHistoryRestoreFailureDropsStop(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "local.md")
	if err := os.WriteFile(local, []byte("# Local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: local, Note: "local.md", Body: "# Local\n"})
	dead := "http://127.0.0.1:1/dead.md"
	m.hist = append(m.hist, histEntry{path: dead, note: dead, sel: -1})

	cmd, ok := m.historyMove(1)
	if !ok || cmd == nil {
		t.Fatal("historyMove to a remote stop produced no load command")
	}
	msg := runCmd(t, cmd)
	failed, isFail := msg.(webLoadFailedMsg)
	if !isFail {
		t.Fatalf("command produced %T, want webLoadFailedMsg", msg)
	}
	m, _ = m.update(failed)
	if len(m.hist) != 1 || m.histIdx != 0 {
		t.Errorf("history = %d stops at %d, want the dead stop dropped (1 stop at 0)", len(m.hist), m.histIdx)
	}
	if m.renderedPath != local {
		t.Errorf("renderedPath = %q, want the surviving local document", m.renderedPath)
	}
}

func TestWebRemoteStopSurvivesSessionAndRestoresFromCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Cached Page\n")
	}))

	cfg := webCfg()
	cfg.WebCache = "disk"
	cfg.WebCacheDir = t.TempDir()
	cfg.StateFile = filepath.Join(t.TempDir(), "zogg-state.json")
	cache := newWebCache()
	page := srv.URL + "/page.md"

	res := loadRemoteDocument(cfg, cache, page, false)
	if res.err != nil {
		t.Fatalf("load failed: %v", res.err)
	}

	m := webPager(t, cfg, 80, 24)
	m.currentDocument = res.md
	m.remoteBase = page
	m.renderedPath = page
	m.renderedNote = page
	m.hist = []histEntry{{path: page, note: page, sel: -1}}
	m.histIdx = 0
	m.saveSession()

	sess := loadSession(cfg.StateFile)
	if sess == nil {
		t.Fatal("the session did not survive save/load")
	}
	found := false
	for _, stop := range sess.Stops {
		if stop.Path == page {
			found = true
		}
	}
	if !found {
		t.Fatalf("the remote stop was dropped by loadSession: %+v", sess.Stops)
	}

	// With the server down, the stop restores from the disk
	// cache.
	srv.Close()
	msg := runCmd(t, m.openRemoteCmd(page, false))
	open, isOpen := msg.(openDocMsg)
	if !isOpen {
		t.Fatalf("restore produced %T, want openDocMsg (from cache)", msg)
	}
	if !strings.Contains(open.md.Body, "# Cached Page") {
		t.Errorf("restored body = %q, want the cached page", open.md.Body)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("server hits = %d, want 1 (the restore came from cache)", got)
	}
}

func TestWebResumeFailureDropsStopAndFallsToNext(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "survivor.md")
	if err := os.WriteFile(local, []byte("# Survivor\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dead := "http://127.0.0.1:1/dead.md"
	m := webPager(t, webCfg(), 80, 24)
	m.pendingSession = &sessionState{
		Version: sessionVersion,
		Stops: []sessionStop{
			{Path: dead, Note: dead, Sel: -1},
			{Path: local, Note: "survivor.md", Sel: -1},
		},
		Index: 0,
	}
	cmd := m.handleWebLoadFailure(webLoadFailedMsg{url: dead, err: fmt.Errorf("connection refused")})
	if cmd == nil {
		t.Fatal("the resume failure produced no follow-up load")
	}
	msg := runCmd(t, cmd)
	open, isOpen := msg.(openDocMsg)
	if !isOpen {
		t.Fatalf("follow-up produced %T, want openDocMsg for the surviving stop", msg)
	}
	if open.md.localPath != local {
		t.Errorf("fell to %q, want the surviving local stop %q", open.md.localPath, local)
	}
	if len(m.pendingSession.Stops) != 1 || m.pendingSession.Stops[0].Path != local {
		t.Errorf("pending session = %+v, want only the survivor", m.pendingSession.Stops)
	}
}

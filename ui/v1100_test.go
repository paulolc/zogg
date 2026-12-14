package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Tests for the v1.10.0 round: external renderer command lines
// and configurable timeouts (B3/B14 amendment), the status-bar
// loading spinner with Esc cancel, view source (B19), and
// print location on exit (B20).

var (
	kV    = tea.KeyPressMsg{Code: 'v', Text: "v"}
	kPgDn = tea.KeyPressMsg{Code: tea.KeyPgDown}
	kPgUp = tea.KeyPressMsg{Code: tea.KeyPgUp}
)

func TestSplitCommandLine(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"figurehead", []string{"figurehead"}},
		{"mdream --origin", []string{"mdream", "--origin"}},
		{"figurehead convert --color never", []string{"figurehead", "convert", "--color", "never"}},
		{"/home/u/bin/my script.sh", []string{"/home/u/bin/my", "script.sh"}},
		{`"/home/u/my dir/conv" --flag`, []string{"/home/u/my dir/conv", "--flag"}},
		{`'/home/u/my dir/conv' --flag`, []string{"/home/u/my dir/conv", "--flag"}},
		{`/home/u/my\ dir/conv --flag`, []string{"/home/u/my dir/conv", "--flag"}},
		{`conv --title="a \"quoted\" title"`, []string{"conv", `--title=a "quoted" title`}},
		{`conv 'it'\''s'`, []string{"conv", "it's"}},
		{"  spaced   out\twords  ", []string{"spaced", "out", "words"}},
		{"", nil},
		{"   ", nil},
		{`""`, []string{""}},
	}
	for _, c := range cases {
		got, err := splitCommandLine(c.in)
		if err != nil {
			t.Errorf("splitCommandLine(%q) error: %v", c.in, err)
			continue
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("splitCommandLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, in := range []string{`conv "unterminated`, `conv 'unterminated`, `conv trailing\`} {
		if _, err := splitCommandLine(in); err == nil {
			t.Errorf("splitCommandLine(%q) succeeded, want an error", in)
		}
	}
}

func TestRendererTimeout(t *testing.T) {
	if got := rendererTimeout(0); got != 15*time.Second {
		t.Errorf("rendererTimeout(0) = %v, want 15s", got)
	}
	if got := rendererTimeout(-5); got != 15*time.Second {
		t.Errorf("rendererTimeout(-5) = %v, want 15s", got)
	}
	if got := rendererTimeout(30); got != 30*time.Second {
		t.Errorf("rendererTimeout(30) = %v, want 30s", got)
	}
	if got := rendererTimeout(1); got != time.Second {
		t.Errorf("rendererTimeout(1) = %v, want 1s", got)
	}
}

// writeArgStub creates a converter stub that requires its first
// argument to be --origin and its second the page URL, records
// both, and prints fixed Markdown.
func writeArgStub(t *testing.T) (cmd, argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	cmd = filepath.Join(dir, "stub-converter")
	script := "#!/bin/sh\n" +
		"printf '%s|%s' \"$1\" \"$2\" > " + argsFile + "\n" +
		"cat > /dev/null\n" +
		"printf '# Converted\\n\\nconverted body\\n'\n"
	if err := os.WriteFile(cmd, []byte(script), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	return cmd, argsFile
}

func TestHTMLConverterCommandLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body>page</body></html>")
	}))
	defer srv.Close()

	stub, argsFile := writeArgStub(t)
	cfg := webCfg()
	cfg.HTMLConverter = stub + " --origin"
	res := loadRemoteDocument(cfg, newWebCache(), srv.URL+"/page", false)
	if res.err != nil {
		t.Fatalf("load with a command-line converter failed: %v", res.err)
	}
	if !strings.Contains(res.md.Body, "converted body") {
		t.Errorf("converted body = %q", res.md.Body)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--origin|" + srv.URL + "/page"; string(args) != want {
		t.Errorf("converter argv = %q, want %q (own argument, then final URL last)", args, want)
	}
}

func TestHTMLConverterTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html></html>")
	}))
	defer srv.Close()

	dir := t.TempDir()
	stub := filepath.Join(dir, "slow-converter")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nsleep 5\nprintf '# Late\\n'\n"), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	cfg := webCfg()
	cfg.HTMLConverter = stub
	cfg.HTMLConverterTimeout = 1
	start := time.Now()
	res := loadRemoteDocument(cfg, newWebCache(), srv.URL+"/page", false)
	if res.err == nil || !strings.Contains(res.err.Error(), "timed out after 1s") {
		t.Fatalf("slow converter error = %v, want a 1s timeout", res.err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("timeout took %v, want about 1s", elapsed)
	}
}

func TestMermaidArgv(t *testing.T) {
	argv, err := mermaidArgv("figurehead")
	if err != nil || fmt.Sprint(argv) != fmt.Sprint([]string{"figurehead", "convert", "--color", "never"}) {
		t.Errorf("bare program argv = %q, %v; want the legacy appended arguments", argv, err)
	}
	argv, err = mermaidArgv("/opt/my renderer/fig convert --color never")
	if err != nil || fmt.Sprint(argv) != fmt.Sprint([]string{"/opt/my", "renderer/fig", "convert", "--color", "never"}) {
		t.Errorf("command line argv = %q, %v; want verbatim words", argv, err)
	}
	argv, err = mermaidArgv(`"/opt/my renderer/fig" --flag`)
	if err != nil || fmt.Sprint(argv) != fmt.Sprint([]string{"/opt/my renderer/fig", "--flag"}) {
		t.Errorf("quoted command line argv = %q, %v; want verbatim", argv, err)
	}
}

// writeArgsRenderer creates a mermaid stub recording its argv,
// one invocation per line, and printing fixed art.
func writeArgsRenderer(t *testing.T) (cmd, argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	cmd = filepath.Join(dir, "stub-renderer")
	script := "#!/bin/sh\ncat > /dev/null\necho \"$@\" >> " + argsFile + "\nprintf 'ART\\n'\n"
	if err := os.WriteFile(cmd, []byte(script), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	return cmd, argsFile
}

func TestMermaidCommandLineAndCacheKey(t *testing.T) {
	stub, argsFile := writeArgsRenderer(t)
	cacheDir := t.TempDir()

	// Bare path: legacy arguments appended.
	m := mermaidPager(stub, cacheDir)
	if out, _ := m.substituteMermaidDiagrams(mermaidDoc); !strings.Contains(out, "ART") {
		t.Fatalf("bare-path renderer did not substitute:\n%s", out)
	}
	// Same command again: cache hit, no new invocation.
	m = mermaidPager(stub, cacheDir)
	_, _ = m.substituteMermaidDiagrams(mermaidDoc)
	// Command line with arguments: verbatim, and a different
	// cache key, so it runs again despite the cached diagram.
	m = mermaidPager(stub+" --flag x", cacheDir)
	if out, _ := m.substituteMermaidDiagrams(mermaidDoc); !strings.Contains(out, "ART") {
		t.Fatalf("command-line renderer did not substitute:\n%s", out)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("renderer invocations = %q, want 2 (bare, then command line; the repeat cached)", lines)
	}
	if lines[0] != "convert --color never" {
		t.Errorf("bare-path argv = %q, want the legacy arguments", lines[0])
	}
	if lines[1] != "--flag x" {
		t.Errorf("command-line argv = %q, want verbatim", lines[1])
	}
}

func TestMermaidRendererTimeout(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "slow-renderer")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nsleep 5\nprintf 'ART\\n'\n"), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	m := mermaidPager(stub, t.TempDir())
	m.common.cfg.MermaidRendererTimeout = 1
	start := time.Now()
	out, _ := m.substituteMermaidDiagrams(mermaidDoc)
	if strings.Contains(out, "ART") || !strings.Contains(out, "graph TD") {
		t.Errorf("timed-out renderer should leave the source block:\n%s", out)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("timeout took %v, want about 1s", elapsed)
	}
}

func TestSpinnerDelayFramesAndSupersede(t *testing.T) {
	tr := &loadTracker{}
	cancelled := false
	l, tick := tr.begin(loadWeb, "Loading http://example.com/", func() { cancelled = true })
	if tick == nil {
		t.Fatal("begin returned no tick command")
	}
	if _, ok := tr.spinnerText(time.Now()); ok {
		t.Error("spinner visible before the appearance delay")
	}
	l.started = time.Now().Add(-spinnerDelay - time.Millisecond)
	text, ok := tr.spinnerText(time.Now())
	if !ok || text != "| Loading http://example.com/" {
		t.Errorf("spinner text = %q, %v; want the first frame and label", text, ok)
	}
	if next := tr.tick(l.id); next == nil {
		t.Fatal("tick returned no next tick")
	}
	text, _ = tr.spinnerText(time.Now())
	if !strings.HasPrefix(text, "/ ") {
		t.Errorf("spinner frame after one tick = %q, want the second frame", text)
	}
	if next := tr.tick(l.id + 99); next != nil {
		t.Error("a tick for another load returned a next tick")
	}

	// A render load does not supersede the web load: separate
	// slots, so a resize render cannot cancel a fetch, and the
	// spinner keeps the web load's label.
	lr, _ := tr.begin(loadRender, "Rendering", nil)
	if cancelled || tr.isCancelled(l.id) {
		t.Error("a render load cancelled the web load")
	}
	if tr.current() != l {
		t.Error("spinner does not prefer the web load")
	}
	tr.end(lr.id)

	// A second load of the same kind supersedes the first:
	// cancelled, result dropped, spinner now the second load's.
	l2, _ := tr.begin(loadWeb, "Loading http://example.com/other", nil)
	if !cancelled {
		t.Error("superseding did not cancel the first load")
	}
	if !tr.isCancelled(l.id) || tr.isCancelled(l2.id) || tr.isCancelled(0) {
		t.Error("cancelled bookkeeping wrong")
	}
	// Ending the superseded load does not clear its successor.
	tr.end(l.id)
	if tr.current() != l2 {
		t.Error("ending a superseded load cleared the current one")
	}
	tr.end(l2.id)
	if tr.current() != nil {
		t.Error("ending the current load did not clear it")
	}
	if _, ok := tr.spinnerText(time.Now().Add(time.Hour)); ok {
		t.Error("spinner visible with no load in flight")
	}
}

// blockingServer serves Markdown only when released; a
// cancelled request unblocks it through the request context.
func blockingServer(t *testing.T) (*httptest.Server, chan struct{}) {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/markdown")
		fmt.Fprint(w, "# Slow\n")
	}))
	t.Cleanup(srv.Close)
	return srv, release
}

// driveLoadCmd executes a tracked load's work command (not its
// spinner tick) in the background, returning the message
// channel.
func driveLoadCmd(t *testing.T, cmd tea.Cmd) chan tea.Msg {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("tracked load command produced %T, want a batch of tick and work", cmd())
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- batch[1]() }()
	return ch
}

func TestEscCancelsWebFollow(t *testing.T) {
	srv, release := blockingServer(t)
	defer close(release)

	dir := t.TempDir()
	local := filepath.Join(dir, "local.md")
	if err := os.WriteFile(local, []byte("# Local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: local, Note: "local.md", Body: "# Local\n"})
	histLen := len(m.hist)

	ch := driveLoadCmd(t, m.openRemoteCmd(srv.URL+"/slow.md", false))
	// The spinner shows once the delay passes.
	m.loads().current().started = time.Now().Add(-time.Second)
	if view := plainOf(m.View()); !strings.Contains(view, "Loading "+srv.URL+"/slow.md") {
		t.Errorf("status bar during load lacks the spinner label:\n%s", view)
	}

	m, cmd := m.update(kEsc)
	if cmd != nil {
		t.Errorf("Esc cancel returned a command %T, want landing in place", cmd())
	}
	if m.loads().current() != nil {
		t.Error("loading state not cleared by Esc")
	}
	if m.renderedPath != local || len(m.hist) != histLen {
		t.Errorf("cancel navigated: renderedPath %q, history %d stops", m.renderedPath, len(m.hist))
	}

	// The cancelled load's failure arrives and is dropped: no
	// status message, no navigation.
	msg := <-ch
	failed, isFail := msg.(webLoadFailedMsg)
	if !isFail {
		t.Fatalf("cancelled load produced %T, want webLoadFailedMsg", msg)
	}
	m, _ = m.update(failed)
	if m.state == pagerStateStatusMessage {
		t.Errorf("cancelled load surfaced status message %q", m.statusMessage)
	}
	if m.renderedPath != local {
		t.Errorf("cancelled load navigated to %q", m.renderedPath)
	}
}

func TestEscCancelsStartupURLLoad(t *testing.T) {
	srv, release := blockingServer(t)
	defer close(release)

	cfg := webCfg()
	cfg.Path = srv.URL + "/slow.md"
	tm := newModel(cfg, "")
	mm, ok := tm.(model)
	if !ok {
		t.Fatalf("newModel returned %T", tm)
	}
	m := mm.pager
	m.setSize(80, 24)
	ch := driveLoadCmd(t, m.openRemoteCmd(srv.URL+"/slow.md", false))

	m, cmd := m.update(kEsc)
	if cmd == nil {
		t.Fatal("Esc on the startup load returned no command, want exit to the listing")
	}
	if _, isExit := cmd().(exitPagerMsg); !isExit {
		t.Fatalf("Esc on the startup load produced %T, want exitPagerMsg", cmd())
	}
	if m.pendingRemoteResume != "" {
		t.Errorf("pendingRemoteResume = %q, want cleared", m.pendingRemoteResume)
	}
	<-ch // the cancelled fetch ends
}

// The first WindowSizeMsg arrives while a startup URL load is
// in flight. Its resize render must neither cancel the fetch
// nor render the placeholder into a history stop: the load
// lands normally afterwards. (Found by PTY verification: the
// single-slot tracker let the resize render supersede the web
// load, leaving an empty pager.)
func TestResizeDuringStartupLoadKeepsLoad(t *testing.T) {
	srv, release := blockingServer(t)

	cfg := webCfg()
	cfg.Path = srv.URL + "/slow.md"
	tm := newModel(cfg, "")
	mm, ok := tm.(model)
	if !ok {
		t.Fatalf("newModel returned %T", tm)
	}
	m := mm.pager
	m.setSize(80, 24)
	ch := driveLoadCmd(t, m.openRemoteCmd(srv.URL+"/slow.md", false))

	m, cmd := m.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if cmd != nil {
		t.Errorf("resize during the startup load returned a command, want none (no placeholder render)")
	}
	if m.loads().web == nil {
		t.Fatal("resize cancelled the startup web load")
	}
	if m.renderedPath != "" || len(m.hist) != 0 {
		t.Errorf("placeholder rendered: renderedPath %q, history %d stops", m.renderedPath, len(m.hist))
	}

	close(release)
	msg := <-ch
	open, isOpen := msg.(openDocMsg)
	if !isOpen {
		t.Fatalf("startup load produced %T, want openDocMsg", msg)
	}
	m, cmd = m.update(open)
	if cmd == nil {
		t.Fatal("landed startup load returned no render command")
	}
	m, _ = m.update(runCmd(t, cmd))
	if m.renderedPath != srv.URL+"/slow.md" {
		t.Errorf("renderedPath = %q, want the startup URL", m.renderedPath)
	}
	if len(m.hist) != 1 {
		t.Errorf("history = %d stops, want 1", len(m.hist))
	}
}

func TestEscCancelsHistoryRestoreKeepsStop(t *testing.T) {
	srv, release := blockingServer(t)
	defer close(release)

	dir := t.TempDir()
	local := filepath.Join(dir, "local.md")
	if err := os.WriteFile(local, []byte("# Local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: local, Note: "local.md", Body: "# Local\n"})
	remote := srv.URL + "/slow.md"
	m.hist = append(m.hist, histEntry{path: remote, note: remote, sel: -1})

	cmd, ok := m.historyMove(1)
	if !ok || cmd == nil {
		t.Fatal("historyMove to the remote stop produced no load")
	}
	ch := driveLoadCmd(t, cmd)
	m, _ = m.update(kEsc)
	if m.histIdx != 0 || len(m.hist) != 2 {
		t.Errorf("after cancel: history %d stops at %d, want both stops kept, back at 0", len(m.hist), m.histIdx)
	}
	if m.pendingRestore != nil {
		t.Error("pendingRestore not cleared by cancel")
	}
	if m.renderedPath != local {
		t.Errorf("renderedPath = %q, want the document landed back on", m.renderedPath)
	}
	msg := <-ch
	m, _ = m.update(msg)
	if m.state == pagerStateStatusMessage {
		t.Errorf("cancelled restore surfaced status message %q", m.statusMessage)
	}
	if len(m.hist) != 2 {
		t.Errorf("cancelled restore dropped its stop: %d stops", len(m.hist))
	}
}

func TestEscCancelsNavigationRender(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	b := filepath.Join(dir, "b.md")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("# Doc\n\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{localPath: a, Note: "a.md", Body: "# Doc\n\nbody\n"})

	m, renderCmd := m.update(openDocMsg{md: markdown{localPath: b, Note: "b.md", Body: "# Doc\n\nbody\n"}})
	if m.currentDocument.localPath != b {
		t.Fatalf("currentDocument = %q, want b.md before the render lands", m.currentDocument.localPath)
	}
	m, _ = m.update(kEsc)
	if m.currentDocument.localPath != a {
		t.Errorf("after Esc, currentDocument = %q, want back on a.md", m.currentDocument.localPath)
	}
	// The cancelled render's result is dropped.
	msg := runCmd(t, renderCmd)
	rendered, isRendered := msg.(contentRenderedMsg)
	if !isRendered {
		t.Fatalf("render produced %T", msg)
	}
	m, _ = m.update(rendered)
	if m.renderedPath != a {
		t.Errorf("cancelled render installed: renderedPath = %q, want a.md", m.renderedPath)
	}
}

// sourceDoc writes a document with frontmatter, a heading, a
// link, a mermaid fence and enough lines to page through.
func sourceDoc(t *testing.T) (dir, path, body string) {
	t.Helper()
	dir = t.TempDir()
	var sb strings.Builder
	sb.WriteString("---\ntitle: Source Test\n---\n\n# Heading\n\nSee [the link](other.md).\n\n```mermaid\ngraph TD\n  A --> B\n```\n\n```\n" + strings.Repeat("w", 150) + "\n```\n\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&sb, "Source line %d with a long tail %s\n\n", i, strings.Repeat("x", 100))
	}
	body = sb.String()
	path = filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path, body
}

func TestViewSourceToggleRestores(t *testing.T) {
	dir, path, body := sourceDoc(t)
	m := renderPagerFor(t, dir, path, "doc.md", 120, 24)
	// A rendered position worth restoring: scrolled, a link
	// selected, panned.
	m.viewport.SetYOffset(3)
	if len(m.links) == 0 {
		t.Fatal("no links in the rendered document")
	}
	m.selIdx = 0
	m.hoff = 5
	m.refreshContent()
	histLen := len(m.hist)

	m, _ = m.update(kV)
	if !m.sourceView {
		t.Fatal("v did not enter source view")
	}
	// v2.4.8: entry lands near the rendered position, not
	// necessarily the top; rendered YOffset 3 is near the
	// start, so the source landing is too.
	if m.viewport.YOffset() > 6 {
		t.Errorf("source view YOffset = %d, want near the rendered position", m.viewport.YOffset())
	}
	view := plainOf(m.View())
	// The entry position (v2.4.8) may land below the
	// frontmatter; it is in the source lines regardless.
	if !strings.Contains(strings.Join(m.sourceViewLines, "\n"), "title: Source Test") {
		t.Error("source view lacks the frontmatter")
	}
	if !strings.Contains(view, "[the link](other.md)") {
		t.Errorf("source view lacks the authored link syntax:\n%s", view)
	}
	if !strings.Contains(view, "[source] doc.md") {
		t.Errorf("status bar does not indicate source mode:\n%s", view)
	}
	if m.paintTocPanel("x") != "x" {
		t.Error("TOC panel painted over the source view")
	}
	if len(m.hist) != histLen {
		t.Errorf("entering source view changed history: %d stops, want %d", len(m.hist), histLen)
	}

	// PgDn/PgUp scroll the source; the rendered position is
	// untouched behind it.
	m, _ = m.update(kPgDn)
	if m.viewport.YOffset() == 0 {
		t.Error("PgDn did not scroll the source")
	}
	down := m.viewport.YOffset()
	m, _ = m.update(kPgUp)
	if m.viewport.YOffset() >= down {
		t.Errorf("PgUp YOffset = %d, want above %d", m.viewport.YOffset(), down)
	}
	// Long source lines wrap to the text width (v2.4.8), so
	// there is nothing to pan.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.hoff != 0 {
		t.Error("Right panned the wrapped source")
	}

	// Toggle back: the rendered position returns exactly.
	m, _ = m.update(kV)
	if m.sourceView {
		t.Fatal("second v did not leave source view")
	}
	if m.viewport.YOffset() != 3 || m.selIdx != 0 || m.hoff != 5 {
		t.Errorf("restored position = yoff %d sel %d hoff %d, want 3/0/5",
			m.viewport.YOffset(), m.selIdx, m.hoff)
	}
	if len(m.hist) != histLen {
		t.Errorf("source toggle changed history: %d stops, want %d (not a stop)", len(m.hist), histLen)
	}
	_ = body
}

func TestViewSourceEscAndCodeDocument(t *testing.T) {
	dir, path, _ := sourceDoc(t)
	m := renderPagerFor(t, dir, path, "doc.md", 80, 24)
	m, _ = m.update(kV)
	if !m.sourceView {
		t.Fatal("v did not enter source view")
	}
	m, cmd := m.update(kEsc)
	if m.sourceView {
		t.Error("Esc did not leave source view")
	}
	if cmd != nil {
		t.Errorf("Esc leaving source view returned %T, want no navigation", cmd())
	}
	// A second Esc is history Previous: at the oldest stop,
	// the listing.
	_, cmd = m.update(kEsc)
	if cmd == nil {
		t.Fatal("second Esc returned no command")
	}
	if _, isExit := cmd().(exitPagerMsg); !isExit {
		t.Errorf("second Esc produced %T, want exitPagerMsg", cmd())
	}

	// A code document already shows its source: v is a no-op.
	code := filepath.Join(dir, "main.go")
	if err := os.WriteFile(code, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = renderPagerFor(t, dir, code, "main.go", 80, 24)
	m, _ = m.update(kV)
	if m.sourceView {
		t.Error("v entered source view on a code document")
	}
}

func TestViewSourceRemoteAndPiped(t *testing.T) {
	// Remote: the converted Markdown is the source.
	m := webPager(t, webCfg(), 80, 24)
	remote := "http://example.com/page"
	m = installWebDoc(t, m, markdown{localPath: remote, Note: remote, Body: "# Converted\n\nconverted [link](x.md)\n"})
	m, _ = m.update(kV)
	if !m.sourceView {
		t.Fatal("v did not enter source view on a remote document")
	}
	if view := plainOf(m.View()); !strings.Contains(view, "converted [link](x.md)") {
		t.Errorf("remote source view lacks the converted Markdown:\n%s", view)
	}
	m, _ = m.update(kV)

	// Piped: the input as piped, frontmatter included.
	m = webPager(t, webCfg(), 80, 24)
	m = installWebDoc(t, m, markdown{Body: "---\ntitle: Piped\n---\n\n# Piped\n"})
	m, _ = m.update(kV)
	if !m.sourceView {
		t.Fatal("v did not enter source view on piped input")
	}
	if view := plainOf(m.View()); !strings.Contains(view, "title: Piped") {
		t.Errorf("piped source view lacks the frontmatter:\n%s", view)
	}
}

func TestExitLocation(t *testing.T) {
	dir, path, _ := sourceDoc(t)

	// A file: absolute path as opened.
	m := renderPagerFor(t, dir, path, "doc.md", 80, 24)
	m.common.cfg.PrintLocationOnExit = true
	if got := m.exitLocation(); got != path {
		t.Errorf("file exit location = %q, want %q", got, path)
	}

	// An anchor stop appends its fragment.
	m2 := renderPagerFor(t, dir, path, "doc.md", 80, 24)
	if _, ok := m2.jumpToAnchor("heading"); !ok {
		t.Fatal("anchor jump not consumed")
	}
	// The heading is at the top, so the jump may be a no-op;
	// scroll away and jump again to land the stop.
	m2.viewport.SetYOffset(10)
	if _, ok := m2.jumpToAnchor("heading"); !ok {
		t.Fatal("anchor jump not consumed")
	}
	if got := m2.exitLocation(); got != path+"#heading" {
		t.Errorf("anchor exit location = %q, want %q", got, path+"#heading")
	}

	// A remote document: its final URL.
	m3 := webPager(t, webCfg(), 80, 24)
	remote := "http://example.com/page"
	m3 = installWebDoc(t, m3, markdown{localPath: remote, Note: remote, Body: "# Page\n"})
	if got := m3.exitLocation(); got != remote {
		t.Errorf("remote exit location = %q, want %q", got, remote)
	}

	// Piped input prints nothing.
	m4 := webPager(t, webCfg(), 80, 24)
	m4 = installWebDoc(t, m4, markdown{Body: "# Piped\n"})
	if got := m4.exitLocation(); got != "" {
		t.Errorf("piped exit location = %q, want empty", got)
	}

	// The listing prints the browsed directory; the switch
	// off prints nothing; the paintModel wrapper unwraps.
	common := &commonModel{cfg: Config{PrintLocationOnExit: true}, cwd: dir}
	model := model{common: common, state: stateShowStash}
	if got := FinalLocation(model); got != dir {
		t.Errorf("listing exit location = %q, want %q", got, dir)
	}
	if got := FinalLocation(paintModel{inner: model}); got != dir {
		t.Errorf("paintModel exit location = %q, want %q", got, dir)
	}
	common.cfg.PrintLocationOnExit = false
	if got := FinalLocation(model); got != "" {
		t.Errorf("exit location with the switch off = %q, want empty", got)
	}
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/reflow/ansi"
)

// v2.9.3 queue: local HTML files, ssh deep-linking and
// confinement, RESTART in the shell-mode Exit dialog, and
// the navbar box tabs (not walkable, Tab toggles,
// PREVIOUS/TOC renames).

const localHTMLPage = `<html><head><title>Local Page</title></head><body>
<h1>Local Heading</h1>
<p>Body with a <a href="other.html">relative link</a> and
<a href="#sec">fragment</a>.</p>
<h2 id="sec">Section</h2>
<p>More text.</p>
</body></html>`

func TestLocalHTMLConversionRoute(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"page.html", "page.htm", "page.xhtml"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(localHTMLPage), 0o644); err != nil {
			t.Fatal(err)
		}
		body, err := loadLocalDocumentBody(
			Config{HTMLConverter: "native"}, p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(body, "# Local Heading") ||
			!strings.Contains(body, "[relative link](other.html)") {
			t.Errorf("%s converted body missing heading/relative link:\n%s",
				name, body)
		}
	}
	// (Listing patterns removed with the stash, v2.16.0.)
	// An external converter wins, as on the web route.
	script := filepath.Join(dir, "conv.sh")
	if err := os.WriteFile(script,
		[]byte("#!/bin/sh\ncat >/dev/null\necho '# From Converter'\n"),
		0o755); err != nil {
		t.Fatal(err)
	}
	body, err := loadLocalDocumentBody(
		Config{HTMLConverter: script}, filepath.Join(dir, "page.html"))
	if err != nil || !strings.Contains(body, "# From Converter") {
		t.Errorf("external converter body = %q, err %v", body, err)
	}
	// html_converter empty disables HTML loading.
	if _, err := loadLocalDocumentBody(Config{},
		filepath.Join(dir, "page.html")); err == nil ||
		!strings.Contains(err.Error(), "no converter") {
		t.Errorf("disabled converter err = %v, want no-converter refusal", err)
	}
}

func TestLocalHTMLOpenDialogAndFollow(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page, []byte(localHTMLPage), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark",
		Path: dir, HTMLConverter: "native"}
	// Open dialog: a local HTML path opens converted.
	m, cmd := submitDialog(t, cfg, "page.html")
	if m.openDlg != nil || cmd == nil {
		t.Fatalf("open page.html: dlg=%v cmd=%v err=%v",
			m.openDlg, cmd, m.openDlg)
	}
	open, ok := cmd().(openDocMsg)
	if !ok || !strings.Contains(open.md.Body, "# Local Heading") {
		t.Fatalf("open command = %T body %q", cmd(), open.md.Body)
	}
	// A followed relative link to an HTML file likewise.
	p := renderCrumbPager(t, "# Doc\n\n[go](page.html)\n", 120, 30)
	docDir := filepath.Dir(p.currentDocument.localPath)
	if err := os.WriteFile(filepath.Join(docDir, "page.html"),
		[]byte(localHTMLPage), 0o644); err != nil {
		t.Fatal(err)
	}
	p.common.cfg.HTMLConverter = "native"
	p.selIdx = -1
	for i, l := range p.links {
		if l.dest == "page.html" {
			p.selIdx = i
		}
	}
	if p.selIdx < 0 {
		t.Fatal("fixture: page.html link not walkable")
	}
	fcmd, consumed := p.followSelected()
	if !consumed || fcmd == nil {
		t.Fatal("follow page.html not consumed")
	}
	open, ok = fcmd().(openDocMsg)
	if !ok || !strings.Contains(open.md.Body, "# Local Heading") {
		t.Fatalf("follow command = %T body %q", fcmd(), open.md.Body)
	}
}

func TestDeepLinkTarget(t *testing.T) {
	root, outside := shellFixture(t)
	web := Config{ShellMode: true, ShellRoot: root, ShellWeb: true}
	noWeb := Config{ShellMode: true, ShellRoot: root}

	accept := map[string]string{
		"https://example.com/page":     "https://example.com/page",
		"http://127.0.0.1:8080/x.html": "http://127.0.0.1:8080/x.html",
		"doc.md":                       filepath.Join(root, "doc.md"),
		"sub/inner.md":                 filepath.Join(root, "sub", "inner.md"),
		filepath.Join(root, "doc.md"):  filepath.Join(root, "doc.md"),
		"sub":                          filepath.Join(root, "sub"),
		"./sub/../doc.md":              filepath.Join(root, "doc.md"),
	}
	for in, want := range accept {
		got, reason := DeepLinkTarget(web, in)
		if reason != "" || got != want {
			t.Errorf("DeepLinkTarget(%q) = %q, %q; want %q", in, got, reason, want)
		}
	}
	refuse := []string{
		"ls", "scp -t .", "rsync --server . .", "",
		"file:///etc/passwd",
		"file://" + filepath.Join(root, "doc.md"),
		"ftp://example.com/x",
		"https://example.com/a b",
		"../outside/secret.md",
		filepath.Join(outside, "secret.md"),
		".hidden/h.md", ".dot.md", "escape.md", // symlink out
		"missing.md", "/etc/passwd", "doc.md;id", "'doc.md'",
	}
	for _, in := range refuse {
		if got, reason := DeepLinkTarget(web, in); reason == "" {
			t.Errorf("DeepLinkTarget(%q) = %q, want refusal", in, got)
		}
	}
	// A URL deep link still respects shell_web.
	if _, reason := DeepLinkTarget(noWeb,
		"https://example.com/"); !strings.Contains(reason, "web fetching is disabled") {
		t.Errorf("URL with shell_web off: reason %q", reason)
	}
	// A path deep link does not need it.
	if _, reason := DeepLinkTarget(noWeb, "doc.md"); reason != "" {
		t.Errorf("path with shell_web off refused: %q", reason)
	}
}

func TestShellFileURLAndOutsideRefusedEverywhere(t *testing.T) {
	root, _ := shellFixture(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark",
		ShellMode: true, ShellRoot: root, HTMLConverter: "native"}
	// Open dialog: file:// and outside paths refused.
	for input, want := range map[string]string{
		"file:///etc/passwd":                      "only http and https",
		"file://" + filepath.Join(root, "doc.md"): "only http and https",
		"../outside/secret.md":                    "outside the served root",
	} {
		m, _ := submitDialog(t, cfg, input)
		if m.openDlg == nil || !strings.Contains(m.openDlg.err, want) {
			t.Errorf("shell open %q: err = %v, want %q", input, m.openDlg, want)
		}
	}
	// Followed links: file:// and outside paths refused.
	p := renderCrumbPager(t,
		"# Doc\n\n[f](file:///etc/passwd) [o](../outside.md)\n", 120, 30)
	p.common.cfg.ShellMode = true
	p.common.cfg.ShellRoot = filepath.Dir(p.currentDocument.localPath)
	for _, dest := range []string{"file:///etc/passwd", "../outside.md"} {
		p.selIdx = -1
		for i, l := range p.links {
			if l.dest == dest {
				p.selIdx = i
			}
		}
		if p.selIdx < 0 {
			t.Fatalf("fixture: %s link not walkable", dest)
		}
		p.statusMessage = ""
		if _, consumed := p.followSelected(); !consumed ||
			!strings.Contains(p.statusMessage, "Cannot open") {
			t.Errorf("follow %s in shell mode: consumed=%v status=%q",
				dest, consumed, p.statusMessage)
		}
	}
}

func TestExitRestartShellOnly(t *testing.T) {
	// Shell mode: EXIT / RESTART / STAY, STAY default,
	// R restarts with ExitRestart.
	m := exitFixture(t, true)
	m2, _ := m.Update(key('q'))
	m = m2.(model)
	if !m.exitDlg || m.exitButton != 2 {
		t.Fatalf("shell exit dialog: dlg=%v button=%d, want STAY (2)",
			m.exitDlg, m.exitButton)
	}
	if view := plainOf(m.View().Content); !strings.Contains(view, "RESTART") {
		t.Errorf("shell exit dialog missing RESTART:\n%s", view)
	}
	m2, cmd := m.Update(key('r'))
	m = m2.(model)
	if cmd == nil || ExitCode(m) != ExitRestart || ExitRestart != 75 {
		t.Errorf("R in shell mode: cmd=%v code=%d, want quit + 75",
			cmd, ExitCode(m))
	}
	// A click on RESTART restarts too.
	m = exitFixture(t, true)
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	box := exitModal(m.common.width, m.exitButton, true)
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	bw := dialogButtonsWidth(ansi.PrintableRuneWidth(box[0])-4, 3)
	m2, cmd = m.Update(tea.MouseClickMsg{
		X: boxX + 2 + (bw + 2) + bw/2, Y: boxY + len(box) - 3,
		Button: tea.MouseLeft,
	})
	m = m2.(model)
	if cmd == nil || ExitCode(m) != ExitRestart {
		t.Errorf("click RESTART: cmd=%v code=%d", cmd, ExitCode(m))
	}
	// Normal mode: no RESTART, R does nothing, code 0.
	m = exitFixture(t, false)
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	if view := plainOf(m.View().Content); strings.Contains(view, "RESTART") {
		t.Errorf("normal exit dialog shows RESTART:\n%s", view)
	}
	m2, cmd = m.Update(key('r'))
	m = m2.(model)
	if cmd != nil || !m.exitDlg || ExitCode(m) != ExitDisconnect {
		t.Errorf("R in normal mode: cmd=%v dlg=%v code=%d",
			cmd, m.exitDlg, ExitCode(m))
	}
}

func TestBoxTabsNotWalkableTabCyclesRegions(t *testing.T) {
	m := renderTocPager(t,
		"# Title\n\n## Alpha\n\nText.\n\n## Beta\n\nMore.\n", 200, 40)
	m.hist = []histEntry{
		{path: "/tmp/a.md", title: "First Doc"},
		{path: m.renderedPath, title: "Title"},
	}
	m.histIdx = 1
	// Box tabs attached to the panel top, TOC showing:
	// tops, labels, junction with TOC open into the panel.
	lines := strings.Split(plainOf(m.View()), "\n")
	// Row 0: BACK/FORWARD at the top-left edge (v2.10.0);
	// the box tabs sit below it and the breadcrumb.
	if !strings.HasPrefix(lines[0], "< BACK") {
		t.Errorf("line 0 = %q, want BACK at the top-left edge", lines[0])
	}
	if !strings.HasPrefix(lines[1], "┌─────────┬─────┐") {
		t.Errorf("line 1 = %q, want tab tops below the buttons row", lines[2])
	}
	if !strings.HasPrefix(lines[2], "│ EXPLORE │ TOC │") {
		t.Errorf("line 2 = %q, want box-tab labels", lines[3])
	}
	if !strings.HasPrefix(lines[3], "├─────────┘     └") {
		t.Errorf("line 3 = %q, want junction, TOC open", lines[4])
	}
	// h opens history; the junction flips.
	m, _ = m.update(key('h'))
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore ||
		m.explore.section != sectionHistory {
		t.Fatalf("h: tab=%v focus=%v section=%q", m.navTab, m.navFocus,
			m.explore.section)
	}
	lines = strings.Split(plainOf(m.View()), "\n")
	if !strings.HasPrefix(lines[3], "│         └─────┴") {
		t.Errorf("history line 3 = %q, want junction, EXPLORE open", lines[4])
	}
	// The tabs are not walk stops: never inverse, and
	// Left/Right move entries <-> PREVIOUS/body, never
	// landing on a tab or flipping the panel.
	if strings.Contains(m.View(), revVideoOn+"HISTORY") ||
		strings.Contains(m.View(), revVideoOn+"TOC") {
		t.Error("tab label inverse video (walkable look)")
	}
	m.moveLink(dirLeft)
	if m.navFocus != navFocusBack || m.navTab != navTabExplore {
		t.Fatalf("left from history entries: focus=%v tab=%v",
			m.navFocus, m.navTab)
	}
	m.moveLink(dirRight)
	if m.navFocus != navFocusExplore || m.navTab != navTabExplore {
		t.Fatalf("right from PREVIOUS: focus=%v tab=%v",
			m.navFocus, m.navTab)
	}
	m.moveLink(dirRight)
	if m.navFocus != navFocusBody || m.navTab != navTabExplore {
		t.Fatalf("right from history entries: focus=%v tab=%v, want body/explore",
			m.navFocus, m.navTab)
	}
	// v2.16.2: Tab cycles focusable groups in one fixed
	// order independent of the selected navbar tab.
	// Walk to BACK, through the sections to HISTORY,
	// then TOC, then MAIN.
	for i := 0; i < 10 && m.navFocus != navFocusBack; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	if m.navFocus != navFocusBack || m.navTab != navTabExplore {
		t.Fatalf("tab cycle to BACK: focus=%v tab=%v", m.navFocus, m.navTab)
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
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.navFocus != navFocusContents || m.navTab != navTabContents {
		t.Fatalf("tab to TOC: focus=%v tab=%v, want TOC",
			m.navFocus, m.navTab)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.navFocus != navFocusBody {
		t.Fatalf("tab to MAIN: focus=%v, want body", m.navFocus)
	}
	// Shift+Tab reverses through TOC to HISTORY;
	// ]/[ switch tabs in the navbar.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.navFocus != navFocusContents {
		t.Fatalf("shift+tab: focus=%v, want TOC", m.navFocus)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.navFocus != navFocusExplore || m.explore.section != sectionHistory {
		t.Fatalf("shift+tab: focus=%v section=%q, want HISTORY",
			m.navFocus, m.explore.section)
	}
	m, _ = m.update(key(']'))
	if m.navTab != navTabContents || m.navFocus != navFocusContents {
		t.Fatalf("]: tab=%v focus=%v, want TOC entries", m.navTab, m.navFocus)
	}
	m, _ = m.update(key('['))
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore ||
		m.explore.section != sectionHistory {
		t.Fatalf("[: tab=%v focus=%v section=%q, want EXPLORE/HISTORY",
			m.navTab, m.navFocus, m.explore.section)
	}
}

func TestPreviousRename(t *testing.T) {
	m := pagerModel{hist: []histEntry{{}, {}, {}}, histIdx: 1}
	out := plainOf(m.navButtonsText())
	if out != "< BACK        FORWARD >" { // one blank cell between (v2.9.9)
		t.Errorf("buttons = %q, want equal-size BACK/FORWARD", out)
	}
	if m.navButtonsWidth() != len(out) {
		t.Errorf("width %d, want %d", m.navButtonsWidth(), len(out))
	}

}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for design B17 (login shell), settled Dec 12, 2026.

func shellFixture(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "root")
	outside = filepath.Join(base, "outside")
	for _, d := range []string{root, filepath.Join(root, "sub"), filepath.Join(root, ".hidden"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "doc.md"):          "# Doc\n\n[out](../outside/secret.md) [web](https://example.com) [mail](mailto:a@b.c)\n",
		filepath.Join(root, "sub", "inner.md"): "# Inner\n",
		filepath.Join(root, ".hidden", "h.md"): "# Hidden\n",
		filepath.Join(root, ".dot.md"):         "# Dot\n",
		filepath.Join(outside, "secret.md"):    "# Secret\n",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "escape.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "sub", "inner.md"), filepath.Join(root, "alias.md")); err != nil {
		t.Fatal(err)
	}
	return root, outside
}

func TestShellConfinement(t *testing.T) {
	root, outside := shellFixture(t)
	cfg := Config{ShellMode: true, ShellRoot: root}

	served := []string{
		filepath.Join(root, "doc.md"),
		filepath.Join(root, "sub", "inner.md"),
		filepath.Join(root, "alias.md"), // symlink staying inside
		root,
	}
	for _, p := range served {
		if !cfg.servedPath(p) {
			t.Errorf("servedPath(%q) = false, want true", p)
		}
	}
	refused := []string{
		filepath.Join(outside, "secret.md"),
		filepath.Join(root, "..", "outside", "secret.md"), // traversal
		filepath.Join(root, "escape.md"),                  // symlink out
		filepath.Join(root, ".hidden", "h.md"),            // hidden dir
		filepath.Join(root, ".dot.md"),                    // hidden file
		"/etc/passwd",
	}
	for _, p := range refused {
		if cfg.servedPath(p) {
			t.Errorf("servedPath(%q) = true, want false", p)
		}
	}
	// Outside shell mode everything is served.
	if !(Config{}).servedPath("/etc/passwd") {
		t.Error("non-shell servedPath refused")
	}
	// Web defaults off in shell mode, on with shell_web.
	if cfg.webAllowed() {
		t.Error("web allowed in shell mode by default")
	}
	cfg.ShellWeb = true
	if !cfg.webAllowed() {
		t.Error("shell_web did not allow web")
	}
}

func shellPager(t *testing.T, root string) pagerModel {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, "doc.md"))
	if err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled: true, GlamourStyle: "dark",
			GlamourMaxWidth: 80, MaxIndent: 50, Breadcrumb: true,
			ShellMode: true, ShellRoot: root,
		},
		styles: newStyles(true), width: 100, height: 24, cwd: root,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{
		localPath: filepath.Join(root, "doc.md"), Note: "doc.md", Body: string(body),
	}
	m.setSize(100, 24)
	b, err := glamourRender(m, string(body))
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin,
		srcMap: b.srcMap, srcLines: b.srcLines, width: m.viewport.Width(),
	})
	return m
}

func TestShellRestrictions(t *testing.T) {
	root, _ := shellFixture(t)
	m := shellPager(t, root)

	// e opens EXPLORE (v2.12.1; no editor shortcut);
	// e again collapses it back to the body. Save As
	// stays disabled in shell mode.
	m, _ = m.update(key('e'))
	if m.navTab != navTabExplore || m.navFocus != navFocusExplore {
		t.Errorf("e: tab=%v focus=%v, want EXPLORE", m.navTab, m.navFocus)
	}
	m, _ = m.update(key('e'))
	if m.navFocus != navFocusBody {
		t.Errorf("e again: focus=%v, want body", m.navFocus)
	}
	m, _ = m.update(key('s'))
	if m.saveAs != nil || !strings.Contains(m.statusMessage, "Save As is disabled") {
		t.Errorf("s opened Save As or wrong status %q", m.statusMessage)
	}

	// Following the outside link does not resolve.
	for i, l := range m.links {
		if strings.Contains(l.dest, "secret") {
			m.selIdx = i
		}
	}
	m, _ = m.update(kEnter)
	if !strings.Contains(m.statusMessage, "Cannot open") {
		t.Errorf("outside link status = %q", m.statusMessage)
	}
	if m.currentDocument.Note != "doc.md" {
		t.Error("outside link navigated")
	}

	// Web link inert while shell_web is off; mailto inert.
	for i, l := range m.links {
		if strings.HasPrefix(l.dest, "https://") {
			m.selIdx = i
		}
	}
	m, _ = m.update(kEnter)
	if !strings.Contains(m.statusMessage, "Web fetching is disabled") {
		t.Errorf("web link status = %q", m.statusMessage)
	}
	for i, l := range m.links {
		if strings.HasPrefix(l.dest, "mailto:") {
			m.selIdx = i
		}
	}
	m, _ = m.update(kEnter)
	if !strings.Contains(m.statusMessage, "in shell mode") {
		t.Errorf("mailto status = %q", m.statusMessage)
	}
}

func TestShellExitConfirm(t *testing.T) {
	root, _ := shellFixture(t)
	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark",
		ShellMode: true, ShellRoot: root, Resume: false,
	}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 100, 24

	// q asks first — the same EXIT dialog as normal mode
	// (v2.4.5), no logoff wording.
	m2, cmd := m.Update(key('q'))
	m = m2.(model)
	if !m.exitDlg || cmd != nil {
		t.Fatalf("q did not ask (exitDlg=%v cmd=%v)", m.exitDlg, cmd)
	}
	if view := plainOf(m.View().Content); !strings.Contains(view, "Exit Zogg?") ||
		!strings.Contains(view, "STAY") || strings.Contains(view, "Log off") {
		t.Errorf("exit dialog missing: %q", view)
	}
	// S stays.
	m2, _ = m.Update(key('s'))
	m = m2.(model)
	if m.exitDlg {
		t.Error("S did not stay")
	}
	// q then E exits.
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	_, cmd = m.Update(key('e'))
	if cmd == nil {
		t.Error("E did not exit")
	}
	// Print-on-exit suppressed.
	if loc := m.exitLocation(); loc != "" {
		t.Errorf("exitLocation = %q in shell mode, want empty", loc)
	}
}

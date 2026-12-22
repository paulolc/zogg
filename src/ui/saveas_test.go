package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B16 (Save As), settled Dec 12, 2026.

const saveBody = `# Mixed Case Title

Some prose with [a link](https://example.com/page).

| Name | Value |
| ---- | ----- |
| one  | 1     |
| two  | 2     |

` + "```mermaid\ngraph TD\n  A --> B\n```\n"

func TestSaveAsDefaultsAndToggle(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 100, 24)
	dir := filepath.Dir(m.currentDocument.localPath)

	// Document view: rendered form armed, .txt default in the
	// document's own directory.
	m, _ = m.update(key('s'))
	if m.saveAs == nil {
		t.Fatal("s did not open the Save As dialog")
	}
	if !m.saveAs.rendered {
		t.Error("document view should arm the rendered form")
	}
	if got, want := m.saveAs.input.Value(), filepath.Join(dir, "doc.txt"); got != want {
		t.Errorf("default target = %q, want %q", got, want)
	}
	// The dialog is a centred modal naming the form in
	// CAPS in its top border (v2.4.5).
	if view := plainOf(m.View()); !strings.Contains(view, "SAVE RENDERED") {
		t.Errorf("dialog modal missing from view: %q", view)
	}
	// R12/R18: Tab moves focus to the form radio, it does
	// not toggle; Space/Right there toggles, extension
	// following.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.saveAs.focus != saveFocusForm || !m.saveAs.rendered {
		t.Errorf("Tab: focus=%d rendered=%v, want form focus, still rendered",
			m.saveAs.focus, m.saveAs.rendered)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeySpace})
	if m.saveAs.rendered {
		t.Error("Space on the form radio did not toggle to source form")
	}
	if got, want := m.saveAs.input.Value(), filepath.Join(dir, "doc.md"); got != want {
		t.Errorf("source target = %q, want %q", got, want)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.saveAs.rendered || !strings.HasSuffix(m.saveAs.input.Value(), "doc.txt") {
		t.Errorf("Right back: rendered=%v target=%q", m.saveAs.rendered, m.saveAs.input.Value())
	}
	// Tab onward reaches the buttons, never the form toggle.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.saveAs.focus != saveFocusButtons || !m.saveAs.rendered {
		t.Errorf("Tab to buttons: focus=%d rendered=%v", m.saveAs.focus, m.saveAs.rendered)
	}
	// Esc cancels, writing nothing.
	m, _ = m.update(kEsc)
	if m.saveAs != nil {
		t.Error("Esc did not cancel the dialog")
	}
	if _, err := os.Stat(filepath.Join(dir, "doc.txt")); !os.IsNotExist(err) {
		t.Error("cancelled dialog wrote a file")
	}

	// Source view: source form armed (no cached draft:
	// v2.16.3 cache would restore the cancelled contents).
	m.common.dialogCache().saveAs = nil
	m.enterSourceView()
	m, _ = m.update(key('s'))
	if m.saveAs == nil || m.saveAs.rendered {
		t.Error("source view should arm the source form")
	}
	m, _ = m.update(kEsc)
	m.exitSourceView()
}

func TestSaveAsRenderedPreservesTextual(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 100, 24)
	dir := filepath.Dir(m.currentDocument.localPath)
	target := filepath.Join(dir, "doc.txt")

	m, _ = m.update(key('s'))
	m, _ = m.update(kEnter)
	if m.saveAs != nil {
		t.Fatal("dialog still open after Enter")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	// No escapes at all.
	if strings.Contains(got, "\x1b") {
		t.Errorf("rendered save carries escapes: %q", got)
	}
	// Caps preserved, table frame preserved, link text kept.
	for _, want := range []string{"MIXED CASE TITLE", "┏", "┃", "┗", "a link"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered save lacks %q:\n%s", want, got)
		}
	}
	// Centring margin removed: the heading starts its line
	// (section indentation inside the column may remain, the
	// 10-cell margin may not).
	for _, ln := range strings.Split(got, "\n") {
		if strings.Contains(ln, "MIXED CASE TITLE") &&
			strings.HasPrefix(ln, strings.Repeat(" ", 10)) {
			t.Errorf("margin not removed: %q", ln)
		}
		if ln != strings.TrimRight(ln, " ") {
			t.Errorf("trailing padding kept: %q", ln)
		}
	}
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("rendered save should end with one newline: %q", got[len(got)-10:])
	}
	// Status bar confirms, naming the path.
	if m.state != pagerStateStatusMessage || !strings.Contains(m.statusMessage, target) {
		t.Errorf("status = %q, want Saved %s", m.statusMessage, target)
	}
}

func TestSaveAsSourceAndOverwrite(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 100, 24)
	dir := filepath.Dir(m.currentDocument.localPath)
	target := filepath.Join(dir, "copy.md")

	m, _ = m.update(key('s'))
	// Tab to the form radio, Space toggles to source (R18).
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeySpace})
	m.saveAs.input.SetValue(target)
	m, _ = m.update(kEnter)
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != saveBody {
		t.Errorf("source save = %q, want the document source", data)
	}

	// Saving again over it asks first; n returns to editing,
	// nothing written.
	if err := os.WriteFile(target, []byte("sentinel"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ = m.update(key('s'))
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeySpace})
	m.saveAs.input.SetValue(target)
	m, _ = m.update(kEnter)
	if m.saveAs == nil || !m.saveAs.overwrite {
		t.Fatal("existing target did not prompt overwrite")
	}
	if view := plainOf(m.View()); !strings.Contains(view, "OVERWRITE") ||
		!strings.Contains(view, "CANCEL") {
		t.Errorf("overwrite buttons missing: %q", view)
	}
	// CANCEL is the default: Enter returns to editing.
	m, _ = m.update(kEnter)
	if m.saveAs == nil || m.saveAs.overwrite {
		t.Error("Enter on CANCEL default should return to editing")
	}
	if data, _ := os.ReadFile(target); string(data) != "sentinel" {
		t.Error("declined overwrite wrote the file")
	}
	// Enter again, then O (the OVERWRITE shortcut, buttons
	// focused): written.
	m, _ = m.update(kEnter)
	m, _ = m.update(key('o'))
	if m.saveAs != nil {
		t.Error("dialog still open after overwrite O")
	}
	if data, _ := os.ReadFile(target); string(data) != saveBody {
		t.Error("confirmed overwrite did not write")
	}
}

func TestSaveAsRemoteAndPipedDefaults(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 100, 24)
	cwd := m.common.cwd

	m.remoteBase = "https://example.com/guides/augustine.html"
	dir, stem, ext := m.saveAsDefaultName()
	if dir != cwd || stem != "augustine" || ext != ".md" {
		t.Errorf("remote default = %q %q %q, want cwd/augustine/.md", dir, stem, ext)
	}
	m.remoteBase = "https://example.com/"
	if _, stem, _ := m.saveAsDefaultName(); stem != "index" {
		t.Errorf("remote root stem = %q, want index", stem)
	}

	m.remoteBase = ""
	m.currentDocument.localPath = ""
	dir, stem, ext = m.saveAsDefaultName()
	if dir != cwd || stem != "zogg" || ext != ".md" {
		t.Errorf("piped default = %q %q %q, want cwd/zogg/.md", dir, stem, ext)
	}
}

func TestSaveAsWriteErrorStaysOpen(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 100, 24)
	m, _ = m.update(key('s'))
	m.saveAs.input.SetValue(filepath.Join(m.common.cwd, "no-such-dir", "x.txt"))
	m, _ = m.update(kEnter)
	// R18/R20: the error stays inline in the dialog,
	// focus back on the field; nothing closes.
	if m.saveAs == nil {
		t.Fatal("failed write closed the dialog")
	}
	if !strings.Contains(m.saveAs.err, "no such directory") {
		t.Errorf("inline error = %q, want no-such-directory", m.saveAs.err)
	}
	if m.saveAs.focus != saveFocusInput {
		t.Errorf("focus = %d, want the path field", m.saveAs.focus)
	}
	if view := plainOf(m.View()); !strings.Contains(view, "⚠") {
		t.Errorf("inline ⚠ missing from dialog:\n%s", view)
	}
	// Correcting the path and saving works from there.
	target := filepath.Join(m.common.cwd, "fixed.txt")
	m.saveAs.input.SetValue(target)
	m, _ = m.update(kEnter)
	if m.saveAs != nil {
		t.Error("dialog still open after corrected save")
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("corrected save did not write: %v", err)
	}
}

func TestSwapSaveExt(t *testing.T) {
	if got := swapSaveExt("/a/b/doc.md", true, ".md"); got != "/a/b/doc.txt" {
		t.Errorf("swap to rendered = %q", got)
	}
	if got := swapSaveExt("/a/b/doc.txt", false, ".markdown"); got != "/a/b/doc.markdown" {
		t.Errorf("swap to source = %q", got)
	}
	if got := swapSaveExt("/a/b/doc", true, ".md"); got != "/a/b/doc.txt" {
		t.Errorf("swap extensionless = %q", got)
	}
}

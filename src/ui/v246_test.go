package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.4.6: index.md history root, paste into the
// modal inputs, navbar title, corner frame, dialog button
// reverse video inside only.

func TestIndexMdHistoryRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.md"),
		[]byte("# Index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Directory argument: index.md opens, not the browser.
	m := newModel(Config{Path: dir}, "").(model)
	if m.state != stateShowDocument ||
		m.pager.currentDocument.localPath != filepath.Join(dir, "index.md") {
		t.Errorf("dir arg: state %v path %q, want index.md document",
			m.state, m.pager.currentDocument.localPath)
	}
	// No index.md: EXPLORE over an empty body (v2.12.1).
	empty := t.TempDir()
	m = newModel(Config{Path: empty}, "").(model)
	if m.state != stateShowDocument || m.pager.navTab != navTabExplore ||
		m.pager.navFocus != navFocusExplore {
		t.Errorf("no index: state %v tab %v focus %v, want EXPLORE",
			m.state, m.pager.navTab, m.pager.navFocus)
	}
	// Resumed history wins over index.md (bare start in dir).
	other := filepath.Join(dir, "other.md")
	if err := os.WriteFile(other, []byte("# Other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(t.TempDir(), "state.json")
	sess := sessionState{Version: sessionVersion, Index: 0,
		Stops: []sessionStop{{Path: other, Note: "other.md"}}}
	data, _ := json.Marshal(sess)
	if err := os.WriteFile(stateFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	m = newModel(Config{Resume: true, StateFile: stateFile}, "").(model)
	if m.pager.currentDocument.localPath != other {
		t.Errorf("resume: path %q, want %q (history before index)",
			m.pager.currentDocument.localPath, other)
	}
	// History document gone: index.md is the root.
	sess.Stops[0].Path = filepath.Join(dir, "gone.md")
	data, _ = json.Marshal(sess)
	if err := os.WriteFile(stateFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	m = newModel(Config{Resume: true, StateFile: stateFile}, "").(model)
	if filepath.Base(m.pager.currentDocument.localPath) != "index.md" {
		t.Errorf("gone history: path %q, want index.md root",
			m.pager.currentDocument.localPath)
	}
	// Shell root index, confinement intact.
	m = newModel(Config{ShellMode: true, ShellRoot: dir}, "").(model)
	if filepath.Base(m.pager.currentDocument.localPath) != "index.md" {
		t.Errorf("shell root: path %q, want index.md",
			m.pager.currentDocument.localPath)
	}
}

func TestPasteIntoModalInputs(t *testing.T) {
	// Open dialog via the root model routing.
	m := newModel(Config{Path: t.TempDir()}, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	next, _ := m.Update(tea.PasteMsg{Content: "https://example.com/a\nb"})
	m = next.(model)
	// R23: the newline collapses to a space.
	if got := m.openDlg.input.Value(); got != "https://example.com/a b" {
		t.Errorf("open paste = %q, want newline flattened to space", got)
	}
	// Save As and search via the pager.
	p := renderTocPager(t, tocBody, 120, 36)
	p.openSaveAs()
	p, _ = p.update(tea.PasteMsg{Content: "/tmp/x.txt"})
	if got := p.saveAs.input.Value(); !strings.HasSuffix(got, "/tmp/x.txt") {
		t.Errorf("save paste = %q, want pasted suffix", got)
	}
	p.saveAs = nil
	p.openSearch()
	p, _ = p.update(tea.PasteMsg{Content: "Life"})
	if p.search.query != "Life" && !strings.Contains(p.search.query, "Life") {
		t.Errorf("search paste query = %q", p.search.query)
	}
	// R23: newlines collapse to spaces, ends trimmed.
	if sanitizePaste("a\r\nb\tc\x07") != "a b c" {
		t.Errorf("sanitizePaste = %q, want flattened", sanitizePaste("a\r\nb\tc\x07"))
	}
}

func TestNavbarTitleUppercaseBlankLine(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	lines := strings.Split(m.View(), "\n")
	// Buttons row, then panel rows: box-tab tops, labels,
	// junction, entries (v2.16.5).
	if !strings.HasPrefix(plainOf(lines[1]), "┌─────────┬─────┐") {
		t.Errorf("row 1 = %q, want square-corner tab tops", plainOf(lines[1]))
	}
	if !strings.HasPrefix(plainOf(lines[2]), "│ EXPLORE │ TOC │") {
		t.Errorf("row 2 = %q, want box-tab labels", plainOf(lines[2]))
	}
	if plain2 := plainOf(lines[3]); !strings.HasPrefix(plain2, "├─────────┘     └") {
		t.Errorf("row 3 = %q, want tab junction with TOC open into panel", plain2)
	}
	if m.tocEntryAtRow(2) != -1 || m.tocEntryAtRow(3) != m.tocOffset {
		t.Errorf("entry rows: blank=%d first=%d, want -1/%d",
			m.tocEntryAtRow(2), m.tocEntryAtRow(3), m.tocOffset)
	}
}

func TestCornerFrame(t *testing.T) {
	m := renderCrumbPager(t, crumbBody, 300, 24)
	view := m.View()
	lines := strings.Split(view, "\n")
	// Blank row (screen row 1) carries the horizontal arm
	// starting at the separation column margin-1, about
	// half the screen wide, fading to dim dotted.
	plain := []rune(plainOf(lines[1]))
	x := m.margin - 1
	if plain[x] != '╭' || plain[x+1] != '─' {
		t.Errorf("corner at %d = %q, want ╭─", x, string(plain[x:x+4]))
	}
	armEnd := x + 300/2
	if plain[armEnd-1] != '┄' {
		t.Errorf("arm end cell = %q, want dotted fade ┄", plain[armEnd-1])
	}
	if !strings.Contains(lines[1], "\x1b[2m┄") {
		t.Errorf("arm fade not dim: %q", lines[1])
	}
	// Vertical arm in the separation column, half the
	// height, text untouched to its right.
	for r := 2; r < 2+24/2-1; r++ {
		row := []rune(plainOf(lines[r]))
		if row[x] != '│' && row[x] != '╎' && row[x] != '┆' {
			t.Errorf("row %d col %d = %q, want vertical arm", r, x, row[x])
		}
	}
}

func TestDialogButtonReverseInsideOnly(t *testing.T) {
	rows := dialogButtonRows(38, [2]dialogButton{{label: "EXIT"}, {label: "STAY"}}, 1)
	// Border rows carry no bold inverse at all.
	for _, r := range []string{rows[0], rows[2]} {
		if strings.Contains(r, gramWalkOn) {
			t.Errorf("button border row bold-inverse: %q", r)
		}
	}
	// Label row: bold inverse inside the focused
	// button's frame only (v2.16.5 walk).
	label := rows[1]
	i := strings.Index(label, gramWalkOn)
	j := strings.LastIndex(label, gramWalkOff)
	if i < 0 || j < 0 {
		t.Fatalf("no bold inverse in label row %q", label)
	}
	if !strings.HasSuffix(label[:i], "│") {
		t.Errorf("bold inverse starts inside frame wrongly: %q", label[:i])
	}
	if !strings.HasPrefix(label[j+len(gramWalkOff):], "│") {
		t.Errorf("bold inverse ends inside frame wrongly: %q", label[j:])
	}
}

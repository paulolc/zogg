package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Tests for v2.4.7: text selection/copy in view source, no
// corner frame in view source, no code_block style on
// externally rendered diagrams, wide tables at full width.

func TestSourceViewSelectionCopy(t *testing.T) {
	body := "# Title\n\nSome **bold** source text here.\n\nMore lines follow.\n"
	m := renderCrumbPager(t, body, 200, 30)
	m.enterSourceView()
	if !m.sourceView {
		t.Fatal("not in source view")
	}
	// Drag across the bold line (source line 2, screen row 2:
	// no breadcrumb in source view).
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 20, Y: 2, Button: tea.MouseLeft})
	if !m.tsel.active {
		t.Fatal("drag in source view made no selection")
	}
	if !strings.Contains(m.View(), revVideoOn) {
		t.Error("source selection not painted reverse video")
	}
	// R22: release copies nothing; selection persists.
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseReleaseMsg{X: 20, Y: 2, Button: tea.MouseLeft})
	if !m.tsel.active {
		t.Error("release dropped the source selection")
	}
	if lastCopy != "copied earlier" {
		t.Errorf("release overwrote the register: %q", lastCopy)
	}
	got := m.selectedText(buildPlainMap(m.sourceContent))
	if got != "Some **bold** source" {
		t.Errorf("selected source text = %q, want %q", got, "Some **bold** source")
	}
	// y copies the source selection explicitly.
	m, cmd := m.update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil || m.statusMessage != "Copied selection" {
		t.Errorf("y in source view: cmd=%v status=%q", cmd, m.statusMessage)
	}
	if lastCopy == "copied earlier" || lastCopy == "" {
		t.Errorf("y did not record the copy: %q", lastCopy)
	}
	// Shift-release likewise copies nothing; the same
	// source text as shown is selected.
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 6, Y: 0, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 6, Y: 0, Button: tea.MouseLeft, Mod: tea.ModShift})
	if lastCopy != "copied earlier" {
		t.Errorf("shift-release overwrote the register: %q", lastCopy)
	}
	if got := m.selectedText(buildPlainMap(m.sourceContent)); got != "# Title" {
		t.Errorf("shift-release selection = %q, want %q", got, "# Title")
	}
	// A click follows nothing and selects nothing.
	m, _ = m.update(tea.MouseClickMsg{X: 3, Y: 4, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 3, Y: 4, Button: tea.MouseLeft})
	if m.tsel.active {
		t.Error("click in source view left a selection")
	}
	// Leaving restores the rendered view's own selection state.
	m.exitSourceView()
	if m.tsel.active {
		t.Error("source selection leaked into rendered view")
	}
}

func TestNoCornerFrameInSourceView(t *testing.T) {
	m := renderCrumbPager(t, crumbBody, 300, 24)
	if !strings.Contains(plainOf(m.View()), "╭") {
		t.Fatal("rendered view lost its corner frame")
	}
	m.enterSourceView()
	view := plainOf(m.View())
	if strings.Contains(view, "╭") {
		t.Error("corner frame horizontal arm drawn in source view")
	}
	x := m.margin - 1
	for r, ln := range strings.Split(view, "\n") {
		runes := []rune(ln)
		if x < len(runes) && (runes[x] == '│' || runes[x] == '╎' || runes[x] == '┆') {
			t.Errorf("row %d: corner frame vertical arm in source view", r)
		}
	}
	m.exitSourceView()
	if !strings.Contains(plainOf(m.View()), "╭") {
		t.Error("corner frame did not return with rendered view")
	}
}

func TestDiagramIgnoresCodeBlockStyle(t *testing.T) {
	dir := t.TempDir()
	style := filepath.Join(dir, "s.json")
	if err := os.WriteFile(style, []byte(
		`{"document":{"margin":2,"color":"#0000ff"},"code_block":{"color":"#ff0000","background_color":"#00ff00"}}`),
		0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "fig.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\necho 'DIAGRAM ART'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled: true, GlamourStyle: style,
			GlamourMaxWidth: 80, MaxIndent: 50, PanStep: 8,
			MermaidRenderer: script, MermaidCacheDir: dir,
		},
		styles: newStyles(true), width: 100, height: 40,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md", localPath: "/tmp/nonexistent/test.md"}
	m.setSize(100, 40)
	out, err := glamourRender(m, "# T\n\n```mermaid\ngraph TD\n```\n\n```\nCODE LINE\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, ln := range strings.Split(out.content, "\n") {
		if strings.Contains(ln, "DIAGRAM ART") && strings.Contains(ln, "\x1b[") {
			t.Errorf("diagram line carries style escapes: %q", ln)
		}
		if strings.Contains(ln, "CODE LINE") && !strings.Contains(ln, "38;2;255;0;0") {
			t.Errorf("code line lost stylesheet colour: %q", ln)
		}
	}
	// A failed renderer leaves the source fence styled as code.
	common.cfg.MermaidRenderer = filepath.Join(dir, "missing-renderer")
	common.cfg.MermaidCacheDir = t.TempDir()
	m2 := newPagerModel(common)
	m2.currentDocument = m.currentDocument
	m2.setSize(100, 40)
	out, err = glamourRender(m2, "```mermaid\ngraph TD\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.content, "graph TD") {
		t.Errorf("failed renderer: source not shown: %q", out.content)
	}
}

const wideTableSrc = "# T\n\n" +
	"| Alpha head | Beta head | Gamma head | Delta head | Epsil head | Zeta head |\n" +
	"|---|---|---|---|---|---|\n" +
	"| a | [link](https://example.com) | c | d | e | f |\n\ntext after\n"

func TestWideTableFullWidth(t *testing.T) {
	lines := plainLines(t, wideTableSrc) // terminal 100, column 80, margin 10
	hi := findLine(lines, "Alpha head")
	if hi < 0 {
		t.Fatal("header line not found")
	}
	header := strings.TrimRight(lines[hi], " ")
	for _, h := range []string{"Alpha head", "Beta head", "Gamma head",
		"Delta head", "Epsil head", "Zeta head"} {
		if !strings.Contains(header, h) {
			t.Errorf("header %q shortened in %q", h, header)
		}
	}
	if strings.Contains(header, "…") {
		t.Errorf("header still truncated: %q", header)
	}
	// Wider than the 80-cell column, inside the 100-cell
	// terminal, left edge where an unextended table starts
	// (margin 10 + document margin 2; v2.4.8 alignment,
	// superseding the v2.4.7 centring).
	if w := runewidth.StringWidth(header); w <= 80 || w > 100 {
		t.Errorf("wide table line width = %d, want 81..100", w)
	}
	// Margin 10 + section indent 1 (under the H1) + document
	// margin 2: exactly where the unextended table starts.
	if left := leadingSpacesOf(header); left != 15 {
		t.Errorf("wide table left edge = %d, want 15 (text body left)", left)
	}
	// The link inside keeps true coordinates.
	b := renderPlain(t, wideTableSrc)
	found := false
	for _, l := range b.links {
		for _, f := range l.frags {
			plain := strings.Split(plainish(b.content), "\n")[f.line]
			if got := cellSlice(plain, f.cstart, f.cend); got == "link" {
				found = true
			}
		}
	}
	if !found {
		t.Error("link fragment in wide table does not cover its text")
	}
}

func TestNarrowTableUnchanged(t *testing.T) {
	lines := plainLines(t, "| A | B |\n|---|---|\n| 1 | 2 |\n")
	hi := findLine(lines, "┏")
	if hi < 0 {
		t.Fatal("table frame not found")
	}
	// Column 80, margin 10, document margin 2: frame at 12,
	// table filling the column as before.
	if left := leadingSpacesOf(lines[hi]); left != 14 {
		t.Errorf("narrow table left edge = %d, want 14", left)
	}
	if w := runewidth.StringWidth(strings.TrimRight(lines[hi], " ")); w != 90 {
		t.Errorf("narrow table line width = %d, want 90", w)
	}
}

func TestWideTableTriggerIsHeaders(t *testing.T) {
	// Long body cells with short headers: no wide render —
	// body wrapping is not the trigger.
	src := "| A | B |\n|---|---|\n| " + strings.Repeat("word ", 30) + "| x |\n"
	lines := strings.Split(src, "\n")
	a := analyzeSource(src)
	if got := findWideTables(lines, a, 80, 100, 10, 2); len(got) != 0 {
		t.Errorf("body overflow triggered wide table: %+v", got)
	}
	// Headers needing more than the terminal cap at its
	// right edge: left edge 12 (margin 10 + document margin
	// 2), so the table width caps at 88.
	src = "| " + strings.Repeat("Long header ", 4) + "| " +
		strings.Repeat("Other header ", 4) + "|\n|---|---|\n| a | b |\n"
	lines = strings.Split(src, "\n")
	a = analyzeSource(src)
	got := findWideTables(lines, a, 80, 100, 10, 2)
	if len(got) != 1 || got[0].width != 88 {
		t.Errorf("oversize headers: %+v, want one table capped at 88", got)
	}
	// A table inside a fence is not a table.
	src = "```\n| Alpha head | Beta head | Gamma head | Delta head | Epsil head | Zeta head |\n|---|---|---|---|---|---|\n```\n"
	lines = strings.Split(src, "\n")
	a = analyzeSource(src)
	if got := findWideTables(lines, a, 80, 100, 10, 2); len(got) != 0 {
		t.Errorf("fenced table triggered wide render: %+v", got)
	}
}

func TestCornerFrameYieldsToWideTable(t *testing.T) {
	m := renderCrumbPager(t, wideTableSrc, 100, 40)
	view := plainOf(m.View())
	if !strings.Contains(view, "Alpha head") {
		t.Errorf("corner arm sliced the wide table:\n%s", view)
	}
	if !strings.Contains(view, "╭") {
		t.Error("corner frame missing in rendered view")
	}
}

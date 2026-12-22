package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B10 (source copy), settled Dec 12, 2026.

const srcCopyBody = `# Mixed Case Title

First paragraph with [a link](https://example.com/page) inside it.

| Name | Value |
| ---- | ----- |
| one  | 1     |
| two  | 2     |
| three | 3    |

` + "```go\nfunc main() {}\nprintln(1)\n```\n" + `
![alt text](img.png)

Last paragraph here.
`

// selectRenderedLine selects the whole rendered line containing
// needle.
func selectRenderedLine(t *testing.T, m *pagerModel, needle string) int {
	t.Helper()
	plain := buildPlainMap(m.cleanContent).plain
	for i, ln := range strings.Split(plain, "\n") {
		if strings.Contains(ln, needle) {
			m.tsel = textSel{
				anchor: textPoint{line: i, col: 0},
				end:    textPoint{line: i, col: 200},
				active: true,
			}
			return i
		}
	}
	t.Fatalf("rendered line containing %q not found", needle)
	return -1
}

func TestSourceCopyHeadingAndLink(t *testing.T) {
	m := renderCrumbPager(t, srcCopyBody, 100, 24)

	selectRenderedLine(t, &m, "MIXED CASE TITLE")
	text, n := m.selectionSourceText()
	if text != "# Mixed Case Title" || n != 1 {
		t.Errorf("heading source = %q (%d lines), want original case with #", text, n)
	}

	selectRenderedLine(t, &m, "First paragraph")
	text, _ = m.selectionSourceText()
	want := "First paragraph with [a link](https://example.com/page) inside it."
	if text != want {
		t.Errorf("link line source = %q, want %q", text, want)
	}

	selectRenderedLine(t, &m, "Image: alt text")
	text, _ = m.selectionSourceText()
	if text != "![alt text](img.png)" {
		t.Errorf("image source = %q", text)
	}
}

func TestSourceCopyTableRowsOnly(t *testing.T) {
	m := renderCrumbPager(t, srcCopyBody, 100, 24)

	// One body row: that row verbatim, no header prepended.
	selectRenderedLine(t, &m, "two")
	text, n := m.selectionSourceText()
	if text != "| two  | 2     |" || n != 1 {
		t.Errorf("row source = %q (%d), want the single source row", text, n)
	}

	// Two body rows: both, rows only.
	plain := buildPlainMap(m.cleanContent).plain
	var lo, hi int
	for i, ln := range strings.Split(plain, "\n") {
		if strings.Contains(ln, "one") && strings.Contains(ln, "┃") {
			lo = i
		}
		if strings.Contains(ln, "three") {
			hi = i
		}
	}
	m.tsel = textSel{
		anchor: textPoint{line: lo, col: 0},
		end:    textPoint{line: hi, col: 200},
		active: true,
	}
	text, _ = m.selectionSourceText()
	want := "| one  | 1     |\n| two  | 2     |\n| three | 3    |"
	if text != want {
		t.Errorf("rows source = %q, want %q", text, want)
	}
}

func TestSourceCopyFenceExpandsWhole(t *testing.T) {
	m := renderCrumbPager(t, srcCopyBody, 100, 24)
	// Touching one code line copies the entire fence.
	selectRenderedLine(t, &m, "println(1)")
	text, n := m.selectionSourceText()
	want := "```go\nfunc main() {}\nprintln(1)\n```"
	if text != want || n != 4 {
		t.Errorf("fence source = %q (%d lines), want whole fence", text, n)
	}
}

// Copy forms: source by default (plain drag, y),
// rendered shifted (Shift-drag, Y) — all explicit,
// release copies nothing (R22).
func TestSourceCopyExplicitForms(t *testing.T) {
	m := renderCrumbPager(t, srcCopyBody, 100, 24)

	// y copies source and confirms with the line count.
	selectRenderedLine(t, &m, "Last paragraph")
	m, _ = m.update(key('y'))
	if m.statusMessage != "copied 1 source lines" {
		t.Errorf("status = %q, want copied 1 source lines", m.statusMessage)
	}
	if !m.tsel.active {
		t.Error("y cleared the selection it copied")
	}
	// Y copies the rendered selection.
	m, _ = m.update(key('Y'))
	if m.statusMessage != "Copied selection" {
		t.Errorf("Y status = %q, want rendered copy", m.statusMessage)
	}

	// Plain drag marks the source form, Shift-drag the
	// rendered form; neither release copies (R22).
	plain := buildPlainMap(m.cleanContent).plain
	line := 0
	for i, ln := range strings.Split(plain, "\n") {
		if strings.Contains(ln, "Last paragraph") {
			line = i
		}
	}
	y := line + m.breadcrumbHeight() + m.crumbBlankHeight()
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseClickMsg{X: 15, Y: y, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 30, Y: y, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 30, Y: y, Button: tea.MouseLeft})
	if lastCopy != "copied earlier" || m.tsel.rendered {
		t.Errorf("plain release: register=%q rendered=%v, want untouched source form",
			lastCopy, m.tsel.rendered)
	}
	m, _ = m.update(key('y'))
	if m.statusMessage != "copied 1 source lines" {
		t.Errorf("y after plain drag status = %q, want source copy", m.statusMessage)
	}
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseClickMsg{X: 15, Y: y, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 30, Y: y, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 30, Y: y, Button: tea.MouseLeft, Mod: tea.ModShift})
	if lastCopy != "copied earlier" || !m.tsel.rendered {
		t.Errorf("shift release: register=%q rendered=%v, want untouched rendered form",
			lastCopy, m.tsel.rendered)
	}
	m, _ = m.update(key('Y'))
	if m.statusMessage != "Copied selection" {
		t.Errorf("Y after shift drag status = %q, want rendered copy", m.statusMessage)
	}
}

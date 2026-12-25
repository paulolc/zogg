package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.6.1: fold stops inside tables/lists, walked-link
// highlight, paragraph collapse scope, code block wrap.

// A details answer repeating a table cell's wording must
// not drag the fold stop into the table (bp-24 repro,
// Dec 16, 2026): the stop sits on the summary line in the
// list, and collapse/expand is fully reversible.
const tableDetailsBody = `# Topics

## What this section says

| ID | Topic | Next action |
|---|---|---|
| 3 | Image signing cannot be used: Cosign is not supported by OCP with BYO PKI, which is preferred for Nokia CNFs | Feature postponed to NCP 25.3; further clarification needed on options |
| 4 | Class B HW supports 4x 6.4TB NVMEs per HW server only, which blocks NCES use | Clarification on Single Node OpenShift ongoing |

## Check yourself

1. Why is image signing postponed?
<details><summary>Answer</summary>Cosign is not supported by OCP with BYO PKI, preferred for Nokia CNFs; moved to NCP 25.3.</details>
2. Why is SNO Hub problematic?
<details><summary>Answer</summary>No ODF on SNO Hub, and without ODF Quay geo-redundancy fails; mirroring does not work so backup and restore would be needed.</details>
`

func TestDetailsStopNotInTable(t *testing.T) {
	m := renderTocPager(t, tableDetailsBody, 200, 50)
	lines := strings.Split(buildPlainMap(m.canonContent).plain, "\n")
	answers := 0
	for _, f := range m.foldables {
		if f.kind != foldDetails {
			continue
		}
		answers++
		head := strings.TrimSpace(lines[f.headLine])
		if head != "Answer" && !strings.HasPrefix(head, "Answer ") {
			t.Errorf("details head line = %q, want the summary line", head)
		}
	}
	if answers != 2 {
		t.Fatalf("details foldables = %d, want 2", answers)
	}
	// Details start folded: answers hidden, table intact,
	// no separator inside the table.
	plain := dispPlain(m)
	if strings.Contains(plain, "moved to NCP 25.3") {
		t.Error("folded answer visible")
	}
	if !strings.Contains(plain, "Image signing cannot be used") {
		t.Error("table row hidden by details fold")
	}
	// Expand all: fully reversible.
	m, _ = m.update(tea.KeyPressMsg{Code: 'E', Text: "E"})
	plain = dispPlain(m)
	for _, want := range []string{
		"moved to NCP 25.3", "backup and restore would be needed",
		"Image signing cannot be used", "Class B HW supports",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("after E, missing %q:\n%s", want, plain)
		}
	}
	// Collapse all, then expand again: still whole.
	m, _ = m.update(tea.KeyPressMsg{Code: 'C', Text: "C"})
	m, _ = m.update(tea.KeyPressMsg{Code: 'E', Text: "E"})
	if !strings.Contains(dispPlain(m), "moved to NCP 25.3") {
		t.Error("second expand did not restore the answer")
	}
}

// A walked link in a table cell paints reverse video over
// its own text (v2.6.1: fragment byte offsets are
// recomputed in display coordinates).
func TestWalkedTableCellLinkHighlighted(t *testing.T) {
	body := "# Title\n\n| Area | Page | Note |\n|---|---|---|\n" +
		"| Performance mgmt | [performance-management-and-monitoring](../q4/performance-management-and-monitoring.md) | metrics sources |\n"
	m := renderTocPager(t, body, 200, 40)
	idx := -1
	for i, l := range m.links {
		if strings.Contains(l.dest, "performance-management") {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("table cell link not walkable: %v", m.links)
	}
	m.selIdx = idx
	m.refreshContent()
	view := m.View() // selection overlay (v2.9.0)
	// Reverse video on, then the link text, on the same
	// painted line.
	found := false
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "performance-management") &&
			strings.Contains(line, gramWalkOn) {
			found = true
		}
	}
	if !found {
		t.Errorf("selected table link not bold-inverse:\n%q", view)
	}
}

// Paragraph collapse hides only the paragraph (v2.6.1).
func TestParagraphCollapseOnlyItself(t *testing.T) {
	body := "# Title\n\n" +
		"A long first paragraph that wraps across several rendered lines at the column width so collapsing it has continuation lines to hide from view.\n\n" +
		"Following paragraph remains visible.\n"
	m := renderTocPager(t, body, 200, 40)
	selectFold(t, &m, "A long first paragraph that wraps across")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain := dispPlain(m)
	if !strings.Contains(plain, "Following paragraph remains visible") {
		t.Errorf("following paragraph hidden:\n%s", plain)
	}
	if strings.Contains(plain, "continuation lines to hide") {
		t.Errorf("paragraph continuation visible:\n%s", plain)
	}
	if !strings.Contains(plain, "lines)") || !strings.Contains(plain, "────") {
		t.Errorf("count/separator missing:\n%s", plain)
	}
	selectFold(t, &m, "A long first paragraph that wraps across")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(dispPlain(m), "continuation lines to hide") {
		t.Error("unfold did not restore the paragraph")
	}
}

// Code block wrap modes from the stylesheet (v2.6.1).
func TestCodeBlockWrapModes(t *testing.T) {
	long := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma"
	body := "# Title\n\n```\n" + long + "\nshort\n```\n\nAfter.\n"
	for _, tc := range []struct {
		wrap     string
		wantWrap bool
		maxCells int
		wantMark bool
	}{
		{"none", false, 0, false},
		{"body", true, 200, true}, // column 80 + margin 50
		{"wide", true, 200, true},
	} {
		style := filepath.Join(t.TempDir(), "style.json")
		json := `{"document":{"margin":2},"code_block":{"wrap":"` + tc.wrap + `"}}`
		if err := os.WriteFile(style, []byte(json), 0o644); err != nil {
			t.Fatal(err)
		}
		m := renderTocPagerStyled(t, body, style, 200, 40)
		plain := dispPlain(m)
		if tc.wantWrap && strings.Contains(plain, long) {
			t.Errorf("wrap %s: long line unwrapped:\n%s", tc.wrap, plain)
		}
		if !tc.wantWrap && !strings.Contains(plain, long) {
			t.Errorf("wrap %s: long line wrapped:\n%s", tc.wrap, plain)
		}
		if tc.wantMark && !strings.Contains(plain, "↳ ") {
			t.Errorf("wrap %s: continuation marker missing:\n%s", tc.wrap, plain)
		}
		if !strings.Contains(plain, "short") || !strings.Contains(plain, "After.") {
			t.Errorf("wrap %s: content lost:\n%s", tc.wrap, plain)
		}
		// Block edge aligned with the text body: code
		// glyphs start one cell inside it, the 1-char
		// padding (v2.7.3).
		codeCol, afterCol := -1, -1
		for _, line := range strings.Split(plain, "\n") {
			if codeCol < 0 && strings.Contains(line, "alpha beta") {
				codeCol = strings.Index(line, "alpha")
			}
			if strings.Contains(line, "After.") {
				afterCol = strings.Index(line, "After.")
			}
		}
		if codeCol < 0 || afterCol < 0 || codeCol != afterCol+1 {
			t.Errorf("wrap %s: code col %d, body col %d", tc.wrap, codeCol, afterCol)
		}
	}
	// Body wraps tighter than wide at a wide terminal.
	count := func(wrap string) int {
		style := filepath.Join(t.TempDir(), "style.json")
		json := `{"document":{"margin":2},"code_block":{"wrap":"` + wrap + `"}}`
		if err := os.WriteFile(style, []byte(json), 0o644); err != nil {
			t.Fatal(err)
		}
		m := renderTocPagerStyled(t, body, style, 200, 40)
		return strings.Count(dispPlain(m), "↳")
	}
	if count("body") <= count("wide") {
		t.Errorf("body should wrap more than wide: body %d wide %d",
			count("body"), count("wide"))
	}
}

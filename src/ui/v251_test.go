package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.5.1: inline details, source entry position
// on repeated boilerplate, -/+ fold icons, collapse
// grouping, paragraph folding, separator line not box.

const inlineDetailsBody = `# Hub

## Check yourself

1. Which hub applications are active/active?
<details><summary>Answer</summary>Quay is active-active; ACM is Active/Standby.</details>
2. How is the switchover triggered?
<details><summary>Answer</summary>Manually by the administrator.</details>
3. Where is backup data stored?
<details><summary>Answer</summary>In the ODF storage of the other hub.</details>

## After

After text.
`

func TestInlineDetailsFoldInList(t *testing.T) {
	m := renderTocPager(t, inlineDetailsBody, 200, 40)
	plain := dispPlain(m)
	// Answers hidden until unfolded; questions and numbering
	// intact; no literal tags.
	for _, want := range []string{
		"1. Which hub applications", "2. How is the switchover",
		"3. Where is backup data", "Answer",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q:\n%s", want, plain)
		}
	}
	for _, bad := range []string{
		"Quay is active-active", "Manually by the administrator",
		"<details>", "</summary>",
	} {
		if strings.Contains(plain, bad) {
			t.Errorf("folded inline details leaked %q:\n%s", bad, plain)
		}
	}
	// Unfold the first Answer: its body appears, others stay
	// folded, numbering intact.
	selectFold(t, &m, "Answer")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain = dispPlain(m)
	if !strings.Contains(plain, "Quay is active-active") {
		t.Errorf("unfolded answer body missing:\n%s", plain)
	}
	if strings.Contains(plain, "Manually by the administrator") {
		t.Error("second answer wrongly unfolded")
	}
	if !strings.Contains(plain, "2. How is the switchover") ||
		!strings.Contains(plain, "3. Where is backup data") {
		t.Errorf("numbering broken after unfold:\n%s", plain)
	}
}

func TestFoldIconsAndSeparator(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	// Selected indicator shows - unfolded.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.selIdx < 0 || m.links[m.selIdx].kind != kindFold {
		t.Fatalf("down selected %v, want a fold stop", m.links)
	}
	if got := m.links[m.selIdx].foldGlyph; got != "-" {
		t.Errorf("unfolded glyph = %q, want -", got)
	}
	// Fold Alpha: + glyph, separator line below, no box.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain := dispPlain(m)
	if strings.Contains(plain, "╭") || strings.Contains(plain, "╰") {
		t.Errorf("folded heading still boxed:\n%s", plain)
	}
	lines := strings.Split(plain, "\n")
	ai := findLine(lines, "ALPHA")
	if ai < 0 {
		ai = findLine(lines, "Alpha")
	}
	if ai < 0 || ai+1 >= len(lines) ||
		!strings.Contains(lines[ai+1], "────") {
		t.Errorf("no separator below folded Alpha (line %d):\n%s", ai, plain)
	}
	for _, l := range m.links {
		if l.kind == kindFold && l.text == "Alpha" && l.foldGlyph != "+" {
			t.Errorf("folded glyph = %q, want +", l.foldGlyph)
		}
	}
}

func TestCollapseGroupsChildrenStatesKept(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	// Fold Alpha Sub, leave Alpha body visible.
	selectFold(t, &m, "Alpha Sub")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if strings.Contains(dispPlain(m), "Sub body") {
		t.Fatal("sub not folded")
	}
	// Collapse Alpha: everything grouped under it.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain := dispPlain(m)
	if strings.Contains(plain, "Alpha body one") ||
		strings.Contains(plain, "Alpha Sub") {
		t.Errorf("children not grouped under collapsed Alpha:\n%s", plain)
	}
	// Expand Alpha: Sub keeps its folded state, body back.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain = dispPlain(m)
	if !strings.Contains(plain, "Alpha body one") {
		t.Error("Alpha body not restored")
	}
	if strings.Contains(plain, "Sub body") {
		t.Error("Alpha Sub lost its folded state")
	}
	// z on Alpha collapses folds below; x expands inside.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !strings.Contains(dispPlain(m), "Sub body") {
		t.Error("x did not expand folds inside Alpha")
	}
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	if strings.Contains(dispPlain(m), "Sub body") {
		t.Error("z did not collapse folds below Alpha")
	}
	if !strings.Contains(dispPlain(m), "Alpha body one") {
		t.Error("z collapsed Alpha itself")
	}
}

const paraBody = `# Title

## Section

First paragraph stays visible as the head and wraps over several rendered lines so that collapsing it hides its own continuation lines else at all.

Second paragraph stays visible below the fold.

### Subsection

Subsection body also hidden.

## Next

Next section text.
`

func TestParagraphFolding(t *testing.T) {
	m := renderTocPager(t, paraBody, 200, 40)
	// The first paragraph is a fold stop.
	var key string
	for _, l := range m.links {
		if l.kind == kindFold && strings.HasPrefix(l.text, "First paragraph") {
			key = l.foldKey
		}
	}
	if key == "" {
		t.Fatalf("no paragraph fold stop in %v", m.links)
	}
	selectFold(t, &m, "First paragraph stays visible as the hea")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain := dispPlain(m)
	if !strings.Contains(plain, "First paragraph stays visible") {
		t.Error("paragraph head hidden")
	}
	// v2.6.1: only the paragraph itself collapses; the
	// paragraph below and the subsection stay visible.
	for _, want := range []string{
		"Second paragraph stays visible", "Subsection body also hidden",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("paragraph fold hid %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "continuation lines") {
		t.Errorf("paragraph continuation still visible:\n%s", plain)
	}
	if !strings.Contains(plain, "Next section text") {
		t.Error("next section wrongly hidden")
	}
	if !strings.Contains(plain, "lines)") || !strings.Contains(plain, "────") {
		t.Errorf("count/separator missing:\n%s", plain)
	}
	// Enter again restores.
	selectFold(t, &m, "First paragraph stays visible as the hea")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(dispPlain(m), "continuation lines") {
		t.Error("paragraph unfold did not restore")
	}
}

func TestSourceEntryRepeatedBoilerplate(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Title\n\n> Sources: [raw](../raw/x.md)\n\n")
	for s := 0; s < 12; s++ {
		fmt.Fprintf(&b, "## Section %d heading words here\n\n", s)
		for p := 0; p < 4; p++ {
			fmt.Fprintf(&b, "Paragraph %d %d with [a link](other-%d.md) and ordinary prose that wraps across the rendered width several times over and over again in the document body text.\n\n", s, p, p)
		}
		b.WriteString("| Agent | Velero | Other |\n|---|---|---|\n| Storage | Stores backups into ODF Storage | Retrieves backups from ODF Storage |\n| Quay | Mirrors images between hubs | Proxy cache for clusters |\n\n")
		b.WriteString("- first bullet item with some text\n- second bullet item\n- third bullet\n\n")
	}
	b.WriteString("## Source map\n\n| Raw | Section |\n|---|---|\n| Slides | End |\n")
	body := b.String()
	m := renderCrumbPager(t, body, 200, 40)
	plain := strings.Split(buildPlainMap(m.cleanContent).plain, "\n")
	srcLines := len(strings.Split(body, "\n"))
	for _, frac := range []float64{0.1, 0.23, 0.5, 0.8} {
		y := int(frac * float64(len(plain)))
		m.viewport.SetYOffset(y)
		m.enterSourceView()
		top := m.sourceViewWrap[m.viewport.YOffset()].src
		want := int(frac * float64(srcLines))
		if top < want-25 || top > want+25 {
			t.Errorf("frac %.2f: source top %d, want near %d of %d",
				frac, top, want, srcLines)
		}
		m.exitSourceView()
	}
}

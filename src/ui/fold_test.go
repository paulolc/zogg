package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// B2 collapsible sections (v2.5.0).

const foldBody = `# Title

Intro text.

## Alpha

Alpha body one.
Alpha body two with [link](a.md).

### Alpha Sub

Sub body.

## Beta

Beta body.

<details>
<summary>Hidden details</summary>

Details body secret.

</details>

<details open>
<summary>Open details</summary>

Open details body.

</details>

## Gamma

Gamma body.
`

func dispPlain(m pagerModel) string {
	return buildPlainMap(m.cleanContent).plain
}

func selectFold(t *testing.T, m *pagerModel, title string) {
	t.Helper()
	for i, l := range m.links {
		if l.kind == kindFold && l.text == title {
			m.selIdx = i
			m.refreshContent()
			return
		}
	}
	t.Fatalf("no fold stop for %q in %v", title, m.links)
}

func TestFoldWalkToggleSeparatorCount(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	// Indicator hidden at rest: the fold stop's cell is
	// blank in the display content.
	for _, l := range m.links {
		if l.kind != kindFold {
			continue
		}
		line := strings.Split(dispPlain(m), "\n")[l.line]
		if cellSlice(line, l.col, l.col+1) != " " {
			t.Fatalf("indicator visible at rest on %q", line)
		}
		break
	}
	// Walk down onto the first fold stop: glyph appears in
	// reverse video in the painted content.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.selIdx < 0 || m.links[m.selIdx].kind != kindFold {
		t.Fatalf("down selected %v, want a fold stop", m.links)
	}
	if got := m.links[m.selIdx].foldGlyph; got != "-" {
		t.Errorf("selected indicator glyph = %q, want -", got)
	}
	if !strings.Contains(plainOf(m.viewport.View()), "-") {
		t.Error("selected indicator glyph not painted")
	}
	// Enter folds Alpha: body hidden, separator + count shown.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain := dispPlain(m)
	if strings.Contains(plain, "Alpha body one") {
		t.Error("folded body still visible")
	}
	if strings.Contains(plain, "╭") || strings.Contains(plain, "╰") {
		t.Error("folded heading still boxed")
	}
	if !strings.Contains(plain, "────") {
		t.Error("separator line below folded heading missing")
	}
	if !strings.Contains(plain, "lines)") {
		t.Errorf("hidden-line count missing:\n%s", plain)
	}
	if !strings.Contains(plain, "Beta body") {
		t.Error("sibling section wrongly hidden")
	}
	// Navbar minus on Alpha only.
	for _, e := range m.toc {
		if e.text == "Alpha" && !e.folded {
			t.Error("Alpha toc entry not marked folded")
		}
		if e.text == "Beta" && e.folded {
			t.Error("Beta toc entry wrongly folded")
		}
	}
	// Enter again unfolds.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(dispPlain(m), "Alpha body one") {
		t.Error("unfold did not restore body")
	}
}

func TestFoldDetailsDefaultAndToggle(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	plain := dispPlain(m)
	if strings.Contains(plain, "Details body secret") {
		t.Error("plain <details> should start folded")
	}
	if !strings.Contains(plain, "Hidden details") {
		t.Error("summary line missing")
	}
	if !strings.Contains(plain, "Open details body") {
		t.Error("<details open> should start unfolded")
	}
	if strings.Contains(plain, "<details") || strings.Contains(plain, "<summary") {
		t.Error("raw details tags rendered")
	}
	selectFold(t, &m, "Hidden details")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(dispPlain(m), "Details body secret") {
		t.Error("details unfold failed")
	}
	// Separator below a folded details summary too, no box.
	selectFold(t, &m, "Open details")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	plain = dispPlain(m)
	if strings.Contains(plain, "Open details body") {
		t.Error("details fold failed")
	}
	for _, ln := range strings.Split(plain, "\n") {
		if strings.Contains(ln, "Open details") && strings.Contains(ln, "│") {
			t.Error("details summary boxed, want separator only")
		}
	}
}

func TestFoldKeysCE(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	// C collapses all folds; E expands all (v2.6.0).
	m, _ = m.update(tea.KeyPressMsg{Code: 'C', Text: "C"})
	plain := dispPlain(m)
	if strings.Contains(plain, "Alpha body one") || strings.Contains(plain, "Beta body") {
		t.Error("C did not collapse all")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: 'E', Text: "E"})
	plain = dispPlain(m)
	if !strings.Contains(plain, "Alpha body one") || !strings.Contains(plain, "Details body secret") {
		t.Error("E did not expand all")
	}
	// z on Alpha collapses folds below (Alpha Sub), not Alpha.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	plain = dispPlain(m)
	if !strings.Contains(plain, "Alpha body one") {
		t.Error("z collapsed the selected section itself")
	}
	if strings.Contains(plain, "Sub body") {
		t.Error("z did not collapse descendant fold")
	}
	// x on Alpha expands inside again.
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !strings.Contains(dispPlain(m), "Sub body") {
		t.Error("x did not expand inside")
	}
}

func TestFoldAnchorAndSearchReveal(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	m, _ = m.update(tea.KeyPressMsg{Code: 'C', Text: "C"})
	// Anchor into folded Alpha Sub reveals the chain.
	if _, ok := m.jumpToAnchor("alpha-sub"); !ok {
		t.Fatal("anchor jump failed")
	}
	if !strings.Contains(dispPlain(m), "Sub body") {
		t.Error("anchor jump did not reveal folded section")
	}
	// Search for text inside a folded section reveals on jump.
	m, _ = m.update(tea.KeyPressMsg{Code: 'C', Text: "C"})
	m.openSearch()
	for _, r := range "Beta body" {
		m.searchKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.confirmSearch()
	if !strings.Contains(dispPlain(m), "Beta body") {
		t.Error("search jump did not reveal folded section")
	}
}

func TestFoldCopyFullContents(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Select across the folded Alpha heading.
	plain := strings.Split(dispPlain(m), "\n")
	head := -1
	for i, ln := range plain {
		if strings.Contains(ln, "Alpha") && strings.Contains(ln, "lines)") {
			head = i
		}
	}
	if head < 0 {
		t.Fatalf("folded Alpha heading not found:\n%s", strings.Join(plain, "\n"))
	}
	m.tsel = textSel{active: true,
		anchor: textPoint{line: head - 1, col: 0},
		end:    textPoint{line: head + 2, col: 200}}
	got := m.selectedTextExpanded()
	if !strings.Contains(got, "Alpha body one") || !strings.Contains(got, "Sub body") {
		t.Errorf("rendered copy missing hidden contents:\n%s", got)
	}
	if strings.Contains(got, "╭") || strings.Contains(got, "────") || strings.Contains(got, "lines)") {
		t.Errorf("rendered copy includes fold chrome:\n%s", got)
	}
	src, n := m.selectionSourceText()
	if n == 0 || !strings.Contains(src, "Alpha body one") ||
		!strings.Contains(src, "### Alpha Sub") {
		t.Errorf("source copy missing hidden contents (%d lines):\n%s", n, src)
	}
}

func TestFoldPersistConfig(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte(foldBody), 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state.json")
	mk := func(persist bool) pagerModel {
		common := &commonModel{
			cfg: Config{
				GlamourEnabled: true, GlamourStyle: "dark",
				GlamourMaxWidth: 80, MaxIndent: 50,
				StateFile: state, PersistFolds: persist,
			},
			styles:         newStyles(true),
			width:          200,
			height:         40,
			cwd:            dir,
			persistedFolds: loadPersistedFolds(Config{StateFile: state}),
		}
		m := newPagerModel(common)
		m.currentDocument = markdown{localPath: doc, Note: "doc.md", Body: foldBody}
		m.setSize(200, 40)
		b, err := glamourRender(m, foldBody)
		if err != nil {
			t.Fatal(err)
		}
		m.onContentRendered(contentRenderedMsg{
			content: b.content, links: b.links, anchors: b.anchors,
			headings: b.headings, margin: b.margin, srcMap: b.srcMap,
			srcLines: b.srcLines, details: b.details, paragraphs: b.paragraphs, width: m.viewport.Width(),
		})
		return m
	}
	// persist_folds on: fold Alpha, state file carries it,
	// a fresh pager on the document starts folded.
	m := mk(true)
	selectFold(t, &m, "Alpha")
	m.toggleFold(m.links[m.selIdx].foldKey)
	m2 := mk(true)
	if strings.Contains(dispPlain(m2), "Alpha body one") {
		t.Error("persisted fold not restored")
	}
	// persist_folds off: fresh pager starts unfolded.
	m3 := mk(false)
	if !strings.Contains(dispPlain(m3), "Alpha body one") {
		t.Error("fold persisted despite persist_folds off")
	}
}

func TestFoldHistoryRestoresState(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	selectFold(t, &m, "Alpha")
	m.toggleFold(m.links[m.selIdx].foldKey)
	// Anchor jump away and back: fold state rides the stop.
	if _, ok := m.jumpToAnchor("gamma"); !ok {
		t.Fatal("jump failed")
	}
	if _, ok := m.historyMove(-1); !ok {
		t.Fatal("history back failed")
	}
	if strings.Contains(dispPlain(m), "Alpha body one") {
		t.Error("fold state lost across history")
	}
}

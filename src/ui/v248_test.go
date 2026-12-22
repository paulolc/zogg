package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Tests for v2.4.8: wide table alignment, wrapped source
// view with exact copy, source entry position.

func TestWideTableLeftAlignedWithTextBody(t *testing.T) {
	// The wide table starts exactly where a narrow table
	// under the same heading starts, and extends right only.
	narrow := plainLines(t, "# T\n\n| A | B |\n|---|---|\n| 1 | 2 |\n")
	ni := findLine(narrow, "┏")
	wide := plainLines(t, wideTableSrc)
	wi := findLine(wide, "Alpha head")
	if ni < 0 || wi < 0 {
		t.Fatal("table lines not found")
	}
	if got, want := leadingSpacesOf(wide[wi]), leadingSpacesOf(narrow[ni]); got != want {
		t.Errorf("wide table left edge = %d, want %d (unextended start)", got, want)
	}
	if w := runewidth.StringWidth(strings.TrimRight(wide[wi], " ")); w > 100 {
		t.Errorf("wide table right edge = %d, past the 100-cell terminal", w)
	}
	// Capped at the right edge: margin 10 + gutter 2 +
	// indent 0 + document margin 2 leaves 86 cells in a
	// 100 terminal (gutter v2.15.1).
	src := "| " + strings.Repeat("Long header ", 4) + "| " +
		strings.Repeat("Other header ", 4) + "|\n|---|---|\n| a | b |\n"
	got := findWideTables(strings.Split(src, "\n"), analyzeSource(src), 80, 100, 12, 2)
	if len(got) != 1 || got[0].width != 86 {
		t.Errorf("capped wide table: %+v, want width 86", got)
	}
}

// v2.15.1 supersedes the v2.4.8 wrapped source view:
// display lines are the logical source lines, unwrapped.
func TestLogicalSourceLinesIdentity(t *testing.T) {
	lines := []string{
		"alpha beta gamma delta epsilon zeta eta theta",
		strings.Repeat("x", 145),
		"",
		"short",
		"  indented line with several words to wrap around",
	}
	display, segs := logicalSourceLines(lines)
	if display != strings.Join(lines, "\n") {
		t.Errorf("display = %q, want the lines exactly", display)
	}
	if len(segs) != len(lines) {
		t.Fatalf("segments %d != lines %d", len(segs), len(lines))
	}
	for i, seg := range segs {
		if seg.src != i || seg.start != 0 ||
			seg.end != runewidth.StringWidth(lines[i]) {
			t.Errorf("segment %d = %+v, want identity", i, seg)
		}
	}
}

func TestSourceViewLogicalCopyExact(t *testing.T) {
	long := "The quick brown fox jumps over the lazy dog and then keeps " +
		"running through the forest toward the river bank beyond."
	body := "# T\n\n" + long + "\n\nAfter.\n"
	m := renderCrumbPager(t, body, 100, 30)
	m.enterSourceView()
	// One display line per logical line; the long line
	// is wider than the viewport and pans.
	if len(m.sourceViewWrap) != len(m.sourceViewLines) {
		t.Fatalf("display %d != source %d lines",
			len(m.sourceViewWrap), len(m.sourceViewLines))
	}
	if m.maxLineWidth <= 100 {
		t.Errorf("maxLineWidth = %d, want past the viewport", m.maxLineWidth)
	}
	// Selecting the whole logical line copies it exact,
	// no wrap breaks inserted.
	m.tsel = textSel{active: true,
		anchor: textPoint{line: 2, col: 0},
		end:    textPoint{line: 2, col: len(long) - 1}}
	if got := m.selectedSourceText(); got != long {
		t.Errorf("logical copy = %q, want exact %q", got, long)
	}
	// Partial selection is the exact substring.
	m.tsel = textSel{active: true,
		anchor: textPoint{line: 2, col: 10},
		end:    textPoint{line: 2, col: 25}}
	if got, want := m.selectedSourceText(), long[10:26]; got != want {
		t.Errorf("partial copy = %q, want %q", got, want)
	}
	// Dragging over the visible part copies that part;
	// panning first reaches the rest.
	m.tsel = textSel{}
	m.viewport.SetYOffset(0)
	m.hoff = 60
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 39, Y: 2, Button: tea.MouseLeft})
	// R22: release copies nothing; y copies explicitly.
	lastCopy = "copied earlier"
	m, _ = m.update(tea.MouseReleaseMsg{X: 39, Y: 2, Button: tea.MouseLeft})
	if lastCopy != "copied earlier" {
		t.Errorf("release overwrote the register: %q", lastCopy)
	}
	if got, want := m.selectedSourceText(), long[60:100]; got != want {
		t.Errorf("panned drag selection = %q, want %q", got, want)
	}
	m, cmd := m.update(key('y'))
	if cmd == nil || lastCopy != long[60:100] {
		t.Errorf("y copy: cmd=%v register=%q, want the exact slice", cmd, lastCopy)
	}
}

func TestSourceViewSearchLongLine(t *testing.T) {
	var words []string
	for i := 0; i < 30; i++ {
		words = append(words, "tok"+string(rune('a'+i/10))+string(rune('0'+i%10)))
	}
	long := strings.Join(words, " ") + " needlepoint here"
	body := "# T\n\n" + long + "\n"
	m := renderCrumbPager(t, body, 100, 30)
	m.enterSourceView()
	m.openSearch()
	m.search.query = "needlepoint"
	m.recomputeSearch()
	if len(m.search.occ) != 1 {
		t.Fatalf("occurrences = %d, want 1", len(m.search.occ))
	}
	occ := m.search.occ[0]
	if occ.line != 2 || len(occ.spans) != 1 {
		t.Errorf("occurrence line/spans = %d/%d, want 2/1",
			occ.line, len(occ.spans))
	}
	// Confirming pans the far-right match into view.
	m.confirmSearch()
	if m.hoff == 0 {
		t.Error("confirm did not pan to the long-line match")
	}
	if occ.cstart < m.hoff || occ.cend > m.hoff+m.viewport.Width() {
		t.Errorf("match [%d,%d) not in window [%d,%d)",
			occ.cstart, occ.cend, m.hoff, m.hoff+m.viewport.Width())
	}
}

func TestSourceViewEntryPosition(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Doc\n\n")
	for i := 0; i < 30; i++ {
		b.WriteString("Filler paragraph with some ordinary prose in it.\n\n")
	}
	b.WriteString("## Later Section\n\nLater body text.\n")
	body := b.String()
	m := renderCrumbPager(t, body, 100, 12)
	// Scroll the rendered view to the later section.
	plain := strings.Split(buildPlainMap(m.cleanContent).plain, "\n")
	renLine := findLine(plain, "LATER SECTION")
	if renLine < 0 {
		renLine = findLine(plain, "Later Section")
	}
	if renLine < 0 {
		t.Fatal("later heading not in rendered content")
	}
	m.viewport.SetYOffset(renLine)
	saved := m.viewport.YOffset() // the viewport may clamp
	m.enterSourceView()
	y := m.viewport.YOffset()
	if y >= len(m.sourceViewWrap) {
		t.Fatalf("source YOffset %d past display", y)
	}
	srcTop := m.sourceViewWrap[y].src
	wantSrc := m.srcMap[saved].lo
	if srcTop < wantSrc-2 || srcTop > wantSrc+2 {
		t.Errorf("source top line = %d, want near %d (rendered top's source)", srcTop, wantSrc)
	}
	if srcTop < 40 {
		t.Errorf("source landed near top (%d) for a mid-document rendered view", srcTop)
	}
	// Scrolling in source, then leaving, restores the
	// rendered position exactly (no reverse mapping).
	m.viewport.SetYOffset(0)
	m.exitSourceView()
	if got := m.viewport.YOffset(); got != saved {
		t.Errorf("rendered YOffset after exit = %d, want %d", got, saved)
	}
	// Proportional fallback with no source map.
	m.srcMap = nil
	m.viewport.SetYOffset(renLine)
	m.enterSourceView()
	if m.viewport.YOffset() == 0 {
		t.Error("proportional fallback landed at top mid-document")
	}
	m.exitSourceView()
}

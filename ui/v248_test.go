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
	// Capped at the right edge: margin 10 + indent 0 +
	// document margin 2 leaves 88 cells in a 100 terminal.
	src := "| " + strings.Repeat("Long header ", 4) + "| " +
		strings.Repeat("Other header ", 4) + "|\n|---|---|\n| a | b |\n"
	got := findWideTables(strings.Split(src, "\n"), analyzeSource(src), 80, 100, 10, 2)
	if len(got) != 1 || got[0].width != 88 {
		t.Errorf("capped wide table: %+v, want width 88", got)
	}
}

func TestWrapSourceLinesPartition(t *testing.T) {
	lines := []string{
		"alpha beta gamma delta epsilon zeta eta theta",
		strings.Repeat("x", 45),
		"",
		"short",
		"  indented line with several words to wrap around",
	}
	display, segs := wrapSourceLines(lines, 20)
	dispLines := strings.Split(display, "\n")
	if len(dispLines) != len(segs) {
		t.Fatalf("display lines %d != segments %d", len(dispLines), len(segs))
	}
	for i, ln := range dispLines {
		if w := runewidth.StringWidth(ln); w > 20 {
			t.Errorf("display line %d width %d > 20: %q", i, w, ln)
		}
	}
	// Segments partition each original line exactly.
	for src, line := range lines {
		var joined strings.Builder
		for i, seg := range segs {
			if seg.src == src {
				joined.WriteString(dispLines[i])
			}
		}
		if joined.String() != line {
			t.Errorf("source line %d partition = %q, want %q", src, joined.String(), line)
		}
	}
}

func TestSourceViewWrapCopyExact(t *testing.T) {
	long := "The quick brown fox jumps over the lazy dog and then keeps " +
		"running through the forest toward the river bank beyond."
	body := "# T\n\n" + long + "\n\nAfter.\n"
	m := renderCrumbPager(t, body, 100, 30) // text width 80
	m.enterSourceView()
	// The long line wraps: more display lines than source lines.
	if len(m.sourceViewWrap) <= len(m.sourceViewLines) {
		t.Fatalf("source did not wrap: %d display, %d source",
			len(m.sourceViewWrap), len(m.sourceViewLines))
	}
	for _, ln := range strings.Split(m.sourceContent, "\n") {
		if w := runewidth.StringWidth(ln); w > 80 {
			t.Errorf("wrapped source line width %d > 80", w)
		}
	}
	// Select the whole wrapped line across its display lines:
	// display line of source line 2 through its last segment.
	first := m.sourceDisplayLine(2)
	last := first
	for last+1 < len(m.sourceViewWrap) && m.sourceViewWrap[last+1].src == 2 {
		last++
	}
	if last == first {
		t.Fatal("long line occupies one display line")
	}
	m.tsel = textSel{active: true,
		anchor: textPoint{line: first, col: 0},
		end:    textPoint{line: last, col: 79}}
	if got := m.selectedSourceText(); got != long {
		t.Errorf("wrapped copy = %q, want exact original %q", got, long)
	}
	// Partial selection across the wrap boundary: from inside
	// the first segment to inside the second, no inserted
	// newline or space.
	m.tsel = textSel{active: true,
		anchor: textPoint{line: first, col: 10},
		end:    textPoint{line: first + 1, col: 5}}
	seg := m.sourceViewWrap[first+1]
	want := long[10 : seg.start+6]
	if got := m.selectedSourceText(); got != want {
		t.Errorf("partial wrapped copy = %q, want %q", got, want)
	}
	// Dragging with the mouse over the wrapped lines copies
	// the same exact text.
	m.tsel = textSel{}
	m.viewport.SetYOffset(0)
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: first, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 79, Y: last, Button: tea.MouseLeft})
	m, cmd := m.update(tea.MouseReleaseMsg{X: 79, Y: last, Button: tea.MouseLeft})
	if cmd == nil {
		t.Error("release over wrapped source returned no copy command")
	}
	if got := m.selectedSourceText(); got != long {
		t.Errorf("drag copy = %q, want %q", got, long)
	}
}

func TestSourceViewSearchAcrossWrap(t *testing.T) {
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
	// A query spanning the wrap boundary is found whole.
	seg := m.sourceViewWrap[m.sourceDisplayLine(2)+1]
	span := long[seg.start-4 : seg.start+6]
	m.search.query = span
	m.recomputeSearch()
	if len(m.search.occ) != 1 {
		t.Fatalf("wrap-spanning %q occurrences = %d, want 1", span, len(m.search.occ))
	}
	if len(m.search.occ[0].spans) < 2 {
		t.Errorf("wrap-spanning occurrence spans = %d, want >= 2",
			len(m.search.occ[0].spans))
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

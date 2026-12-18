package ui

import (
	"strings"
	"testing"
)

// Tests for the v1.9.3 navbar refinements to design B1: on
// Left, panning has priority over entering the panel (item 1);
// the handle chars lose their underline (item 2); the `<`
// handle moves one cell inside the box (item 3).

// tocWideBody has headings, one text link, and a line far
// wider than any test viewport, so the pan can actually move.
func tocWideBody() string {
	return "# Title\n\nIntro [first](a.md) link here.\n\n```\n" +
		strings.Repeat("x", 400) + "\n```\n\n## Later\n\nEnd.\n"
}

// --- item 1: pan before panel on Left ---

func TestToc193LeftPansBeforeEnteringNoSelection(t *testing.T) {
	m := renderTocPager(t, tocWideBody(), 300, 24)
	m, _ = m.update(kRight)
	m, _ = m.update(kRight)
	if m.hoff != 16 {
		t.Fatalf("hoff = %d after two right pans, want 16", m.hoff)
	}
	// Each Left un-pans a step; none enters the panel — the
	// last step lands on the limit and still does not enter.
	for _, want := range []int{8, 0} {
		m, _ = m.update(kLeft)
		if m.hoff != want {
			t.Fatalf("hoff = %d, want %d (left should pan, not enter)", m.hoff, want)
		}
		if m.tocSel != -1 {
			t.Fatalf("left entered the panel at hoff %d, before the limit", want)
		}
	}
	// At the limit, Left enters, landing on the current section.
	m, _ = m.update(kLeft)
	if m.tocSel < 0 {
		t.Fatal("left at the pan limit did not enter the panel")
	}
	want := m.tocCurrent()
	if want < 0 {
		want = 0
	}
	if m.tocSel != want {
		t.Errorf("entered at entry %d, want %d (the current section)", m.tocSel, want)
	}
	if m.hoff != 0 {
		t.Errorf("hoff = %d after entering, want 0", m.hoff)
	}
}

func TestToc193LeftPansBeforeEnteringWithSelection(t *testing.T) {
	m := renderTocPager(t, tocWideBody(), 300, 24)
	// Down past the fold stops to the "first" link (B2):
	// Right from the paragraph stop reaches the link on
	// its line (v2.5.1).
	for i := 0; i < 15 && (m.selIdx < 0 || m.links[m.selIdx].kind == kindFold); i++ {
		m, _ = m.update(kDown)
		if m.selIdx >= 0 && strings.HasPrefix(m.links[m.selIdx].foldKey, "p:") {
			m, _ = m.update(kRight)
		}
	}
	link := m.selIdx
	if link < 0 {
		t.Fatal("down selected no text link")
	}
	m.hoff = 0              // drop the selection-visibility pan
	m, _ = m.update(kRight) // no link right of it on its line: pans
	if m.hoff != 8 {
		t.Fatalf("hoff = %d, want 8 (right panned)", m.hoff)
	}
	if m.selIdx != link {
		t.Fatalf("the pan pruned the selection (selIdx = %d, want %d)", m.selIdx, link)
	}
	// Left un-pans instead of entering; the one-line
	// paragraph has no fold stop (v2.6.1), so the link
	// stays selected.
	for i := 0; i < 5 && m.hoff > 0; i++ {
		m, _ = m.update(kLeft)
		if m.tocSel != -1 {
			t.Fatalf("left entered the panel at hoff %d, before the limit", m.hoff)
		}
	}
	if m.hoff != 0 {
		t.Fatalf("hoff = %d, want pan back to 0", m.hoff)
	}
	if m.selIdx != link {
		t.Fatalf("selIdx = %d after un-panning, want the link %d", m.selIdx, link)
	}
	link = m.selIdx
	// At the limit, Left enters, remembering the link for the
	// restoring exits.
	m, _ = m.update(kLeft)
	if m.tocSel < 0 {
		t.Fatal("left at the pan limit did not enter the panel")
	}
	if m.tocSavedSel != link {
		t.Errorf("tocSavedSel = %d, want the entry link %d", m.tocSavedSel, link)
	}
}

func TestToc193LeftPansBeforeEnteringNoLinks(t *testing.T) {
	body := "# Title\n\n## Alpha\n\n```\n" + strings.Repeat("x", 400) + "\n```\n\n## Beta\n\nBeta body.\n"
	m := renderTocPager(t, body, 300, 24)
	for _, l := range m.links {
		if l.kind != kindFold {
			t.Fatalf("fixture has link %v, want none (fold stops aside)", l)
		}
	}
	m, _ = m.update(kRight) // no links: the key falls through to a pan
	if m.hoff != 8 {
		t.Fatalf("hoff = %d, want 8", m.hoff)
	}
	m, _ = m.update(kLeft) // pans back; no entry
	if m.hoff != 0 || m.tocSel != -1 {
		t.Fatalf("left with hoff > 0: hoff=%d tocSel=%d, want a pan back to 0, no entry",
			m.hoff, m.tocSel)
	}
	m, _ = m.update(kLeft) // at the limit: enters
	if m.tocSel < 0 {
		t.Error("left at the pan limit did not enter the panel in a link-less document")
	}
}

func TestToc193StripExpandsOnlyAtPanLimit(t *testing.T) {
	m := renderTocPager(t, tocWideBody(), 100, 24)
	if m.tocOpen() {
		t.Fatal("a narrow terminal starts open")
	}
	m, _ = m.update(kRight)
	if m.hoff != 8 {
		t.Fatalf("hoff = %d, want 8", m.hoff)
	}
	// Left un-pans; the strip stays a strip.
	m, _ = m.update(kLeft)
	if m.hoff != 0 {
		t.Fatalf("hoff = %d, want 0", m.hoff)
	}
	if m.tocOpen() || m.tocSel != -1 {
		t.Fatal("left expanded the strip before the pan limit")
	}
	// At the limit, Left expands the strip and enters it.
	m, _ = m.update(kLeft)
	if !m.tocOpen() || !m.tocOverlay() {
		t.Error("left at the pan limit did not expand the strip as an overlay")
	}
	if m.tocSel < 0 {
		t.Error("left at the pan limit did not enter the panel")
	}
}

// --- item 2: the handle chars are not underlined ---

func TestToc193HandleCharsNotUnderlined(t *testing.T) {
	// The strip's `>`.
	row := tocStripRow(12, 24)
	if !strings.Contains(row, tocHandleStyleOn+">") {
		t.Errorf("strip `>` lacks the handle style: %q", row)
	}
	if strings.Contains(row, "\x1b[4m") {
		t.Errorf("strip `>` is underlined: %q", row)
	}
	// The panel's `<`: bold in the default terminal colour, no underline — while
	// the current-section style keeps its underline.
	m := renderTocPager(t, tocBody, 300, 24)
	line := strings.Split(m.View(), "\n")[m.viewport.Height()/2]
	if !strings.Contains(line, tocHandleStyleOn+"<") {
		t.Errorf("the `<` handle lacks the handle style: %q", line)
	}
	if strings.Contains(line, tocCurrentStyleOn+"<") {
		t.Errorf("the `<` handle is underlined: %q", line)
	}
	if !strings.Contains(tocCurrentStyleOn, "\x1b[4m") {
		t.Error("the current-section style lost its underline; only the handles change")
	}
}

// --- item 3: the `<` sits inside the box ---

func TestToc193HandleInsideUnbrokenBorder(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	h := m.viewport.Height()
	pw := m.tocPanelWidth()
	row := []rune(plainOf(strings.Split(m.View(), "\n")[h/2]))
	if row[pw-1] != '│' {
		t.Errorf("middle row cell %d = %q, want the unbroken right border", pw-1, row[pw-1])
	}
	if row[pw-2] != '<' {
		t.Errorf("middle row cell %d = %q, want the `<` one inside the border", pw-2, row[pw-2])
	}
	// Every entry row's border cell is a border too: the
	// handle row is the only difference, and it is inside.
	// (Rows 0-2 are the box tabs since v2.9.3.)
	for r := 3; r < h-1; r++ {
		rr := []rune(plainOf(strings.Split(m.View(), "\n")[r]))
		if rr[pw-1] != '│' {
			t.Errorf("row %d border cell = %q, want │", r, rr[pw-1])
		}
	}
}

func TestToc193HandleClickBeatsEntryOnSameRow(t *testing.T) {
	// A short viewport puts an entry on the middle row.
	m := renderTocPager(t, tocBody, 300, 10)
	h := m.viewport.Height()
	pw := m.tocPanelWidth()
	idx := m.tocEntryAtRow(h / 2)
	if idx < 0 {
		t.Fatalf("fixture: the middle row %d carries no entry", h/2)
	}
	row := []rune(plainOf(strings.Split(m.View(), "\n")[h/2]))
	if row[pw-2] != '<' || row[pw-1] != '│' {
		t.Fatalf("middle row handle cells = %q/%q, want `<`/│", row[pw-2], row[pw-1])
	}
	// Clicking the entry's text on that row follows it.
	f := clickAt(m, 5, h/2)
	if got := f.viewport.YOffset(); got != m.toc[idx].line {
		t.Errorf("entry click: top line = %d, want entry %d's line %d", got, idx, m.toc[idx].line)
	}
	// Clicking the handle cell on the same row collapses
	// instead — it never follows.
	c := clickAt(m, pw-2, h/2)
	if c.tocOpen() {
		t.Error("a click on the handle cell did not collapse the panel")
	}
	if got := c.viewport.YOffset(); got != m.viewport.YOffset() {
		t.Errorf("the handle click moved the view (top line %d -> %d): it followed the entry",
			m.viewport.YOffset(), got)
	}
}

func TestToc193NarrowPanelHasNoHandle(t *testing.T) {
	// A margin of 5 with the threshold lowered to fit it: the
	// panel opens 4 cells wide — too narrow for a box, so no
	// handle exists.
	m := renderTocPager(t, tocBody, 90, 24)
	m.common.cfg.TocMinMargin = 4
	if !m.tocOpen() {
		t.Fatal("the panel did not open in the lowered-threshold margin")
	}
	if pw := m.tocPanelWidth(); pw >= 5 {
		t.Fatalf("panel width = %d, want the unboxed fallback (< 5)", pw)
	}
	if m.tocHandleAt(m.tocPanelWidth()-2, m.viewport.Height()/2) {
		t.Error("the unboxed panel reports a handle cell")
	}
	// Scope to the panel's own cells: the notes strip's
	// `<` tab at the right edge (v2.10.0) is not a handle.
	if line := strings.Split(m.View(), "\n")[m.viewport.Height()/2]; strings.Contains(cellSlice(plainOf(line), 0, m.tocPanelWidth()), "<") {
		t.Errorf("the unboxed panel paints a handle: %q", plainOf(line))
	}
}

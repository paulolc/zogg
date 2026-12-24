package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B1: the table-of-contents side panel.
//
// The fixture harness renders with GlamourMaxWidth 80 and
// MaxIndent 50, so the centring margin is 50 at viewport width
// 300 (roomy at the default toc_min_margin), 10 at width 100
// and 5 at width 90 (both collapsed to the strip).

func renderTocPager(t *testing.T, body string, w, h int) pagerModel {
	t.Helper()
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
			ImplicitLinks:   true,
		},
		styles: newStyles(true),
		width:  w,
		height: h,
		cwd:    dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: doc, Note: "doc.md", Body: body}
	m.setSize(w, h)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap, srcLines: b.srcLines, details: b.details, paragraphs: b.paragraphs, width: m.viewport.Width(),
	})
	return m
}

const tocBody = `# Title

Intro [first](a.md) link here.

## Alpha

Alpha body text.

## Beta

Beta body text.

## Gamma

Gamma body text.

## Delta

Delta body text.

Trailing filler one.

Trailing filler two.

Trailing filler three.

Trailing filler four.

Trailing filler five.

Trailing filler six.
`

func key(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: string(code)}
}

func TestTocNoHeadingsNoPanel(t *testing.T) {
	for _, body := range []string{
		"Just prose.\n\nMore prose with [a link](a.md).\n",
		"```\ncode only, no headings\n```\n",
	} {
		m := renderTocPager(t, body, 300, 24)
		if len(m.toc) != 0 {
			t.Fatalf("toc = %v, want no entries for %q", m.toc, body)
		}
		if m.tocOpen() {
			t.Error("panel open for a document without headings")
		}
		if got := m.tocOcclusion(); got != 0 {
			t.Errorf("occlusion = %d, want 0 (no panel, no strip)", got)
		}
		if got := m.paintTocPanel("line"); got != "line" {
			t.Errorf("paintTocPanel changed the view: %q", got)
		}
		if strings.Contains(plainOf(m.View()), "┌") {
			t.Error("the strip box shows for a document without headings")
		}
	}
}

func TestTocWideMarginOpenByDefault(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	if m.margin != 50 {
		t.Fatalf("margin = %d, want 50", m.margin)
	}
	if len(m.toc) != 5 {
		t.Fatalf("toc entries = %d, want 5", len(m.toc))
	}
	if m.toc[0].text != "Title" || m.toc[0].level != 1 {
		t.Errorf("first entry = %+v, want the H1 as authored", m.toc[0])
	}
	if m.toc[1].text != "Alpha" || m.toc[1].level != 2 {
		t.Errorf("second entry = %+v, want Alpha at level 2", m.toc[1])
	}
	if !m.tocOpen() {
		t.Fatal("panel not open by default in a roomy margin")
	}
	if m.tocOverlay() {
		t.Error("a roomy panel must not be overlay mode")
	}
	// The box is the margin minus the separation column
	// (v1.9.2); the footprint — box plus gap — is the margin.
	if got := m.tocPanelWidth(); got != 49 {
		t.Errorf("panel width = %d, want the margin minus the gap (49)", got)
	}
	if got := m.tocOcclusion(); got != 50 {
		t.Errorf("occlusion = %d, want 50", got)
	}
	// The panel is boxed (v1.9.1): line 0 is the top border,
	// and the first entry sits two rows down and two cells in —
	// the border plus the padding inside it.
	m.hist = append([]histEntry{{path: "/tmp/prev.md"}}, m.hist...)
	m.histIdx = 1
	view := strings.Split(m.View(), "\n")
	if first := plainOf(view[0]); !strings.HasPrefix(first, "< BACK") {
		t.Errorf("view line 0 = %q, want BACK at the top-left edge (v2.10.0)", first)
	}
	if got := plainOf(view[1]); !strings.HasPrefix(got, "┌─────────┬─────┐") {
		t.Errorf("view line 1 = %q, want tab tops below the buttons row", got)
	}
	if got := plainOf(view[4]); !strings.HasPrefix(got, "│Title") {
		t.Errorf("view line 4 = %q, want the Title entry inside the box", got)
	}
}

func TestTocNarrowMarginStrip(t *testing.T) {
	for _, w := range []int{100, 90} {
		m := renderTocPager(t, tocBody, w, 24)
		if m.tocOpen() {
			t.Fatalf("width %d: panel open below the threshold", w)
		}
		if got := m.tocOcclusion(); got != tocStripWidth+1 {
			t.Errorf("width %d: occlusion = %d, want the strip box's %d cells plus its gap", w, got, tocStripWidth)
		}
		// The collapsed form is a vertical line only
		// (v2.9.6; 3-wide box before), with a single `>`
		// beside it on the vertically middle row.
		view := strings.Split(plainOf(m.View()), "\n")
		h := m.viewport.Height()
		if got := view[0]; !strings.HasPrefix(got, "│  ") {
			t.Errorf("width %d: view line 0 = %q, want the strip line, no box", w, got)
		}
		if got := view[h-1]; !strings.HasPrefix(got, "│  ") {
			t.Errorf("width %d: view line %d = %q, want the strip line, no box", w, h-1, got)
		}
		if got := view[h/2]; !strings.HasPrefix(got, "│> ") {
			t.Errorf("width %d: middle view line = %q, want the strip's `>`", w, got)
		}
	}
}

func TestTocMinMarginDefaultAndConfig(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m.common.cfg.TocMinMargin = 0
	if got := m.tocMinMargin(); got != 50 {
		t.Errorf("tocMinMargin with an unset config = %d, want the default 50", got)
	}
	// A threshold at the margin makes a narrow document roomy.
	n := renderTocPager(t, tocBody, 100, 24)
	if n.tocOpen() {
		t.Fatal("margin 10 open at the default threshold")
	}
	n.common.cfg.TocMinMargin = 10
	if !n.tocOpen() || n.tocOverlay() {
		t.Error("margin 10 with toc_min_margin 10 should be open in the margin")
	}
	// A threshold above the margin collapses a roomy document.
	m.common.cfg.TocMinMargin = 200
	if m.tocOpen() {
		t.Error("margin 50 open with toc_min_margin 200")
	}
}

func TestTocHighlightIsDeepestHeadingAtTopLine(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 10)
	// Set the top line exactly on a heading, between headings,
	// and just before the next one: the governing entry is the
	// deepest heading at or above it.
	m.viewport.SetYOffset(m.toc[2].line)
	if got := m.tocCurrent(); got != 2 {
		t.Errorf("current at Beta's line = %d, want 2", got)
	}
	m.viewport.SetYOffset(m.toc[2].line + 1)
	if got := m.tocCurrent(); got != 2 {
		t.Errorf("current below Beta = %d, want 2", got)
	}
	m.viewport.SetYOffset(m.toc[3].line - 1)
	if got := m.tocCurrent(); got != 2 {
		t.Errorf("current just above Gamma = %d, want 2", got)
	}
	m.viewport.SetYOffset(m.toc[3].line)
	if got := m.tocCurrent(); got != 3 {
		t.Errorf("current at Gamma's line = %d, want 3", got)
	}
}

func TestTocHighlightTracksScrolling(t *testing.T) {
	m := renderTocPager(t, tocLongBody(12), 300, 24)
	before := m.tocCurrent()
	for i := 0; i < 3; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	cur := m.tocCurrent()
	if cur <= before {
		t.Fatalf("current entry did not advance with scrolling: %d -> %d", before, cur)
	}
	top := m.viewport.YOffset()
	if m.toc[cur].line > top {
		t.Errorf("current entry's line %d is below the top line %d", m.toc[cur].line, top)
	}
	if cur+1 < len(m.toc) && m.toc[cur+1].line <= top {
		t.Errorf("entry %d also governs the top line; current = %d is not the deepest", cur+1, cur)
	}
	// The current entry is underlined (v2.1.0; white, bold
	// and underlined in v1.9.1) at its panel row — two rows
	// below its entry index, past the box's border and title
	// row.
	row := cur - m.tocOffset + 3 // border, title, empty row (v2.4.6)
	line := strings.Split(m.View(), "\n")[row]
	if !strings.Contains(line, "\x1b[4m") {
		t.Errorf("panel row %d lacks the current-section underline: %q", row, line)
	}
	if !strings.Contains(plainOf(line), m.toc[cur].text) {
		t.Errorf("panel row %d = %q, want the current entry %q", row, plainOf(line), m.toc[cur].text)
	}
}

func TestTocToggleAndResizeOverride(t *testing.T) {
	resize := func(m pagerModel, w, h int) pagerModel {
		m.setSize(w, h)
		_, cmd := m.update(tea.WindowSizeMsg{Width: w, Height: h})
		if cmd == nil {
			t.Fatal("resize produced no render command")
		}
		msg, ok := runCmd(t, cmd).(contentRenderedMsg)
		if !ok {
			t.Fatalf("resize render produced %T", msg)
		}
		m, _ = m.update(msg)
		return m
	}

	// Roomy: open by default, body focused. R10: `t`
	// focuses the open panel; `t` again while focused
	// collapses it, and the manual choice survives a
	// resize re-render.
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(key('t'))
	if !m.tocOpen() || m.navFocus != navFocusContents {
		t.Fatalf("t on open panel: open=%v focus=%v, want open+TOC",
			m.tocOpen(), m.navFocus)
	}
	m, _ = m.update(key('t'))
	if m.tocOpen() {
		t.Fatal("t while focused did not close the roomy panel")
	}
	if m.navFocus != navFocusBody {
		t.Errorf("collapse focus = %v, want body", m.navFocus)
	}
	m = resize(m, 320, 24)
	if m.tocOpen() {
		t.Error("a resize overrode the manual close")
	}
	m, _ = m.update(key('t'))
	if !m.tocOpen() || m.navFocus != navFocusContents {
		t.Error("t did not reopen and focus the panel")
	}

	// Narrow: collapsed by default; `t` opens and focuses
	// the overlay and the choice survives a resize too.
	n := renderTocPager(t, tocBody, 100, 24)
	n, _ = n.update(key('t'))
	if !n.tocOpen() || !n.tocOverlay() || n.navFocus != navFocusContents {
		t.Fatal("t did not open+focus the overlay on a narrow terminal")
	}
	n = resize(n, 110, 24)
	if !n.tocOpen() {
		t.Error("a resize overrode the manual open")
	}
}

func TestTocTextLayoutIdenticalOpenOrClosed(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	open := strings.Split(plainOf(m.View()), "\n")
	// R10: first `t` focuses the open panel, second
	// collapses it back to body focus for the comparison.
	m, _ = m.update(key('t'))
	m, _ = m.update(key('t'))
	if m.tocOpen() {
		t.Fatal("t while focused did not collapse the panel")
	}
	closed := strings.Split(plainOf(m.View()), "\n")
	if len(open) != len(closed) {
		t.Fatalf("line counts differ: %d vs %d", len(open), len(closed))
	}
	// Past the margin (the panel's width), the text is laid out
	// identically whether the panel is open or collapsed.
	// (Compared by runes: the strip's marker is a multi-byte
	// rune of one cell.) The status bar (last line) is
	// excluded: its owner/Esc hint legitimately differs
	// (R25) and shifts the note.
	if !strings.Contains(open[len(open)-1], "Esc collapse navbar") ||
		!strings.Contains(closed[len(closed)-1], "Esc exit dialog") {
		t.Errorf("status hints: open %q closed %q",
			open[len(open)-1], closed[len(closed)-1])
	}
	for i := range open[:len(open)-1] {
		ro, rc := []rune(open[i]), []rune(closed[i])
		if len(ro) < 50 || len(rc) < 50 {
			continue
		}
		if string(ro[50:]) != string(rc[50:]) {
			t.Errorf("line %d text differs past the margin:\n open:  %q\n closed: %q", i, string(ro[50:]), string(rc[50:]))
		}
	}
}

func tocLongBody(n int) string {
	var sb strings.Builder
	sb.WriteString("# Title\n\nIntro [first](a.md) link.\n\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "## Section %02d\n\n", i)
		for j := 0; j < 6; j++ {
			sb.WriteString("Filler prose line.\n\n")
		}
	}
	return sb.String()
}

func TestTocWalkEnterMoveFollow(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 10)
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	left := tea.KeyPressMsg{Code: tea.KeyLeft}

	// Down selects the first visible text link.
	m, _ = m.update(down)
	if m.selIdx < 0 {
		t.Fatal("down selected no text link")
	}

	// Left from the text link enters the panel, landing on the
	// current visible section's entry (v1.9.1).
	m, _ = m.update(left)
	if m.tocSel < 0 || m.selIdx != -1 {
		t.Fatalf("left did not enter the panel: tocSel=%d selIdx=%d", m.tocSel, m.selIdx)
	}
	want := m.tocCurrent()
	if want < 0 {
		want = 0
	}
	if m.tocSel != want {
		t.Errorf("entered at entry %d, want %d (the current section)", m.tocSel, want)
	}

	// Down and up move entry to entry.
	sel := m.tocSel
	m, _ = m.update(down)
	if m.tocSel != sel+1 {
		t.Fatalf("down in the panel: tocSel = %d, want %d", m.tocSel, sel+1)
	}
	m, _ = m.update(up)
	if m.tocSel != sel {
		t.Fatalf("up in the panel: tocSel = %d, want %d", m.tocSel, sel)
	}

	// Enter follows the entry: an anchor jump to its heading
	// line, recorded as an anchor history stop.
	histBefore := len(m.hist)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.tocSel != -1 {
		t.Error("the walk stayed in the panel after following")
	}
	if got := m.viewport.YOffset(); got != m.toc[sel].line {
		t.Errorf("after follow, top line = %d, want the heading line %d", got, m.toc[sel].line)
	}
	if len(m.hist) != histBefore+1 {
		t.Fatalf("history = %d stops, want %d (the follow is a stop)", len(m.hist), histBefore+1)
	}
	if stop := m.hist[m.histIdx]; !stop.anchor || stop.yoff != m.toc[sel].line {
		t.Errorf("follow stop = %+v, want an anchor stop at the heading line", stop)
	}

	// `b` returns from the anchor stop (v2.9.8).
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	if got := m.viewport.YOffset(); got != 0 {
		t.Errorf("after b, top line = %d, want 0 (back from the anchor stop)", got)
	}
}

func TestTocWalkRightLeavesWithoutFollowing(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown}) // text link
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft}) // into the panel
	if m.tocSel < 0 {
		t.Fatal("the walk did not enter the panel")
	}
	yoff := m.viewport.YOffset()
	histBefore := len(m.hist)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.tocSel != -1 {
		t.Error("right did not leave the panel")
	}
	if m.selIdx < 0 {
		t.Error("right out of the panel selected no text link")
	}
	if m.viewport.YOffset() != yoff || len(m.hist) != histBefore {
		t.Error("leaving the panel followed the entry (the view or history moved)")
	}
	if !m.tocOpen() {
		t.Error("leaving the panel in margin mode collapsed it")
	}
}

func TestTocDuplicateHeadingsLandOnTheirOwnLine(t *testing.T) {
	body := "# Title\n\n## Dup\n\nFirst dup body.\n\n## Mid\n\nMiddle body.\n\n## Dup\n\nSecond dup body.\n\nTrailing one.\n\nTrailing two.\n\nTrailing three.\n\nTrailing four.\n"
	m := renderTocPager(t, body, 300, 8)
	if len(m.toc) != 4 || m.toc[1].text != "Dup" || m.toc[3].text != "Dup" {
		t.Fatalf("toc = %+v, want Title/Dup/Mid/Dup", m.toc)
	}
	if m.toc[1].line == m.toc[3].line {
		t.Fatal("the duplicate entries share a line")
	}
	if anchor := m.anchors["dup"]; anchor != m.toc[1].line {
		t.Fatalf("slug anchor = %d, want the first Dup's line %d", anchor, m.toc[1].line)
	}
	// Following the second Dup goes by line, not slug: it lands
	// on its own instance, past the slug's target.
	if _, ok := m.followTocEntry(3); !ok {
		t.Fatal("following the second Dup failed")
	}
	if got := m.viewport.YOffset(); got != m.toc[3].line {
		t.Errorf("top line = %d, want the second Dup's line %d", got, m.toc[3].line)
	}
}

func TestTocOverlayCollapseTriggers(t *testing.T) {
	click := func(m pagerModel, x, y int) pagerModel {
		m, _ = m.update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		return m
	}
	open := func(m pagerModel) pagerModel {
		m, _ = m.update(key('t'))
		if !m.tocOverlay() {
			t.Fatal("the panel did not open as an overlay")
		}
		return m
	}

	m := renderTocPager(t, tocBody, 100, 10)
	if m.tocOpen() {
		t.Fatal("a narrow terminal starts open")
	}

	// Esc collapses the overlay before it can mean Previous:
	// no history move happens.
	m = open(m)
	histIdx := m.histIdx
	m, cmd := m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.tocOpen() {
		t.Error("Esc did not collapse the overlay")
	}
	if m.histIdx != histIdx || cmd != nil {
		t.Error("Esc moved in history instead of only collapsing the panel")
	}

	// R26 as amended by Robustness III (v2.16.4): a click
	// on the text acts on the body — focus moves there and
	// the overlay covering the text closes, nothing is
	// followed on plain text.
	m = open(m)
	histBefore := len(m.hist)
	m = click(m, 60, 3)
	if m.tocOpen() {
		t.Error("a text click left the overlapping overlay open")
	}
	if m.navFocus != navFocusBody {
		t.Errorf("text click focus = %v, want body", m.navFocus)
	}
	if len(m.hist) != histBefore || m.viewport.YOffset() != 0 {
		t.Error("the plain-text click followed or scrolled")
	}

	// Following an entry collapses the overlay.
	m = open(m)
	m = click(m, 3, 4) // entry row 1 (Alpha), below border, title and empty rows
	if m.tocOpen() {
		t.Error("following an entry did not collapse the overlay")
	}
	if got := m.viewport.YOffset(); got != m.toc[1].line {
		t.Errorf("after the entry click, top line = %d, want Alpha's line %d", got, m.toc[1].line)
	}

	// The walk leaving the panel collapses the overlay:
	// body link selected, `t` focuses the TOC (R10),
	// Right returns to the body with the link restored
	// (R13/R14).
	m = renderTocPager(t, tocBody, 100, 10)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	link := m.selIdx
	if link < 0 {
		t.Fatal("down selected no text link")
	}
	m = open(m)
	if m.tocSel < 0 || m.navFocus != navFocusContents {
		t.Fatal("t did not focus the overlay panel")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.tocOpen() {
		t.Error("the walk leaving the panel did not collapse the overlay")
	}
	if m.tocSel != -1 || m.selIdx != link || m.navFocus != navFocusBody {
		t.Errorf("after leaving: tocSel=%d selIdx=%d focus=%v, want link %d in body",
			m.tocSel, m.selIdx, m.navFocus, link)
	}

	// Scrolling does NOT collapse the overlay.
	m = open(m)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if !m.tocOpen() {
		t.Error("scrolling collapsed the overlay")
	}
}

func TestTocStripClickExpands(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m, _ = m.update(tea.MouseClickMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 0, Y: 2, Button: tea.MouseLeft})
	if !m.tocOpen() {
		t.Fatal("a strip click did not expand the panel")
	}
	if !m.tocOverlay() {
		t.Error("a strip expansion on a narrow terminal should be overlay mode")
	}
	// A click on the text of a margin-mode panel does not
	// collapse it.
	r := renderTocPager(t, tocBody, 300, 24)
	r, _ = r.update(tea.MouseClickMsg{X: 120, Y: 2, Button: tea.MouseLeft})
	r, _ = r.update(tea.MouseReleaseMsg{X: 120, Y: 2, Button: tea.MouseLeft})
	if !r.tocOpen() {
		t.Error("a text click collapsed the margin-mode panel")
	}
}

func TestTocPanelIndependentScrolling(t *testing.T) {
	// 41 entries, fewer visible rows than entries: the panel
	// must scroll to keep the walk selection visible.
	m := renderTocPager(t, tocLongBody(40), 300, 14)
	h := m.tocVisibleRows()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown}) // text link
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft}) // into the panel
	if m.tocSel < 0 {
		t.Fatal("the walk did not enter the panel")
	}
	for i := 0; i < 30; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if want := m.tocSel - h + 1; m.tocOffset != want {
		t.Errorf("panel offset = %d, want %d (selection %d on the bottom row)", m.tocOffset, want, m.tocSel)
	}
	for i := 0; i < 40; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyUp})
	}
	if m.tocSel != 0 || m.tocOffset != 0 {
		t.Errorf("after walking to the top: tocSel=%d offset=%d, want 0/0", m.tocSel, m.tocOffset)
	}

	// The wheel over the panel scrolls the panel alone.
	yoff := m.viewport.YOffset()
	m, _ = m.update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	if m.tocOffset != 3 {
		t.Errorf("wheel over the panel: offset = %d, want 3", m.tocOffset)
	}
	if m.viewport.YOffset() != yoff {
		t.Error("the wheel over the panel scrolled the text")
	}
	if !m.tocFree {
		t.Error("a wheel scroll of the panel should hold as a manual scroll")
	}
	// A change of the current section re-anchors the panel.
	// PgDn pages the navbar while walking it (v2.9.9), so
	// leave the walk in the body for the body page-down.
	m.navFocus = navFocusBody
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.tocFree {
		t.Error("the manual panel scroll held past a section change")
	}
	cur := m.tocCurrent()
	if cur < m.tocOffset || cur >= m.tocOffset+h {
		t.Errorf("current entry %d not visible in the panel window [%d, %d)", cur, m.tocOffset, m.tocOffset+h)
	}
}

func TestTocPanLeavesPanelFixed(t *testing.T) {
	body := "# Title\n\nSee [early](a.md) now.\n\n```\n" + strings.Repeat("x", 400) + "\n```\n\n## Later\n\nEnd.\n"
	m := renderTocPager(t, body, 300, 24)
	if !m.tocOpen() {
		t.Fatal("panel not open")
	}
	if len(m.links) == 0 {
		t.Fatal("no links in the fixture")
	}
	frag := m.links[0].frags[0]
	if !m.linkVisibleX(0) {
		t.Fatal("the early link should be visible unpanned")
	}
	// Pan so the link's fragment slides under the panel's right
	// edge: it is no longer visible, and asking for it pans back
	// to the panel's edge, not to the line's start.
	m.hoff = frag.cend - m.margin + 1
	m.refreshContent()
	if m.linkVisibleX(0) {
		t.Error("a link under the panel still counts as visible")
	}
	m.selIdx = 0
	m.ensureSelectionVisibleX()
	if want := frag.cstart - m.margin; m.hoff != want {
		t.Errorf("hoff = %d, want %d (the fragment at the panel's edge)", m.hoff, want)
	}
	if !m.linkVisibleX(0) {
		t.Error("the link is still not visible after the corrective pan")
	}
	// With the text panned, the panel still starts at column 0:
	// its box border is on line 0 and the Title entry inside it.
	m.hoff = 60
	m.hist = append([]histEntry{{path: "/tmp/prev.md"}}, m.hist...)
	m.histIdx = 1
	m.refreshContent()
	view := strings.Split(m.View(), "\n")
	if first := plainOf(view[0]); !strings.HasPrefix(first, "< BACK") {
		t.Errorf("panned view line 0 = %q, want BACK at the top-left edge (v2.10.0)", first)
	}
	if got := plainOf(view[1]); !strings.HasPrefix(got, "┌─────────┬─────┐") {
		t.Errorf("panned view line 1 = %q, want panel fixed at column 0", got)
	}
	if entry := plainOf(view[4]); !strings.HasPrefix(entry, "│Title") {
		t.Errorf("panned view line 4 = %q, want the panel's Title entry at column 0", entry)
	}
}

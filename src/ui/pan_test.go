package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Tests for design B9: horizontal panning of the whole text area.

// panPager builds a pager model with the production pan
// configuration at the given size.
func panPager(t *testing.T, w, h int) pagerModel {
	t.Helper()
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:    true,
			GlamourStyle:      "dark",
			GlamourMaxWidth:   80,
			MaxIndent:         50,
			PanStep:           8,
			PanIndicatorRight: " >",
			PanIndicatorLeft:  "< ",
		},
		styles: newStyles(true),
		width:  w,
		height: h,
	}
	m := newPagerModel(common)
	m.setSize(w, h)
	return m
}

// install feeds handcrafted content and links through the render
// installation path.
func install(t *testing.T, m pagerModel, content string, links []docLink) pagerModel {
	t.Helper()
	m.onContentRendered(contentRenderedMsg{
		content: content, links: links, anchors: map[string]int{}, width: m.viewport.Width(),
	})
	return m
}

func TestPanLineShiftClipKeepsEscapes(t *testing.T) {
	// A styled line: SGR colour, an OSC 8 hyperlink over the b's,
	// then plain text, closed by a reset.
	line := "\x1b[38;5;252m" + strings.Repeat("a", 10) +
		"\x1b]8;;https://example.org\x1b\\" + strings.Repeat("b", 10) +
		"\x1b]8;;\x1b\\" + strings.Repeat("c", 10) + "\x1b[0m"
	plain := plainOf(line)
	if len(plain) != 30 {
		t.Fatalf("fixture plain width = %d, want 30", len(plain))
	}
	out := panLine(line, 15, 10, "< ", " >")
	// The window covers cells [15, 25): the last 5 b's and the
	// first 5 c's. The line is cut on the left (no leading
	// blanks) and continues on the right, so both indicators
	// overwrite the edge cells: "< " + 3 b's + 3 c's + " >".
	want := "< " + "bbb" + "ccc" + " >"
	if got := plainOf(out); got != want {
		t.Errorf("panned plain = %q, want %q", got, want)
	}
	// The escape state at the cut point is replayed: the colour
	// and the hyperlink's closing sequence survive, and no
	// sequence is severed (a severed tail would print as text
	// and show up in the plain output, checked above).
	if !strings.Contains(out, "\x1b[38;5;252m") {
		t.Errorf("colour sequence not replayed at the cut: %q", out)
	}
	if !strings.Contains(out, "\x1b]8;;\x1b\\") {
		t.Errorf("hyperlink close not preserved: %q", out)
	}
	if !strings.Contains(out, "\x1b[0m") {
		t.Errorf("trailing reset lost: %q", out)
	}
}

func TestPanLineRightIndicatorOnlyOnOverflow(t *testing.T) {
	short := "short line"
	if got := panLine(short, 0, 40, "< ", " >"); got != short {
		t.Errorf("short line changed: %q", got)
	}
	long := strings.Repeat("x", 50)
	out := panLine(long, 0, 40, "< ", " >")
	if got := plainOf(out); !strings.HasSuffix(got, " >") || runewidth.StringWidth(got) != 40 {
		t.Errorf("overflowing line = %q (width %d), want 40 cells ending in \" >\"", got, runewidth.StringWidth(got))
	}
	// An empty right indicator disables the mark; the line is
	// still clipped.
	out = panLine(long, 0, 40, "< ", "")
	if got := plainOf(out); strings.Contains(got, ">") || runewidth.StringWidth(got) != 40 {
		t.Errorf("indicator-disabled line = %q, want a plain 40-cell clip", got)
	}
}

func TestPanLineLeftIndicatorNeedsRealCut(t *testing.T) {
	// A deeply indented line panned within its own leading
	// blanks loses nothing: no left indicator (Paulo's Q3
	// correction).
	deep := strings.Repeat(" ", 20) + strings.Repeat("x", 60)
	out := panLine(deep, 10, 40, "< ", " >")
	got := plainOf(out)
	if strings.HasPrefix(got, "<") {
		t.Errorf("line panned within its blanks shows a left indicator: %q", got)
	}
	if !strings.HasPrefix(got, strings.Repeat(" ", 10)) {
		t.Errorf("line panned within its blanks should keep the remaining 10: %q", got)
	}
	// Panned past the blanks, content is cut: the indicator
	// marks the loss.
	out = panLine(deep, 25, 40, "< ", " >")
	got = plainOf(out)
	if !strings.HasPrefix(got, "< ") {
		t.Errorf("line cut on the left lacks its indicator: %q", got)
	}
	// A line with no leading blanks is cut by any pan.
	flush := strings.Repeat("y", 60)
	out = panLine(flush, 5, 40, "< ", " >")
	if got := plainOf(out); !strings.HasPrefix(got, "< ") {
		t.Errorf("flush line cut on the left lacks its indicator: %q", got)
	}
	// An empty left indicator disables the mark.
	out = panLine(flush, 5, 40, "", " >")
	if got := plainOf(out); strings.HasPrefix(got, "<") {
		t.Errorf("left indicator not disabled by the empty value: %q", got)
	}
}

func TestPanByClampsAtMaxHoff(t *testing.T) {
	m := panPager(t, 60, 12)
	m = install(t, m, "short\n"+strings.Repeat("a", 150), nil)
	if got := m.maxHoff(); got != 90 {
		t.Fatalf("maxHoff = %d, want 90 (150 wide, viewport 60)", got)
	}
	if !m.panBy(1000) || m.hoff != 90 {
		t.Errorf("panBy(1000): hoff = %d, want a move clamped to 90", m.hoff)
	}
	if m.panBy(8) {
		t.Error("panBy past maxHoff reported a move")
	}
	if !m.panBy(-1000) || m.hoff != 0 {
		t.Errorf("panBy(-1000): hoff = %d, want a move clamped to 0", m.hoff)
	}
	if m.panBy(-8) {
		t.Error("panBy below 0 reported a move")
	}
}

func TestPanStepConfigDefault(t *testing.T) {
	// An unset step selects the default of 8; a configured step
	// is honoured.
	m := panPager(t, 60, 12)
	m.common.cfg.PanStep = 0
	if got := m.panCfg().step; got != 8 {
		t.Errorf("unset pan step = %d, want the default 8", got)
	}
	m.common.cfg.PanStep = 3
	if got := m.panCfg().step; got != 3 {
		t.Errorf("configured pan step = %d, want 3", got)
	}
}

// panFixture installs a document with a long line carrying a
// link far to the right, plus two links sharing a short line.
func panFixture(t *testing.T) pagerModel {
	t.Helper()
	long := strings.Repeat("a", 100) + "FARLINK" + strings.Repeat("a", 43) // link at col 100, line width 150
	short := "aa" + strings.Repeat(" ", 8) + "bb"
	content := short + "\n" + long
	frag := func(line, cstart, cend int) spanFrag {
		return spanFrag{line: line, start: cstart, end: cend, cstart: cstart, cend: cend}
	}
	links := []docLink{
		{text: "aa", dest: "a.md", kind: kindFile, frags: []spanFrag{frag(0, 0, 2)}, line: 0, col: 0},
		{text: "bb", dest: "b.md", kind: kindFile, frags: []spanFrag{frag(0, 10, 12)}, line: 0, col: 10},
		{text: "FARLINK", dest: "far.md", kind: kindFile, frags: []spanFrag{frag(1, 100, 107)}, line: 1, col: 100},
	}
	m := panPager(t, 60, 12)
	return install(t, m, content, links)
}

func TestLeftRightFallThroughToPan(t *testing.T) {
	m := panFixture(t)

	// No selection: Right pans, it does not select.
	if !m.moveLink(dirRight) {
		t.Fatal("Right with no selection not consumed")
	}
	if m.selIdx != -1 {
		t.Errorf("Right with no selection selected link %d; it must pan instead", m.selIdx)
	}
	if m.hoff != 8 {
		t.Fatalf("hoff = %d, want one step (8)", m.hoff)
	}

	// Select aa, then Right moves to bb on the same line without
	// panning.
	m.hoff = 0
	m.refreshContent()
	m.selIdx = 0
	if !m.moveLink(dirRight) || m.selIdx != 1 {
		t.Fatalf("Right from aa: selIdx = %d, want bb (1)", m.selIdx)
	}
	if m.hoff != 0 {
		t.Errorf("hoff = %d after a same-line link move, want 0", m.hoff)
	}

	// Right again: no link left on the line — the key falls
	// through to a pan.
	if !m.moveLink(dirRight) {
		t.Fatal("Right at the line's last link not consumed")
	}
	if m.hoff != 8 {
		t.Errorf("hoff = %d, want a fall-through pan of one step (8)", m.hoff)
	}
}

func TestLeftRightPanWithNoLinksAtAll(t *testing.T) {
	m := panPager(t, 60, 12)
	m = install(t, m, strings.Repeat("a", 150), nil)
	right := tea.KeyPressMsg{Code: tea.KeyRight}
	m, _ = m.update(right)
	if m.hoff != 8 {
		t.Errorf("Right with no links: hoff = %d, want 8", m.hoff)
	}
	left := tea.KeyPressMsg{Code: tea.KeyLeft}
	m, _ = m.update(left)
	if m.hoff != 0 {
		t.Errorf("Left with no links: hoff = %d, want 0", m.hoff)
	}
}

func TestAutoPanOnSelectingOffscreenLink(t *testing.T) {
	m := panFixture(t)
	// Down from no selection enters the page's links (aa); Down
	// again reaches the far link on the long line and the view
	// pans so its fragment is visible.
	m.moveLink(dirDown)
	m.moveLink(dirDown)
	if m.selIdx != 2 {
		t.Fatalf("selIdx = %d, want the far link (2)", m.selIdx)
	}
	if !m.linkVisibleX(2) {
		t.Errorf("far link not visible after selection: hoff = %d, frag at 100..107, viewport 60", m.hoff)
	}
	if got := plainOf(m.viewport.GetContent()); !strings.Contains(got, "FARLINK") {
		t.Errorf("display does not show the far link after auto-pan:\n%s", got)
	}
}

func TestManualPanClearsSelectionOutOfWindow(t *testing.T) {
	m := panFixture(t)
	m.selIdx = 0 // aa, at col 0
	m.panBy(1000)
	if m.selIdx != -1 {
		t.Errorf("selection survived a pan that moved it out of the window (hoff = %d)", m.hoff)
	}
}

func TestShiftWheelPans(t *testing.T) {
	m := panFixture(t)
	wheel := tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown, Mod: tea.ModShift}
	m, _ = m.update(wheel)
	if m.hoff != 8 {
		t.Errorf("shift+wheel down: hoff = %d, want 8", m.hoff)
	}
	// A plain wheel scrolls vertically instead: the offset is
	// untouched.
	yBefore := m.viewport.YOffset()
	m, _ = m.update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	if m.hoff != 8 {
		t.Errorf("plain wheel changed hoff to %d", m.hoff)
	}
	_ = yBefore
}

func TestHoffRidesHistory(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := write("a.md", "# A\n\n[To B](b.md)\n\n```\n"+strings.Repeat("x", 130)+"\n```\n")
	write("b.md", "# B\n\nPlain.\n")

	m := renderPagerFor(t, dir, a, "a.md", 60, 24)
	m.common.cfg.PanStep = 8
	m.common.cfg.PanIndicatorRight = " >"
	m.common.cfg.PanIndicatorLeft = "< "
	if m.maxHoff() == 0 {
		t.Fatal("fixture document has no pan range")
	}
	m.panBy(24)
	if m.hoff != 24 {
		t.Fatalf("hoff = %d, want 24", m.hoff)
	}

	// Following a link opens a new document, which starts
	// unpanned.
	m = followDest(t, m, "b.md")
	if m.hoff != 0 {
		t.Errorf("new document starts with hoff = %d, want 0", m.hoff)
	}

	// Back restores the first document's remembered offset.
	cmd, ok := m.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("back should reload the first document")
	}
	m = driveFollow(t, m, cmd)
	if m.hoff != 24 {
		t.Errorf("after history back, hoff = %d, want the remembered 24", m.hoff)
	}
	if m.hist[m.histIdx].hoff != 24 {
		t.Errorf("history stop hoff = %d, want 24", m.hist[m.histIdx].hoff)
	}
}

func TestSessionRoundTripsHoff(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte("# Doc\n\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(dir, "zogg-state.json")
	m := panPager(t, 60, 12)
	m.common.cfg.StateFile = stateFile
	m.currentDocument = markdown{localPath: doc, Note: "doc.md"}
	m = install(t, m, "# Doc\n\nText.", nil)
	m.hoff = 16
	m.saveSession()

	sess := loadSession(stateFile)
	if sess == nil {
		t.Fatal("no session was saved")
	}
	if len(sess.Stops) != 1 || sess.Stops[0].Hoff != 16 {
		t.Fatalf("saved stops = %+v, want one stop with hoff 16", sess.Stops)
	}
}

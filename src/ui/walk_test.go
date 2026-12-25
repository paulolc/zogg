package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

type pagerFixture struct {
	dir  string
	doc  string
	body string
}

func makeCorpus(t *testing.T) pagerFixture {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("bible-books/Books of the Bible/Jeremiah.md", "# Jeremiah\n")
	write("bible-books/Books of the Bible/Genesis.md", "# Genesis\n")
	write("other.md", "# Other\n\nBack to [the index](bible-books.md).\n")

	var sb strings.Builder
	sb.WriteString("# Books of the Bible\n\n")
	sb.WriteString("Jeremiah and Genesis are books. See [Other](other.md) and [Missing](missing.md).\n\n")
	for i := 0; i < 30; i++ {
		sb.WriteString("Filler line of prose with nothing to click.\n\n")
	}
	sb.WriteString("```\n")
	sb.WriteString("diagram: Jeremiah | Genesis\n")
	sb.WriteString("```\n\n")
	sb.WriteString("End. [Top](#books-of-the-bible)\n")
	doc := write("bible-books.md", sb.String())
	return pagerFixture{dir: dir, doc: doc, body: sb.String()}
}

func renderPager(t *testing.T, f pagerFixture, w, h int) pagerModel {
	t.Helper()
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
		cwd:    f.dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: f.doc, Note: "bible-books.md", Body: f.body}
	m.setSize(w, h)
	b, err := glamourRender(m, f.body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
	return m
}

func TestPagerLinksFound(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)

	dests := map[string]int{}
	for _, l := range m.links {
		dests[l.dest]++
	}
	want := map[string]int{
		"bible-books/Books of the Bible/Jeremiah.md": 2, // prose + diagram
		"bible-books/Books of the Bible/Genesis.md":  2,
		"other.md":            1,
		"missing.md":          1,
		"#books-of-the-bible": 1,
	}
	for d, n := range want {
		if dests[d] != n {
			t.Errorf("dest %q count = %d, want %d (all: %v)", d, dests[d], n, dests)
		}
	}
	// No appended destination remains in the visible text.
	plain := buildPlainMap(m.cleanContent).plain
	if strings.Contains(plain, "Other other.md") || strings.Contains(plain, "Jeremiah bible-books") {
		t.Errorf("appended destination still visible in text")
	}
	if _, ok := m.anchors["books-of-the-bible"]; !ok {
		t.Errorf("anchor for the H1 missing: %v", m.anchors)
	}
}

func TestPagerWalkPageLocal(t *testing.T) {
	f := makeCorpus(t)
	// Short page: 10 rows -> 9 viewport lines.
	m := renderPager(t, f, 80, 10)
	if m.selIdx != -1 {
		t.Fatalf("initial selIdx = %d, want -1", m.selIdx)
	}
	if !m.moveLink(dirDown) {
		t.Fatal("moveLink should consume the key when links exist")
	}
	if m.selIdx != 0 {
		t.Fatalf("first walk selIdx = %d, want 0", m.selIdx)
	}
	// Walk until the selection stops advancing: at the last visible link
	// the walk must scroll instead of selecting an off-screen link.
	prevY := m.viewport.YOffset()
	scrolled := false
	for i := 0; i < 50; i++ {
		before := m.selIdx
		m.moveLink(dirDown)
		if m.viewport.YOffset() != prevY {
			scrolled = true
			if m.selIdx >= 0 && m.links[m.selIdx].firstLine() >= m.viewport.YOffset()+m.viewport.Height() {
				t.Fatal("selected an off-screen link")
			}
			_ = before
			break
		}
		if m.selIdx == before {
			t.Fatal("walk neither selected nor scrolled")
		}
	}
	if !scrolled {
		t.Fatal("walk never scrolled at the page boundary")
	}
	// Walk back up: eventually selection returns to a visible link and
	// scrolling up happens at the first visible link.
	for i := 0; i < 200 && m.viewport.YOffset() > 0; i++ {
		m.moveLink(dirUp)
	}
	if m.viewport.YOffset() != 0 {
		t.Fatalf("after walking up, YOffset = %d, want 0", m.viewport.YOffset())
	}
}

func TestPagerSelectionClearsOffPage(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 10)
	m.moveLink(dirDown)
	if m.selIdx != 0 {
		t.Fatalf("selIdx = %d", m.selIdx)
	}
	m.viewport.SetYOffset(m.viewport.YOffset() + 30)
	m.pruneSelection()
	if m.selIdx != -1 {
		t.Fatalf("selection should clear off-page, got %d", m.selIdx)
	}
}

func TestPagerPositionalWalk(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	// Page 1 has four links on one rendered line, in order: Jeremiah
	// (implicit), Genesis (implicit), Other, Missing.
	if len(m.links) < 4 {
		t.Fatalf("links = %d, want at least 4", len(m.links))
	}
	m.moveLink(dirDown)
	if m.selIdx != 0 {
		t.Fatalf("down from nothing: selIdx = %d, want 0", m.selIdx)
	}
	// Right walks the line; a further right at the last link on the
	// line does nothing.
	for want := 1; want <= 3; want++ {
		m.moveLink(dirRight)
		if m.selIdx != want {
			t.Fatalf("right: selIdx = %d, want %d", m.selIdx, want)
		}
	}
	m.moveLink(dirRight)
	if m.selIdx != 3 {
		t.Fatalf("right at line end: selIdx = %d, want 3 (no move)", m.selIdx)
	}
	m.moveLink(dirLeft)
	if m.selIdx != 2 {
		t.Fatalf("left: selIdx = %d, want 2", m.selIdx)
	}
	// Down from Other: no link below on this page (the diagram is
	// off-page), so the view scrolls a line and the selection stays.
	m.moveLink(dirDown)
	if m.viewport.YOffset() != 1 {
		t.Fatalf("down at last row of links: YOffset = %d, want 1 (scrolled)", m.viewport.YOffset())
	}
	if m.selIdx != 2 {
		t.Fatalf("selection after scroll = %d, want 2", m.selIdx)
	}
	// Up mirrors: no link above, so it scrolls back.
	m.moveLink(dirUp)
	if m.viewport.YOffset() != 0 {
		t.Fatalf("up: YOffset = %d, want 0", m.viewport.YOffset())
	}
}

func TestStyleLinksUnderline(t *testing.T) {
	content := "See Genesis and Other here.\n"
	links := []docLink{
		{text: "Genesis", dest: "genesis.md", frags: []spanFrag{{line: 0, start: 4, end: 11}}},
		{text: "Other", dest: "other.md", frags: []spanFrag{{line: 0, start: 16, end: 21}}},
	}
	out := styleLinks(content, links, -1)
	if !strings.Contains(out, "\x1b[4m") {
		t.Errorf("unselected links not underlined: %q", out)
	}
	if strings.Contains(out, "58;5") {
		t.Errorf("underline-colour sequence present (blinks on some terminals): %q", out)
	}
	if strings.Contains(out, revVideoOn) {
		t.Errorf("nothing selected, but reverse video present: %q", out)
	}
	if buildPlainMap(out).plain != content {
		t.Errorf("styling changed the text: %q", buildPlainMap(out).plain)
	}
	out = styleLinks(content, links, 1)
	if !strings.Contains(out, gramWalkOn) {
		t.Errorf("selected link not bold-inverse: %q", out)
	}
}

func TestPagerStatusBarShowsHistoryHint(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	plain := buildPlainMap(m.View()).plain
	// R25 owner form.
	if !strings.Contains(plain, "BODY · Esc exit dialog · b Back · f Forward") ||
		!strings.Contains(plain, "? Help") {
		t.Errorf("status bar lacks owner/history hint; view plain:\n%s", plain)
	}
	if strings.Contains(plain, "⇧←/⇧→ history") {
		t.Errorf("status bar still shows the old shift-arrow history hint; view plain:\n%s", plain)
	}
}

func TestPagerMouseClickFollows(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	idx := -1
	for i, l := range m.links {
		if l.dest == "other.md" {
			idx = i
		}
	}
	if idx < 0 || len(m.links[idx].frags) == 0 {
		t.Fatal("Other link not found")
	}
	fr := m.links[idx].frags[0]
	click := tea.MouseClickMsg{X: fr.cstart + 1, Y: fr.line - m.viewport.YOffset() + m.topChromeHeight(), Button: tea.MouseLeft}
	release := tea.MouseReleaseMsg{X: click.X, Y: click.Y, Button: tea.MouseLeft}

	// A click on empty space does nothing.
	m2, _ := m.update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	m2, _ = m2.update(tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if m2.selIdx != -1 {
		t.Fatalf("click on empty space: selIdx = %d, want -1", m2.selIdx)
	}
	// Since v1.3.0 the press alone follows nothing — it may become a
	// drag; the release on the same cell completes the click.
	m3, cmd := m.update(click)
	if cmd != nil {
		t.Fatal("press on a link followed before the release")
	}
	if _, cmd := m3.update(release); cmd == nil {
		t.Fatal("click on a link produced no follow command")
	}
}

func TestPagerMouseMotionBitPress(t *testing.T) {
	// Terminals that report a button press with the motion bit set
	// (Windows Terminal via ConPTY) deliver it as a MouseMotionMsg,
	// never a MouseClickMsg; it must still follow the link.
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	idx := -1
	for i, l := range m.links {
		if l.dest == "other.md" {
			idx = i
		}
	}
	if idx < 0 || len(m.links[idx].frags) == 0 {
		t.Fatal("Other link not found")
	}
	fr := m.links[idx].frags[0]
	motion := tea.MouseMotionMsg{X: fr.cstart + 1, Y: fr.line - m.viewport.YOffset() + m.topChromeHeight(), Button: tea.MouseLeft}
	release := tea.MouseReleaseMsg{X: motion.X, Y: motion.Y, Button: tea.MouseLeft}

	// The motion event is the press; the follow belongs to the
	// release (v1.3.0), so the press alone produces no command.
	m2, cmd := m.update(motion)
	if cmd != nil {
		t.Fatal("motion-bit press followed before the release")
	}
	// An identical second motion event is the same press in the
	// same cell, not a new one.
	m2, cmd = m2.update(motion)
	if cmd != nil {
		t.Fatal("identical second motion event produced a command")
	}
	// The release on the same cell completes the click and follows.
	m2, cmd = m2.update(release)
	if cmd == nil {
		t.Fatal("release after a motion-bit press produced no follow command")
	}
	// An immediate second press on the same cell is a
	// double-click: it selects the word, copies nothing
	// and does not follow (R22).
	m2, _ = m2.update(motion)
	m2, cmd = m2.update(release)
	if cmd != nil || !m2.tsel.active {
		t.Errorf("double-click: cmd=%v selection=%v, want word selected, no follow",
			cmd, m2.tsel.active)
	}
	// A fresh press after the double-click window
	// follows again.
	m2.tsel.lastClick = time.Time{}
	m2, _ = m2.update(motion)
	if _, cmd := m2.update(release); cmd == nil {
		t.Fatal("motion press after a release did not follow")
	}
}

func TestPagerMouseWheelScrollsAndPrunes(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 10)
	m.moveLink(dirDown)
	if m.selIdx != 0 {
		t.Fatalf("selIdx = %d, want 0", m.selIdx)
	}
	// Wheel over the body region (R7 spatial).
	wheel := tea.MouseWheelMsg{X: 40, Y: 5, Button: tea.MouseWheelDown}
	for i := 0; i < 20 && m.viewport.YOffset() < 12; i++ {
		m, _ = m.update(wheel)
	}
	if m.viewport.YOffset() == 0 {
		t.Fatal("mouse wheel did not scroll")
	}
	if m.selIdx != -1 {
		t.Fatalf("selection should clear after its link scrolled off, got %d", m.selIdx)
	}
}

func TestPagerFollowAndHistory(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)

	// Select the explicit link to other.md and follow it.
	idx := -1
	for i, l := range m.links {
		if l.dest == "other.md" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("other.md link not found")
	}
	m.selIdx = idx
	// Scroll first: a fresh navigation must start at the top, and going
	// back must restore this offset.
	m.viewport.SetYOffset(5)
	cmd, ok := m.followSelected()
	if !ok || cmd == nil {
		t.Fatal("follow should return a command")
	}
	msg := cmd()
	openMsg, ok := msg.(openDocMsg)
	if !ok {
		t.Fatalf("follow cmd produced %T, want openDocMsg", msg)
	}
	var cmd2 tea.Cmd
	m, cmd2 = m.update(openMsg)
	if cmd2 == nil {
		t.Fatal("openDocMsg should trigger a render")
	}
	rendered := runCmd(t, cmd2)
	crm, ok := rendered.(contentRenderedMsg)
	if !ok {
		t.Fatalf("render produced %T", rendered)
	}
	m, _ = m.update(crm)
	if filepath.Base(m.currentDocument.localPath) != "other.md" {
		t.Fatalf("current doc = %q", m.currentDocument.localPath)
	}
	if m.histIdx != 1 || len(m.hist) != 2 {
		t.Fatalf("history = idx %d len %d, want 1/2", m.histIdx, len(m.hist))
	}
	if m.viewport.YOffset() != 0 {
		t.Fatalf("fresh navigation should start at the top, YOffset = %d", m.viewport.YOffset())
	}

	// Back: returns to bible-books.md.
	cmd, ok = m.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("history back should load the previous file")
	}
	msg = cmd()
	openMsg = msg.(openDocMsg)
	m, cmd2 = m.update(openMsg)
	m, _ = m.update(runCmd(t, cmd2))
	if filepath.Base(m.currentDocument.localPath) != "bible-books.md" {
		t.Fatalf("after back, doc = %q", m.currentDocument.localPath)
	}
	if m.histIdx != 0 {
		t.Fatalf("histIdx = %d, want 0", m.histIdx)
	}
	if m.viewport.YOffset() != 5 {
		t.Fatalf("back should restore the scroll offset 5, got %d", m.viewport.YOffset())
	}

	// Forward again.
	cmd, _ = m.historyMove(1)
	msg = cmd()
	m, cmd2 = m.update(msg.(openDocMsg))
	m, _ = m.update(runCmd(t, cmd2))
	if filepath.Base(m.currentDocument.localPath) != "other.md" {
		t.Fatalf("after forward, doc = %q", m.currentDocument.localPath)
	}

	// Back, then back again at the oldest entry: exit to the listing.
	cmd, _ = m.historyMove(-1)
	m, cmd2 = m.update(cmd().(openDocMsg))
	m, _ = m.update(runCmd(t, cmd2))
	cmd, ok = m.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("back at oldest entry should emit the exit command")
	}
	if _, isExit := cmd().(openExploreMsg); !isExit {
		t.Fatalf("expected openExploreMsg, got %T", cmd())
	}
}

func TestPagerFollowMissingAndAnchor(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)

	for i, l := range m.links {
		if l.dest == "missing.md" {
			m.selIdx = i
		}
	}
	cmd, ok := m.followSelected()
	if !ok || cmd == nil {
		t.Fatal("missing target should produce a status-message command")
	}
	if m.state != pagerStateStatusMessage {
		t.Fatalf("state = %v, want status message", m.state)
	}
	m.state = pagerStateBrowse

	// Anchor follow scrolls to the heading and pushes history.
	for i, l := range m.links {
		if l.dest == "#books-of-the-bible" {
			m.selIdx = i
		}
	}
	before := len(m.hist)
	if _, ok := m.followSelected(); !ok {
		t.Fatal("anchor follow not consumed")
	}
	if len(m.hist) != before+1 {
		t.Fatalf("anchor jump should push history (%d -> %d)", before, len(m.hist))
	}
	if m.viewport.YOffset() != m.anchors["books-of-the-bible"] {
		t.Fatalf("YOffset = %d, want anchor line %d", m.viewport.YOffset(), m.anchors["books-of-the-bible"])
	}
}

func TestPagerCentredColumn(t *testing.T) {
	f := makeCorpus(t)
	// 120-col terminal, 80-col configured column: margin (120-80)/2 = 20.
	m := renderPager(t, f, 120, 24)
	lines := strings.Split(m.cleanContent, "\n")
	diagramLine := -1
	for i, ln := range lines {
		plain := buildPlainMap(ln).plain
		if strings.Contains(plain, "diagram:") {
			diagramLine = i
		}
		if strings.TrimSpace(plain) == "" {
			continue
		}
		if !strings.HasPrefix(plain, strings.Repeat(" ", 20)) {
			t.Errorf("line %d lacks the 20-space margin: %q", i, plain)
		}
	}
	if diagramLine < 0 {
		t.Fatal("diagram line not found")
	}
	// Code and prose share a left edge: glamour's document margin (2)
	// plus the H1 section's body indent (1) applies to both inside the
	// 20-space centring margin, so prose text starts at column 23 and
	// the diagram's glyphs at 24 — the block edge aligns, with the
	// 1-char code padding (v2.7.3) inside it.
	textCol := func(i int) int {
		plain := buildPlainMap(lines[i]).plain
		return len(plain) - len(strings.TrimLeft(plain, " "))
	}
	proseLine := -1
	for i, ln := range lines {
		if strings.Contains(buildPlainMap(ln).plain, "Jeremiah and Genesis are books") {
			proseLine = i
		}
	}
	if proseLine < 0 {
		t.Fatal("prose line not found")
	}
	if textCol(diagramLine) != 26 || textCol(proseLine) != 25 {
		t.Errorf("text columns: diagram %d, prose %d, want 26 and 25 (gutter v2.15.1)", textCol(diagramLine), textCol(proseLine))
	}
}

func TestPagerCodeLinesClipAtTerminalEdge(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	long := strings.Repeat("x", 130)
	mid := strings.Repeat("y", 85)
	body := "# Title\n\nSome prose.\n\n```\n" + long + "\n" + mid + "\n```\n"
	if err := os.WriteFile(docPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:    true,
			GlamourStyle:      "dark",
			GlamourMaxWidth:   80,
			MaxIndent:         50,
			ImplicitLinks:     true,
			PanStep:           8,
			PanIndicatorRight: " >",
			PanIndicatorLeft:  "< ",
		},
		styles: newStyles(true),
		width:  100,
		height: 24,
		cwd:    dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: docPath, Note: "doc.md", Body: body}
	m.setSize(100, 24)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	// Terminal is 100 wide, column 80, margin 10. Since B9 the
	// canonical content is NOT clipped: both code lines keep their
	// full extent (the 130-cell line runs past the terminal edge in
	// the content), so the overflow stays reachable by panning and
	// link fragments carry true extents. The 85-cell code line also
	// passes the column edge (90) untouched: margin 10 + 85 = 95.
	plain := buildPlainMap(b.content).plain
	if !strings.Contains(plain, mid) {
		t.Errorf("85-cell code line was clipped at the column; it must run past it")
	}
	if !strings.Contains(plain, long) {
		t.Errorf("130-cell code line missing from the canonical content; B9 keeps full lines")
	}
	// What reaches the terminal is the display: the pan transform
	// clips every line to the viewport width, and the overflowing
	// code line carries the right overflow indicator at its edge.
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
	disp := buildPlainMap(m.viewport.GetContent()).plain
	for i, ln := range strings.Split(disp, "\n") {
		if w := runewidth.StringWidth(ln); w > 100 {
			t.Errorf("display line %d exceeds terminal width: %d cells", i, w)
		}
	}
	di := findLine(strings.Split(disp, "\n"), strings.Repeat("x", 50))
	if di < 0 {
		t.Fatal("long code line not found in the display")
	}
	if got := strings.Split(disp, "\n")[di]; !strings.HasSuffix(got, " >") {
		t.Errorf("overflowing code line does not end with the pan indicator: %q", got)
	}
}

func TestPagerStatusBarShowsDestination(t *testing.T) {
	f := makeCorpus(t)
	// Wide terminal: with the history hint also on the bar, an 80-cell
	// bar would truncate this destination (design F2); at 120 it fits.
	m := renderPager(t, f, 120, 24)
	m.moveLink(dirDown)
	view := m.View()
	plain := buildPlainMap(view).plain
	want := "1/" + itoa(len(m.links)) + "  " + m.links[0].dest
	if !strings.Contains(plain, want) {
		t.Errorf("status bar missing %q; view plain:\n%s", want, plain)
	}
	// The view must show the selected link in reverse video
	// (painted as a View overlay since v2.9.0).
	if !strings.Contains(view, gramWalkOn) {
		t.Errorf("selected link not bold-inverse highlighted")
	}
	_ = tea.KeyDown
}

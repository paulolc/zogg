package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2/styles"
)

// Tests for the v1.9.2 navbar round (design B1): the
// case-transform fix (items 1+3), the separation column
// (item 2), resize following the space rule (item 4), the `<`
// collapse handle (item 5), empty-area click collapse
// (item 6), and hover (item 7).

// upperStylePath writes a style file identical to the dark
// style except that its base heading block sets `upper` —
// Paulo's stylesheet configuration, which uppercases every
// heading level in the render.
func upperStylePath(t *testing.T) string {
	t.Helper()
	cfg := *styles.DefaultStyles["dark"]
	upper := true
	cfg.Heading.Upper = &upper
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "upper.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// renderTocPagerStyled is renderTocPager with a named style.
func renderTocPagerStyled(t *testing.T, body, style string, w, h int) pagerModel {
	t.Helper()
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    style,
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
		headings: b.headings, margin: b.margin, srcMap: b.srcMap, srcLines: b.srcLines, details: b.details, width: m.viewport.Width(),
	})
	return m
}

func resizeTocPager(t *testing.T, m pagerModel, w, h int) pagerModel {
	t.Helper()
	// The root model records the size on common before the
	// pager sees the message; mirror that here.
	m.common.width, m.common.height = w, h
	m.setSize(w, h)
	// The model the size update returns carries the panel's
	// re-evaluation; it must be the one the render lands on.
	m, cmd := m.update(tea.WindowSizeMsg{Width: w, Height: h})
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

func clickAt(m pagerModel, x, y int) pagerModel {
	m, _ = m.update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	return m
}

// --- items 1+3: the case-transform fix ---

const upperBody = `# Knowledge Base

This index names Second Section and Third Section in prose.

## Second Section

Body with a jump to [the third](#third-section).

### Third Section

Deeper body text.

Filler line one.

Filler line two.

Filler line three.

Filler line four.

Filler line five.

Filler line six.

Filler line seven.

Filler line eight.

Filler line nine.

Filler line ten.

Filler line eleven.

Filler line twelve.
`

func TestToc192UpperStyleHeadingsReachToc(t *testing.T) {
	m := renderTocPagerStyled(t, upperBody, upperStylePath(t), 300, 24)
	if len(m.toc) != 3 {
		t.Fatalf("toc = %+v, want all three headings under an uppercasing style", m.toc)
	}
	want := []struct {
		text     string
		level    int
		rendered string
	}{
		{"Knowledge Base", 1, "KNOWLEDGE BASE"},
		{"Second Section", 2, "## SECOND SECTION"},
		{"Third Section", 3, "### THIRD SECTION"},
	}
	plain := strings.Split(plainOf(m.cleanContent), "\n")
	for i, w := range want {
		e := m.toc[i]
		if e.text != w.text || e.level != w.level {
			t.Errorf("entry %d = %+v, want %q at level %d (authored form)", i, e, w.text, w.level)
		}
		if got := strings.TrimSpace(plain[e.line]); got != w.rendered {
			t.Errorf("entry %q resolved to line %d (%q), want its rendered heading line %q",
				e.text, e.line, got, w.rendered)
		}
	}
	// The prose line naming both sections is not a heading line.
	prose := -1
	for i, ln := range plain {
		if strings.Contains(ln, "names Second Section") {
			prose = i
		}
	}
	if prose < 0 {
		t.Fatal("fixture: the prose mention line was not found")
	}
	for _, e := range m.toc {
		if e.line == prose {
			t.Errorf("entry %q points at the prose mention line %d", e.text, prose)
		}
	}
	// Anchors resolve to the same heading lines (design B6):
	// no "No such anchor" for case-transformed headings.
	for slug, idx := range map[string]int{"second-section": 1, "third-section": 2} {
		if got := m.anchors[slug]; got != m.toc[idx].line {
			t.Errorf("anchor #%s = %d, want the heading line %d", slug, got, m.toc[idx].line)
		}
	}
}

func TestToc192UpperStyleAnchorFollowJumps(t *testing.T) {
	m := renderTocPagerStyled(t, upperBody, upperStylePath(t), 300, 24)
	for i := 0; i < 5 && (m.selIdx < 0 || m.links[m.selIdx].dest != "#third-section"); i++ {
		m, _ = m.update(kDown)
	}
	if m.selIdx < 0 || m.links[m.selIdx].dest != "#third-section" {
		t.Fatalf("selected link = %v, want the #third-section anchor link", m.links)
	}
	m, _ = m.update(kEnter)
	if got := m.viewport.YOffset(); got != m.toc[2].line {
		t.Errorf("top line after the anchor follow = %d, want Third Section's title line %d",
			got, m.toc[2].line)
	}
}

func TestAnalyzeSourceUpperLevels(t *testing.T) {
	a := analyzeSourceUpper("# Top\n\n## Mixed Case\n\n### Lower One\n",
		[7]bool{2: true})
	if got := a.headings[0].renderText; got != "Top" {
		t.Errorf("H1 renderText = %q, want authored (level not flagged)", got)
	}
	if got := a.headings[1].renderText; got != "MIXED CASE" {
		t.Errorf("H2 renderText = %q, want the uppercased form", got)
	}
	if got := a.headings[2].renderText; got != "Lower One" {
		t.Errorf("H3 renderText = %q, want authored (level not flagged)", got)
	}
}

// --- item 2: the separation column ---

func TestToc192GapColumn(t *testing.T) {
	// Margin mode: the box is the margin minus the gap, and
	// the gap cell between the box and the text is blank.
	m := renderTocPager(t, tocBody, 300, 24)
	row := []rune(plainOf(strings.Split(m.View(), "\n")[3]))
	if row[48] != '│' {
		t.Errorf("entry row cell 48 = %q, want the box's right border", row[48])
	}
	if row[49] != '│' {
		t.Errorf("entry row cell 49 = %q, want the corner frame's vertical arm in the separation column (v2.4.6)", row[49])
	}
	if got := m.tocGapWidth(); got != 1 {
		t.Errorf("gap width in margin mode = %d, want 1", got)
	}

	// The strip reserves its gap too: footprint 3 + 1.
	n := renderTocPager(t, tocBody, 100, 24)
	if got := n.tocOcclusion(); got != 4 {
		t.Errorf("strip occlusion = %d, want 4 (footprint 3 + gap 1)", got)
	}
	top := []rune(plainOf(strings.Split(n.View(), "\n")[0]))
	if string(top[:3]) != "│  " || top[3] != ' ' {
		t.Errorf("strip top row = %q, want the line then a blank gap cell", string(top[:6]))
	}

	// Overlay mode reserves no gap: the text shows past the box.
	o := renderTocPager(t, tocBody, 100, 24)
	o, _ = o.update(key('t'))
	if got := o.tocGapWidth(); got != 0 {
		t.Errorf("gap width in overlay mode = %d, want 0", got)
	}
	if got := o.tocOcclusion(); got != o.tocPanelWidth() {
		t.Errorf("overlay occlusion = %d, want the box width %d", got, o.tocPanelWidth())
	}
}

// --- item 4: resize follows the space rule ---

func TestToc192ResizeExpandsAndCollapses(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	if m.tocOpen() {
		t.Fatal("a narrow terminal starts open")
	}
	m = resizeTocPager(t, m, 300, 24)
	if !m.tocOpen() || m.tocOverlay() {
		t.Error("widening past the threshold did not open the panel in the margin")
	}
	m = resizeTocPager(t, m, 100, 24)
	if m.tocOpen() {
		t.Error("narrowing below the threshold did not collapse the panel")
	}
}

func TestToc192ResizeDocksOverlay(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m = clickAt(m, 0, 2) // the strip expands as an overlay
	if !m.tocOverlay() {
		t.Fatal("the strip click did not open the overlay")
	}
	m = resizeTocPager(t, m, 300, 24)
	if !m.tocOpen() || m.tocOverlay() {
		t.Error("widening did not dock the overlay panel into the margin")
	}
}

func TestToc192ResizeReopensAfterDismissal(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m = clickAt(m, 0, 2)
	m, _ = m.update(kEsc) // an overlay dismissal, not a `t` toggle
	if m.tocOpen() {
		t.Fatal("Esc did not dismiss the overlay")
	}
	m = resizeTocPager(t, m, 300, 24)
	if !m.tocOpen() {
		t.Error("a widening resize did not reopen the panel after a mere dismissal")
	}
}

func TestToc192ManualToggleSurvivesResize(t *testing.T) {
	// `t` closed in a roomy margin: widening and narrowing
	// alike leave it closed.
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(key('t')) // focus TOC (R10)
	m, _ = m.update(key('t')) // focused: collapse
	m = resizeTocPager(t, m, 320, 24)
	if m.tocOpen() {
		t.Error("a resize overrode the manual (`t`) close")
	}
	// `t` opened on a narrow terminal: narrowing further
	// leaves it open (as an overlay).
	n := renderTocPager(t, tocBody, 100, 24)
	n, _ = n.update(key('t'))
	n = resizeTocPager(t, n, 90, 24)
	if !n.tocOpen() {
		t.Error("a resize overrode the manual (`t`) open")
	}
}

func TestToc192ResizeSelectionSurvivesDocking(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m = clickAt(m, 0, 2)
	m, _ = m.update(kLeft) // the walk enters the overlay
	if m.tocSel < 0 {
		t.Fatal("the walk did not enter the panel")
	}
	sel := m.tocSel
	m = resizeTocPager(t, m, 300, 24)
	if m.tocOverlay() {
		t.Fatal("the panel did not dock on widening")
	}
	if m.tocSel != sel {
		t.Errorf("the panel selection = %d after docking, want %d (survives)", m.tocSel, sel)
	}
}

func TestToc192ResizeCollapseReturnsWalkToText(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kDown) // select the text link
	link := m.selIdx
	if link < 0 {
		t.Fatal("no text link selected")
	}
	m, _ = m.update(kLeft) // enter the panel, remembering the link
	if m.tocSel < 0 {
		t.Fatal("the walk did not enter the panel")
	}
	m = resizeTocPager(t, m, 100, 24) // the space rule collapses the panel
	if m.tocOpen() {
		t.Fatal("the panel did not collapse on narrowing")
	}
	if m.tocSel != -1 {
		t.Errorf("tocSel = %d with the panel collapsed, want the walk out of the panel", m.tocSel)
	}
	if m.selIdx != link {
		t.Errorf("selIdx = %d after the collapse, want the entry link %d restored", m.selIdx, link)
	}
}

// --- item 5: the `<` handle ---

func TestToc192HandlePaintedAndClickCollapses(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	h := m.viewport.Height()
	pw := m.tocPanelWidth()
	row := []rune(plainOf(strings.Split(m.View(), "\n")[h/2]))
	// v1.9.3: the handle sits one cell inside the box, in the
	// right padding column; the border cell is an unbroken │.
	if row[pw-1] != '│' {
		t.Fatalf("middle row cell %d = %q, want the unbroken right border", pw-1, row[pw-1])
	}
	if row[pw-2] != '<' {
		t.Fatalf("middle row cell %d = %q, want the `<` handle inside the box", pw-2, row[pw-2])
	}
	line := strings.Split(m.View(), "\n")[h/2]
	if !strings.Contains(line, tocHandleStyleOn+"<") {
		t.Errorf("the handle does not carry the (ununderlined) handle style: %q", line)
	}
	if strings.Contains(line, tocCurrentStyleOn+"<") {
		t.Errorf("the handle is underlined; v1.9.3 removed the underline: %q", line)
	}
	m = clickAt(m, pw-2, h/2)
	if m.tocOpen() {
		t.Error("clicking the `<` handle did not collapse the panel")
	}
}

func TestToc192HandleRestoresEntrySelection(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kDown)
	link := m.selIdx
	m, _ = m.update(kLeft)
	if m.tocSel < 0 {
		t.Fatal("the walk did not enter the panel")
	}
	m = clickAt(m, m.tocPanelWidth()-2, m.viewport.Height()/2)
	if m.tocOpen() {
		t.Fatal("the handle click did not collapse the panel")
	}
	if m.selIdx != link {
		t.Errorf("selIdx = %d after the handle dismissal, want the entry link %d restored", m.selIdx, link)
	}
}

// --- item 6: empty-area click (R26: focuses, never collapses) ---

func TestToc192EmptyAreaClickFocuses(t *testing.T) {
	// A blank row below the last entry, inside the box:
	// the panel stays open and takes keyboard focus.
	m := renderTocPager(t, tocBody, 300, 24)
	m = clickAt(m, 10, 15)
	if !m.tocOpen() {
		t.Error("a click on a blank panel row collapsed the panel (margin mode)")
	}
	if m.navFocus != navFocusContents {
		t.Errorf("blank-row click focus = %v, want TOC", m.navFocus)
	}
	// The border column of an entry's row is empty area too.
	m = renderTocPager(t, tocBody, 300, 24)
	m = clickAt(m, 0, 3)
	if !m.tocOpen() || m.navFocus != navFocusContents {
		t.Errorf("border click: open=%v focus=%v, want open+TOC",
			m.tocOpen(), m.navFocus)
	}
	// Right-click is inert (R26): no collapse, no focus move.
	m = renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(tea.MouseClickMsg{X: 10, Y: 15, Button: tea.MouseRight})
	m, _ = m.update(tea.MouseReleaseMsg{X: 10, Y: 15, Button: tea.MouseRight})
	if !m.tocOpen() || m.navFocus != navFocusBody {
		t.Errorf("right-click: open=%v focus=%v, want open+body",
			m.tocOpen(), m.navFocus)
	}
	// Overlay mode: blank click focuses, panel stays.
	n := renderTocPager(t, tocBody, 100, 24)
	n, _ = n.update(kDown)
	n, _ = n.update(kLeft) // enter the overlay panel
	if n.tocSel < 0 {
		t.Fatal("the walk did not enter the overlay panel")
	}
	n = clickAt(n, 10, 15)
	if !n.tocOpen() || n.navFocus != navFocusContents {
		t.Errorf("overlay blank click: open=%v focus=%v, want open+TOC",
			n.tocOpen(), n.navFocus)
	}
	// A press dragged out of the panel neither collapses
	// nor focuses it.
	o := renderTocPager(t, tocBody, 300, 24)
	o, _ = o.update(tea.MouseClickMsg{X: 10, Y: 15, Button: tea.MouseLeft})
	o, _ = o.update(tea.MouseReleaseMsg{X: 120, Y: 15, Button: tea.MouseLeft})
	if !o.tocOpen() {
		t.Error("a blank-area press released outside the panel collapsed it")
	}
	if o.navFocus == navFocusContents {
		t.Error("a blank-area press released outside the panel focused it")
	}
}

// --- item 7: hover ---

func TestToc192HoverBolds(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	hover := func(m pagerModel, x, y int) pagerModel {
		m, _ = m.update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseNone})
		return m
	}
	// Entry row 2 on screen row 5 (Beta, below the current
	// section): a plain entry gaining the hover bold (v2.1.0;
	// a double underline in v1.9.2).
	m = hover(m, 5, 5)
	if m.tocHover != 2 {
		t.Fatalf("tocHover = %d, want entry 2", m.tocHover)
	}
	if line := strings.Split(m.View(), "\n")[5]; !strings.Contains(line, tocHoverStyleOn) {
		t.Errorf("the hovered entry's row lacks the hover bold: %q", line)
	}
	if line := strings.Split(m.View(), "\n")[5]; strings.Contains(line, "\x1b[4:2m") {
		t.Errorf("the hovered entry's row still double-underlines: %q", line)
	}
	if m.tocSel != -1 || m.selIdx != -1 {
		t.Errorf("hover moved a selection (tocSel=%d selIdx=%d)", m.tocSel, m.selIdx)
	}
	// The current section's entry hovered: bold plus its
	// underline (v2.1.0). Scroll first so a current section
	// exists, then hover its row.
	s := renderTocPager(t, tocLongBody(12), 300, 14)
	for i := 0; i < 3; i++ {
		s, _ = s.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	cur := s.tocCurrent()
	if cur <= 0 {
		t.Fatalf("fixture: current section = %d after scrolling, want a later section", cur)
	}
	row := cur - s.tocOffset + 3
	s = hover(s, 5, row)
	if s.tocHover != cur {
		t.Fatalf("tocHover = %d, want the current entry %d", s.tocHover, cur)
	}
	if line := strings.Split(s.View(), "\n")[row]; !strings.Contains(line, tocCurrentHoverOn) {
		t.Errorf("the hovered current entry lacks bold plus underline: %q", line)
	}
	// Off the panel, the hover clears.
	m = hover(m, 120, 4)
	if m.tocHover != -1 {
		t.Errorf("tocHover = %d over the text, want -1", m.tocHover)
	}
	if got := m.tocEntryText(2, m.tocPanelWidth()-4); strings.Contains(got, "\x1b[1m") {
		t.Errorf("the hover bold survived the pointer leaving: %q", got)
	}
	// A collapsed panel has no hover.
	n := renderTocPager(t, tocBody, 100, 24)
	n = hover(n, 1, 4)
	if n.tocHover != -1 {
		t.Errorf("tocHover = %d over the strip, want -1", n.tocHover)
	}
}

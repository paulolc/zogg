package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B12 (breadcrumb bar), the v2.1.0 navbar
// marks and title, the v2.1.1 adjustments, and the status-bar
// logo. All settled by Paulo, Dec 12, 2026.

func renderCrumbPager(t *testing.T, body string, w, h int) pagerModel {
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
			Breadcrumb:      true,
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

const crumbBody = `Preamble before any heading.

# Complete Guide to Augustine

Intro text.

## Overview and Identity

Overview text.

### Biographical Nomenclature

Deep text one.

Deep text two.

## Later Section

Later text.

Filler one.

Filler two.

Filler three.

Filler four.

Filler five.

Filler six.

Filler seven.

Filler eight.

Filler nine.

Filler ten.

Filler eleven.

Filler twelve.
`

func TestBreadcrumbChainConstruction(t *testing.T) {
	m := pagerModel{toc: []tocEntry{
		{line: 0, level: 1, text: "One"},
		{line: 5, level: 2, text: "Two"},
		{line: 9, level: 3, text: "Three"},
		{line: 15, level: 2, text: "Two B"},
		{line: 20, level: 4, text: "Four"},
		{line: 25, level: 1, text: "One B"},
	}}
	m.viewport.SetHeight(10)
	m.viewport.SetContent(strings.Repeat("x\n", 40))
	// v2.2.0: the nearest heading is the deepest one that has
	// scrolled wholly out of sight — while a heading is on
	// screen the nearest segment is its parent.
	cases := []struct {
		yoff int
		want []int
	}{
		{0, nil},             // One itself is visible: no nearest
		{1, []int{0}},        // One scrolled away
		{9, []int{1, 0}},     // Three visible: nearest is Two
		{10, []int{2, 1, 0}}, // Three gone
		{14, []int{2, 1, 0}}, // still governed by Three
		{15, []int{2, 1, 0}}, // Two B visible: nearest stays Three
		{16, []int{3, 0}},    // Two B's parent is One, not Two
		{20, []int{3, 0}},    // Four visible
		{21, []int{4, 3, 0}}, // skipped level: Four under Two B
		{25, []int{4, 3, 0}}, // One B visible
		{26, []int{5}},
	}
	for _, c := range cases {
		m.viewport.SetYOffset(c.yoff)
		got := m.crumbChain()
		if len(got) != len(c.want) {
			t.Errorf("yoff %d: chain = %v, want %v", c.yoff, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("yoff %d: chain = %v, want %v", c.yoff, got, c.want)
				break
			}
		}
	}
	// Before the first heading there is no chain.
	m.toc[0].line = 3
	m.viewport.SetYOffset(0)
	if got := m.crumbChain(); got != nil {
		t.Errorf("before first heading: chain = %v, want nil", got)
	}
}

func TestBreadcrumbMiddleCut(t *testing.T) {
	cases := []struct {
		text  string
		width int
		want  string
	}{
		{"short", 10, "short"},
		{"Overview and Identity", 21, "Overview and Identity"},
		{"Overview and Identity", 13, "Overv...ntity"},
		{"Overview and Identity", 12, "Overv...tity"},
		{"Overview and Identity", 5, "O...y"},
		{"Overview and Identity", 4, "O..."},
		{"Overview and Identity", 0, ""},
	}
	for _, c := range cases {
		if got := middleCut(c.text, c.width); got != c.want {
			t.Errorf("middleCut(%q, %d) = %q, want %q", c.text, c.width, got, c.want)
		}
	}
}

func TestBreadcrumbWaterFilling(t *testing.T) {
	anc := func(texts ...string) []tocEntry {
		out := make([]tocEntry, len(texts))
		for i, s := range texts {
			out[i] = tocEntry{text: s}
		}
		return out
	}
	cases := []struct {
		ancestors []tocEntry
		budget    int
		want      []int
	}{
		// Equal shares for equal need.
		{anc(strings.Repeat("a", 20), strings.Repeat("b", 20)), 20, []int{10, 10}},
		// A short ancestor leaves its surplus to the long one.
		{anc("tiny", strings.Repeat("b", 30)), 20, []int{4, 16}},
		// Everyone whole when the budget allows.
		{anc("one", "two"), 20, []int{3, 3}},
		// Remainder cells go to the nearest ancestor first.
		{anc(strings.Repeat("a", 20), strings.Repeat("b", 20)), 21, []int{11, 10}},
		// Three-way redistribution.
		{anc("ab", strings.Repeat("b", 30), strings.Repeat("c", 30)), 24, []int{2, 11, 11}},
	}
	for _, c := range cases {
		got := waterFill(c.ancestors, c.budget)
		if len(got) != len(c.want) {
			t.Fatalf("waterFill budget %d: %v, want %v", c.budget, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("waterFill budget %d: %v, want %v", c.budget, got, c.want)
				break
			}
		}
	}
}

func TestBreadcrumbLayoutFitsAndDrops(t *testing.T) {
	chain := []tocEntry{
		{level: 3, text: "Biographical Identity & Nomenclature"},
		{level: 2, text: "Overview & Foundational Identity"},
		{level: 1, text: "Complete & Unabridged Guide to Augustine of Hippo"},
	}
	idxs := []int{2, 1, 0}
	join := func(pieces []crumbPiece) string {
		parts := make([]string, len(pieces))
		for i, p := range pieces {
			parts[i] = p.text
		}
		return strings.Join(parts, crumbSep)
	}

	// Wide: everything in full, nearest first.
	if got := join(layoutBreadcrumb(chain, idxs, 200)); got !=
		"Biographical Identity & Nomenclature > Overview & Foundational Identity > Complete & Unabridged Guide to Augustine of Hippo" {
		t.Errorf("wide layout = %q", got)
	}
	// Narrow: ancestors middle-cut, nearest whole, fits width.
	pieces := layoutBreadcrumb(chain, idxs, 80)
	got := join(pieces)
	if len([]rune(got)) > 80 {
		t.Errorf("narrow layout %q is %d cells, want <= 80", got, len([]rune(got)))
	}
	if !strings.HasPrefix(got, "Biographical Identity & Nomenclature > ") {
		t.Errorf("narrow layout does not keep the nearest whole first: %q", got)
	}
	if !strings.Contains(got, "...") {
		t.Errorf("narrow layout has no middle-cut ancestor: %q", got)
	}
	if len(pieces) != 3 {
		t.Errorf("narrow layout pieces = %d, want 3 (no level dropped at 80)", len(pieces))
	}
	// Very narrow: the highest ancestor drops behind the marker.
	pieces = layoutBreadcrumb(chain, idxs, 51)
	got = join(pieces)
	if len([]rune(got)) > 51 {
		t.Errorf("very narrow layout %q exceeds 51 cells", got)
	}
	if !strings.HasSuffix(got, "> ...") {
		t.Errorf("very narrow layout %q lacks the dropped-levels marker", got)
	}
	// Nearest alone wider than the screen: it is middle-cut
	// and ancestors are gone.
	pieces = layoutBreadcrumb(chain, idxs, 20)
	if len(pieces) != 1 || pieces[0].text != middleCut(chain[0].text, 20) {
		t.Errorf("nearest-overflow layout = %+v", pieces)
	}
}

func TestBreadcrumbPresenceAndRow(t *testing.T) {
	// Headings: bar present, takes a viewport row, blank
	// before the first heading.
	m := renderCrumbPager(t, crumbBody, 100, 24)
	m.hist = append([]histEntry{{path: "/tmp/prev.md"}}, m.hist...)
	m.histIdx = 1
	m.applyBreadcrumbSize() // the buttons row appears with BACK
	if !m.breadcrumbVisible() {
		t.Fatal("breadcrumb not visible for a document with headings")
	}
	if got := m.viewport.Height(); got != 24-1-3 {
		t.Errorf("viewport height = %d, want %d (status bar + buttons + breadcrumb + blank rows taken)", got, 20)
	}
	// The panel keeps its height against the blank row
	// (v2.1.1): the blank row comes out of the text alone.
	if got := m.panelHeight(); got != 21 {
		t.Errorf("panel height = %d, want 21 (unaffected by the blank row)", got)
	}
	bar := plainOf(strings.Split(m.View(), "\n")[1])
	if strings.TrimSpace(bar) != "" {
		t.Errorf("bar before first heading = %q, want blank (buttons on row 0, v2.10.0)", bar)
	}
	if row0 := plainOf(strings.Split(m.View(), "\n")[0]); !strings.HasPrefix(row0, "< BACK") {
		t.Errorf("buttons row = %q, want BACK at top-left edge", row0)
	}
	// Scroll into the deep section: nearest first.
	deep := -1
	for i, e := range m.toc {
		if e.text == "Biographical Nomenclature" {
			deep = i
		}
	}
	if deep < 0 {
		t.Fatal("fixture: deep heading not in toc")
	}
	// v2.2.0: with the deep heading itself at the top of the
	// viewport it is visible, so the nearest segment is its
	// parent — bar and heading never show together.
	m.viewport.SetYOffset(m.toc[deep].line)
	bar = plainOf(strings.Split(m.View(), "\n")[1])
	if strings.Contains(bar, "Biographical") {
		t.Errorf("bar repeats the visible heading: %q", bar)
	}
	// The chain starts at the text column; the buttons
	// stand on their own row above (v2.10.0).
	if !strings.Contains(bar, "Overview and Identity > Complete Guide to Augustine") {
		t.Errorf("bar with deep heading visible = %q, want parent nearest", bar)
	}
	// One line further and the heading has scrolled away: it
	// becomes the nearest segment, carrying its rendered
	// indentation (margin 10 at width 100, plus the heading's
	// own indent relative to the text column).
	m.viewport.SetYOffset(m.toc[deep].line + 1)
	bar = plainOf(strings.Split(m.View(), "\n")[1])
	offset := strings.Index(bar, "Biographical")
	want := "Biographical Nomenclature > Overview and Identity > Complete Gui...o Augustine"
	if !strings.HasSuffix(bar, want) {
		t.Errorf("bar = %q, want suffix %q", bar, want)
	}
	if m.margin != 10 {
		t.Errorf("fixture margin = %d, want 10", m.margin)
	}
	if m.toc[deep].indent <= 0 {
		t.Errorf("deep heading indent = %d, want its section indentation", m.toc[deep].indent)
	}
	// Segment hit-testing follows the offset.
	if got := m.crumbSegmentAt(offset - 1); got != -1 {
		t.Errorf("segment at offset-1 = %d, want -1", got)
	}
	if got := m.crumbSegmentAt(offset); got != deep {
		t.Errorf("segment at offset = %d, want nearest %d", got, deep)
	}
	// Nearest is bold in the default terminal colour; ancestors dimmed and underlined
	// (v2.2.0), hover bold in the default terminal colour.
	raw := strings.Split(m.View(), "\n")[1]
	if !strings.Contains(raw, crumbNearestStyleOn+"Biographical Nomenclature") {
		t.Errorf("nearest heading not bold in the default terminal colour: %q", raw)
	}
	if !strings.Contains(raw, crumbAncestorStyleOn+"Overview and Identity") {
		t.Errorf("ancestors not dimmed+underlined: %q", raw)
	}
	if !strings.Contains(crumbAncestorStyleOn, "\x1b[4m") {
		t.Errorf("ancestor style %q lacks underline", crumbAncestorStyleOn)
	}
	parent := deep - 1
	m.crumbHover = parent
	raw = strings.Split(m.View(), "\n")[1]
	if !strings.Contains(raw, crumbHoverStyleOn+"Overview and Identity") {
		t.Errorf("hovered ancestor not bold in the default terminal colour: %q", raw)
	}
	m.crumbHover = -1

	// Headingless: no bar, no row taken.
	n := renderCrumbPager(t, "Just prose.\n\nMore prose.\n", 100, 24)
	if n.breadcrumbVisible() {
		t.Error("breadcrumb visible for a headingless document")
	}
	if got := n.viewport.Height(); got != 23 {
		t.Errorf("headingless viewport height = %d, want 23", got)
	}

	// Disabled in config: no bar.
	m.common.cfg.Breadcrumb = false
	m.applyBreadcrumbSize()
	if m.breadcrumbVisible() {
		t.Error("breadcrumb visible with breadcrumb: false")
	}
	if got := m.viewport.Height(); got != 22 {
		t.Errorf("disabled viewport height = %d, want 22 (bar rows returned, buttons row kept)", got)
	}
	m.common.cfg.Breadcrumb = true
	m.applyBreadcrumbSize()

	// Source view: bar absent, row returned; back: row retaken.
	m.enterSourceView()
	if m.breadcrumbVisible() {
		t.Error("breadcrumb visible in source view")
	}
	if got := m.viewport.Height(); got != 23 {
		t.Errorf("source viewport height = %d, want 23", got)
	}
	m.exitSourceView()
	if !m.breadcrumbVisible() {
		t.Error("breadcrumb not back after source view")
	}
	if got := m.viewport.Height(); got != 20 {
		t.Errorf("restored viewport height = %d, want 20", got)
	}
}

func TestBreadcrumbClickJumps(t *testing.T) {
	m := renderCrumbPager(t, crumbBody, 100, 24)
	deep := -1
	for i, e := range m.toc {
		if e.text == "Biographical Nomenclature" {
			deep = i
		}
	}
	m.viewport.SetYOffset(m.toc[deep].line + 1)
	// Click the parent segment ("Overview and Identity").
	bar := plainOf(strings.Split(m.View(), "\n")[0])
	x := strings.Index(bar, "Overview")
	if x < 0 {
		t.Fatalf("parent segment not in bar %q", bar)
	}
	m, _ = m.update(tea.MouseClickMsg{X: x + 2, Y: 0, Button: tea.MouseLeft})
	if !m.crumbPress {
		t.Fatal("press on the breadcrumb row was not claimed")
	}
	m, _ = m.update(tea.MouseReleaseMsg{X: x + 2, Y: 0, Button: tea.MouseLeft})
	parent := m.toc[deep-1]
	if m.viewport.YOffset() != parent.line {
		t.Errorf("after breadcrumb click YOffset = %d, want parent heading line %d",
			m.viewport.YOffset(), parent.line)
	}
	// The jump is a history stop: `b` returns (v2.9.8).
	m, _ = m.update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	if m.viewport.YOffset() != m.toc[deep].line+1 {
		t.Errorf("b after breadcrumb jump: YOffset = %d, want %d",
			m.viewport.YOffset(), m.toc[deep].line+1)
	}
	// A press released off the segment does not jump.
	m, _ = m.update(tea.MouseClickMsg{X: x + 2, Y: 0, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if m.viewport.YOffset() != m.toc[deep].line+1 {
		t.Errorf("release off segment jumped: YOffset = %d", m.viewport.YOffset())
	}
}

func TestNavbarTitleAndMarks(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	// Box tabs attached to the panel top (v2.9.3, design
	// B30): left-aligned HISTORY/TOC boxes, labels on
	// row 1 starting at cell 2, entries beneath.
	line := strings.Split(m.View(), "\n")[1]
	plainLine := plainOf(line)
	if idx := len([]rune(plainLine[:strings.Index(plainLine, "HISTORY")])); idx != 2 {
		t.Errorf("tabs start at cell %d, want 2 (left-aligned): %q", idx, plainLine)
	}
	if !strings.HasPrefix(plainLine, "│ HISTORY │ EXPLORE │ TOC │") {
		t.Errorf("tab row missing: %q", plainLine)
	}
	if strings.Contains(tocTitleStyleOn, "38;") ||
		!strings.Contains(tocTitleStyleOn, "\x1b[1m") {
		t.Errorf("title style %q, want bold with no fg colour (v2.4.5)", tocTitleStyleOn)
	}
	// Collapsed strip has no title.
	n := renderTocPager(t, tocBody, 100, 24)
	if strings.Contains(plainOf(n.View()), "HISTORY") {
		t.Error("tabs show in the collapsed strip")
	}
	// Clicking the tab row does not collapse the panel.
	m = clickAt(m, 5, 1)
	if !m.tocOpen() {
		t.Error("clicking the title collapsed the panel")
	}

	// Mark precedence, exercised on the entry text directly.
	// Scroll so a current section exists.
	s := renderTocPager(t, tocLongBody(12), 300, 14)
	for i := 0; i < 3; i++ {
		s, _ = s.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	cur := s.tocCurrent()
	if cur <= 0 {
		t.Fatalf("fixture: current = %d", cur)
	}
	erow := cur - s.tocOffset
	w := s.tocPanelWidth() - 4
	// Current, not walked, not hovered: underline over the
	// entry text only (v2.1.1) — indent before it and padding
	// after it stay plain.
	s.tocSel, s.tocHover = -1, -1
	got := s.tocEntryText(erow, w)
	curText := s.toc[cur].text
	if !strings.Contains(got, tocCurrentStyleOn+curText+tocStyleOff) ||
		strings.Contains(got, "\x1b[1m") {
		t.Errorf("current entry = %q, want underline over text only", got)
	}
	if plainOf(got) != strings.Repeat(" ", (s.toc[cur].level-1)*2+2)+curText+
		strings.Repeat(" ", w-(s.toc[cur].level-1)*2-2-len(curText)) {
		t.Errorf("current entry plain = %q", plainOf(got))
	}
	// Hover over current: bold in the default terminal colour plus underline, text only.
	s.tocHover = cur
	got = s.tocEntryText(erow, w)
	if !strings.Contains(got, tocCurrentHoverOn+curText+tocStyleOff) {
		t.Errorf("hovered current entry = %q, want bold in the default terminal colour plus underline over text", got)
	}
	// Walked (also current and hovered): inverse only.
	s.tocSel = cur
	got = s.tocEntryText(erow, w)
	if !strings.HasPrefix(got, revVideoOn) ||
		strings.Contains(got, "\x1b[4m") || strings.Contains(got, "\x1b[1m") {
		t.Errorf("walked entry = %q, want inverse only", got)
	}
	// Hovered plain entry: bold in the default terminal colour only (v2.1.1), over the
	// text.
	s.tocSel = -1
	other := cur + 1
	s.tocHover = other
	got = s.tocEntryText(other-s.tocOffset, w)
	if !strings.Contains(got, tocHoverStyleOn+s.toc[other].text+tocStyleOff) ||
		strings.Contains(got, "\x1b[4m") {
		t.Errorf("hovered entry = %q, want bold in the default terminal colour over text only", got)
	}
	if strings.Contains(tocHoverStyleOn, "38;") ||
		!strings.Contains(tocHoverStyleOn, "\x1b[1m") {
		t.Errorf("hover style %q, want bold with no fg colour (v2.4.5)", tocHoverStyleOn)
	}
	// The handle, current-hover and breadcrumb styles likewise
	// carry no foreground colour (v2.4.5); the current-section
	// underline and ancestor dim+underline stay.
	for name, style := range map[string]string{
		"handle": tocHandleStyleOn, "currentHover": tocCurrentHoverOn,
		"crumbNearest": crumbNearestStyleOn, "crumbHover": crumbHoverStyleOn,
	} {
		if strings.Contains(style, "38;") || !strings.Contains(style, "\x1b[1m") {
			t.Errorf("%s style %q, want bold with no fg colour", name, style)
		}
	}
	if tocCurrentStyleOn != "\x1b[4m" || crumbAncestorStyleOn != "\x1b[2m\x1b[4m" {
		t.Errorf("current/ancestor marks changed: %q %q",
			tocCurrentStyleOn, crumbAncestorStyleOn)
	}
}

func TestStatusBarLogoBlackOnWhite(t *testing.T) {
	// v2.4.3 (Paulo, Dec 13, 2026): black text on the
	// brightest white background, replacing the
	// reverse-video-of-the-status-bar scheme. v2.4.4:
	// explicit RGB, because palette colour 0 resolves
	// through the terminal theme (amber on Paulo's).
	for _, isDark := range []bool{true, false} {
		logo := zoggLogoView(newStyles(isDark))
		if !strings.Contains(logo, "38;2;0;0;0") {
			t.Errorf("isDark=%v logo foreground not RGB black: %q", isDark, logo)
		}
		if !strings.Contains(logo, "48;2;255;255;255") {
			t.Errorf("isDark=%v logo background not RGB white: %q", isDark, logo)
		}
		if plainOf(logo) != " Zogg " {
			t.Errorf("logo text = %q", plainOf(logo))
		}
	}
}

// TestBreadcrumbBlankRow (v2.1.1): a blank row sits between
// the bar and the text, taken from the text viewport only —
// the navbar's height and geometry are unchanged, its top one
// row above the text's. No blank row when the bar is absent.
func TestBreadcrumbBlankRow(t *testing.T) {
	// Wide enough for the panel in the margin: width 300,
	// margin 50, panel box 49.
	m := renderCrumbPager(t, crumbBody, 300, 24)
	if !m.tocOpen() {
		t.Fatal("fixture: panel not open in margin")
	}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 24 {
		t.Fatalf("view lines = %d, want 24", len(lines))
	}
	// Row 0 is the bar; row 1 is the panel's top border with
	// the corner frame's horizontal arm beside it (v2.4.6);
	// the text starts at row 2.
	if got := plainOf(lines[1]); !strings.HasPrefix(got, "┌") ||
		!strings.Contains(string([]rune(got)[m.tocPanelWidth():]), "╭─") {
		t.Errorf("blank row = %q, want panel top border + corner arm", got)
	}
	if got := plainOf(lines[2]); !strings.HasPrefix(got, "│ HISTORY │ EXPLORE │ TOC │") {
		t.Errorf("row 2 = %q, want the box-tab labels beside the first text row", got)
	}
	// Panel geometry: full v2.1.0 height, bottom border on
	// the last viewport row.
	if got := plainOf(lines[22]); !strings.HasPrefix(got, "└") {
		t.Errorf("row 22 = %q, want the panel bottom border", got)
	}
	if got := m.tocVisibleRows(); got != 22-5 {
		t.Errorf("visible entry rows = %d, want %d (three box-tab rows, v2.9.3)", got, 17)
	}

	// Source view: no bar, no blank row, text from row 0.
	m.enterSourceView()
	lines = strings.Split(m.View(), "\n")
	if len(lines) != 24 {
		t.Fatalf("source view lines = %d, want 24", len(lines))
	}
	if got := m.viewport.Height(); got != 23 {
		t.Errorf("source viewport height = %d, want 23 (both rows returned)", got)
	}
	m.exitSourceView()
	if got := m.viewport.Height(); got != 21 {
		t.Errorf("restored viewport height = %d, want 21", got)
	}

	// Headingless: no bar, no blank row.
	n := renderCrumbPager(t, "Just prose.\n\nMore prose.\n", 300, 24)
	if got := n.viewport.Height(); got != 23 {
		t.Errorf("headingless viewport height = %d, want 23", got)
	}
	if got := plainOf(n.View()); !strings.Contains(got, "Just prose") {
		t.Errorf("headingless view lacks the text: %q", got)
	}
}

// TestBreadcrumbCapsAndHover (v2.2.0): the nearest segment
// retains the styled CAPS while ancestors stay as authored,
// and a no-button motion over an ancestor hovers it bold.
func TestBreadcrumbCapsAndHover(t *testing.T) {
	m := renderCrumbPager(t, crumbBody, 200, 24)
	// Overview (H2) at the top: visible, so the nearest
	// segment is its parent, the H1, in rendered CAPS.
	m.viewport.SetYOffset(m.toc[1].line)
	bar := plainOf(strings.Split(m.View(), "\n")[0])
	if !strings.Contains(bar, "COMPLETE GUIDE TO AUGUSTINE") {
		t.Errorf("nearest H1 not in styled CAPS: %q", bar)
	}
	if strings.Contains(bar, "Overview") {
		t.Errorf("bar repeats the visible H2: %q", bar)
	}
	// Deep section gone: nearest as authored (dark style does
	// not uppercase H3), ancestors as authored — the H1
	// ancestor is not CAPS.
	deep := 2
	m.viewport.SetYOffset(m.toc[deep].line + 1)
	bar = plainOf(strings.Split(m.View(), "\n")[0])
	if !strings.Contains(bar, "Complete Guide to Augustine") ||
		strings.Contains(bar, "COMPLETE") {
		t.Errorf("ancestor H1 should stay as authored: %q", bar)
	}
	// Hover motion over the parent segment.
	x := strings.Index(bar, "Overview")
	m, _ = m.update(tea.MouseMotionMsg{X: x + 2, Y: 0, Button: tea.MouseNone})
	if m.crumbHover != 1 {
		t.Errorf("crumbHover = %d, want parent 1", m.crumbHover)
	}
	raw := strings.Split(m.View(), "\n")[0]
	if !strings.Contains(raw, crumbHoverStyleOn+"Overview and Identity") {
		t.Errorf("hovered ancestor not bold in the default terminal colour: %q", raw)
	}
	// Motion off the bar clears the hover.
	m, _ = m.update(tea.MouseMotionMsg{X: x + 2, Y: 5, Button: tea.MouseNone})
	if m.crumbHover != -1 {
		t.Errorf("crumbHover after leaving bar = %d, want -1", m.crumbHover)
	}
}

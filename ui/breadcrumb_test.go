package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B12 (breadcrumb bar), the v2.1.0 navbar
// marks and title, and the status-bar logo. All settled by
// Paulo, Dec 12, 2026.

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
		headings: b.headings, margin: b.margin, width: m.viewport.Width(),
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
	cases := []struct {
		yoff int
		want []int
	}{
		{0, []int{0}},
		{9, []int{2, 1, 0}},
		{14, []int{2, 1, 0}}, // still governed by Three
		{15, []int{3, 0}},    // Two B's parent is One, not Two
		{20, []int{4, 3, 0}}, // skipped level: Four under Two B
		{25, []int{5}},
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
	if !m.breadcrumbVisible() {
		t.Fatal("breadcrumb not visible for a document with headings")
	}
	if got := m.viewport.Height(); got != 24-1-1 {
		t.Errorf("viewport height = %d, want %d (status bar + breadcrumb rows taken)", got, 22)
	}
	bar := plainOf(strings.Split(m.View(), "\n")[0])
	if strings.TrimSpace(bar) != "" {
		t.Errorf("bar before first heading = %q, want blank", bar)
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
	m.viewport.SetYOffset(m.toc[deep].line)
	bar = plainOf(strings.Split(m.View(), "\n")[0])
	want := "Biographical Nomenclature > Overview and Identity > Complete Guide to Augustine"
	if !strings.HasPrefix(bar, want) {
		t.Errorf("bar = %q, want prefix %q", bar, want)
	}
	// Nearest is white bold; ancestors dimmed.
	raw := strings.Split(m.View(), "\n")[0]
	if !strings.Contains(raw, crumbNearestStyleOn+"Biographical Nomenclature") {
		t.Errorf("nearest heading not white bold: %q", raw)
	}
	if !strings.Contains(raw, crumbAncestorStyleOn) {
		t.Errorf("ancestors not dimmed: %q", raw)
	}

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
	if got := m.viewport.Height(); got != 23 {
		t.Errorf("disabled viewport height = %d, want 23 (row returned)", got)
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
	if got := m.viewport.Height(); got != 22 {
		t.Errorf("restored viewport height = %d, want 22", got)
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
	m.viewport.SetYOffset(m.toc[deep].line)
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
	// The jump is a history stop: Esc returns.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.viewport.YOffset() != m.toc[deep].line {
		t.Errorf("Esc after breadcrumb jump: YOffset = %d, want %d",
			m.viewport.YOffset(), m.toc[deep].line)
	}
	// A press released off the segment does not jump.
	m, _ = m.update(tea.MouseClickMsg{X: x + 2, Y: 0, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if m.viewport.YOffset() != m.toc[deep].line {
		t.Errorf("release off segment jumped: YOffset = %d", m.viewport.YOffset())
	}
}

func TestNavbarTitleAndMarks(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	// Title row inside the box, bold, entries beneath.
	line := strings.Split(m.View(), "\n")[1]
	if got := plainOf(line); !strings.HasPrefix(got, "│ Table of Contents") {
		t.Errorf("panel row 1 = %q, want the Table of Contents title", got)
	}
	if !strings.Contains(line, tocTitleStyleOn+"Table of Contents") {
		t.Errorf("title not bold: %q", line)
	}
	// Collapsed strip has no title.
	n := renderTocPager(t, tocBody, 100, 24)
	if strings.Contains(plainOf(n.View()), "Table of Contents") {
		t.Error("title shows in the collapsed strip")
	}
	// Clicking the title does not collapse the panel.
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
	// Current, not walked, not hovered: underline only.
	s.tocSel, s.tocHover = -1, -1
	got := s.tocEntryText(erow, w)
	if !strings.HasPrefix(got, tocCurrentStyleOn) || strings.Contains(got, "\x1b[1m") {
		t.Errorf("current entry = %q, want plain underline", got)
	}
	// Hover over current: bold plus underline.
	s.tocHover = cur
	got = s.tocEntryText(erow, w)
	if !strings.HasPrefix(got, tocCurrentHoverOn) {
		t.Errorf("hovered current entry = %q, want bold plus underline", got)
	}
	// Walked (also current and hovered): inverse only.
	s.tocSel = cur
	got = s.tocEntryText(erow, w)
	if !strings.HasPrefix(got, revVideoOn) ||
		strings.Contains(got, "\x1b[4m") || strings.Contains(got, "\x1b[1m") {
		t.Errorf("walked entry = %q, want inverse only", got)
	}
	// Hovered plain entry: bold only.
	s.tocSel = -1
	other := cur + 1
	s.tocHover = other
	got = s.tocEntryText(other-s.tocOffset, w)
	if !strings.HasPrefix(got, tocHoverStyleOn) || strings.Contains(got, "\x1b[4m") {
		t.Errorf("hovered entry = %q, want bold only", got)
	}
}

func TestStatusBarLogoReverseVideo(t *testing.T) {
	styles := newStyles(true)
	logo := zoggLogoView(styles)
	// No yellow (#ECFD65) on fuchsia (#EE6FF8): lipgloss emits
	// truecolor sequences for those hex values.
	for _, banned := range []string{"236;253;101", "238;111;248"} {
		if strings.Contains(logo, banned) {
			t.Errorf("logo still carries upstream colour %s: %q", banned, logo)
		}
	}
	// Reverse of the status bar: bar background #242424 as
	// foreground, note foreground #7D7D7D as background.
	for _, want := range []string{"38;2;36;36;36", "48;2;125;125;125"} {
		if !strings.Contains(logo, want) {
			t.Errorf("logo lacks reverse-video colour %s: %q", want, logo)
		}
	}
	if plainOf(logo) != " Zogg " {
		t.Errorf("logo text = %q", plainOf(logo))
	}
}

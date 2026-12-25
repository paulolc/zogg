package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// v2.9.9: BACK/FORWARD spacing and right alignment,
// site-search panel inline typing, code-block background
// straight edge (tabs), pan chrome, PgUp/PgDn in navbar.

func TestNavButtonsRightAligned299(t *testing.T) {
	m := renderCrumbPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	m.hist = []histEntry{{path: "/tmp/a.md"}, {path: m.renderedPath}, {path: "/tmp/c.md"}}
	m.histIdx = 1
	backX, fwdX := m.navButtonRects()
	// Pair at the top-left edge on the breadcrumb line
	// (v2.12.2, Paulo: no row of their own when the bar
	// shows); one blank cell between the buttons;
	// buttons never move right.
	if backX != 0 {
		t.Errorf("BACK x = %d, want top-left edge 0", backX)
	}
	if m.navButtonsRowHeight() != 0 {
		t.Errorf("buttons row height = %d, want 0 (breadcrumb line carries them)", m.navButtonsRowHeight())
	}
	// The buttons are on frame row 0, the breadcrumb
	// line itself.
	frame := strings.Split(m.View(), "\n")
	if len(frame) < 1 || !strings.Contains(plainOf(frame[0]), "BACK") {
		t.Errorf("breadcrumb line lacks buttons: %q", plainOf(frame[0]))
	}
	if backX+navButtonWidth+1 != fwdX {
		t.Errorf("gap between buttons = %d cells, want 1",
			fwdX-(backX+navButtonWidth))
	}
	line0 := plainOf(strings.Split(m.View(), "\n")[0])
	if got := cellSlice(line0, backX, backX+navButtonWidth); got != "< BACK     " {
		t.Errorf("BACK at %d = %q", backX, got)
	}
	if got := cellSlice(line0, backX+navButtonWidth, fwdX); got != " " {
		t.Errorf("cell between buttons = %q, want one blank", got)
	}
	if got := cellSlice(line0, fwdX, fwdX+navButtonWidth); got != "  FORWARD >" {
		t.Errorf("FORWARD at %d = %q", fwdX, got)
	}
	if !strings.Contains(m.View(), "< \x1b[4mB") ||
		!strings.Contains(m.View(), "  \x1b[4mF") {
		t.Error("enabled buttons not plain unselected")
	}
	// Click geometry follows the rects; the blank cell
	// and the old top-left spot claim no button.
	if m.navButtonAtX(backX+2) != -2 || m.navButtonAtX(fwdX+2) != -3 ||
		m.navButtonAtX(backX+navButtonWidth) != -1 {
		t.Error("button click geometry does not follow the rects")
	}
	// Stable slots: hiding one button does not move the
	// other.
	m.histIdx = 2 // BACK only
	if bx, _ := m.navButtonRects(); bx != backX {
		t.Errorf("BACK moved to %d with FORWARD hidden, want %d", bx, backX)
	}
	if !strings.Contains(m.View(), "\x1b[2m  FORWARD >") {
		t.Error("FORWARD not shown disabled with no forward stop")
	}
	m.histIdx = 0 // FORWARD only
	if _, fx := m.navButtonRects(); fx != fwdX {
		t.Errorf("FORWARD moved to %d with BACK hidden, want %d", fx, fwdX)
	}
	if !strings.Contains(m.View(), "\x1b[2m< BACK") {
		t.Error("BACK not shown disabled with no back stop")
	}
	// Walk order between the buttons is unchanged.
	m.histIdx = 1
	m.tocOverride = tocOvrOpen
	m.navTab = navTabExplore
	m.navFocus = navFocusExplore
	_ = m.setExploreSection(sectionHistory)
	m.moveLink(dirLeft)
	if m.navFocus != navFocusForward {
		t.Fatalf("left from entries: focus=%v, want FORWARD", m.navFocus)
	}
	m.moveLink(dirLeft)
	if m.navFocus != navFocusBack {
		t.Fatalf("left from FORWARD: focus=%v, want BACK", m.navFocus)
	}
	m.moveLink(dirRight)
	if m.navFocus != navFocusForward {
		t.Fatalf("right from BACK: focus=%v, want FORWARD", m.navFocus)
	}
}

func sitePanelPager(t *testing.T) pagerModel {
	t.Helper()
	m := renderCrumbPager(t, "# Title\n\nText [x](b.md).\n", 160, 40)
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.applyFolds()
	return m
}

func TestSitePanelInlineTyping299(t *testing.T) {
	m := sitePanelPager(t)
	stop := m.sitePanelStop()
	if stop == nil {
		t.Fatal("no panel stop")
	}
	for i := range m.links {
		if m.links[i].kind == kindSiteSearch {
			m.selIdx = i
		}
	}
	// Enter focuses the box; shortcuts mute and letters
	// type — q/o/i/t/h/s/b/f would all fire unmuted.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.sitePanelEdit == nil {
		t.Fatal("Enter did not focus the panel box")
	}
	for _, r := range "qot" {
		m, _ = m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if got := m.sitePanelEdit.input.Value(); got != "qot" {
		t.Fatalf("typed value = %q, want qot", got)
	}
	if m.siteSearchDlg != nil || m.saveAs != nil || m.search != nil {
		t.Error("a shortcut fired while typing in the panel box")
	}
	if !strings.Contains(plainOf(m.View()), "qot") {
		t.Error("typed text not painted in the panel box")
	}
	// Chrome exclusions hold for the typed text.
	if occ := findOccurrences(m.searchPlainText(), "qot"); len(occ) != 0 {
		t.Error("panel typing is searchable")
	}
	// Esc leaves focus and discards the draft.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.sitePanelEdit != nil {
		t.Fatal("Esc did not leave panel focus")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.sitePanelEdit == nil || m.sitePanelEdit.input.Value() != "" {
		t.Errorf("re-entered box = %+v, want empty (draft discarded)",
			m.sitePanelEdit)
	}
	// Enter submits: query remembered, focus left, a
	// load command issued (not executed here).
	for _, r := range "15 puzzle" {
		m, _ = m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	var cmd tea.Cmd
	m, cmd = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.sitePanelEdit != nil {
		t.Error("submit left the box focused")
	}
	if m.siteQueries["example.com"] != "15 puzzle" {
		t.Errorf("remembered query = %q", m.siteQueries["example.com"])
	}
	if cmd == nil {
		t.Error("submit issued no load command")
	}
	// `S` opens the dialog when the panel box is not
	// the selected stop (selected, it types — v2.9.10).
	m.selIdx = -1
	m, _ = m.update(tea.KeyPressMsg{Code: 'S', Text: "S"})
	if m.siteSearchDlg == nil ||
		m.siteSearchDlg.input.Value() != "15 puzzle" {
		t.Errorf("S dialog = %+v, want prefilled dialog", m.siteSearchDlg)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.siteSearchDlg != nil {
		t.Error("Esc did not close the S dialog")
	}
	// Click focuses the box too.
	f := stop.frags[0]
	if _, ok := m.handleLinkClick(f.cstart+5, f.line-m.viewport.YOffset()); !ok ||
		m.sitePanelEdit == nil {
		t.Error("click on the panel box did not focus it")
	}
	if got := m.sitePanelEdit.input.Value(); got != "15 puzzle" {
		t.Errorf("click-focused box = %q, want last query", got)
	}
}

// The top level must not steal typed letters either:
// q/o/i are exit/Open/info there.
func TestSitePanelTypingTopLevel299(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	if err := os.WriteFile(path, []byte("# A\n\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := newModel(Config{Path: path, GlamourEnabled: true,
		GlamourStyle: "dark", GlamourMaxWidth: 80}, "").(model)
	renderModelDoc(t, &root)
	root.pager.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	root.pager.applyFolds()
	root.pager.enterSitePanelEdit()
	for _, r := range "qoi" {
		next, _ := root.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		root = next.(model)
	}
	if root.exitDlg || root.openDlg != nil || root.infoDlg != nil {
		t.Error("top-level shortcut fired while typing in the panel box")
	}
	if root.pager.sitePanelEdit == nil ||
		root.pager.sitePanelEdit.input.Value() != "qoi" {
		t.Errorf("panel value = %+v, want qoi", root.pager.sitePanelEdit)
	}
}

// Regression (v2.9.9): ragged wide code lines — the
// showcase asm block plus tab-indented Go — must fill
// the background to one straight right edge per block.
// Tabs were the root cause: counted as zero cells by
// every width computation, expanded by the terminal to
// the next 8-column stop, so tabbed lines painted wider
// than measured by a per-line amount.
func TestCodeBlockBackgroundStraightEdge299(t *testing.T) {
	src := "# Doc\n\n```asm\n" +
		"VDP_data        EQU     $C00000         ; VDP data, R/W word or longword access only\n" +
		"VDP_ctrl        EQU     $C00004         ; VDP control, word or longword writes only\n" +
		"short\n" +
		"DC.B $04 ; 0 mode register 1\n" +
		"a_much_longer_line_of_code_here equ $00FF0000 ; Ram for Cursor Xpos and other things\n" +
		"x\n```\n\n```go\nfunc f() {\n" +
		"\tif x {\n" +
		"\t\treturn someVeryLongFunctionCall(argumentOne, argumentTwo, argumentThree) // comment here\n" +
		"\t}\n" +
		"y := 1\t// tabbed comment aligning far to the right of the block edge here\n" +
		"}\n```\n"
	m := renderCrumbPager(t, src, 160, 40)
	if strings.Contains(m.cleanContent, "\t") {
		t.Error("tab survived into the rendered code block")
	}
	// Consecutive background lines form one block: every
	// line the same plain width (the straight edge).
	var block []int
	flush := func() {
		for _, w := range block {
			if w != block[0] {
				t.Errorf("code block line widths ragged: %v", block)
			}
		}
		block = nil
	}
	for _, ln := range strings.Split(m.cleanContent, "\n") {
		if strings.Contains(ln, "48;") {
			block = append(block, runewidth.StringWidth(plainOf(ln)))
			// Panned, the background survives the cut and
			// the line clips to exactly the window.
			panned := panLine(ln, 30, 100, "< ", " >")
			if !strings.Contains(panned, "48;") {
				t.Errorf("background lost under pan: %q", panned)
			}
			want := min(100, runewidth.StringWidth(plainOf(ln))-30)
			if w := runewidth.StringWidth(plainOf(panned)); w != want {
				t.Errorf("panned code line width = %d, want %d", w, want)
			}
		} else if len(block) > 0 {
			flush()
		}
	}
	flush()
}

func TestPanChrome299(t *testing.T) {
	// Left marker at the visible edge (past the navbar
	// occlusion), only on lines actually clipped there.
	long := strings.Repeat(" ", 40) + strings.Repeat("x", 90)
	out := panLineAt(long, 48, 70, "< ", " >", 40)
	if got := cellSlice(plainOf(out), 40, 42); got != "< " {
		t.Errorf("left marker at occlusion edge = %q, want \"< \" (%q)", got, plainOf(out))
	}
	if !strings.HasSuffix(plainOf(out), " >") {
		t.Errorf("right marker missing: %q", plainOf(out))
	}
	// Glyphs all surviving past the visible edge: none.
	deep := strings.Repeat(" ", 90) + strings.Repeat("x", 60)
	out = panLineAt(deep, 48, 100, "< ", " >", 40)
	if strings.Contains(plainOf(out), "<") {
		t.Errorf("marker on unclipped line: %q", plainOf(out))
	}
	// A line panned wholly out of view: no marker, and
	// the line is not extended by one.
	out = panLineAt("short", 48, 100, "< ", " >", 40)
	if strings.Contains(plainOf(out), "<") || plainOf(out) != "" {
		t.Errorf("wholly-panned line = %q, want empty", plainOf(out))
	}

	// Corner frame: present unpanned, gone while panned;
	// left markers show right of the open navbar.
	src := "# Doc\n\n```\n" + strings.Repeat("code ", 30) + "\nshort\n```\n"
	m := renderCrumbPager(t, src, 160, 40)
	m.common.cfg.PanIndicatorLeft = "< "
	m.common.cfg.PanIndicatorRight = " >"
	if !strings.Contains(plainOf(m.View()), "╭") {
		t.Fatal("corner frame missing unpanned (fixture)")
	}
	m.tocOverride = tocOvrOpen
	m.hoff = 60
	m.refreshContent()
	view := plainOf(m.View())
	if strings.Contains(view, "╭") || strings.Contains(view, "╎") ||
		strings.Contains(view, "┆") {
		t.Errorf("corner frame still painted while panned:\n%s", view)
	}
	occ := m.tocOcclusion()
	found := false
	for _, ln := range strings.Split(view, "\n") {
		if cellSlice(ln, occ, occ+2) == "< " {
			found = true
		}
	}
	if !found {
		t.Errorf("no left pan marker at occlusion column %d:\n%s", occ, view)
	}
}

func TestPgUpPgDnNavbar299(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Title\n\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "## Section %02d\n\nBody %d.\n\n", i, i)
	}
	m := renderTocPager(t, b.String(), 200, 40)
	m.enterTocPanel()
	if m.navFocus == navFocusBody {
		t.Fatal("walk did not enter the navbar (fixture)")
	}
	m.tocSel = 0
	m.viewport.SetYOffset(10)
	y := m.viewport.YOffset()
	rows := m.tocVisibleRows()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.tocSel != rows {
		t.Errorf("PgDn in navbar: tocSel = %d, want %d (one panel-full)",
			m.tocSel, rows)
	}
	if m.viewport.YOffset() != y {
		t.Errorf("PgDn in navbar scrolled the body: y %d -> %d",
			y, m.viewport.YOffset())
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if m.tocSel != 0 || m.viewport.YOffset() != y {
		t.Errorf("PgUp in navbar: tocSel = %d y = %d, want 0/%d",
			m.tocSel, m.viewport.YOffset(), y)
	}
	// Clamps at the last entry.
	for i := 0; i < 5; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	if m.tocSel != len(m.toc)-1 {
		t.Errorf("PgDn clamp: tocSel = %d, want %d", m.tocSel, len(m.toc)-1)
	}
	// HISTORY section pages the same way, by its content
	// window (headers pinned, B37).
	m.hist = make([]histEntry, 60)
	for i := range m.hist {
		m.hist[i] = histEntry{path: fmt.Sprintf("/tmp/%d.md", i)}
	}
	m.histIdx = 59
	_ = m.openHistoryTab()
	sel := m.tocSel
	page := m.exploreContentVisibleRows()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.tocSel != min(sel+page, len(m.explore.rows)-1) ||
		m.viewport.YOffset() != y {
		t.Errorf("PgDn in HISTORY: tocSel = %d y = %d", m.tocSel, m.viewport.YOffset())
	}
	// In the body, PgDn still pages the body.
	m.navFocus = navFocusBody
	m.viewport.SetYOffset(0)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.viewport.YOffset() == 0 {
		t.Error("PgDn in body did not scroll the body")
	}
}

package ui

import (
	"strings"
	"testing"
)

// v2.16.5 item 3 audit: per-element state tests for the
// element grammar and Paulo's Dec 25 rulings. Each test
// covers a representative element across the states it
// can occupy: disabled / resting / hover / walk /
// current-remembered / hover+current, plus report-style
// where ruling 6 applies.

func TestV2165GrammarPrecedence(t *testing.T) {
	cases := []struct {
		st   gramState
		want string
	}{
		{gramState{disabled: true, walk: true, hover: true}, gramDimOn},
		{gramState{walk: true, hover: true, current: true}, gramWalkOn},
		{gramState{hover: true, current: true}, gramHoverCur},
		{gramState{hover: true}, gramBoldOn},
		{gramState{current: true}, gramUnderOn},
		{gramState{report: true}, gramReportOn},
		{gramState{report: true, hover: true}, gramReportOn + gramBoldOn},
		{gramState{report: true, walk: true}, gramWalkOn + gramStrikeOn},
		{gramState{}, ""},
	}
	for _, c := range cases {
		on, _ := gramStyle(c.st)
		if on != c.want {
			t.Errorf("gramStyle(%+v) on = %q, want %q", c.st, on, c.want)
		}
	}
	// Shortcut exception (ruling 1): single underlined
	// letter at rest/hover, full underline current, none
	// disabled.
	if got := gramLabel("SAVE", 0, gramState{}); got != "\x1b[4mS\x1b[24mAVE" {
		t.Errorf("rest label = %q", got)
	}
	if got := gramLabel("SAVE", 0, gramState{current: true}); got != gramUnderOn+"SAVE"+gramUnderOff {
		t.Errorf("current label = %q", got)
	}
	if got := gramLabel("SAVE", 0, gramState{disabled: true}); strings.Contains(got, "\x1b[4m") {
		t.Errorf("disabled label keeps shortcut underline: %q", got)
	}
}

func TestV2165FieldStates(t *testing.T) {
	st := newStyles(true)
	fe := &fieldEdit{}
	bg, muted := st.inputBgOn(), st.inputBgMutedOn()
	// Resting: input bg, no cursor, no inverse.
	out := fe.viewOpts("abc", 1, 6, fieldViewOpts{bg: bg, mutedBg: muted})
	if !strings.Contains(out, bg) || strings.Contains(out, revVideoOn) {
		t.Errorf("resting field = %q, want input bg, no inverse", out)
	}
	// Focused: same bg, cursor inverse block, no
	// whole-field inverse.
	out = fe.viewOpts("abc", 1, 6, fieldViewOpts{focused: true, bg: bg, mutedBg: muted})
	if !strings.Contains(out, bg) || !strings.Contains(out, revVideoOn+"b") {
		t.Errorf("focused field = %q, want bg + inverse cursor", out)
	}
	if strings.Count(out, revVideoOn) != 1 {
		t.Errorf("focused field inverse count: %q", out)
	}
	// Focused selection: inverse block, no bold.
	fe.sel, fe.anchor = true, 0
	out = fe.viewOpts("abc", 2, 6, fieldViewOpts{focused: true, bg: bg, mutedBg: muted})
	if !strings.Contains(out, revVideoOn) || strings.Contains(out, gramBoldOn) {
		t.Errorf("focused selection = %q, want inverse no bold", out)
	}
	// Unfocused selection: underlined on input bg.
	out = fe.viewOpts("abc", 2, 6, fieldViewOpts{bg: bg, mutedBg: muted})
	if !strings.Contains(out, bg+gramUnderOn) || strings.Contains(out, revVideoOn) {
		t.Errorf("unfocused selection = %q, want underline on bg", out)
	}
	fe.sel = false
	// Ghost: faint preview.
	fe.ghost = "def"
	out = fe.viewOpts("abc", 3, 8, fieldViewOpts{focused: true, bg: bg, mutedBg: muted})
	if !strings.Contains(out, bg+gramDimOn+"d") {
		t.Errorf("ghost = %q, want faint on bg", out)
	}
	fe.ghost = ""
	// Disabled: dimmed, muted bg, no cursor, hover inert.
	out = fe.viewOpts("abc", 1, 6, fieldViewOpts{
		focused: true, disabled: true, hover: true, bg: bg, mutedBg: muted})
	if !strings.Contains(out, muted+gramDimOn) ||
		strings.Contains(out, revVideoOn) || strings.Contains(out, gramBoldOn) {
		t.Errorf("disabled field = %q", out)
	}
	// Hover unfocused: bold on bg.
	out = fe.viewOpts("abc", 1, 6, fieldViewOpts{hover: true, bg: bg, mutedBg: muted})
	if !strings.Contains(out, bg+gramBoldOn) {
		t.Errorf("hover field = %q, want bold on bg", out)
	}
}

func TestV2165DialogButtonStates(t *testing.T) {
	buttons := []dialogButton{{label: "SAVE"}, {label: "CANCEL"}}
	row := dialogButtonRowsState(38, buttons,
		dialogButtonsState{walk: -1, def: 0, hover: -1})[1]
	if !strings.Contains(row, gramUnderOn+"SAVE"+gramUnderOff) ||
		strings.Contains(row, gramWalkOn) {
		t.Errorf("Enter default not underlined-only: %q", row)
	}
	if !strings.Contains(row, "\x1b[4mC\x1b[24mANCEL") {
		t.Errorf("resting button shortcut: %q", row)
	}
	row = dialogButtonRowsState(38, buttons,
		dialogButtonsState{walk: -1, def: 0, hover: 0})[1]
	if !strings.Contains(row, gramHoverCur+"SAVE") {
		t.Errorf("hover+default not bold+underline: %q", row)
	}
	row = dialogButtonRowsState(38, buttons,
		dialogButtonsState{walk: 1, def: -1, hover: 0})[1]
	if !strings.Contains(row, gramWalkOn) ||
		!strings.Contains(row, gramBoldOn+"\x1b[4mS") {
		t.Errorf("walk/hover buttons: %q", row)
	}
	// Report button (POST SEARCH): strike+faint rest,
	// bold hover, bold inverse walk.
	rep := []dialogButton{{label: "SEARCH", report: true}, {label: "CANCEL"}}
	row = dialogButtonRowsState(38, rep,
		dialogButtonsState{walk: -1, def: 0, hover: -1})[1]
	if !strings.Contains(row, gramReportOn+gramUnderOn+"SEARCH") {
		t.Errorf("report default: %q", row)
	}
	row = dialogButtonRowsState(38, rep,
		dialogButtonsState{walk: 0, def: -1, hover: -1})[1]
	if !strings.Contains(row, gramWalkOn+gramStrikeOn) {
		t.Errorf("report walk: %q", row)
	}
}

func TestV2165RadioStates(t *testing.T) {
	// Chosen glyph is the mark; no underline unfocused.
	out := radioRowText([]string{"Every", "This"}, 0, false, -1)
	if strings.Contains(out, "\x1b[") || !strings.Contains(out, "(●) Every") {
		t.Errorf("radio rest = %q", out)
	}
	out = radioRowText([]string{"Every", "This"}, 0, true, 1)
	if !strings.Contains(out, gramWalkOn+"(●) Every") ||
		!strings.Contains(out, gramBoldOn+"(○) This") {
		t.Errorf("radio walk/hover = %q", out)
	}
}

func TestV2165BodyLinkStates(t *testing.T) {
	m := renderTocPager(t,
		"# Title\n\nSee [Alpha](a.md) and [Beta](b.md).\n", 200, 40)
	idx := -1
	for i, l := range m.links {
		if l.dest == "a.md" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("link not found")
	}
	// Hover: bold, selection untouched.
	m.linkHoverPlus = idx + 1
	m.selIdx = -1
	if view := m.View(); !strings.Contains(view, gramBoldOn+gramUnderOn+"Alpha") {
		t.Error("hovered body link not bold")
	}
	if m.selIdx != -1 {
		t.Error("hover moved selection")
	}
	// Walk: bold inverse.
	m.linkHoverPlus = 0
	m.selIdx = idx
	m.navFocus = navFocusBody
	if view := m.View(); !strings.Contains(view, gramWalkOn) ||
		!strings.Contains(view, "Alpha") {
		t.Error("walked body link not bold inverse")
	}
	// Remembered: underlined only, no inverse/faint.
	m.navFocus = navFocusContents
	view := m.View()
	if strings.Contains(view, gramWalkOn+"Alpha") ||
		strings.Contains(view, "\x1b[2;4mAlpha") {
		t.Error("remembered body link inverse/faint")
	}
	// Hover+remembered: bold+underline.
	m.linkHoverPlus = idx + 1
	if view := m.View(); !strings.Contains(view, gramHoverCur+"Alpha") {
		t.Error("hover+remembered body link not bold+underline")
	}
}

func TestV2165ReportAndFoldLinkStates(t *testing.T) {
	// Report link rest/hover/walk via frag styles.
	links := []docLink{{text: "x", dest: "a.md", report: true,
		frags: []spanFrag{{line: 0, cstart: 0, cend: 1, start: 0, end: 1}}}}
	out := applyFragStyles("x", linkFragStyles(links, -1, true))
	if !strings.Contains(out, gramReportOn) {
		t.Errorf("report rest = %q, want strike+faint", out)
	}
	out = applyFragStyles("x", linkFragStyles(links, 0, true))
	if !strings.Contains(out, gramWalkOn+gramStrikeOn) {
		t.Errorf("report walk = %q", out)
	}
	// Fold: invisible rest, bold inverse walk.
	fold := []docLink{{kind: kindFold, foldGlyph: "+",
		frags: []spanFrag{{line: 0, cstart: 0, cend: 1, start: 0, end: 1}}}}
	if got := linkFragStyles(fold, -1, true); len(got) != 0 {
		t.Errorf("fold rest styled: %v", got)
	}
	out = applyFragStyles(" ", linkFragStyles(fold, 0, true))
	if !strings.Contains(out, gramWalkOn+"+") {
		t.Errorf("fold walk = %q", out)
	}
	// Shell external link is report; ordinary is not.
	m := pagerModel{common: &commonModel{cfg: Config{ShellMode: true}}}
	if !m.linkReport(docLink{kind: kindExternal, dest: "mailto:a@b.c"}) {
		t.Error("shell external not report")
	}
	m.common.cfg.ShellMode = false
	if m.linkReport(docLink{kind: kindExternal, dest: "mailto:a@b.c"}) {
		t.Error("non-shell external report")
	}
}

func TestV2165ExploreRowStates(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m.navTab = navTabExplore
	m.navFocus = navFocusBody
	m.explore.rows = []*exploreNode{
		{kind: exploreSection, label: "FILES", section: sectionFiles, expanded: true},
		{kind: exploreInfo, label: "No matches"},
		{kind: exploreFile, label: "fwd.md"},
		{kind: exploreFile, label: "bad.bin", unsupported: true},
		{kind: exploreHistory, label: "later", histIdx: 5},
	}
	_ = m
	// Section header: plain rest, hover bold, walk bold
	// inverse, remembered underlined.
	m.tocSel, m.tocHover = -1, -1
	if got := m.exploreEntryText(0, 30); strings.Contains(got, "\x1b[") {
		t.Errorf("header rest styled: %q", got)
	}
	m.tocHover = 0
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramBoldOn) {
		t.Errorf("header hover: %q", got)
	}
	m.tocHover, m.tocSel, m.navFocus = -1, 0, navFocusExplore
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramWalkOn) {
		t.Errorf("header walk: %q", got)
	}
	m.navFocus = navFocusBody
	if got := m.exploreEntryText(0, 30); !strings.Contains(got, gramUnderOn) {
		t.Errorf("header remembered: %q", got)
	}
	// Info: dimmed, hover inert.
	m.tocSel, m.tocHover = -1, 1
	if got := m.exploreEntryText(1, 30); !strings.Contains(got, gramDimOn) ||
		strings.Contains(got, gramBoldOn) {
		t.Errorf("info row: %q", got)
	}
	// Unsupported: report style, hover bold.
	m.tocHover = 3
	if got := m.exploreEntryText(3, 30); !strings.Contains(got, gramReportOn+gramBoldOn) {
		t.Errorf("unsupported hover: %q", got)
	}
	// Forward history: plain enabled.
	m.histIdx, m.tocHover = 1, -1
	if got := m.exploreEntryText(4, 30); strings.Contains(got, "\x1b[2m") {
		t.Errorf("forward history faint: %q", got)
	}
	// Info walk-skipped both ways and by page/g/G.
	m.navFocus, m.tocSel = navFocusExplore, 0
	m.moveExploreSelection(1)
	if m.tocSel != 2 {
		t.Errorf("move down landed %d, want 2 (info skipped)", m.tocSel)
	}
	m.moveExploreSelection(-1)
	if m.tocSel != 0 {
		t.Errorf("move up landed %d, want 0", m.tocSel)
	}
}

func TestV2165TabAndHandleStates(t *testing.T) {
	// Headingless: TOC tab disabled, unclickable.
	m := renderTocPager(t, "Just prose.\n", 200, 40)
	m.navTab = navTabExplore
	row := m.navTabBoxRow(1, 40)
	if !strings.Contains(row, gramDimOn+"TOC") ||
		strings.Contains(row, "\x1b[4mT\x1b[24mOC") {
		t.Errorf("headingless TOC tab not disabled: %q", row)
	}
	if got := m.navTabAtX(navTabExploreWidth+2, 40); got != -1 {
		t.Errorf("headingless TOC clickable: %d", got)
	}
	// Hover bold; showing+hover bold+underline.
	m2 := renderTocPager(t, tocBody, 300, 24)
	m2.navTab = navTabContents
	m2.tabHoverPlus = int(navTabExplore) + 1
	if row := m2.navTabBoxRow(1, 40); !strings.Contains(row, gramBoldOn) {
		t.Errorf("tab hover not bold: %q", row)
	}
	m2.tabHoverPlus = int(navTabContents) + 1
	if row := m2.navTabBoxRow(1, 40); !strings.Contains(row, gramHoverCur+"TOC") {
		t.Errorf("showing tab hover: %q", row)
	}
	// Handles plain rest, bold hover.
	if got := m2.tocHandleCell(5, 11, 40); got != "<" {
		t.Errorf("handle rest = %q", got)
	}
	m2.handleHover = true
	if got := m2.tocHandleCell(5, 11, 40); !strings.Contains(got, gramBoldOn+"<") {
		t.Errorf("handle hover = %q", got)
	}
}

func TestV2165AnnotationSegmentStates(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage", hypTagAnnotation),
	}, map[string]bool{})
	// Walk: bold inverse (+ stylesheet underline).
	if view := m.View(); !strings.Contains(view, gramWalkOn) {
		t.Error("segment walk not bold inverse")
	}
	// Remembered (tooltip control walked): underlined,
	// never inverse.
	m.ann.tipFocus = annCtlLayer
	m.ann.tipKey = annSegmentKey(m.links[m.selIdx])
	view := m.View()
	if strings.Contains(view, gramWalkOn+"\x1b[4mNarada") {
		t.Error("remembered segment inverse")
	}
	// Hover only: bold, never inverse.
	m2 := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage", hypTagAnnotation),
	}, map[string]bool{})
	idx := m2.selIdx
	m2.selIdx = -1
	m2.ann.hoverIdx = idx
	m2.ann.hoverIDs = m2.links[idx].annIDs
	m2.annSyncTip()
	if view := m2.View(); !strings.Contains(view, gramBoldOn) ||
		strings.Contains(view, gramWalkOn+"\x1b[4mNarada") {
		t.Error("segment hover not bold-only")
	}
	// Stylesheet underline off: shown rest has no
	// underline; remembered still underlined.
	m3 := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage", hypTagAnnotation),
	}, map[string]bool{})
	m3.linkUnderline = false
	m3.selIdx = -1
	m3.ann.hoverIdx = -1
	m3.ann.hoverIDs = nil
	if view := m3.View(); strings.Contains(view, "\x1b[4mNarada") {
		t.Error("segment underlined despite stylesheet")
	}
}

func TestV2165TooltipControlStates(t *testing.T) {
	// Paging tooltip: unavailable arrow dimmed/inert,
	// hover bold, focus bold inverse, no fall-through.
	brief := strings.Repeat("word ", 60)
	m := annTestPager(t, "# P\n\nNarada sings.\n", []hypAnnotation{
		mkAnn("a1", "Narada", brief, hypTagAnnotation),
	}, map[string]bool{})
	lay, ok := m.annTooltip()
	if !ok || lay.pages < 2 {
		t.Fatalf("tooltip pages = %d ok=%v", lay.pages, ok)
	}
	joined := strings.Join(lay.rows, "\n")
	if !strings.Contains(joined, gramDimOn+"◀") {
		t.Error("unavailable prev arrow not dimmed")
	}
	// Press on unavailable arrow: claimed inert.
	r := lay.controls[annCtlPrev]
	if _, claimed := m.annMousePress(r.x, r.y); !claimed || !m.ann.tipPress {
		t.Error("unavailable arrow press fell through")
	}
	// Hover unavailable: no hover recorded.
	m.annMouseHover(r.x, r.y)
	if m.ann.tipHoverCtl == annCtlPrev {
		t.Error("unavailable arrow hovered")
	}
	// Hover available next: bold; focus: bold inverse.
	r = lay.controls[annCtlNext]
	m.annMouseHover(r.x, r.y)
	if m.ann.tipHoverCtl != annCtlNext {
		t.Fatal("next arrow not hovered")
	}
	lay, _ = m.annTooltip()
	if !strings.Contains(strings.Join(lay.rows, "\n"), gramBoldOn+"▶") {
		t.Error("hovered arrow not bold")
	}
	m.ann.tipFocus = annCtlNext
	m.ann.tipKey = lay.segKey
	lay, _ = m.annTooltip()
	if !strings.Contains(strings.Join(lay.rows, "\n"), gramWalkOn+"▶") {
		t.Error("focused arrow not bold inverse")
	}
}

func TestV2165DocnoteTitleStates(t *testing.T) {
	m := seedAtomDocnote(t)
	m.notes.sidebar.open = true
	// Editor focused: title input bg, editor no bg.
	m.notes.sidebar.focused = true
	m.notes.infoSelected = false
	m.navFocus = navFocusBody
	row := m.notesPanelRow(0, 20, 50, nil)
	if !strings.Contains(row, m.inputBgOn()) || strings.Contains(row, gramWalkOn) {
		t.Errorf("editor-focused title: %q", row)
	}
	// Title walk: bold inverse.
	m.navFocus = navFocusDocnoteTitle
	m.notes.sidebar.focused = false
	row = m.notesPanelRow(0, 20, 50, nil)
	if !strings.Contains(row, gramWalkOn) {
		t.Errorf("title walk: %q", row)
	}
	// Remembered: underlined; hover bold+underline.
	m.navFocus = navFocusBody
	m.notes.titleRemembered = true
	row = m.notesPanelRow(0, 20, 50, nil)
	if !strings.Contains(row, gramUnderOn) {
		t.Errorf("title remembered: %q", row)
	}
	m.docnoteTitleHover = true
	row = m.notesPanelRow(0, 20, 50, nil)
	if !strings.Contains(row, gramHoverCur) {
		t.Errorf("title hover+remembered: %q", row)
	}
	// Status line carries no inverse focus indicator.
	m.docnoteTitleHover = false
	m.notes.sidebar.focused = true
	if row := m.notesPanelRow(18, 20, 50, nil); strings.Contains(row, revVideoOn) {
		t.Errorf("status line inverse: %q", row)
	}
}

func TestV2165SiteSearchStates(t *testing.T) {
	m := renderTocPager(t, "# Title\n\nText.\n", 200, 40)
	m.siteSearch = &siteSearchForm{
		Action: "https://example.com/search", Param: "q",
		Host: "example.com"}
	lines, _, _, _ := m.siteSearchPanelLines(80)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, m.inputBgOn()) ||
		strings.Contains(joined, revVideoOn) {
		t.Errorf("site-search box rest not input-bg: %q", joined)
	}
	// POST dialog: SEARCH report-style, still default.
	m.siteSearch.Post = true
	_ = m.openSiteSearch()
	box := strings.Join(m.siteSearchModal(), "\n")
	if !strings.Contains(box, gramReportOn) {
		t.Error("POST SEARCH not report-style")
	}
	// Enter reports and keeps dialog.
	m.siteSearchDlg.input.SetValue("query")
	cmd := m.siteSearchActivate(0)
	_ = cmd
	if m.siteSearchDlg == nil || m.siteSearchDlg.err == "" {
		t.Error("POST SEARCH did not report")
	}
}

func TestV2165ModalStaleHover(t *testing.T) {
	m := renderTocPager(t,
		"# Title\n\nSee [Alpha](a.md).\n", 200, 40)
	for i, l := range m.links {
		if l.dest == "a.md" {
			m.linkHoverPlus = i + 1
		}
	}
	m.tocHover = 0
	// Open a modal: background hover must not paint.
	m.errDlg = &errorDialog{message: "boom"}
	view := m.View()
	if strings.Contains(view, gramBoldOn+gramUnderOn+"Alpha") {
		t.Error("stale body hover painted behind modal")
	}
	// Dialog hover motion records the OK button.
	box := m.errorModal()
	ox, oy := dialogOrigin(box, m.common.width, m.common.height)
	_ = ox
	m.modalHoverAt(m.common.width/2, oy+len(box)-3)
	if m.dlgHoverPlus != 1 {
		t.Errorf("dialog button hover = %d, want OK", m.dlgHoverPlus)
	}
	if m.linkHoverPlus != 0 || m.tocHover != -1 {
		t.Error("background hover not cleared by modal motion")
	}
}

func TestV2165BreadcrumbStates(t *testing.T) {
	m := renderCrumbPager(t, crumbBody, 200, 24)
	m.viewport.SetYOffset(m.toc[2].line + 1)
	bar, spans := m.breadcrumbView()
	if len(spans) < 2 {
		t.Fatal("no breadcrumb spans")
	}
	// Remembered segment underlined when focus elsewhere.
	m.crumbSel = spans[1].idx
	m.navFocus = navFocusBody
	bar, _ = m.breadcrumbView()
	if !strings.Contains(bar, gramUnderOn) {
		t.Error("remembered crumb not underlined")
	}
	// Walk bold inverse.
	m.navFocus = navFocusBreadcrumbs
	bar, _ = m.breadcrumbView()
	if !strings.Contains(bar, gramWalkOn) {
		t.Error("crumb walk not bold inverse")
	}
	// Source view: no BACK/FORWARD row (ruling 8).
	m.sourceView = true
	if m.navButtonsRowHeight() != 0 ||
		strings.Contains(plainOf(strings.Split(m.View(), "\n")[0]), "BACK") {
		t.Error("source view shows BACK/FORWARD row")
	}
}

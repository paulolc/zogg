package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/reflow/ansi"
)

// v2.16.5 Robustness III items 2-4.

// Item 2: the docnote never pushes the main text under the
// navbar; excess panel width overlaps the text instead.

func geom2165(t *testing.T, width int) model {
	t.Helper()
	m := overlap2164(t, width)
	return m
}

func renderMargin2165(t *testing.T, m *model) int {
	t.Helper()
	b, err := glamourRender(m.pager, tocBody)
	if err != nil {
		t.Fatal(err)
	}
	return b.margin
}

// Screenshot geometry: wide terminal (200), navbar open in
// the 50-cell margin, wide manual docnote (90). The text
// column stays at margin 50; the panel's excess overlaps
// the text's right edge instead of shifting the column
// left under the navbar.
func TestV2165DocnoteDoesNotPushTextUnderNavbar(t *testing.T) {
	m := geom2165(t, 200)
	openNavbar2164(&m)
	if got := renderMargin2165(t, &m); got != 50 {
		t.Fatalf("margin before docnote = %d, want 50", got)
	}
	openDocnote2164(&m, 90)
	if got := m.pager.notesReservedWidth(); got != 68 {
		t.Errorf("reserved = %d, want 68 (room right of text)", got)
	}
	if !m.pager.notesOverlay() {
		t.Error("excess docnote width does not report overlap")
	}
	left, right := m.pager.mainTextSpan()
	if left != 50 || right != 132 {
		t.Errorf("text span = [%d,%d), want [50,132)", left, right)
	}
	if got := renderMargin2165(t, &m); got != 50 {
		t.Errorf("margin with docnote = %d, want 50 (unmoved)", got)
	}
	// Closing does not move the text back: it never moved.
	m.pager.notes.sidebar.open = false
	if got := renderMargin2165(t, &m); got != 50 {
		t.Errorf("margin after close = %d, want 50", got)
	}
}

// Navbar closed: the column may shift left into genuinely
// empty margin so the panel sits beside the text.
func TestV2165DocnoteShiftsTextIntoEmptyMargin(t *testing.T) {
	m := geom2165(t, 200)
	openDocnote2164(&m, 90)
	if m.pager.notesOverlay() {
		t.Error("docnote overlaps although empty margin fits it")
	}
	if got := renderMargin2165(t, &m); got != 28 {
		t.Errorf("margin = %d, want 28 (shifted into empty margin)", got)
	}
	_, right := m.pager.mainTextSpan()
	if right != 110 {
		t.Errorf("text right edge = %d, want 110 = panel left edge", right)
	}
}

// Default width minimum (half the text width) overlapping:
// width 120, room right of the centred column is 18, the
// panel opens 40 wide; the column shifts left into the
// empty margin (20 -> 0) keeping its width, and the
// remaining excess overlaps instead of reflowing narrower.
func TestV2165DocnoteMinimumOverlapsWithoutReflow(t *testing.T) {
	m := geom2165(t, 120)
	m.pager.notes.sidebar.open = true // default width rule
	if got := m.pager.notesPanelWidth(); got != 40 {
		t.Fatalf("panel width = %d, want 40 (W/2 minimum)", got)
	}
	left, right := m.pager.mainTextSpan()
	if left != 0 || right != 82 {
		t.Errorf("text span = [%d,%d), want [0,82) unreflowed", left, right)
	}
	if !m.pager.notesOverlay() {
		t.Error("minimum-width docnote does not report overlap")
	}
}

// Navbar opens second: same invariant.
func TestV2165NavbarSecondDoesNotPushText(t *testing.T) {
	m := geom2165(t, 200)
	openDocnote2164(&m, 90)
	if got := renderMargin2165(t, &m); got != 28 {
		t.Fatalf("margin docnote-only = %d, want 28", got)
	}
	openNavbar2164(&m)
	if got := renderMargin2165(t, &m); got != 50 {
		t.Errorf("margin navbar-second = %d, want 50 (clear of navbar)", got)
	}
	if got := m.pager.notesReservedWidth(); got != 68 {
		t.Errorf("reserved = %d, want 68", got)
	}
}

// Resize into the squeeze: the margin is never pushed
// below the centred margin by the docnote.
func TestV2165ResizeKeepsMarginFloor(t *testing.T) {
	m := geom2165(t, 200)
	openNavbar2164(&m)
	openDocnote2164(&m, 90)
	m.pager.common.width = 120
	m.pager.setSize(120, 40)
	left, _ := m.pager.mainTextSpan()
	if left != 20 {
		t.Errorf("text left after resize = %d, want centred margin 20", left)
	}
	if got := renderMargin2165(t, &m); got != 20 {
		t.Errorf("render margin after resize = %d, want 20", got)
	}
}

// v2.16.4 still holds under the new geometry: focusing
// MAIN closes the overlapping docnote, navbar beside stays.
func TestV2165MainFocusClosesOverlappingDocnote(t *testing.T) {
	m := geom2165(t, 200)
	openNavbar2164(&m)
	openDocnote2164(&m, 90)
	m.pager.focusBody()
	if m.pager.notes.sidebar.open {
		t.Error("overlapping docnote still open on MAIN")
	}
	if !m.pager.tocOpen() {
		t.Error("beside navbar closed on MAIN")
	}
}

// Item 4: fixed help window; About dialog from help.

func TestV2165HelpWindowFixedAcrossPages(t *testing.T) {
	for _, size := range [][2]int{{200, 40}, {120, 30}, {80, 24}, {60, 20}} {
		m := root2160(t)
		m.pager.common.width, m.pager.common.height = size[0], size[1]
		m.pager.setSize(size[0], size[1])
		m.pager.help = &helpState{ctx: helpBody}
		var wantH, wantW, wantX, wantY int
		for c := helpContext(0); c < helpContextCount; c++ {
			m.pager.help.ctx = c
			m.pager.help.scroll = 0
			box := m.pager.helpBox()
			w := ansi.PrintableRuneWidth(box[0])
			x, y := dialogOrigin(box, size[0], size[1])
			if c == 0 {
				wantH, wantW, wantX, wantY = len(box), w, x, y
				continue
			}
			if len(box) != wantH || w != wantW || x != wantX || y != wantY {
				t.Errorf("size %v page %s: rect %dx%d at (%d,%d), want %dx%d at (%d,%d)",
					size, c.title(), w, len(box), x, y, wantW, wantH, wantX, wantY)
			}
		}
	}
}

func TestV2165AboutFromHelp(t *testing.T) {
	m := root2160(t)
	m.pager.common.cfg.Version = "2.16.5"
	m.pager.common.width, m.pager.common.height = 120, 20
	m.pager.setSize(120, 20)
	m = send2160(m, key('?'))
	if m.pager.help == nil {
		t.Fatal("? did not open help")
	}
	// Scroll the BODY page, then i opens About over it.
	m.pager.help.scroll = 3
	m = send2160(m, key('i'))
	if m.owner().name() != "ABOUT" {
		t.Fatalf("owner = %s, want ABOUT", m.owner().name())
	}
	view := plainOf(m.pager.View())
	for _, want := range []string{"ABOUT", "zogg v2.16.5",
		"Terminal Markdown browser", "Named for ZOG",
		"github.com/paulolc/zogg", "OK"} {
		if !strings.Contains(view, want) {
			t.Errorf("About view missing %q", want)
		}
	}
	// Esc returns to the same help page at the same scroll.
	m = send2160(m, kEsc)
	if m.owner() != ownerHelp || m.pager.help.ctx != helpBody ||
		m.pager.help.scroll != 3 {
		t.Fatalf("Esc from About: owner %v ctx %v scroll %d",
			m.owner(), m.pager.help.ctx, m.pager.help.scroll)
	}
	// Enter on OK and i both close About back to help.
	m = send2160(m, key('i'))
	m = send2160(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.owner() != ownerHelp {
		t.Error("Enter did not close About to help")
	}
	m = send2160(m, key('i'))
	m = send2160(m, key('i'))
	if m.owner() != ownerHelp {
		t.Error("i did not toggle About closed to help")
	}
	// Help advertises i as about: status hint + OVERLAYS row.
	if hint := m.pager.statusHintText(ownerHelp); !strings.Contains(hint, "i about") {
		t.Errorf("help status hint = %q, want i about", hint)
	}
	found := false
	for _, r := range helpRows(helpOverlays) {
		if r.key == "i" && strings.Contains(r.desc, "about") {
			found = true
		}
	}
	if !found {
		t.Error("OVERLAYS help row does not name i as about")
	}
}

// Item 3 core: BACK/FORWARD always visible; disabled
// dimmed and inert; enabled rest plain, hover bold, walk
// bold inverse. (Consistency I superseded the remembered
// underline with grey backgrounds; see
// consistency1_test.go.)

func TestV2165NavButtonsAlwaysVisibleDisabled(t *testing.T) {
	m := root2160(t) // no history stops
	if m.pager.backAvailable() || m.pager.forwardAvailable() {
		t.Fatal("setup: history available")
	}
	text := m.pager.navButtonsText()
	plain := plainOf(text)
	if !strings.Contains(plain, "< BACK") ||
		!strings.Contains(plain, "FORWARD >") {
		t.Errorf("buttons not both visible: %q", plain)
	}
	if !strings.Contains(text, "\x1b[2m") {
		t.Errorf("disabled buttons not dimmed: %q", text)
	}
	if strings.Contains(text, "\x1b[1m") || strings.Contains(text, "\x1b[7m") {
		t.Errorf("disabled buttons bold/inverse: %q", text)
	}
	if got := m.pager.navButtonsWidth(); got != 23 {
		t.Errorf("buttons width = %d, want 23 always", got)
	}
	for _, g := range m.pager.focusGroups() {
		if g.kind == "backforward" {
			t.Error("Tab cycle includes disabled BACK/FORWARD")
		}
	}
	// Click on a disabled button is inert.
	if idx := m.pager.navButtonAtX(2); idx != -1 {
		t.Errorf("disabled BACK press index = %d, want -1", idx)
	}
	if idx := m.pager.navButtonAtX(14); idx != -1 {
		t.Errorf("disabled FORWARD press index = %d, want -1", idx)
	}
}

func TestV2165NavButtonStates(t *testing.T) {
	m := root2160(t)
	m.pager.hist = []histEntry{{path: "/tmp/a.md"}, {path: "/tmp/b.md"}}
	m.pager.histIdx = 1 // BACK enabled, FORWARD disabled
	m.pager.navFocus = navFocusBody
	rest := m.pager.navButtonText("< BACK", navFocusBack)
	if strings.Contains(rest, "\x1b[2m") || strings.Contains(rest, "\x1b[7m") {
		t.Errorf("enabled rest not plain: %q", rest)
	}
	// Hover bold, never inverse; disabled hover does nothing.
	m.pager.navButtonHover = navFocusBack
	hover := m.pager.navButtonText("< BACK", navFocusBack)
	if !strings.Contains(hover, "\x1b[1m") || strings.Contains(hover, "\x1b[7m") {
		t.Errorf("hover not bold-only: %q", hover)
	}
	m.pager.navButtonHover = navFocusForward
	dis := m.pager.navButtonText("FORWARD >", navFocusForward)
	if strings.Contains(dis, "\x1b[1m") || !strings.Contains(dis, "\x1b[2m") {
		t.Errorf("disabled hover not dimmed-only: %q", dis)
	}
	// Walk bold inverse wins over hover.
	m.pager.navFocus = navFocusBack
	m.pager.navButtonHover = navFocusBack
	walk := m.pager.navButtonText("< BACK", navFocusBack)
	if !strings.Contains(walk, "\x1b[1;7m") {
		t.Errorf("walk not bold inverse: %q", walk)
	}
	// No remembered underline when focus is elsewhere
	// (Consistency I): rest rendering again.
	m.pager.navFocus = navFocusBody
	m.pager.navButtonHover = navFocusBody
	rem := m.pager.navButtonText("< BACK", navFocusBack)
	if rem != rest {
		t.Errorf("button after leaving pair = %q, want rest %q",
			rem, rest)
	}
}

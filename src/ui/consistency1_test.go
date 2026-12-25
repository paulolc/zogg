package ui

import (
	"strings"
	"testing"
)

// Consistency I (Paulo, Dec 25, 2026): BACK/FORWARD keep
// no remembered position — no full-label remembered
// underline, Tab into the pair lands on BACK when
// available, otherwise FORWARD. Both buttons always
// carry a background across their full 11-cell width,
// reusing the field background pair: unavailable the
// darkest grey (muted), dimmed, no shortcut underline;
// actionable one level lighter (input), shortcut letter
// underlined; hover bold on the lighter background; walk
// bold inverse as before.

const (
	consBackUnder = "< \x1b[4mB\x1b[24mACK     "
	consFwdUnder  = "  \x1b[4mF\x1b[24mORWARD >"
	consBackPlain = "< BACK     "
	consFwdPlain  = "  FORWARD >"
)

func TestConsistency1NavButtonBackgrounds(t *testing.T) {
	m := root2160(t)
	// Both actionable.
	m.pager.hist = []histEntry{
		{path: "/tmp/a.md"}, {path: "/tmp/b.md"},
		{path: "/tmp/c.md"},
	}
	m.pager.histIdx = 1
	m.pager.navFocus = navFocusBody
	m.pager.navButtonHover = navFocusBody

	// Dark theme defaults: lighter #2e2e2e, darkest
	// #222222.
	if got := m.pager.inputBgOn(); got != "\x1b[48;2;46;46;46m" {
		t.Fatalf("input bg = %q, want #2e2e2e", got)
	}
	if got := m.pager.inputBgMutedOn(); got != "\x1b[48;2;34;34;34m" {
		t.Fatalf("muted bg = %q, want #222222", got)
	}

	// Actionable rest: lighter background across the
	// full width, shortcut letter underlined only.
	rest := m.pager.navButtonText("< BACK", navFocusBack)
	want := m.pager.inputBgOn() + consBackUnder + inputBgOff
	if rest != want {
		t.Errorf("actionable rest = %q, want %q", rest, want)
	}
	if strings.Contains(rest, "\x1b[4m< BACK") {
		t.Errorf("actionable rest fully underlined: %q", rest)
	}
	restFwd := m.pager.navButtonText("FORWARD >", navFocusForward)
	wantFwd := m.pager.inputBgOn() + consFwdUnder + inputBgOff
	if restFwd != wantFwd {
		t.Errorf("actionable FORWARD rest = %q, want %q",
			restFwd, wantFwd)
	}

	// Hover: bold on the lighter background, never
	// inverse.
	m.pager.navButtonHover = navFocusBack
	hover := m.pager.navButtonText("< BACK", navFocusBack)
	wantHover := m.pager.inputBgOn() + "\x1b[1m" +
		consBackUnder + "\x1b[22m" + inputBgOff
	if hover != wantHover {
		t.Errorf("hover = %q, want %q", hover, wantHover)
	}
	m.pager.navButtonHover = navFocusBody

	// Walk: bold inverse as before, shortcut letter
	// underlined inside it, no grey background sequence.
	m.pager.navFocus = navFocusBack
	walk := m.pager.navButtonText("< BACK", navFocusBack)
	wantWalk := "\x1b[1;7m" + consBackUnder + "\x1b[22;27m"
	if walk != wantWalk {
		t.Errorf("walk = %q, want %q", walk, wantWalk)
	}
	m.pager.navFocus = navFocusBody

	// Unavailable: darkest background, dimmed, no
	// shortcut underline. FORWARD at the newest stop,
	// BACK at the oldest.
	m.pager.histIdx = 2
	dis := m.pager.navButtonText("FORWARD >", navFocusForward)
	wantDis := m.pager.inputBgMutedOn() + "\x1b[2m" +
		consFwdPlain + "\x1b[22m" + inputBgOff
	if dis != wantDis {
		t.Errorf("unavailable FORWARD = %q, want %q", dis, wantDis)
	}
	if strings.Contains(dis, "\x1b[4m") {
		t.Errorf("unavailable button underlined: %q", dis)
	}
	m.pager.histIdx = 0
	disBack := m.pager.navButtonText("< BACK", navFocusBack)
	wantDisBack := m.pager.inputBgMutedOn() + "\x1b[2m" +
		consBackPlain + "\x1b[22m" + inputBgOff
	if disBack != wantDisBack {
		t.Errorf("unavailable BACK = %q, want %q",
			disBack, wantDisBack)
	}
	// Hover on an unavailable button changes nothing.
	m.pager.navButtonHover = navFocusBack
	if got := m.pager.navButtonText("< BACK", navFocusBack); got != disBack {
		t.Errorf("unavailable hover = %q, want %q", got, disBack)
	}
	m.pager.navButtonHover = navFocusBody
	m.pager.histIdx = 1

	// The pair: backgrounds end before the blank cell
	// between them, which stays unstyled.
	pair := m.pager.navButtonsText()
	if pair != rest+" "+restFwd {
		t.Errorf("pair = %q, want %q", pair, rest+" "+restFwd)
	}
	if got := len(plainOf(pair)); got != 23 {
		t.Errorf("pair plain width = %d, want 23", got)
	}

	// Light theme mirrors through the same helpers:
	// lighter #e8e8e8, darkest #f2f2f2.
	m.pager.common.styles = newStyles(false)
	if got := m.pager.inputBgOn(); got != "\x1b[48;2;232;232;232m" {
		t.Errorf("light input bg = %q, want #e8e8e8", got)
	}
	if got := m.pager.inputBgMutedOn(); got != "\x1b[48;2;242;242;242m" {
		t.Errorf("light muted bg = %q, want #f2f2f2", got)
	}
	lightRest := m.pager.navButtonText("< BACK", navFocusBack)
	if want := m.pager.inputBgOn() + consBackUnder +
		inputBgOff; lightRest != want {
		t.Errorf("light actionable rest = %q, want %q",
			lightRest, want)
	}
}

func TestConsistency1NoRememberedPosition(t *testing.T) {
	m := root2160(t)
	m.pager.hist = []histEntry{
		{path: "/tmp/a.md"}, {path: "/tmp/b.md"},
		{path: "/tmp/c.md"},
	}
	m.pager.histIdx = 1 // both actionable
	m.pager.navButtonHover = navFocusBody

	// FORWARD last held focus; leaving the pair leaves
	// no remembered underline on it.
	m.pager.navFocus = navFocusForward
	m.pager.recordGroupPosition()
	m.pager.navFocus = navFocusBody
	fwd := m.pager.navButtonText("FORWARD >", navFocusForward)
	want := m.pager.inputBgOn() + consFwdUnder + inputBgOff
	if fwd != want {
		t.Errorf("FORWARD after leaving = %q, want rest %q",
			fwd, want)
	}

	// Tab back into the pair lands on BACK, not on the
	// FORWARD that last held focus.
	m.pager.enterFocusGroup(focusGroup{kind: "backforward"})
	if m.pager.navFocus != navFocusBack {
		t.Errorf("Tab landing = %v, want BACK", m.pager.navFocus)
	}

	// Only FORWARD actionable: lands on FORWARD.
	m.pager.histIdx = 0
	m.pager.navFocus = navFocusBody
	m.pager.enterFocusGroup(focusGroup{kind: "backforward"})
	if m.pager.navFocus != navFocusForward {
		t.Errorf("Tab landing (no BACK) = %v, want FORWARD",
			m.pager.navFocus)
	}

	// Only BACK actionable: lands on BACK.
	m.pager.histIdx = 2
	m.pager.navFocus = navFocusBody
	m.pager.enterFocusGroup(focusGroup{kind: "backforward"})
	if m.pager.navFocus != navFocusBack {
		t.Errorf("Tab landing (no FORWARD) = %v, want BACK",
			m.pager.navFocus)
	}
}

// Consistency I (Paulo, Dec 25, 2026): a walk-selected
// dialog button paints bold inverse across its full
// interior, edge to edge inside the frame. Regression
// for Paulo's EXIT-dialog screenshot: STAY selected, the
// inverse stopped at the label and the right interior
// padding stayed unpainted.
func TestConsistency1DialogButtonWalkPaintsFullInterior(t *testing.T) {
	rows := dialogButtonRows(38,
		[2]dialogButton{{label: "EXIT"}, {label: "STAY"}}, 1)
	// Border rows: frame cells normal, no inverse.
	for _, r := range []string{rows[0], rows[2]} {
		if strings.Contains(r, gramWalkOn) {
			t.Errorf("button border row bold-inverse: %q", r)
		}
	}
	// Label row, exact: EXIT resting (shortcut letter
	// underlined), two-cell gap, then STAY with inverse
	// continuous from the left interior cell through the
	// right padding to the right frame cell.
	want := "│      " + gramUnderOn + "E" + gramUnderOff +
		"XIT      │  │" + gramWalkOn + "      " +
		gramUnderOn + "S" + gramUnderOff + "TAY      " +
		gramWalkOff + "│"
	if rows[1] != want {
		t.Errorf("EXIT/STAY label row =\n%q\nwant\n%q",
			rows[1], want)
	}

	// Report button on walk: bold inverse plus
	// strikethrough across the full interior, shortcut
	// letter underlined, frame normal.
	rep := dialogButtonRowsState(38,
		[]dialogButton{{label: "SEARCH", report: true},
			{label: "CANCEL"}},
		dialogButtonsState{walk: 0, def: -1, hover: -1})[1]
	wantRep := "│" + gramWalkOn + gramStrikeOn + "     " +
		gramUnderOn + "S" + gramUnderOff + "EARCH     " +
		gramStrikeOff + gramWalkOff + "│"
	if !strings.HasPrefix(rep, wantRep) {
		t.Errorf("report walk button =\n%q\nwant prefix\n%q",
			rep, wantRep)
	}

	// Narrow buttons (bw == 1) still render three rows
	// without panicking.
	narrow := dialogButtonRowsState(1,
		[]dialogButton{{label: "EXIT"}, {label: "STAY"}},
		dialogButtonsState{walk: 1, def: -1, hover: -1})
	for i, r := range narrow {
		if plainOf(r) == "" && i != 1 {
			t.Errorf("narrow button row %d empty: %q", i, r)
		}
	}
}

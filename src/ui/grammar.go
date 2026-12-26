package ui

import runewidth "github.com/mattn/go-runewidth"

// Shared element-state grammar (v2.16.5, Robustness III
// item 3; Paulo's rulings Dec 25, 2026). Every walkable /
// clickable element renders in exactly one of these
// states, with precedence disabled > walk > hover+current:
//
//	disabled            dimmed/faint, never bold/inverse,
//	                    no hover, not walkable/clickable;
//	                    a shortcut letter loses its underline
//	resting enabled     plain, normal brightness (links
//	                    keep their stylesheet rest look; a
//	                    single underlined letter is a
//	                    shortcut, ruling 1)
//	mouse-over          bold, never inverse; moves neither
//	                    focus nor selection
//	walk/keyboard focus BOLD inverse, exactly one element
//	selected/current    underlined, never inverse (a fully
//	(not focused)       underlined label; glyphs ●/[✓]/▶▼
//	                    are state marks and take no added
//	                    underline for chosen/enabled/
//	                    expanded, ruling 3)
//	hover + current     bold + underline
//
// Directory rows in FILES (Consistency I, Paulo
// Dec 25, 2026) rest faint as a kind mark, files plain;
// faint there is not disabled — hover bolds, walk is
// bold inverse and remembered underlined, exactly as
// the grammar above, and only the resting state dims.
//
// Enabled-with-report elements (ruling 6: broken
// references, unsupported/broken EXPLORE rows, disabled-
// layer rows/snippets, shell external links, the POST
// site-search button) stay walkable/clickable and report
// on Enter/click; they carry strikethrough+faint as their
// identity mark under the same state grammar.
//
// Content marks are not element states and keep plain
// inverse: text/field selection blocks, the field cursor
// cell, and the followed-passage highlight.
//
// BACK/FORWARD (Consistency I, Paulo Dec 25, 2026) keep
// no remembered position and no current/remembered
// underline; both always carry a background — unavailable
// the darkest grey (field muted background), dimmed, no
// shortcut underline; actionable one level lighter
// (field input background), shortcut letter underlined,
// hover bold on it; walk bold inverse as everywhere.
//
// Fields (ruling 2) are the one differentiated surface: a
// resting field shows the input background against the
// panel/body background; focused, the same background, a
// bold label and an inverse cursor cell, never whole-
// field inverse. The docnote editor is the exception: no
// differentiated background across the editor; focus
// shows as a differentiated background on its title only.

const (
	gramDimOn     = "\x1b[2m"
	gramBoldOn    = "\x1b[1m"
	gramUnderOn   = "\x1b[4m"
	gramStrikeOn  = "\x1b[9m"
	gramWalkOn    = "\x1b[1;7m" // bold inverse
	gramHoverCur  = "\x1b[1;4m" // bold + underline
	gramReportOn  = "\x1b[2;9m" // faint + strikethrough
	gramOff       = "\x1b[0m"
	gramDimOff    = "\x1b[22m"
	gramBoldOff   = "\x1b[22m"
	gramUnderOff  = "\x1b[24m"
	gramStrikeOff = "\x1b[29m"
	gramWalkOff   = "\x1b[22;27m"
)

// gramState is one element's state for gramStyle.
type gramState struct {
	disabled bool // truly inert (ruling 6 info/disabled)
	report   bool // enabled-with-report (ruling 6)
	walk     bool // keyboard focus stands here
	hover    bool // mouse over
	current  bool // selected/current/remembered, not focused
	faint    bool // resting kind mark (FILES directories)
}

// gramStyle returns the SGR on/off pair for a state.
// shortcut, when >= 0, is the byte index of the shortcut
// letter inside the label the caller underlines at rest
// and on hover (ruling 1); it is dropped when disabled,
// and superseded by the full underline of current and by
// walk. Callers with a shortcut use gramLabel instead.
func gramStyle(s gramState) (on, off string) {
	switch {
	case s.disabled:
		return gramDimOn, gramDimOff
	case s.walk && s.report:
		return gramWalkOn + gramStrikeOn, gramStrikeOff + gramWalkOff
	case s.walk:
		return gramWalkOn, gramWalkOff
	case s.hover && s.current && s.report:
		return gramReportOn + gramHoverCur, "\x1b[24;22;29m"
	case s.hover && s.current:
		return gramHoverCur, "\x1b[24;22m"
	case s.hover && s.report:
		return gramReportOn + gramBoldOn, "\x1b[22;29m"
	case s.hover:
		return gramBoldOn, gramBoldOff
	case s.current && s.report:
		return gramReportOn + gramUnderOn, "\x1b[24;22;29m"
	case s.current:
		return gramUnderOn, gramUnderOff
	case s.report:
		return gramReportOn, "\x1b[22;29m"
	case s.faint:
		return gramDimOn, gramDimOff
	}
	return "", ""
}

// gramWrap wraps text in its state's style.
func gramWrap(text string, s gramState) string {
	on, off := gramStyle(s)
	if on == "" {
		return text
	}
	return on + text + off
}

// gramLabel renders a label whose shortcut letter at byte
// index shortcut is underlined at rest and on hover
// (ruling 1: single underlined letter = shortcut, fully
// underlined label = selected/current, disabled drops the
// shortcut underline). shortcut < 0 means no shortcut.
func gramLabel(label string, shortcut int, s gramState) string {
	if shortcut < 0 || shortcut >= len(label) ||
		s.disabled || s.current {
		return gramWrap(label, s)
	}
	if s.walk {
		under := label[:shortcut] + gramUnderOn +
			label[shortcut:shortcut+1] + gramUnderOff +
			label[shortcut+1:]
		if s.report {
			return gramWalkOn + gramStrikeOn + under +
				gramStrikeOff + gramWalkOff
		}
		return gramWalkOn + under + gramWalkOff
	}
	under := label[:shortcut] + gramUnderOn +
		label[shortcut:shortcut+1] + gramUnderOff +
		label[shortcut+1:]
	if s.hover {
		if s.report {
			return gramReportOn + gramBoldOn + under +
				"\x1b[22;29m"
		}
		return gramBoldOn + under + gramBoldOff
	}
	if s.report {
		return gramReportOn + under + "\x1b[22;29m"
	}
	return under
}

// clearBackgroundHover drops every hover behind a modal
// or overlay, so no stale hover paints under it
// (v2.16.5 audit).
func (m *pagerModel) clearBackgroundHover() {
	m.navButtonHover = navFocusBody
	m.crumbHover = -1
	m.tocHover = -1
	m.linkHoverPlus = 0
	m.tabHoverPlus = 0
	m.handleHover = false
	m.notesStripHover = false
	m.docnoteTitleHover = false
	m.atomHoverPlus = 0
	m.ann.hoverIdx = -1
	m.ann.tipHoverCtl = annCtlNone
	m.ann.tipListHoverPlus = 0
	m.hoverNote = -1
}

// clearDialogHover drops dialog button/option hover; a
// dialog opening or closing under a still mouse shows no
// hover until the mouse moves.
func (m *pagerModel) clearDialogHover() {
	m.dlgHoverPlus = 0
	m.dlgOptHover = ""
}

// dlgButtonHover is the dialog button under the mouse, -1
// for none.
func (m pagerModel) dlgButtonHover() int {
	return m.dlgHoverPlus - 1
}

// inputBgOn is the theme's differentiated input
// background (ruling 2).
func (m pagerModel) inputBgOn() string {
	if m.common == nil {
		return newStyles(true).inputBgOn()
	}
	return m.common.styles.inputBgOn()
}

func (m pagerModel) inputBgMutedOn() string {
	if m.common == nil {
		return newStyles(true).inputBgMutedOn()
	}
	return m.common.styles.inputBgMutedOn()
}

// fieldOpts builds a field's rendering state in the
// pager's theme.
func (m pagerModel) fieldOpts(focused bool) fieldViewOpts {
	return fieldViewOpts{
		focused: focused,
		bg:      m.inputBgOn(), mutedBg: m.inputBgMutedOn(),
	}
}

// promptField renders a status-line prompt field in the
// field grammar: bold label handled by the caller, input
// background, inverse cursor/selection blocks.
func (m pagerModel) promptField(fe *fieldEdit, value string, cursor int) string {
	w := 0
	for _, r := range value {
		w += max(runewidth.RuneWidth(r), 1)
	}
	return fe.viewOpts(value, cursor, w+1, m.fieldOpts(true))
}

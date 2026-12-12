package ui

import (
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

// Modal dialogs (v2.3.3, Paulo Dec 12, 2026: "the save and
// quit dialogs should be proper modal dialogs in the middle
// of the screen"). Save As (B16) was a bottom input line and
// the shell logoff confirmation (B17) a status-bar prompt;
// both are now a bordered box centred over the page, the
// background visible around it. Search (B15) stays a bottom
// bar — Paulo named save and quit only.
//
// The box is composited into the frame string at View time,
// splicing rows into the painted lines the way the TOC panel
// does (design B1), so both paint paths — bubbletea's
// renderer and the text-sizing raw painter, which paints the
// same View content — show it identically. Every box row
// carries its own opaque ground, re-asserted after any
// embedded reset, so text beneath never bleeds through.

// modalRow is one content row of a modal box: styled text
// whose printable width the caller has already fitted to the
// box's inner width. A blank row is the empty string.
type modalRow string

// modalButton is one dialog button (v2.4.1, Paulo: proper
// <ACTION> <CANCEL> buttons — bubbletea/bubbles provide no
// dialog widget, so the row is built here and shared by
// every modal). The selected button is inverse and bright,
// the rest dimmed.
type modalButton struct {
	label    string
	selected bool
}

// buttonText is a button as drawn: < LABEL >.
func (b modalButton) text() string { return "< " + b.label + " >" }

func (b modalButton) width() int { return runewidth.StringWidth(b.text()) }

// modalButtonsWidth is the row width the buttons need,
// two cells between neighbours.
func modalButtonsWidth(buttons []modalButton) int {
	w := 0
	for i, b := range buttons {
		if i > 0 {
			w += 2
		}
		w += b.width()
	}
	return w
}

// modalButtonsRow renders the centred button row within
// inner cells and returns it with each button's span
// [start, end) relative to the inner content's left edge,
// for mouse hit-testing.
func modalButtonsRow(styles Styles, inner int, buttons []modalButton) (string, [][2]int) {
	total := modalButtonsWidth(buttons)
	start := max(0, (inner-total)/2)
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", start))
	spans := make([][2]int, len(buttons))
	col := start
	for i, btn := range buttons {
		if i > 0 {
			b.WriteString(styles.modalOn + "  ")
			col += 2
		}
		style := styles.modalButtonOn
		if btn.selected {
			style = styles.modalButtonSelOn
		}
		b.WriteString(style + btn.text() + styles.modalOn)
		spans[i] = [2]int{col, col + btn.width()}
		col += btn.width()
	}
	return b.String(), spans
}

// modalButtonAt hit-tests a mouse position against the
// button row of a box overlaid centred on a width×height
// screen, returning the button index or -1. inner is the
// box's content width, as passed to modalBoxButtons.
func modalButtonAt(width, height int, box []string, inner int, buttons []modalButton, x, y int) int {
	if len(box) == 0 || len(buttons) == 0 {
		return -1
	}
	ox, oy := modalOrigin(width, height, box)
	// The button row sits four rows from the box's foot:
	// buttons, blank, hint, bottom border.
	if y != oy+len(box)-4 {
		return -1
	}
	_, spans := modalButtonsRow(Styles{}, inner, buttons)
	for i, s := range spans {
		if x >= ox+2+s[0] && x < ox+2+s[1] {
			return i
		}
	}
	return -1
}

// modalOrigin is where overlayModal places box's top-left
// corner on a width×height screen.
func modalOrigin(width, height int, box []string) (int, int) {
	boxW := ansi.PrintableRuneWidth(box[0])
	x := max(0, (width-boxW)/2)
	y := max(0, (height-len(box))/2)
	if y+len(box) > height {
		y = max(0, height-len(box))
	}
	return x, y
}

// modalBox renders a bordered box around rows: a title row,
// a blank row, the body rows, a blank row and a keys-hint
// row, with one cell of padding inside each border. inner is
// the content width; every returned line is exactly inner+4
// cells wide. Title and hint are truncated to fit.
func modalBox(styles Styles, inner int, title string, body []modalRow, hint string) []string {
	return modalBoxButtons(styles, inner, title, body, nil, hint)
}

// modalBoxButtons is modalBox with a button row (v2.4.1)
// between the body and the hint: body, blank, buttons,
// blank, hint. With no body the first blank remains, so the
// button row is always four rows from the foot.
func modalBoxButtons(styles Styles, inner int, title string, body []modalRow, buttons []modalButton, hint string) []string {
	if inner < 1 {
		inner = 1
	}
	row := func(content string) string {
		if ansi.PrintableRuneWidth(content) > inner {
			// Safety net: no row may widen the box.
			content = truncate.StringWithTail(content,
				uint(inner), ellipsis) //nolint:gosec
		}
		pad := inner - ansi.PrintableRuneWidth(content)
		if pad < 0 {
			pad = 0
		}
		return "\x1b[0m" + styles.modalOn + "│ " + content +
			styles.modalOn + strings.Repeat(" ", pad) + " │\x1b[0m"
	}
	blank := row("")
	lines := []string{
		"\x1b[0m" + styles.modalOn + "┌" + strings.Repeat("─", inner+2) + "┐\x1b[0m",
		row(styles.modalTitleOn + fitModalText(title, inner) + "\x1b[22m"),
		blank,
	}
	for _, r := range body {
		lines = append(lines, row(string(r)))
	}
	if len(body) > 0 {
		lines = append(lines, blank)
	}
	if len(buttons) > 0 {
		btnRow, _ := modalButtonsRow(styles, inner, buttons)
		lines = append(lines, row(btnRow), blank)
	}
	lines = append(lines,
		row(styles.modalHintOn+fitModalText(hint, inner)+styles.modalOn),
		"\x1b[0m"+styles.modalOn+"└"+strings.Repeat("─", inner+2)+"┘\x1b[0m",
	)
	return lines
}

// fitModalText truncates s to inner cells with an ellipsis
// tail, leaving an exactly-fitting string whole —
// truncate.StringWithTail alone would cut it to make room
// for the tail.
func fitModalText(s string, inner int) string {
	if runewidth.StringWidth(s) <= inner {
		return s
	}
	return truncate.StringWithTail(s, uint(max(inner, 0)), ellipsis) //nolint:gosec
}

// modalInnerWidth picks a dialog's content width: wide enough
// for the widest of title, hint and the caller's desired body
// width, capped so the box keeps a margin from the screen
// edges, and clamped to the screen on narrow terminals.
func modalInnerWidth(screenWidth, desired int, title, hint string) int {
	inner := max(desired,
		runewidth.StringWidth(title),
		runewidth.StringWidth(hint))
	// The box is inner+4 wide; keep at least one cell of
	// background showing on each side where the screen
	// allows, and never exceed the screen. On a very narrow
	// screen the margin goes first.
	cap := screenWidth - 4
	if screenWidth >= 30 {
		cap = screenWidth - 6
	}
	return max(min(inner, cap), 1)
}

// overlayModal composites box, centred horizontally and
// vertically, over a painted frame of the given size. Lines
// shorter than the box's left edge are padded out to it; the
// style in effect before the box on each row is replayed
// after it, so the background to the right keeps its
// colours. A frame taller than the screen (the help view)
// centres the box within the screen height.
func overlayModal(content string, width, height int, box []string) string {
	if width <= 0 || height <= 0 || len(box) == 0 {
		return content
	}
	boxW := ansi.PrintableRuneWidth(box[0])
	x, y := modalOrigin(width, height, box)
	lines := strings.Split(content, "\n")
	for len(lines) < y+len(box) {
		lines = append(lines, "")
	}
	for i, boxRow := range box {
		lines[y+i] = spliceCells(lines[y+i], x, x+boxW, boxRow)
	}
	return strings.Join(lines, "\n")
}

// spliceCells replaces the visible cells [start, end) of a
// styled line with text, padding a short line out to start
// first. Unlike replaceCells it replays the escapes in
// effect before the splice after the inserted text, so what
// follows the box keeps the styling it had.
func spliceCells(line string, start, end int, text string) string {
	pm := buildPlainMap(line)
	if w := runewidth.StringWidth(pm.plain); w < start {
		line += strings.Repeat(" ", start-w)
		pm = buildPlainMap(line)
	}
	loByte := cellOffset(pm.plain, start)
	hiByte := cellOffset(pm.plain, end)
	if hiByte < loByte {
		return line
	}
	lo := pm.rawOfPlain[loByte]
	hi := lo
	if hiByte > loByte {
		hi = pm.rawOfPlain[hiByte-1] + 1
	}
	return line[:lo] + text + escapesBefore(line, lo) + line[hi:]
}

// quitDialogState is the quit confirmation (v2.4.1): a
// centred modal with < QUIT > < STAY > buttons, STAY
// selected by default so Enter is the safe answer.
// Left/Right and Tab/Shift+Tab move the selection, Enter
// activates it, a click activates the button clicked, and
// y/n remain as shortcuts; Esc stays. It appears on every
// quit path — q, Ctrl+C, Esc from the file listing — in
// both modes; in shell mode quitting is logging off
// (design B17), which the title says.
type quitDialogState struct {
	selected int // 0 = QUIT, 1 = STAY
}

func newQuitDialog() *quitDialogState {
	return &quitDialogState{selected: 1}
}

func (q *quitDialogState) buttons() []modalButton {
	return []modalButton{
		{label: "QUIT", selected: q.selected == 0},
		{label: "STAY", selected: q.selected == 1},
	}
}

func quitTitle(shellMode bool) string {
	if shellMode {
		return "Quit (Log Off)?"
	}
	return "Quit?"
}

// quitModal renders the dialog and returns the box with its
// inner width, for button hit-testing.
func quitModal(styles Styles, width int, shellMode bool, q *quitDialogState) ([]string, int) {
	title := quitTitle(shellMode)
	const hint = "←/→: choose · enter: confirm · esc: stay"
	buttons := q.buttons()
	inner := modalInnerWidth(width, modalButtonsWidth(buttons), title, hint)
	return modalBoxButtons(styles, inner, title, nil, buttons, hint), inner
}

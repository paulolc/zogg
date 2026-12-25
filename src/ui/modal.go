package ui

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

// Modal dialogs (v2.3.3 centred modals; redesigned v2.4.5,
// Paulo Dec 13, 2026, with reference image — see
// docs/dialog-wireframes.md "Chosen design"): a framed box
// with rounded borders, centred horizontally and vertically,
// opaque, in the terminal's default colours; the title
// centred in CAPS in the top border; the body left-aligned;
// two buttons centred as equal-width rounded boxes splitting
// the dialog width, the default/focused button in reverse
// video, shortcut letters underlined in the labels; no help
// text in any dialog; Esc closes. The exit confirmation is
// EXIT/STAY in both modes — no quit/logoff distinction
// (v2.4.5, superseding the shell-only logoff confirmation
// of B17) — with RESTART added in shell mode (v2.9.3).
// Search (B15) stays a bottom bar.
//
// The box is composited into the frame string at View time,
// splicing rows into the painted lines the way the TOC panel
// does (design B1), so both paint paths — bubbletea's
// renderer and the text-sizing raw painter, which paints the
// same View content — show it identically. Every box row
// starts from a reset and is padded with plain spaces, so it
// is opaque in the terminal's default colours and text
// beneath never bleeds through.

// modalRow is one content row of a modal box: styled text
// whose printable width the caller has already fitted to the
// box's inner width. A blank row is the empty string.
type modalRow string

// dialogButton is one button of a dialog: an all-caps label
// whose first letter is the shortcut, underlined in the
// rendering. report marks an enabled-with-report button
// (v2.16.5 ruling 6, the POST site-search SEARCH):
// strikethrough+faint, still walkable/clickable, Enter
// reports why it cannot act.
type dialogButton struct {
	label  string
	report bool
}

// dialogButtonsState is the buttons' element states
// (v2.16.5): walk is the button keyboard focus stands on
// (bold inverse, -1 when a field or option holds focus),
// def is the Enter default while focus is elsewhere
// (fully underlined label, never inverse), hover the
// button under the mouse (bold; bold+underline on the
// default). -1 is none.
type dialogButtonsState struct {
	walk, def, hover int
}

// shortcut is the button's shortcut letter, lower-cased for
// key comparison.
func (b dialogButton) shortcut() string {
	if b.label == "" {
		return ""
	}
	return strings.ToLower(b.label[:1])
}

// inputPillRows renders a dialog text input in its pill
// frame (Open dialog v2.6.0; site search joins it v2.9.4):
// rounded border at the dialog's inner width, the input
// scrolling horizontally inside a fixed width, and the
// input text area in reverse video (v2.9.4) — the whole
// area, padding included, so the field reads as a field.
func inputPillRows(input *textinput.Model, inner int) []modalRow {
	return inputPillRowsFE(input, nil, inner, true)
}

// inputPillRowsFE is inputPillRows through the shared
// field editor (v2.16.0): selection, cursor and ghost
// render from fieldEdit, and a focused pill (reverse
// area) is visibly distinct from an unfocused one (plain
// area), so exactly one field reads as owning the
// keyboard (R13).
func inputPillRowsFE(input *textinput.Model, fe *fieldEdit, inner int, focused bool) []modalRow {
	st := newStyles(true)
	return inputPillRowsOpts(input, fe, inner, fieldViewOpts{
		focused: focused, bg: st.inputBgOn(),
		mutedBg: st.inputBgMutedOn(),
	})
}

// inputPillRowsOpts is inputPillRowsFE with the field's
// full rendering state (v2.16.5 ruling 2).
func inputPillRowsOpts(input *textinput.Model, fe *fieldEdit, inner int, o fieldViewOpts) []modalRow {
	top := "╭" + strings.Repeat("─", max(inner-2, 0)) + "╮"
	bot := "╰" + strings.Repeat("─", max(inner-2, 0)) + "╯"
	if inner < 2 {
		top, bot = "╭", "╰"
	}
	area := max(inner-4, 1)
	if fe == nil {
		fe = &fieldEdit{}
	}
	view := fe.viewInputOpts(input, area, o)
	return []modalRow{
		modalRow(top),
		modalRow("│ " + view + " │"),
		modalRow(bot),
	}
}

// modalBox renders a dialog: a rounded frame with the title
// centred in CAPS in the top border, a blank row, the body
// rows left-aligned, a blank row, and the two buttons as
// equal-width rounded boxes splitting the inner width (a
// two-cell gap between them). inner is the content width
// between the one-cell paddings inside the borders; every
// returned line is exactly inner+4 cells wide. focused is
// the index of the default/focused button, rendered in
// reverse video.
func modalBox(inner int, title string, body []modalRow, buttons [2]dialogButton, focused int) []string {
	return modalBoxButtons(inner, title, body, buttons[:], focused)
}

// modalBoxState is modalBox with the buttons' full
// element states (v2.16.5): a field-focused dialog passes
// walk=-1, def=the Enter default, hover from the mouse.
func modalBoxState(inner int, title string, body []modalRow, buttons []dialogButton, st dialogButtonsState) []string {
	return modalBoxButtonsState(inner, title, body, buttons, st)
}

// modalBoxButtons is modalBox with any number of buttons
// (B27's single CLOSE); two buttons split the width as
// before, one spans it.
func modalBoxButtons(inner int, title string, body []modalRow, buttons []dialogButton, focused int) []string {
	return modalBoxButtonsState(inner, title, body, buttons,
		dialogButtonsState{walk: focused, def: -1, hover: -1})
}

func modalBoxButtonsState(inner int, title string, body []modalRow, buttons []dialogButton, bst dialogButtonsState) []string {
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
		return "\x1b[0m│ " + content + "\x1b[0m" +
			strings.Repeat(" ", pad) + " │\x1b[0m"
	}
	lines := []string{"\x1b[0m" + dialogTopBorder(inner, title) + "\x1b[0m",
		row("")}
	for _, r := range body {
		lines = append(lines, row(string(r)))
	}
	if len(body) > 0 {
		lines = append(lines, row(""))
	}
	for _, btnRow := range dialogButtonRowsState(inner, buttons, bst) {
		lines = append(lines, row(btnRow))
	}
	lines = append(lines,
		"\x1b[0m╰"+strings.Repeat("─", inner+2)+"╯\x1b[0m")
	return lines
}

// dialogTopBorder is the top border row: rounded corners and
// the title centred in CAPS, a space either side of it. A
// title too wide for the box is truncated.
func dialogTopBorder(inner int, title string) string {
	width := inner + 4
	title = strings.ToUpper(title)
	// The title with its flanking spaces must leave at least
	// one dash each side where the box allows.
	if maxTitle := width - 6; runewidth.StringWidth(title) > maxTitle {
		title = fitModalText(title, max(maxTitle, 0))
	}
	label := " " + title + " "
	dashes := width - 2 - runewidth.StringWidth(label)
	left := dashes / 2
	return "╭" + strings.Repeat("─", left) + label +
		strings.Repeat("─", dashes-left) + "╮"
}

// dialogButtonWidth is the outer width of each of the two
// equal buttons splitting inner with a two-cell gap.
func dialogButtonWidth(inner int) int {
	return dialogButtonsWidth(inner, 2)
}

// dialogButtonsWidth is the outer width of each of n equal
// buttons splitting inner with two-cell gaps.
func dialogButtonsWidth(inner, n int) int {
	if n < 1 {
		n = 1
	}
	return max((inner-2*(n-1))/n, 1)
}

// dialogButtonRows renders the three button rows (top border,
// label, bottom border) at the inner width. The focused
// button is reverse video over its interior only, never its
// frame (v2.4.6); each label is centred with its shortcut
// letter underlined. A label too wide for a narrow button
// is truncated.
func dialogButtonRows(inner int, buttons [2]dialogButton, focused int) [3]string {
	return dialogButtonRowsN(inner, buttons[:], focused)
}

func dialogButtonRowsN(inner int, buttons []dialogButton, focused int) [3]string {
	return dialogButtonRowsState(inner, buttons,
		dialogButtonsState{walk: focused, def: -1, hover: -1})
}

// dialogButtonRowsState renders the three button rows in
// the element grammar (v2.16.5): walk bold inverse over
// the full interior edge to edge, Enter default fully
// underlined, hover bold, resting plain, each with its
// shortcut letter underlined except where the full
// underline or walk supersedes it; a report button
// carries
// strikethrough+faint under the same states. The frame
// cells stay normal in every state.
func dialogButtonRowsState(inner int, buttons []dialogButton, bst dialogButtonsState) [3]string {
	bw := dialogButtonsWidth(inner, len(buttons))
	render := func(i int, part int) string {
		label := buttons[i].label
		var cell string
		switch part {
		case 0:
			cell = "╭" + strings.Repeat("─", max(bw-2, 0)) + "╮"
			if bw == 1 {
				cell = "╭"
			}
		case 2:
			cell = "╰" + strings.Repeat("─", max(bw-2, 0)) + "╯"
			if bw == 1 {
				cell = "╰"
			}
		default:
			text := fitModalText(label, max(bw-2, 0))
			pad := max(bw-2-runewidth.StringWidth(text), 0)
			left := pad / 2
			st := gramState{
				report:  buttons[i].report,
				walk:    i == bst.walk,
				hover:   i == bst.hover,
				current: i == bst.def && i != bst.walk,
			}
			styled := gramLabel(text, 0, st)
			if bw == 1 {
				cell = styled
			} else if st.walk {
				// Bold inverse across the full
				// interior, edge to edge inside the
				// frame (Consistency I, Paulo
				// Dec 25, 2026): build it here
				// rather than wrapping gramLabel,
				// whose walk-off at the label's end
				// left the right padding unpainted.
				// The shortcut letter stays
				// underlined inside the inverse; a
				// report button keeps its
				// strikethrough under it.
				under := text
				if text != "" {
					under = gramUnderOn + text[:1] +
						gramUnderOff + text[1:]
				}
				on, off := gramStyle(st)
				interior := on +
					strings.Repeat(" ", left) + under +
					strings.Repeat(" ", pad-left) + off
				cell = "│" + interior + "│"
			} else {
				interior := strings.Repeat(" ", left) + styled +
					strings.Repeat(" ", pad-left)
				cell = "│" + interior + "│"
			}
		}
		return cell
	}
	var rows [3]string
	for part := range rows {
		cells := make([]string, len(buttons))
		for i := range buttons {
			cells[i] = render(i, part)
		}
		rows[part] = strings.Join(cells, "  ")
	}
	return rows
}

// dialogButtonAt reports which button of a dialog box
// composited over a width×height frame the screen cell (x, y)
// falls on, or -1. The geometry mirrors overlayModal's
// centring and modalBox's layout: the buttons are the three
// rows above the bottom border, starting two cells inside
// the frame's left edge.
func dialogButtonAt(box []string, width, height, x, y int) int {
	return dialogButtonAtN(box, width, height, x, y, 2)
}

// dialogButtonAtN is dialogButtonAt for a box with n buttons.
func dialogButtonAtN(box []string, width, height, x, y, n int) int {
	if len(box) == 0 || width <= 0 || height <= 0 {
		return -1
	}
	box = capModalBox(box, height)
	boxW := ansi.PrintableRuneWidth(box[0])
	boxX, boxY := dialogOrigin(box, width, height)
	row := y - boxY
	if row < len(box)-4 || row > len(box)-2 {
		return -1
	}
	inner := boxW - 4
	bw := dialogButtonsWidth(inner, n)
	col := x - boxX - 2
	for i := 0; i < n; i++ {
		if col >= i*(bw+2) && col < i*(bw+2)+bw {
			return i
		}
	}
	return -1
}

// dialogOrigin is where overlayModal places box over a
// width×height frame.
func dialogOrigin(box []string, width, height int) (x, y int) {
	box = capModalBox(box, height)
	boxW := ansi.PrintableRuneWidth(box[0])
	x = max(0, (width-boxW)/2)
	y = max(0, (height-len(box))/2)
	if y+len(box) > height {
		y = max(0, height-len(box))
	}
	return x, y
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
// for the caller's desired body width and the title, capped
// so the box keeps a margin from the screen edges, and
// clamped to the screen on narrow terminals.
func modalInnerWidth(screenWidth, desired int, title string) int {
	inner := max(desired, runewidth.StringWidth(title)+4)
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
// capModalBox caps a dialog box to the terminal height
// (R27): title bar and buttons pinned, body windowed with
// an ellipsis row where rows are hidden.
func capModalBox(box []string, height int) []string {
	if height <= 0 || len(box) <= height {
		return box
	}
	if height < 7 {
		return box[:height]
	}
	// top border + blank, body window, ellipsis, blank,
	// 3 button rows, bottom border = height.
	bodyRows := height - 8
	out := []string{box[0], box[1]}
	out = append(out, box[2:2+bodyRows]...)
	inner := ansi.PrintableRuneWidth(box[0]) - 4
	ellipsisRow := "\x1b[0m│ " + "…" +
		strings.Repeat(" ", max(inner-1, 0)) + " │\x1b[0m"
	out = append(out, ellipsisRow, box[len(box)-5])
	out = append(out, box[len(box)-4:]...)
	return out
}

func overlayModal(content string, width, height int, box []string) string {
	if width <= 0 || height <= 0 || len(box) == 0 {
		return content
	}
	box = capModalBox(box, height)
	boxW := ansi.PrintableRuneWidth(box[0])
	x, y := dialogOrigin(box, width, height)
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
// effect at the end of the splice after the inserted text,
// so what follows the box keeps the styling it had. The
// Underline is reset before the inserted text (v2.9.1):
// underlined text touching the box otherwise drew its
// underline across the dialog. The state at the splice
// start is wrong (v2.7.3): a link
// underline opened before the box and closed inside it
// replayed after the box, painting dotted lines across the
// rest of the row.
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
	return line[:lo] + "\x1b[24m" + text + escapesBefore(line, hi) + line[hi:]
}

// The exit dialog's buttons (v2.4.5): EXIT leaves, STAY is
// the default. Shell mode gains RESTART between them
// (v2.9.3): leave with ExitRestart so the wrapper loop
// runs zogg again — a new binary without dropping the
// ssh connection. Normal mode has no wrapper, so no
// RESTART.
func exitButtonsFor(shell bool) []dialogButton {
	if shell {
		return []dialogButton{{label: "EXIT"}, {label: "RESTART"}, {label: "STAY"}}
	}
	return []dialogButton{{label: "EXIT"}, {label: "STAY"}}
}

// exitModal renders the exit confirmation (v2.4.5): title
// EXIT in the top border, body "Exit Zogg?", the buttons
// with focused in reverse video (STAY by default).
func exitModal(width, focused int, shell bool) []string {
	return exitModalHover(width, focused, shell, -1)
}

func exitModalHover(width, focused int, shell bool, hover int) []string {
	inner := modalInnerWidth(width, 38, "EXIT")
	return modalBoxButtonsState(inner, "EXIT",
		[]modalRow{"Exit Zogg?"}, exitButtonsFor(shell),
		dialogButtonsState{walk: focused, def: -1, hover: hover})
}

// buttonState is a dialog's button states with the
// mouse hover folded in (v2.16.5).
func (m pagerModel) buttonState(walk, def int) dialogButtonsState {
	return dialogButtonsState{
		walk: walk, def: def, hover: m.dlgButtonHover(),
	}
}

// radioRowText renders a radio group (v2.16.5 ruling 3):
// the (●)/(○) glyphs are the chosen mark, no underline;
// while the group owns the walk the chosen option is
// bold inverse, the other plain; hover bolds an option.
func radioRowText(labels []string, chosen int, focused bool, hover int) string {
	parts := make([]string, len(labels))
	for i, label := range labels {
		glyph := "(○) "
		if i == chosen {
			glyph = "(●) "
		}
		parts[i] = gramWrap(glyph+label, gramState{
			walk:  focused && i == chosen,
			hover: i == hover,
		})
	}
	return strings.Join(parts, "   ")
}

// fieldLabel is a field's label row: bold while the
// field owns the keyboard or the mouse is over it
// (v2.16.5 ruling 2/7), plain otherwise.
func (m pagerModel) fieldLabel(text string, focused bool, hoverKey string) modalRow {
	if focused || (hoverKey != "" && m.dlgOptHover == hoverKey) {
		return modalRow(gramBoldOn + text + gramBoldOff)
	}
	return modalRow(text)
}

// pillRows is a dialog field's pill rows in the pager's
// theme, hover-bold while the mouse is over it.
func (m pagerModel) pillRows(input *textinput.Model, fe *fieldEdit, inner int, focused bool, hoverKey string) []modalRow {
	o := m.fieldOpts(focused)
	o.hover = hoverKey != "" && m.dlgOptHover == hoverKey
	return inputPillRowsOpts(input, fe, inner, o)
}

// suggHoverKey is a suggestion row's hover key.
func suggHoverKey(i int) string {
	return "sugg:" + strconv.Itoa(i)
}

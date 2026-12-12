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

// modalBox renders a bordered box around rows: a title row,
// a blank row, the body rows, a blank row and a keys-hint
// row, with one cell of padding inside each border. inner is
// the content width; every returned line is exactly inner+4
// cells wide. Title and hint are truncated to fit.
func modalBox(styles Styles, inner int, title string, body []modalRow, hint string) []string {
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
	x := max(0, (width-boxW)/2)
	y := max(0, (height-len(box))/2)
	if y+len(box) > height {
		y = max(0, height-len(box))
	}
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

// logoffModal is the shell-mode logoff confirmation (design
// B17) as a centred modal (v2.3.3): y logs off, anything
// else stays — the key semantics are unchanged.
func logoffModal(styles Styles, width int) []string {
	const title = "Log off?"
	const hint = "y: log off · N: stay"
	inner := modalInnerWidth(width, 0, title, hint)
	return modalBox(styles, inner, title, nil, hint)
}

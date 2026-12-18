package ui

import (
	"strings"

	runewidth "github.com/mattn/go-runewidth"
)

// Corner frame (v2.4.6, Paulo Dec 13, 2026): a corner bracket
// hugging the text body's top-left, right next to it. The
// horizontal arm runs in the blank row between the breadcrumb
// bar and the text body; the vertical arm runs in the
// separation column between the fully-open navbar and the
// text's left edge (the margin's last column). Each arm is
// about half the screen dimension — half the width across,
// half the height down — fading into the background near its
// far end, joined by a rounded corner. Default terminal
// colour family: no forced colour, the fade is dimming plus
// lighter line characters.
//
// Geometry choices, documented: the corner sits at
// (margin-1, blank row) so neither arm ever overlaps text —
// the horizontal arm is drawn only when the breadcrumb's
// blank row exists to hold it (without it there is no gap
// row and the arm would cross the first text line; the
// vertical arm still draws from the top row). The frame
// needs a margin of at least 2 columns to have a separation
// column, and is skipped in navbar overlay mode, where the
// panel lies over the text and there is no gap column, and
// on very small terminals. Resize-safe: computed from the
// live width/height/margin at View time.
//
// Fade: the first half of each arm is a solid line in the
// default colour; then dim solid, then dim dashed, then dim
// dotted at the far end.

// cornerFade returns the styled cell for position i of an arm
// of n cells (i=0 at the corner), given the arm's solid,
// dashed and dotted characters.
func cornerFade(i, n int, solid, dashed, dotted string) string {
	if n <= 1 {
		return solid
	}
	frac := float64(i) / float64(n-1)
	switch {
	case frac < 0.5:
		return solid
	case frac < 0.75:
		return "\x1b[2m" + solid + "\x1b[0m"
	case frac < 0.9:
		return "\x1b[2m" + dashed + "\x1b[0m"
	default:
		return "\x1b[2m" + dotted + "\x1b[0m"
	}
}

// paintCornerFrame composites the corner frame into the
// painted viewport lines (the output of paintTocPanel, whose
// first line is the breadcrumb's blank row when the bar
// shows). It draws after the panel, in the separation column
// the panel leaves blank.
func (m pagerModel) paintCornerFrame(view string) string {
	// The frame belongs to the rendered text body only
	// (v2.4.7): source view shows neither arm. While the
	// text is panned sideways (hoff > 0) there is no
	// corner frame at all (v2.9.9): the body's left edge
	// is out of view, and the arm floated over clipped
	// text; the left pan markers mark the cut instead.
	if m.sourceView || m.hoff > 0 {
		return view
	}
	w, h := m.common.width, m.common.height
	x := m.margin - 1
	if x < 1 || w < 20 || h < 8 || m.tocOverlay() {
		return view
	}
	lines := strings.Split(view, "\n")
	blankRow := m.crumbBlankHeight() > 0
	// Arm lengths: about half the screen dimension each.
	armW := min(w/2, w-x)
	armH := min(h/2, len(lines))
	put := func(row, col int, cell string) {
		if row < 0 || row >= len(lines) || col < 0 || col >= w {
			return
		}
		// Never overwrite content (v2.4.7): a wide table or
		// code line breaking into the margin occupies the
		// separation column, and the arm yields there.
		if plainCellAt(lines[row], col) != ' ' {
			return
		}
		lines[row] = spliceCells(lines[row], col, col+1, cell)
	}
	if blankRow {
		// Horizontal arm along the blank row, corner first,
		// spliced in one piece: spliceCells replays the
		// escapes before the splice, so cell-by-cell splices
		// on one line would duplicate them without bound.
		var arm strings.Builder
		arm.WriteString("╭")
		for i := 1; i < armW; i++ {
			arm.WriteString(cornerFade(i, armW, "─", "╌", "┄"))
		}
		if len(lines) > 0 {
			lines[0] = spliceCells(lines[0], x, x+armW, arm.String())
		}
		// Vertical arm below the corner.
		for i := 1; i < armH; i++ {
			put(i, x, cornerFade(i, armH, "│", "╎", "┆"))
		}
	} else {
		// No gap row: vertical arm only, from the top.
		for i := 0; i < armH; i++ {
			put(i, x, cornerFade(i, armH, "│", "╎", "┆"))
		}
	}
	return strings.Join(lines, "\n")
}

// plainCellAt returns the plain rune occupying cell col of a
// painted line, or a space when the line ends before it.
func plainCellAt(line string, col int) rune {
	c := 0
	for _, r := range buildPlainMap(line).plain {
		w := runewidth.RuneWidth(r)
		if col < c+w {
			return r
		}
		c += w
	}
	return ' '
}

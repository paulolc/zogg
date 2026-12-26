package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mattn/go-runewidth"
)

// Displayed filesystem paths (Consistency I, Paulo
// Dec 25, 2026): the user's home directory shows as ~.
// Display only — stored paths, identities and copy
// targets that are paths in their own right never pass
// through here; the Page Info copy value is the
// displayed Source, ~ form included, as before.

func displayPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return displayPathHome(path, home)
}

func displayPathHome(path, home string) string {
	if path == "" || home == "" {
		return path
	}
	home = filepath.Clean(home)
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

// displayDirPath is displayPath for a directory line:
// a trailing separator marks it a directory
// (~/dev/docs/), the filesystem root excepted.
func displayDirPath(path string) string {
	p := displayPath(path)
	if p != "" && !strings.HasSuffix(p, string(filepath.Separator)) {
		p += string(filepath.Separator)
	}
	return p
}

// uiRuneWidth is the cell width budgeted for UI chrome:
// the ellipsis … measures one cell in runewidth but
// two in Windows Terminal (the v2.13.4 finding), so
// panel rows budget it wide and pad short elsewhere
// rather than pushing the border in Paulo's terminal.
// The medium expander triangles ⏵/⏷ (U+23F5/U+23F7,
// East Asian Neutral) budget one cell, unlike the
// Ambiguous ▶/▼ they replaced (Consistency I).
func uiRuneWidth(r rune) int {
	switch r {
	case '…':
		return 2
	}
	return runewidth.RuneWidth(r)
}

func uiCellWidth(s string) int {
	w := 0
	for _, r := range s {
		w += uiRuneWidth(r)
	}
	return w
}

// uiCellSlice returns the text between two UI cell
// columns of a plain line.
func uiCellSlice(plain string, start, end int) string {
	if end <= start {
		return ""
	}
	var b strings.Builder
	col := 0
	for _, r := range plain {
		w := uiRuneWidth(r)
		if col >= start && col+w <= end {
			b.WriteRune(r)
		}
		col += w
		if col >= end {
			break
		}
	}
	return b.String()
}

// middleTruncatePath cuts a displayed path in the
// middle with … so both edges stay visible
// (~/dev/00_GDRIV…O/dev/tfig/docs/). When space is
// short the rightmost part — the opened directory —
// wins: the last segment shows in full whenever it
// fits at all, the head shrinks first, and at the
// narrowest widths only the tail remains.
func middleTruncatePath(path string, w int) string {
	if w <= 0 {
		return ""
	}
	if uiCellWidth(path) <= w {
		return path
	}
	// Last segment, trailing separator kept: "docs/".
	trimmed := strings.TrimSuffix(path, string(filepath.Separator))
	seg := trimmed
	if i := strings.LastIndex(trimmed, string(filepath.Separator)); i >= 0 {
		seg = trimmed[i+1:]
	}
	if strings.HasSuffix(path, string(filepath.Separator)) && seg != "" {
		seg += string(filepath.Separator)
	}
	segW := uiCellWidth(seg)
	const ellW = 2 // … budgeted wide, as uiRuneWidth
	switch {
	case w <= ellW:
		// Only the rightmost cells survive.
		return uiCellSlice(path, uiCellWidth(path)-w, uiCellWidth(path))
	case segW+ellW <= w && segW+ellW+1 > w:
		// Head sacrificed; last segment in full.
		return "…" + seg
	case segW <= w && segW+ellW > w:
		return seg
	}
	// Split the budget head/tail, tail at least the
	// last segment when that leaves a head cell.
	tail := max((w-ellW+1)/2, min(segW, w-ellW-1))
	head := w - ellW - tail
	return uiCellSlice(path, 0, head) + "…" +
		uiCellSlice(path, uiCellWidth(path)-tail, uiCellWidth(path))
}

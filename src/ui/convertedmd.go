package ui

import (
	"regexp"
	"strings"
)

// Converted Markdown normalization (v2.15.1): source
// view shows logical lines, so converted Markdown —
// web and local HTML, native or external converter —
// must carry no alignment padding and no injected
// breaks: paragraphs, list items and blockquotes are
// single logical lines, tables unpadded, only real
// breaks (blank lines, hard breaks, block structure)
// remain. Authored Markdown is never normalized; it
// shows exactly as written.
//
// The normalizer is deliberately conservative: front
// matter, fenced and indented code pass verbatim, hard
// breaks stay, internal spacing in prose is untouched
// (code spans and link destinations may rely on it),
// and anything it does not recognize as a continuation
// starts its own line.

var (
	convertedHeadingRe   = regexp.MustCompile(`^#{1,6}(\s|$)`)
	convertedListRe      = regexp.MustCompile(`^(\s*)([-+*]|\d{1,9}[.)])\s+`)
	convertedRefDefRe    = regexp.MustCompile(`^\s*\[[^\]]+\]:\s`)
	convertedFootnoteRe  = regexp.MustCompile(`^\[\^[^\]]+\]:\s*`)
	convertedSetextRe    = regexp.MustCompile(`^\s*(=+|-+)\s*$`)
	convertedTableSepCel = regexp.MustCompile(`^:?-+:?$`)
)

// normalizeConvertedMarkdown rewrites converter output
// to logical lines (see above).
func normalizeConvertedMarkdown(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	// A trailing newline splits into a final empty
	// line; remember it and drop it, the join below
	// restores exactly one.
	trailingNL := len(lines) > 0 && lines[len(lines)-1] == ""
	if trailingNL {
		lines = lines[:len(lines)-1]
	}

	var out []string
	joinable := false  // last emitted line takes continuations
	quoteOpen := false // joinable line is a blockquote
	inTable := false
	fence := byte(0) // '`' or '~' while inside a fence
	fenceLen := 0

	emit := func(line string, join, quote bool) {
		out = append(out, line)
		joinable, quoteOpen = join, quote
	}
	blank := func() {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
		joinable, quoteOpen, inTable = false, false, false
	}
	hardBreak := func() bool {
		if len(out) == 0 {
			return false
		}
		last := out[len(out)-1]
		return strings.HasSuffix(last, "  ") ||
			strings.HasSuffix(last, "\\")
	}
	// join appends a continuation's text to the last
	// emitted line with one space.
	join := func(text string) {
		out[len(out)-1] += " " + text
	}

	i := 0
	// Front matter passes verbatim.
	if len(lines) > 1 && strings.TrimSpace(lines[0]) == "---" {
		for j := 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "---" || t == "..." {
				out = append(out, lines[:j+1]...)
				i = j + 1
				break
			}
		}
	}

	for ; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)

		if fence != 0 {
			out = append(out, raw)
			if n := fenceRun(trimmed, fence); n >= fenceLen {
				fence, fenceLen = 0, 0
			}
			joinable, quoteOpen, inTable = false, false, false
			continue
		}
		if trimmed == "" {
			blank()
			continue
		}
		if c, n := fenceStart(trimmed); c != 0 {
			emit(raw, false, false)
			fence, fenceLen = c, n
			inTable = false
			continue
		}
		// Indented code after a blank (or at the top):
		// verbatim, never joined into.
		if indentCells(raw) >= 4 && !joinable &&
			(len(out) == 0 || out[len(out)-1] == "") &&
			!convertedListRe.MatchString(raw) {
			emit(raw, false, false)
			inTable = false
			continue
		}

		// Tables: unpad. A row is a pipe-framed line, a
		// header directly above a separator, or a
		// pipe line continuing a table.
		if isTableSeparator(trimmed) && len(out) > 0 &&
			strings.Contains(out[len(out)-1], "|") {
			out[len(out)-1] = unpadTableRow(out[len(out)-1])
			emit(unpadTableSeparator(trimmed), false, false)
			inTable = true
			continue
		}
		if isTableRow(trimmed) ||
			(inTable && strings.Contains(trimmed, "|")) ||
			(strings.Contains(trimmed, "|") && i+1 < len(lines) &&
				isTableSeparator(strings.TrimSpace(lines[i+1]))) {
			emit(unpadTableRow(trimmed), false, false)
			inTable = true
			continue
		}
		inTable = false

		switch {
		case convertedSetextRe.MatchString(raw) && joinable && !quoteOpen:
			emit(trimmed, false, false)
		case convertedHeadingRe.MatchString(trimmed),
			isThematicBreak(trimmed),
			convertedRefDefRe.MatchString(raw),
			strings.HasPrefix(trimmed, "<"):
			// Heading, rule, reference definition,
			// HTML/comment (the zogg-anchor and
			// borderless-table markers ride here):
			// own line, no continuations.
			emit(strings.TrimRight(raw, " \t"), false, false)
		case strings.HasPrefix(trimmed, ">"):
			content := strings.TrimSpace(
				strings.TrimPrefix(trimmed, ">"))
			switch {
			case content == "":
				// Paragraph break inside the quote.
				emit(">", false, true)
			case quoteOpen && joinable && !hardBreak():
				join(content)
			default:
				emit("> "+withHardBreak(content, raw), true, true)
			}
		case convertedListRe.MatchString(raw):
			emit(withHardBreak(
				strings.TrimRight(raw, " \t"), raw), true, false)
		case convertedFootnoteRe.MatchString(trimmed):
			emit(withHardBreak(trimmed, raw), true, false)
		default:
			// Plain text: a continuation of the open
			// paragraph/item/quote, or a new
			// paragraph. Alignment indent goes.
			text := withHardBreak(trimmed, raw)
			if joinable && !hardBreak() {
				join(text)
			} else {
				emit(text, true, false)
			}
		}
	}

	// No leading or trailing blank lines; one trailing
	// newline when the converter sent one (or always,
	// for a non-empty result: a file convention, and
	// source view shows it as the final empty line
	// either way).
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return md
	}
	result := strings.Join(out, "\n")
	if trailingNL {
		result += "\n"
	}
	return result
}

// withHardBreak restores a line's hard break — two
// trailing spaces or a backslash in the raw line —
// onto its normalized text, exactly two spaces.
func withHardBreak(text, raw string) string {
	if strings.HasSuffix(raw, "  ") {
		return strings.TrimRight(text, " ") + "  "
	}
	return text
}

// indentCells counts a line's leading indent in cells,
// a tab as four.
func indentCells(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

// fenceStart reports a fenced-code opening: the fence
// character and run length, or 0.
func fenceStart(trimmed string) (byte, int) {
	for _, c := range []byte{'`', '~'} {
		if n := fenceRun(trimmed, c); n >= 3 {
			// A backtick fence's info string holds
			// no backticks.
			if c == '`' && strings.Contains(trimmed[n:], "`") {
				return 0, 0
			}
			return c, n
		}
	}
	return 0, 0
}

func fenceRun(trimmed string, c byte) int {
	n := 0
	for n < len(trimmed) && trimmed[n] == c {
		n++
	}
	return n
}

// splitTableCells splits a table row on unescaped
// pipes, dropping the framing empty cells.
func splitTableCells(row string) []string {
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(row); i++ {
		switch {
		case row[i] == '\\' && i+1 < len(row) && row[i+1] == '|':
			cur.WriteString("\\|")
			i++
		case row[i] == '|':
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(row[i])
		}
	}
	cells = append(cells, cur.String())
	if len(cells) > 0 && strings.TrimSpace(cells[0]) == "" {
		cells = cells[1:]
	}
	if len(cells) > 0 && strings.TrimSpace(cells[len(cells)-1]) == "" {
		cells = cells[:len(cells)-1]
	}
	return cells
}

func isTableRow(trimmed string) bool {
	return strings.HasPrefix(trimmed, "|") &&
		strings.HasSuffix(trimmed, "|") &&
		len(splitTableCells(trimmed)) >= 1 &&
		strings.Count(trimmed, "|") >= 2
}

func isTableSeparator(trimmed string) bool {
	if !strings.Contains(trimmed, "-") {
		return false
	}
	cells := splitTableCells(trimmed)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !convertedTableSepCel.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return strings.Contains(trimmed, "|")
}

// unpadTableRow rewrites a row with one space around
// each trimmed cell: no alignment padding.
func unpadTableRow(row string) string {
	cells := splitTableCells(strings.TrimSpace(row))
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return "| " + strings.Join(cells, " | ") + " |"
}

// unpadTableSeparator rewrites a separator row in
// minimal form, alignment colons kept.
func unpadTableSeparator(row string) string {
	cells := splitTableCells(row)
	for i, c := range cells {
		c = strings.TrimSpace(c)
		left, right := strings.HasPrefix(c, ":"), strings.HasSuffix(c, ":")
		switch {
		case left && right:
			cells[i] = ":---:"
		case left:
			cells[i] = ":---"
		case right:
			cells[i] = "---:"
		default:
			cells[i] = "---"
		}
	}
	return "|" + strings.Join(cells, "|") + "|"
}

// isThematicBreak reports a --- / *** / ___ rule line.
func isThematicBreak(trimmed string) bool {
	var c byte
	n := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case ' ', '\t':
		case '-', '*', '_':
			if c == 0 {
				c = trimmed[i]
			} else if trimmed[i] != c {
				return false
			}
			n++
		default:
			return false
		}
	}
	return n >= 3
}

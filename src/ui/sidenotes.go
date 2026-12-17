package ui

import (
	"fmt"
	"regexp"
	"strings"
)

// Sidenotes (design B8, v2.8.0): footnote definitions
// [^label]: text and Paulo's [&label] / [&>right] /
// [&<left] aliases are lifted out of the document before
// rendering; markers become walkable stops. The note text
// hides behind the marker: walking onto it (or hovering)
// shows a tooltip overlay, whose pin attaches the note to
// the right margin for the session. Config
// `sidenotes: tooltip | pinned | endnotes` (default
// tooltip) selects the resting behaviour.

type sideNote struct {
	label string
	text  string
	side  int // -1 left, 0 default, +1 right
	// canonLine is the marker's canonical rendered line.
	canonLine int
}

var (
	noteDefRe    = regexp.MustCompile(`^ {0,3}\[(\^|&[><]?)([^\]]+)\]:[ \t]?(.*)$`)
	noteMarkerRe = regexp.MustCompile(`\[(\^|&[><]?)([^\]]+)\]`)
)

func noteSide(prefix string) int {
	switch prefix {
	case "&>":
		return 1
	case "&<":
		return -1
	}
	return 0
}

// transformSidenotes lifts definitions (blanking their
// lines, so source line numbers hold) and rewrites markers
// as placeholder links the pager recognises. In endnotes
// mode the definitions are appended as a Notes list with
// anchor targets instead, and markers link to them.
func transformSidenotes(md, mode string) (string, []sideNote) {
	lines := strings.Split(md, "\n")
	defs := map[string]*sideNote{}
	var order []string
	inFence := false
	for i := 0; i < len(lines); i++ {
		if isFenceLine(lines[i]) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		mm := noteDefRe.FindStringSubmatch(lines[i])
		if mm == nil {
			continue
		}
		label := strings.TrimSpace(mm[2])
		note := &sideNote{label: label, text: strings.TrimSpace(mm[3]), side: noteSide(mm[1]), canonLine: -1}
		lines[i] = ""
		// Continuation lines are indented at least four
		// spaces (or a tab), footnote-style.
		for i+1 < len(lines) {
			next := lines[i+1]
			if strings.HasPrefix(next, "    ") || strings.HasPrefix(next, "\t") {
				if t := strings.TrimSpace(next); t != "" {
					note.text += " " + t
				}
				lines[i+1] = ""
				i++
				continue
			}
			break
		}
		if _, dup := defs[label]; !dup {
			order = append(order, label)
		}
		defs[label] = note
	}
	if len(defs) == 0 {
		return md, nil
	}
	// Number notes by first marker appearance.
	var notes []sideNote
	index := map[string]int{}
	inFence = false
	for i, line := range lines {
		if isFenceLine(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lines[i] = noteMarkerRe.ReplaceAllStringFunc(line, func(s string) string {
			mm := noteMarkerRe.FindStringSubmatch(s)
			label := strings.TrimSpace(mm[2])
			note, ok := defs[label]
			if !ok {
				return s
			}
			idx, seen := index[label]
			if !seen {
				n := *note
				if side := noteSide(mm[1]); side != 0 {
					n.side = side
				}
				notes = append(notes, n)
				idx = len(notes) - 1
				index[label] = idx
			}
			if mode == "endnotes" {
				return fmt.Sprintf("[†%d](#zogg-endnote-%d)", idx+1, idx+1)
			}
			return fmt.Sprintf("[†%d](zogg-note:%d)", idx+1, idx)
		})
	}
	out := strings.Join(lines, "\n")
	if mode == "endnotes" && len(notes) > 0 {
		var b strings.Builder
		b.WriteString(out)
		b.WriteString("\n\n## Notes\n\n")
		for i, n := range notes {
			fmt.Fprintf(&b, "<!--zogg-anchor:zogg-endnote-%d-->%d. %s\n\n", i+1, i+1, n.text)
		}
		out = b.String()
	}
	return out, notes
}

func isFenceLine(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// noteTooltipBox renders the tooltip for a note: a rounded
// box, note text wrapped, pin affordance in the footer.
func noteTooltipBox(note sideNote, num, width int, pinned bool) []string {
	inner := min(max(width/3, 24), 48)
	body := wrapPlainText(fmt.Sprintf("%d. %s", num, note.text), inner)
	pin := "[pin: p]"
	if pinned {
		pin = "[unpin: p]"
	}
	body = append(body, pin)
	lines := []string{"╭" + strings.Repeat("─", inner+2) + "╮"}
	for _, l := range body {
		pad := inner - len([]rune(l))
		if pad < 0 {
			pad = 0
		}
		lines = append(lines, "│ "+l+strings.Repeat(" ", pad)+" │")
	}
	lines = append(lines, "╰"+strings.Repeat("─", inner+2)+"╯")
	for i := range lines {
		lines[i] = "\x1b[0m" + lines[i] + "\x1b[0m"
	}
	return lines
}

func wrapPlainText(s string, width int) []string {
	if width < 8 {
		width = 8
	}
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		for len([]rune(word)) > width {
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			r := []rune(word)
			lines = append(lines, string(r[:width]))
			word = string(r[width:])
		}
		if cur == "" {
			cur = word
		} else if len([]rune(cur))+1+len([]rune(word)) <= width {
			cur += " " + word
		} else {
			lines = append(lines, cur)
			cur = word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

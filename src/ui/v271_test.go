package ui

import (
	"strings"
	"testing"
)

// v2.7.1: internal-anchor reference-definition links inside
// a code block are walkable stops located on the diagram
// line itself, like external ones — not on an earlier prose
// mention of the same name.
func TestAnchorRefDefLinksInCodeBlock(t *testing.T) {
	src := "# Doc\n\n## Socrates and the Gadfly\n\n" +
		"Socrates, Plato and Descartes walk into a diagram.\n\n" +
		"```\n┌──────────┐  ┌──────────┐\n│ Socrates │  │ Descartes│\n└──────────┘  └──────────┘\n```\n\n" +
		"[Socrates]: #socrates-and-the-gadfly\n" +
		"[Descartes]: https://iep.utm.edu/descarte/\n"
	out := renderPlain(t, src)
	plainLines := strings.Split(plainish(out.content), "\n")
	found := map[string]bool{}
	for _, l := range out.links {
		if len(l.frags) == 0 {
			continue
		}
		line := plainLines[l.frags[0].line]
		if strings.Contains(line, "│") {
			found[l.text+"->"+l.dest] = true
		}
	}
	for _, want := range []string{
		"Socrates->#socrates-and-the-gadfly",
		"Descartes->https://iep.utm.edu/descarte/",
	} {
		if !found[want] {
			t.Errorf("diagram link %s missing or mislocated: %+v", want, out.links)
		}
	}
	// No duplicate Socrates stop from the candidate pass.
	n := 0
	for _, l := range out.links {
		if l.text == "Socrates" && l.dest == "#socrates-and-the-gadfly" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Socrates anchor stops = %d, want 1", n)
	}
}

// v2.7.1: code background fills every cell of every block
// line to the block width, and survives horizontal panning.
func TestCodeBackgroundFillAndPan(t *testing.T) {
	src := "# Doc\n\n```yaml\nkind: PolicyGenTemplate\nmetadata:\n  name: x\n```\n"
	out := renderPlain(t, src)
	var codeLines []string
	for _, ln := range strings.Split(out.content, "\n") {
		if strings.Contains(plainish(ln), "kind:") ||
			strings.Contains(plainish(ln), "metadata:") ||
			strings.Contains(plainish(ln), "name: x") {
			codeLines = append(codeLines, ln)
		}
	}
	if len(codeLines) != 3 {
		t.Fatalf("code lines = %d:\n%s", len(codeLines), plainish(out.content))
	}
	widths := map[int]bool{}
	for _, ln := range codeLines {
		if !strings.Contains(ln, "48;") {
			t.Errorf("background SGR missing on code line %q", ln)
		}
		widths[len([]rune(plainish(ln)))] = true
	}
	if len(widths) != 1 {
		t.Errorf("code lines not filled to one width: %v", widths)
	}
	// Pan: background SGR must survive the cut.
	for _, ln := range codeLines {
		panned := panLine(ln, 12, 40, "< ", " >")
		if !strings.Contains(panned, "48;") {
			t.Errorf("background lost under pan: %q", panned)
		}
	}
}

package ui

import (
	"strings"
	"testing"
)

// v2.7.2: a plain fence is one chroma token, so the
// highlighter emits its SGR once for the whole block.
// Every code line must carry the background before its
// first glyph — in the shell (SSH) rendering, lines after
// the first showed on the default ground, and panning
// removed the ground entirely.
func TestCodeBackgroundEveryLineAndPan(t *testing.T) {
	src := "# Doc\n\n```\n┌──────────┐  ┌──────────┐\n" +
		"│ Socrates │  │ Descartes│\n" +
		"└──────────┘  └──────────┘\n```\n"
	out := renderPlain(t, src)
	var codeLines []string
	for _, ln := range strings.Split(out.content, "\n") {
		if strings.ContainsAny(plainish(ln), "┌│└") {
			codeLines = append(codeLines, ln)
		}
	}
	if len(codeLines) != 3 {
		t.Fatalf("code lines = %d:\n%s", len(codeLines), plainish(out.content))
	}
	for _, ln := range codeLines {
		bgAt := strings.Index(ln, "48;")
		glyphAt := strings.IndexAny(ln, "┌│└")
		if bgAt < 0 || bgAt > glyphAt {
			t.Errorf("line lacks background before first glyph: %q", ln)
		}
		panned := panLine(ln, 12, 40, "< ", " >")
		if !strings.Contains(panned, "48;") {
			t.Errorf("background lost under pan: %q", panned)
		}
	}
}

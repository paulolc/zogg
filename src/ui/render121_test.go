package ui

import (
	"strings"
	"testing"
)

// Fixtures for the v1.2.1 rendering round: the fork's hanging section
// indentation (headings 0/3/6 at levels 1-3, bodies one column deeper)
// and the framed table's left border aligning with the paragraph text
// column — including in a continuation segment, where the pager applies
// the section indent itself after the code block.

// --- hanging section indents ---

func TestHangingSectionIndents(t *testing.T) {
	// Levels 1-3: headings at 0/3/6, section body content one column
	// deeper at 1/4/7 (the fork's WithSectionIndentation(0) selects the
	// default step 3, cap 12). Pinned through the pager pipeline, so the
	// centring margin (10) and the style's document margin (2) are part
	// of every measured column.
	src := "# One\n\none body.\n\n## Two\n\ntwo body.\n\n### Three\n\nthree body.\n"
	lines := plainLines(t, src)
	const margin = 14 // centring margin (10) + gutter (2, v2.15.1) + document margin (2)
	for _, tc := range []struct {
		text   string
		indent int
		skew   int // extra leading cells from the style (the H1's own prefix)
	}{
		{"ONE", 0, 1}, // the dark style prefixes H1 with a space
		{"one body.", 1, 0},
		{"Two", 3, 0},
		{"two body.", 4, 0},
		{"Three", 6, 0},
		{"three body.", 7, 0},
	} {
		i := findLine(lines, tc.text)
		if i < 0 {
			t.Fatalf("line with %q not found in:\n%s", tc.text, strings.Join(lines, "\n"))
		}
		if got, want := leadingSpacesOf(lines[i]), margin+tc.indent+tc.skew; got != want {
			t.Errorf("%q indent = %d cells, want %d (margin + %d scheme indent + %d style skew)",
				tc.text, got, want, tc.indent, tc.skew)
		}
	}
}

// --- framed table alignment ---

// TestFramedTableAlignsWithParagraph proves the framed table's left
// border starts in the same column as the paragraph text around it: at
// the top level (preamble) and inside a section, where the section's
// indent applies to the table as a whole, border included.
func TestFramedTableAlignsWithParagraph(t *testing.T) {
	src := "Paragraph above the table.\n\n" +
		"| Book    | Author |\n| ------- | ------ |\n| Genesis | Moses  |\n\n" +
		"## Section\n\n" +
		"Paragraph inside the section.\n\n" +
		"| Book    | Author |\n| ------- | ------ |\n| Exodus  | Moses  |\n"
	lines := plainLines(t, src)

	borderAfter := func(from int) int {
		for i := from; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimLeft(lines[i], " "), "┏") {
				return leadingSpacesOf(lines[i])
			}
		}
		t.Fatalf("no top border after line %d in:\n%s", from, strings.Join(lines, "\n"))
		return -1
	}

	p1 := findLine(lines, "Paragraph above")
	if p1 < 0 {
		t.Fatalf("first paragraph not found in:\n%s", strings.Join(lines, "\n"))
	}
	if got, want := borderAfter(p1), leadingSpacesOf(lines[p1]); got != want {
		t.Errorf("top-level table border at column %d, paragraph text at column %d", got, want)
	}

	// The heading is looked up by its text: with text sizing enabled
	// (cached process-wide by an earlier test), the style's "## "
	// prefix is replaced by sizing markers.
	h := findLine(lines, "Section")
	if h < 0 {
		t.Fatalf("section heading not found in:\n%s", strings.Join(lines, "\n"))
	}
	p2 := h + findLine(lines[h:], "Paragraph inside")
	if got, want := leadingSpacesOf(lines[h]), 14+3; got != want {
		t.Errorf("H2 heading at column %d, want %d (margin + heading indent 3)", got, want)
	}
	if got, want := leadingSpacesOf(lines[p2]), 14+4; got != want {
		t.Errorf("section paragraph at column %d, want %d (margin + body indent 4)", got, want)
	}
	if got, want := borderAfter(p2), leadingSpacesOf(lines[p2]); got != want {
		t.Errorf("section table border at column %d, paragraph text at column %d", got, want)
	}
}

// TestFramedTableAlignsAfterCodeSegment covers the pager's own indent
// glue: the prose after a code block is a continuation segment, rendered
// at the section's reduced width and indented by the pager (the fork's
// section state resets at a segment boundary). The table in that segment
// and the paragraph around it must still share a text column.
func TestFramedTableAlignsAfterCodeSegment(t *testing.T) {
	src := "# Page\n\n```\ncode line\n```\n\nAfter the code block.\n\n" +
		"| A | B |\n|---|---|\n| 1 | 2 |\n"
	lines := plainLines(t, src)

	p := findLine(lines, "After the code block")
	if p < 0 {
		t.Fatalf("paragraph not found in:\n%s", strings.Join(lines, "\n"))
	}
	border := -1
	for i := p; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimLeft(lines[i], " "), "┏") {
			border = i
			break
		}
	}
	if border < 0 {
		t.Fatalf("table border not found in:\n%s", strings.Join(lines, "\n"))
	}
	if got, want := leadingSpacesOf(lines[p]), 14+1; got != want {
		t.Errorf("continuation paragraph at column %d, want %d (margin + H1 body indent 1)", got, want)
	}
	if got, want := leadingSpacesOf(lines[border]), leadingSpacesOf(lines[p]); got != want {
		t.Errorf("continuation table border at column %d, paragraph text at column %d", got, want)
	}
}

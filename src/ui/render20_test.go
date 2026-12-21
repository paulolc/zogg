package ui

import (
	"regexp"
	"strings"
	"testing"
)

// renderPlain renders markdown through the pager's pipeline and returns
// the plain content plus the link build. Terminal 100 wide, column 80,
// centring margin 10.
func renderPlain(t *testing.T, src string) linkBuild {
	t.Helper()
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:    true,
			GlamourStyle:      "dark",
			GlamourMaxWidth:   80,
			MaxIndent:         50,
			PanStep:           8,
			PanIndicatorRight: " >",
			PanIndicatorLeft:  "< ",
		},
		styles: newStyles(true),
		width:  100,
		height: 40,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md", localPath: "/tmp/nonexistent/test.md"}
	m.setSize(100, 40)
	out, err := glamourRender(m, src)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The text-sizing path wraps heading text in OSC 66 sequences, which the
// plain map strips; this variant folds the payload text back in first,
// so assertions hold whether or not another test has enabled text
// sizing for the process (the detection is cached process-wide).
var osc66Re = regexp.MustCompile(`\x1b]66;[^\x07\x1b]*;([^\x07\x1b]*)\x1b\\`)

func plainish(s string) string {
	return buildPlainMap(osc66Re.ReplaceAllString(s, "$1")).plain
}

func plainLines(t *testing.T, src string) []string {
	t.Helper()
	return strings.Split(plainish(renderPlain(t, src).content), "\n")
}

// leadingSpaces returns a line's number of leading space cells.
func leadingSpacesOf(s string) int {
	n := 0
	for _, c := range s {
		if c != ' ' {
			break
		}
		n++
	}
	return n
}

// findLine returns the index of the first line containing substr.
func findLine(lines []string, substr string) int {
	for i, ln := range lines {
		if strings.Contains(ln, substr) {
			return i
		}
	}
	return -1
}

// --- item 2: no visible link addresses ---

func TestNoVisibleDestinations(t *testing.T) {
	// One document exercising every destination-emitting construct:
	// inline links, reference links, autolinks (bracketed and bare),
	// and links inside a table, whose destinations glamour prints as
	// an endnote list under the table.
	src := "# Page\n\n" +
		"An [inline](bible/Genesis.md) link, a [spaced](<bible/Books of X.md>) one, " +
		"a <https://bracketed.org> autolink, a bare https://bare.org autolink, " +
		"and a [reference][ref] link.\n\n" +
		"| Book | See |\n|---|---|\n| Genesis | [Genesis](bible/Genesis.md) |\n\n" +
		"[ref]: other.md\n"
	out := renderPlain(t, src)
	plain := plainish(out.content)

	// Glamour renders autolinks as their bare URL — the URL is the link
	// text there, so it appears exactly once. Every other destination
	// form is appended text and must not appear at all.
	for _, dest := range []string{"bible/Genesis.md", "bible/Books%20of%20X.md", "other.md"} {
		if n := strings.Count(plain, dest); n != 0 {
			t.Errorf("destination %q visible %d times in body: %q", dest, n, plain)
		}
	}
	for _, dest := range []string{"https://bracketed.org", "https://bare.org"} {
		if n := strings.Count(plain, dest); n != 1 {
			t.Errorf("autolink %q appears %d times, want exactly 1 (as the link text): %q",
				dest, n, plain)
		}
	}
	// The link texts remain, styled as links.
	for _, text := range []string{"inline", "spaced", "reference", "Genesis"} {
		if !strings.Contains(plain, text) {
			t.Errorf("link text %q missing from body", text)
		}
	}
	// The fork's hidden-destination policy suppresses the numbered
	// reference list under a table (and its cells' [N] markers) outright;
	// the cell still carries its link text and stays walkable.
	if strings.Contains(plain, "[1]") {
		t.Errorf("table reference marker or endnote still visible: %q", plain)
	}
	// Every link is in the walk table (autolinks included).
	dests := map[string]bool{}
	for _, l := range out.links {
		dests[l.dest] = true
	}
	for _, want := range []string{"bible/Genesis.md", "bible/Books of X.md", "https://bracketed.org", "https://bare.org", "other.md"} {
		if !dests[want] {
			t.Errorf("link with destination %q not walkable (have %v)", want, dests)
		}
	}
}

func TestSectionIndents(t *testing.T) {
	src := "Preamble text.\n\n" +
		"# One\n\ntext one.\n\n" +
		"## Two\n\ntext two.\n\n" +
		"### Three\n\ntext three.\n\n" +
		"#### Four\n\ntext four.\n\n" +
		"##### Five\n\ntext five.\n\n" +
		"###### Six\n\ntext six.\n"
	lines := plainLines(t, src)

	const margin = 14 // centring margin (10) + gutter (2, v2.15.1) + document margin (2)
	tt := []struct {
		text   string
		indent int
		skew   int // extra leading cells from the style (the H1's own prefix)
	}{
		{"Preamble text.", 0, 0},
		{"ONE", 0, 1},       // the dark style prefixes H1 with a space
		{"text one.", 1, 0}, // body content sits one column under its heading
		{"Two", 3, 0},       // looked up by text: the H2/H3 prefixes may be
		{"text two.", 4, 0}, // replaced by text-sizing markers
		{"Three", 6, 0},
		{"text three.", 7, 0},
		{"#### Four", 9, 0},
		{"text four.", 10, 0},
		{"##### Five", 12, 0},
		{"text five.", 13, 0},
		{"###### Six", 12, 0}, // heading capped at 12
		{"text six.", 13, 0},  // body reaches the cap plus one
	}
	for _, tc := range tt {
		i := findLine(lines, tc.text)
		if i < 0 {
			t.Fatalf("line with %q not found in:\n%s", tc.text, strings.Join(lines, "\n"))
		}
		if got, want := leadingSpacesOf(lines[i]), margin+tc.indent+tc.skew; got != want {
			t.Errorf("%q indent = %d cells, want %d (margin + %d section indent + %d style skew)",
				tc.text, got, want, tc.indent, tc.skew)
		}
	}
}

func TestSectionIndentConsumesWidth(t *testing.T) {
	// The same long paragraph wraps narrower the deeper its section:
	// the configured width does not grow to make room for the indent,
	// so the text content of the deep section loses exactly the step
	// (3). The repeated unit is 3 cells wide so the loss is exact —
	// with 2-cell words, word-boundary rounding can swing it by one.
	text := strings.Repeat("ww ", 27)
	src := "# Shallow\n\n" + text + "\n\n## Deep\n\n" + text + "\n"
	lines := plainLines(t, src)

	// Group the wrapped lines by their indent and measure each block's
	// widest content (the line minus its leading indent).
	type block struct {
		indent, width int
	}
	var blocks []block
	for _, ln := range lines {
		if !strings.Contains(ln, "ww ww") && !strings.HasPrefix(strings.TrimSpace(ln), "ww") {
			continue
		}
		if strings.TrimSpace(ln) == "" || !strings.Contains(ln, "ww ") {
			continue
		}
		ind := leadingSpacesOf(ln)
		w := len([]rune(strings.TrimRight(ln, " "))) - ind
		if len(blocks) == 0 || blocks[len(blocks)-1].indent != ind {
			blocks = append(blocks, block{indent: ind, width: w})
			continue
		}
		blocks[len(blocks)-1].width = max(blocks[len(blocks)-1].width, w)
	}
	if len(blocks) != 2 {
		t.Fatalf("expected 2 wrapped blocks, got %d:\n%s", len(blocks), strings.Join(lines, "\n"))
	}
	if blocks[0].indent != 15 || blocks[1].indent != 18 {
		t.Fatalf("block indents = %d, %d; want 15 and 18", blocks[0].indent, blocks[1].indent)
	}
	if diff := blocks[0].width - blocks[1].width; diff != 3 {
		t.Errorf("shallow content %d cells, deep content %d cells; the indent must consume exactly 3 (diff %d)",
			blocks[0].width, blocks[1].width, diff)
	}
}

func TestSectionSetextAndSibling(t *testing.T) {
	// Setext headings open sections like atx ones; a second heading of
	// the same level does not change the indent.
	src := "Intro.\n\nTitle One\n==========\n\nunder one.\n\n" +
		"Title Two\n----------\n\nunder two.\n\n# Back\n\nback to zero.\n"
	lines := plainLines(t, src)
	tt := []struct {
		text   string
		indent int
		skew   int
	}{
		{"Intro.", 0, 0},
		{"TITLE ONE", 0, 1},
		{"under one.", 1, 0},
		{"Title Two", 3, 0},
		{"under two.", 4, 0},
		{"BACK", 0, 1},
		{"back to zero.", 1, 0},
	}
	for _, tc := range tt {
		i := findLine(lines, tc.text)
		if i < 0 {
			t.Fatalf("line with %q not found in:\n%s", tc.text, strings.Join(lines, "\n"))
		}
		if got, want := leadingSpacesOf(lines[i]), 14+tc.indent+tc.skew; got != want {
			t.Errorf("%q indent = %d, want %d", tc.text, got, want)
		}
	}
}

// --- item 6: lists with a small inside indent ---

func TestListInsideIndent(t *testing.T) {
	src := "# Section\n\nIntro line.\n\n- one\n- two two\n\n1. ord\n\nTail.\n"
	lines := plainLines(t, src)
	const margin = 14 // incl. gutter (v2.15.1)
	for _, tc := range []struct {
		text   string
		indent int
	}{
		{"Intro line.", 1}, // the H1's body indent
		{"• one", 3},       // the list base indent (2) on top of the body indent
		{"• two two", 3},
		{"1. ord", 3},
		{"Tail.", 1},
	} {
		i := findLine(lines, tc.text)
		if i < 0 {
			t.Fatalf("line with %q not found in:\n%s", tc.text, strings.Join(lines, "\n"))
		}
		if got := leadingSpacesOf(lines[i]); got != margin+tc.indent {
			t.Errorf("%q indent = %d, want %d", tc.text, got, margin+tc.indent)
		}
	}
}

func TestListInsideIndentWrapsInside(t *testing.T) {
	// A long item wraps within the section's reduced width; the
	// continuation line keeps today's alignment (the list's own left
	// edge, which shifts with the section and the inside indent).
	item := "start " + strings.Repeat("word ", 18)
	src := "# Section\n\n- " + item + "\n"
	out := renderPlain(t, src)
	plain := plainish(out.content)
	lines := strings.Split(plain, "\n")
	i := findLine(lines, "• start")
	if i < 0 {
		t.Fatalf("list line not found:\n%s", plain)
	}
	if i+1 >= len(lines) || !strings.Contains(lines[i+1], "word") {
		t.Fatalf("item did not wrap:\n%s", plain)
	}
	if got, want := leadingSpacesOf(lines[i+1]), leadingSpacesOf(lines[i]); got != want {
		t.Errorf("continuation indent = %d, want %d (today's alignment, shifted with the section):\n%s", got, want, plain)
	}
	// The wrapped item stays inside the terminal: no line exceeds the
	// centred margin plus the column width.
	for j, ln := range lines {
		if w := len([]rune(strings.TrimRight(ln, " "))); w > 10+80 {
			t.Errorf("line %d exceeds the column: %d cells", j, w)
		}
	}
}

// --- item 7: H1 in all caps ---

func TestH1AllCaps(t *testing.T) {
	src := "# Mixed Case Title\n\nSome prose with [a link](one.md).\n\n## A Second Level\n\nMore.\n"
	out := renderPlain(t, src)
	plain := plainish(out.content)

	if !strings.Contains(plain, "MIXED CASE TITLE") {
		t.Errorf("H1 not rendered in ALL CAPS: %q", plain)
	}
	if strings.Contains(plain, "Mixed Case Title") {
		t.Errorf("H1 rendered in original case: %q", plain)
	}
	if !strings.Contains(plain, "Some prose with a link.") {
		t.Errorf("prose under the H1 must keep its case: %q", plain)
	}
	if !strings.Contains(plain, "A Second Level") || strings.Contains(plain, "A SECOND LEVEL") {
		// Looked up by text: the H2 prefix may be replaced by a
		// text-sizing marker, but the text itself must keep its case.
		t.Errorf("H2 must not be uppercased: %q", plain)
	}
	// The anchor slug comes from the source text, and the anchor still
	// resolves to the heading line.
	line, ok := out.anchors["mixed-case-title"]
	if !ok {
		t.Fatalf("anchor for the H1 missing: %v", out.anchors)
	}
	i := findLine(strings.Split(plain, "\n"), "MIXED CASE TITLE")
	if line != i {
		t.Errorf("anchor line = %d, want %d", line, i)
	}
}

func TestH1LinkWalkableAndCaps(t *testing.T) {
	// A link inside an H1: the text renders uppercased, the span is
	// located in that form, and the appended (uppercased) destination
	// does not appear.
	src := "# Read [the docs](<docs/with space.md>) now\n\nBody.\n"
	out := renderPlain(t, src)
	plain := plainish(out.content)
	if !strings.Contains(plain, "READ THE DOCS NOW") {
		t.Errorf("H1 link text not uppercased with its heading: %q", plain)
	}
	if strings.Contains(plain, "docs/with space.md") || strings.Contains(plain, "DOCS/WITH%20SPACE.MD") {
		t.Errorf("H1 link destination visible: %q", plain)
	}
	found := false
	for _, l := range out.links {
		if l.dest == "docs/with space.md" && l.text == "THE DOCS" {
			found = true
		}
	}
	if !found {
		t.Errorf("link inside H1 not walkable in rendered case: %v", out.links)
	}
}

// --- item 4+5: full table borders ---

func TestBoxedTableFrame(t *testing.T) {
	src := "# Doc\n\n" +
		"| Book | Author | Chapters |\n|---|---|---:|\n" +
		"| Genesis | Moses | 50 |\n| Exodus | Moses | 40 |\n"
	lines := plainLines(t, src)

	// The normative frame (heavy outer border and header separator, light
	// inner lines), around the cell layout glamour computed — column
	// widths, padding and alignment preserved (the right-aligned column
	// keeps its alignment; the auto-expanded widths keep their padding).
	// The section body indent consumes wrap width, so the resizer's
	// budget is one column narrower and the last expandable column
	// carries the loss.
	want := []string{
		"┏━━━━━━━━━━━━━━━━━━━━━━━━┳━━━━━━━━━━━━━━━━━━━━━━━━┳━━━━━━━━━━━━━━━━━━━━━━━┓",
		"┃ Book                   ┃ Author                 ┃              Chapters ┃",
		"┣━━━━━━━━━━━━━━━━━━━━━━━━╇━━━━━━━━━━━━━━━━━━━━━━━━╇━━━━━━━━━━━━━━━━━━━━━━━┫",
		"┃ Genesis                │ Moses                  │                    50 ┃",
		"┠────────────────────────┼────────────────────────┼───────────────────────┨",
		"┃ Exodus                 │ Moses                  │                    40 ┃",
		"┗━━━━━━━━━━━━━━━━━━━━━━━━┷━━━━━━━━━━━━━━━━━━━━━━━━┷━━━━━━━━━━━━━━━━━━━━━━━┛",
	}
	i := findLine(lines, "Book")
	if i < 1 {
		t.Fatalf("table not found:\n%s", strings.Join(lines, "\n"))
	}
	for j, w := range want {
		got := strings.TrimLeft(lines[i-1+j], " ")
		if got != w {
			t.Errorf("frame line %d:\n got %q\nwant %q", j, got, w)
		}
	}
}

func TestBoxedTableWrappedRows(t *testing.T) {
	// A row whose cell wraps spans several rendered lines; the row
	// separator goes between rows, not between a row's own lines. The
	// frame is checked by rule (junction characters and their
	// alignment), since the exact column widths depend on the resizer.
	src := "# Doc\n\n| Book | Notes | More |\n|---|---|---|\n" +
		"| Genesis | a note that is long enough to wrap inside its column for sure yes | x |\n" +
		"| Exodus | short | y |\n"
	lines := plainLines(t, src)

	top := findLine(lines, "┏")
	bottom := findLine(lines, "┗")
	if top < 0 || bottom <= top {
		t.Fatalf("table frame not found:\n%s", strings.Join(lines, "\n"))
	}
	table := make([]string, 0, bottom-top+1)
	for j := top; j <= bottom; j++ {
		table = append(table, strings.TrimLeft(lines[j], " "))
	}

	// Structural frame: top, header, header separator, the wrapped row
	// (several lines), a row separator, the second row, bottom — in that
	// order, with the normative junction characters. The row's exact
	// wrapping depends on the column widths the renderer computes, so the
	// row separator's line is located rather than assumed.
	rowSep := -1
	for j := 3; j < len(table)-1; j++ {
		if strings.ContainsRune(table[j], '┠') {
			rowSep = j
			break
		}
	}
	if rowSep < 0 {
		t.Fatalf("row separator not found:\n%s", strings.Join(table, "\n"))
	}
	if rowSep < 3+2 {
		t.Errorf("wrapped row spans %d lines, want at least 2:\n%s", rowSep-3, strings.Join(table, "\n"))
	}
	for _, tc := range []struct {
		line int
		pat  string
	}{
		{0, `^┏━+┳━+┳━+┓$`},
		{1, `^┃ Book *┃ Notes *┃ More *┃$`},
		{2, `^┣━+╇━+╇━+┫$`},
		{3, `^┃ Genesis *│ a note.*│ x *┃$`},
		{rowSep, `^┠─+┼─+┼─+┨$`},
		{rowSep + 1, `^┃ Exodus *│ short *│ y *┃$`},
		{len(table) - 1, `^┗━+┷━+┷━+┛$`},
	} {
		if !regexp.MustCompile(tc.pat).MatchString(table[tc.line]) {
			t.Errorf("frame line %d = %q, does not match %s", tc.line, table[tc.line], tc.pat)
		}
	}

	// The junction columns align across every frame line and the cell
	// lines' light separators. (Positions are rune columns — the box
	// characters are multi-byte.)
	junctionsOf := func(line string) []int {
		var js []int
		for k, r := range []rune(line) {
			switch r {
			case '┳', '╇', '┼', '┷':
				js = append(js, k)
			}
		}
		return js
	}
	pipesOf := func(line string) []int {
		var js []int
		for k, r := range []rune(line) {
			if r == '│' {
				js = append(js, k)
			}
		}
		return js
	}
	for _, j := range []int{0, 2, rowSep, len(table) - 1} {
		if !equalInts(junctionsOf(table[j]), junctionsOf(table[0])) {
			t.Errorf("frame line %d junctions %v misaligned with top %v",
				j, junctionsOf(table[j]), junctionsOf(table[0]))
		}
	}
	for _, j := range []int{3, rowSep + 1} {
		if !equalInts(pipesOf(table[j]), junctionsOf(table[0])) {
			t.Errorf("cell line %d pipes %v misaligned with junctions %v",
				j, pipesOf(table[j]), junctionsOf(table[0]))
		}
	}
	for j := 3; j < rowSep; j++ {
		if !equalInts(pipesOf(table[j]), junctionsOf(table[0])) {
			t.Errorf("wrapped cell line %d pipes %v misaligned with junctions %v",
				j, pipesOf(table[j]), junctionsOf(table[0]))
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBoxedTableKeepsClipping(t *testing.T) {
	// A table wider than the available width keeps today's clipping
	// behaviour: every line, frame included, is clipped at the terminal
	// edge; no line exceeds the terminal.
	src := "# Doc\n\n| One | Two | Three |\n|---|---|---|\n" +
		"| " + strings.Repeat("x", 40) + " | " + strings.Repeat("y", 40) + " | " + strings.Repeat("z", 40) + " |\n"
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
		},
		styles: newStyles(true),
		width:  60, // narrower than the table
		height: 40,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md", localPath: "/tmp/nonexistent/test.md"}
	m.setSize(60, 40)
	out, err := glamourRender(m, src)
	if err != nil {
		t.Fatal(err)
	}
	for i, ln := range strings.Split(plainish(out.content), "\n") {
		if w := len([]rune(strings.TrimRight(ln, " "))); w > 60 {
			t.Errorf("line %d exceeds the terminal: %d cells: %q", i, w, ln)
		}
	}
}

// --- style resolution (items 6 and 7 plumbing) ---

// --- link map provenance ---

func TestLinkAfterCodeSegmentLocates(t *testing.T) {
	// The prose after a code block is rendered as its own segment; the
	// link map's line numbers must be shifted into the combined output.
	src := "# Page\n\n```\ncode\n```\n\nAfter [link](after.md).\n"
	out := renderPlain(t, src)
	lines := strings.Split(plainish(out.content), "\n")
	want := findLine(lines, "After link.")
	if want < 0 {
		t.Fatalf("link line not found:\n%s", strings.Join(lines, "\n"))
	}
	if len(out.links) != 1 {
		t.Fatalf("links = %v, want exactly 1", out.links)
	}
	l := out.links[0]
	if l.line != want {
		t.Errorf("link line = %d, want %d (content:\n%s)", l.line, want, strings.Join(lines, "\n"))
	}
	if got := plainish(out.content[l.frags[0].start:l.frags[0].end]); got != "link" {
		t.Errorf("fragment text = %q, want link", got)
	}
}

func TestImagesAreNotWalkableLinks(t *testing.T) {
	// The renderer hyperlinks images and reports them in its link map, but
	// images are not links: only the real link may join the walk.
	src := "An ![diagram](pic.png) image and [a link](one.md).\n"
	out := renderPlain(t, src)
	if len(out.links) != 1 || out.links[0].dest != "one.md" {
		t.Fatalf("links = %+v, want only one.md", out.links)
	}
	plain := plainish(out.content)
	if !strings.Contains(plain, "diagram") {
		t.Errorf("image alt text missing: %q", plain)
	}
	if strings.Contains(plain, "pic.png") {
		t.Errorf("image destination visible: %q", plain)
	}
}

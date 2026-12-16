package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# page\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func implicitDests(links []srcLink) map[string]string {
	out := map[string]string{}
	for _, l := range links {
		if l.implicit {
			out[l.text] = l.dest
		}
	}
	return out
}

func TestImplicitLinksBasic(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "bible-books.md")
	writeFile(t, filepath.Join(dir, "bible-books", "Genesis.md"))
	writeFile(t, filepath.Join(dir, "bible-books", "Books of the Bible", "Jeremiah.md"))
	writeFile(t, filepath.Join(dir, "bible-books", "Books of the Bible", "John.md"))
	writeFile(t, filepath.Join(dir, "bible-books", "Books of the Bible", "John Mark.md"))

	source := "Genesis opens it.\n" +
		"\n" +
		"# Books of the Bible\n" +
		"\n" +
		"Jeremiah wept. jeremiah lowercase does not. Jeremiahs neither.\n" +
		"John Mark and John both appear.\n" +
		"Genesis does not link in this section.\n" +
		"\n" +
		"```\n" +
		"Jeremiah inside the diagram\n" +
		"```\n" +
		"\n" +
		"A `Jeremiah` code span does not link. A [Jeremiah](other.md) explicit text does not either.\n"

	a := analyzeSource(source)
	links := collectLinks(a, source, doc, true)
	got := implicitDests(links)

	if got["Genesis"] != "bible-books/Genesis.md" {
		t.Errorf("Genesis dest = %q, want bible-books/Genesis.md", got["Genesis"])
	}
	if got["Jeremiah"] != "bible-books/Books of the Bible/Jeremiah.md" {
		t.Errorf("Jeremiah dest = %q", got["Jeremiah"])
	}
	if got["John Mark"] != "bible-books/Books of the Bible/John Mark.md" {
		t.Errorf("John Mark dest = %q (longest match should win)", got["John Mark"])
	}
	if got["John"] != "bible-books/Books of the Bible/John.md" {
		t.Errorf("John dest = %q", got["John"])
	}

	// Count Jeremiah occurrences: prose(1) + diagram(1) = 2 implicit.
	n := 0
	for _, l := range links {
		if l.implicit && l.text == "Jeremiah" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("Jeremiah implicit occurrences = %d, want 2", n)
	}
	// jeremiah lowercase and Jeremiahs must not appear.
	for _, l := range links {
		if l.text == "jeremiah" || l.text == "Jeremiahs" {
			t.Errorf("unexpected match %q", l.text)
		}
	}
	// The explicit link is present exactly once, as explicit.
	exp := 0
	for _, l := range links {
		if !l.implicit && l.dest == "other.md" {
			exp++
		}
	}
	if exp != 1 {
		t.Errorf("explicit links to other.md = %d, want 1", exp)
	}
}

func TestImplicitLinksPathCompression(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "notes.md")
	// Path compression: the section path is built only from headings
	// that actually exist — a skipped or missing level contributes no
	// component at all.
	writeFile(t, filepath.Join(dir, "notes", "Deep Section", "Haggai.md"))
	writeFile(t, filepath.Join(dir, "notes", "Top", "Sub Sub", "Zephaniah.md"))

	source := "## Deep Section\n\nHaggai speaks.\n\n# Top\n\n### Sub Sub\n\nZephaniah too.\n"
	a := analyzeSource(source)
	links := collectLinks(a, source, doc, true)
	got := implicitDests(links)
	// H2 with no H1 above it: the path is just the H2's text.
	if got["Haggai"] != "notes/Deep Section/Haggai.md" {
		t.Errorf("Haggai dest = %q", got["Haggai"])
	}
	// H1 then H3: the missing H2 level contributes nothing, and the H3
	// heading itself is the deepest path component.
	if got["Zephaniah"] != "notes/Top/Sub Sub/Zephaniah.md" {
		t.Errorf("Zephaniah dest = %q", got["Zephaniah"])
	}
}

func TestImplicitLinksDisabledAndNoRoot(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "plain.md")
	source := "# Nothing\n\nGenesis\n"
	a := analyzeSource(source)
	if links := collectLinks(a, source, doc, true); len(links) != 0 {
		t.Errorf("no link root: got %d links, want 0", len(links))
	}
	writeFile(t, filepath.Join(dir, "plain", "Nothing", "Genesis.md"))
	src2 := "# Nothing\n\nGenesis\n"
	a2 := analyzeSource(src2)
	if links := collectLinks(a2, src2, doc, false); len(links) != 0 {
		t.Errorf("disabled: got %d links, want 0", len(links))
	}
}

func TestImplicitLinkDestinationNotMatched(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "bible-books.md")
	writeFile(t, filepath.Join(dir, "bible-books", "Books of the Bible", "Genesis.md"))

	// The explicit link's destination contains the candidate string
	// "Genesis"; only the final prose occurrence may match implicitly.
	source := "## Books of the Bible\n" +
		"\n" +
		"- [-> Genesis](<bible-books/Books of the Bible/Genesis.md>)\n" +
		"\n" +
		"Genesis again in prose.\n"
	a := analyzeSource(source)
	links := collectLinks(a, source, doc, true)
	implicit := 0
	for _, l := range links {
		if l.implicit {
			implicit++
			if l.text != "Genesis" {
				t.Errorf("implicit match %q, want Genesis", l.text)
			}
		}
	}
	if implicit != 1 {
		t.Errorf("implicit matches = %d, want exactly 1 (the prose occurrence)", implicit)
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Books of the Bible": "books-of-the-bible",
		"Hello, World!":      "hello-world",
		"Under_score & Co":   "under_score--co",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if !strings.Contains(slugify("Café"), "caf") {
		t.Errorf("slugify should keep letters")
	}
}

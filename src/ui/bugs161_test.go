package ui

import (
	"strings"
	"testing"
)

// v1.6.1 regression tests for the three bugs Paulo enumerated on
// Dec 9, 2026: the empty-alt linked image, the escaped citation
// anchors, and the blockquote wrap shedding a word.

const wikiThumb = "https://upload.wikimedia.org/wikipedia/commons/thumb/7/78/Catania%2C_Basilica_Collegiata_-_panoramio.jpg/250px-Catania%2C_Basilica_Collegiata_-_panoramio.jpg?utm_source=en.wikipedia.org&utm_campaign=parser&utm_content=thumbnail"
const wikiFile = "https://en.wikipedia.org/wiki/File:Catania,_Basilica_Collegiata_-_panoramio.jpg"

// Bug 2: anchor links whose text carries backslash escapes
// ([\[1\]](#cite_note-…)) were never located in the rendered text —
// the extracted text kept the backslashes — so the citations were
// not walkable or clickable.
func TestCitationAnchorLinksAreWalkable(t *testing.T) {
	src := "# Sicilian Baroque\n\n" +
		"Sicilian Baroque is the distinctive form of [Baroque architecture](https://en.wikipedia.org/wiki/Baroque_architecture) in Sicily,[\\[1\\]](#cite_note-FOOTNOTEHauptman200510-1)[\\[2\\]](#cite_note-FOOTNOTELancaster193828-2) off the southern coast of Italy.\n"
	b := renderPlain(t, src)
	byText := map[string]string{}
	for _, l := range b.links {
		byText[l.text] = l.dest
	}
	if got := byText["[1]"]; got != "#cite_note-FOOTNOTEHauptman200510-1" {
		t.Errorf("citation [1] dest = %q, want the cite_note anchor (links: %v)", got, byText)
	}
	if got := byText["[2]"]; got != "#cite_note-FOOTNOTELancaster193828-2" {
		t.Errorf("citation [2] dest = %q, want the cite_note anchor (links: %v)", got, byText)
	}
	if got := byText["Baroque architecture"]; got != "https://en.wikipedia.org/wiki/Baroque_architecture" {
		t.Errorf("https link dest = %q (links: %v)", got, byText)
	}
}

func TestUnescapeMarkdown(t *testing.T) {
	for in, want := range map[string]string{
		`\[1\]`:   "[1]",
		`\*x\*`:   "*x*",
		`a\b`:     `a\b`, // backslash before a letter is literal
		`C:\\tmp`: `C:\tmp`,
		"plain":   "plain",
		`trail\`:  `trail\`,
	} {
		if got := unescapeMarkdown(in); got != want {
			t.Errorf("unescapeMarkdown(%q) = %q, want %q", in, got, want)
		}
	}
}

// Bug 1: a linked image with empty alt rendered as a giant walkable
// link whose text was the image's raw URL — six walk stops for one
// construct (the outer link plus one per wrapped line of the image's
// own hyperlink) — and one fragment's overrun range made the
// underline pass sever an SGR sequence, printing "38;5;252m" as
// text. The construct is an image: none of it is walkable. The URL
// still shows as text, as it does for a bare no-alt image.
func TestLinkedImageNoAltIsNotWalkable(t *testing.T) {
	src := "# Sicilian Baroque\n\n" +
		"[![](" + wikiThumb + ")](" + wikiFile + ")\n\n" +
		"Illustration 1: Sicilian Baroque. [Basilica della Collegiata](https://en.wikipedia.org/wiki/Basilica) in Catania.\n"
	b := renderPlain(t, src)
	for _, l := range b.links {
		if l.dest == wikiThumb || l.dest == wikiFile {
			t.Errorf("image construct produced a walkable link: text=%q dest=%q", l.text, l.dest)
		}
	}
	found := false
	for _, l := range b.links {
		if l.dest == "https://en.wikipedia.org/wiki/Basilica" {
			found = true
		}
	}
	if !found {
		t.Errorf("the prose link was lost; links: %v", b.links)
	}
	plain := buildPlainMap(b.content).plain
	if !strings.Contains(plain, "upload.wikimedia") || !strings.Contains(plain, "utm_content=") {
		t.Errorf("the image URL should still show as text:\n%s", plain)
	}
	styled := styleLinks(b.content, b.links, -1)
	if p := buildPlainMap(styled).plain; strings.Contains(p, "38;5;") {
		t.Errorf("styled output prints an escape tail as text:\n%s", p)
	}
}

// A bare no-alt image keeps its standing behaviour: URL as text, no
// walkable link. A linked image WITH alt text keeps its one real
// link to the outer destination.
func TestImageVariantsUnchanged(t *testing.T) {
	b := renderPlain(t, "![](https://example.com/pic.png)\n")
	if len(b.links) != 0 {
		t.Errorf("bare no-alt image produced links: %v", b.links)
	}
	if p := buildPlainMap(b.content).plain; !strings.Contains(p, "https://example.com/pic.png") {
		t.Errorf("bare no-alt image should show its URL:\n%s", p)
	}

	b = renderPlain(t, "[![Catania cathedral](https://example.com/thumb.png)](https://example.com/file)\n")
	if len(b.links) != 1 || b.links[0].dest != "https://example.com/file" {
		t.Errorf("alt-text linked image links = %v, want one link to the file page", b.links)
	}
}

// Bug 3, at the pager level: a wrapped blockquote on the unindented
// path (no heading in effect) shed a word outside the bar. After the
// fork fix (vendored v2.2.3) every line of the quote keeps its bar.
func TestBlockquoteWrapKeepsBarInPager(t *testing.T) {
	sentence := "The Module 03 speaker said full autonomy \"would predominantly be handled by so-called traditional machine learning\". GenAI's main autonomy role is at the intent and knowledge edges."
	for name, src := range map[string]string{
		"paragraph": "> " + sentence + "\n",
		"list":      "> - " + sentence + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			b := renderPlain(t, src)
			plain := buildPlainMap(b.content).plain
			inQuote := false
			quoteLines := 0
			for _, ln := range strings.Split(plain, "\n") {
				if strings.Contains(ln, "│") {
					inQuote = true
					quoteLines++
				} else if inQuote && strings.TrimSpace(ln) != "" {
					t.Errorf("wrapped fragment escaped the quote: %q", ln)
				}
			}
			if quoteLines < 3 {
				t.Fatalf("expected several quote lines, got %d:\n%s", quoteLines, plain)
			}
		})
	}
}

// The styling pass must never splice inside an escape sequence:
// boundaries inside one snap out of it.
func TestSnapOutOfEscapes(t *testing.T) {
	line := "ab\x1b[38;5;252mcd\x1b[0m"
	// The colour sequence spans [2,13); the reset spans [15,19).
	if s, e := snapOutOfEscapes(line, 5, 12); s != 13 || e != 2 {
		t.Errorf("snap(5,12) = (%d,%d), want (13,2)", s, e)
	}
	if s, e := snapOutOfEscapes(line, 0, 2); s != 0 || e != 2 {
		t.Errorf("snap(0,2) = (%d,%d), want (0,2) — boundaries on a sequence edge stay", s, e)
	}
	if s, e := snapOutOfEscapes(line, 13, 15); s != 13 || e != 15 {
		t.Errorf("snap(13,15) = (%d,%d), want (13,15) — the plain span between sequences stays", s, e)
	}
	osc := "x\x1b]8;;https://example.com\x1b\\y"
	if s, e := snapOutOfEscapes(osc, 3, 10); s != len(osc)-1 || e != 1 {
		t.Errorf("snap OSC(3,10) = (%d,%d), want (%d,1)", s, e, len(osc)-1)
	}
}

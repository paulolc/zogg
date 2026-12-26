package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// B49: the cell-to-HTML emitter merges same-style cells into
// runs with explicit cell widths, escapes HTML, and keeps
// wide graphemes at their terminal width.
func TestPrerenderRowRuns(t *testing.T) {
	runs := rowRuns("ab \x1b[38;5;196mcd\x1b[0m <&> コン😀", nil)
	var texts []string
	total := 0
	for _, r := range runs {
		texts = append(texts, r.text)
		total += r.width
	}
	if got := strings.Join(texts, "|"); got != "ab |cd| <&> コン😀" {
		t.Errorf("runs = %q", got)
	}
	// 3 + 2 + 5 + 4 (two wide kana) + 2 (emoji) cells.
	if total != 16 {
		t.Errorf("total width = %d, want 16", total)
	}
	// 256-colour red through amberscale: level 8.
	if runs[1].class != "f8" {
		t.Errorf("red run class = %q, want f8", runs[1].class)
	}
}

// B49: amberscale port — luminance, gamma, foreground floor,
// basic colours to theme levels, bold brightens basic and
// default but not explicit colours, reverse swaps.
func TestPrerenderPhosphor(t *testing.T) {
	if got := phosphorLevel(255, 255, 255, false); got != 20 {
		t.Errorf("white fg level = %d, want 20", got)
	}
	if got := phosphorLevel(0, 0, 0, false); got != 5 {
		t.Errorf("black fg level = %d, want 5 (0.25 floor)", got)
	}
	if got := phosphorLevel(0, 0, 0, true); got != 0 {
		t.Errorf("black bg level = %d, want 0 (no floor)", got)
	}
	// Pure red luma 0.2126, gamma 0.6 -> ~0.395 -> level 8.
	if got := phosphorLevel(255, 0, 0, false); got != 8 {
		t.Errorf("red fg level = %d, want 8", got)
	}
	if r, g, b := palette256(196); r != 255 || g != 0 || b != 0 {
		t.Errorf("palette256(196) = %d,%d,%d, want 255,0,0", r, g, b)
	}
	if r, g, b := palette256(240); r != 88 || g != 88 || b != 88 {
		t.Errorf("palette256(240) = %d,%d,%d, want 88,88,88", r, g, b)
	}
	// Ramp stops land on their levels exactly.
	amber := phosphorThemes["amber"]
	if rampColor(amber, levelBG) != amber.bg ||
		rampColor(amber, levelNormal) != amber.normal ||
		rampColor(amber, levelBold) != amber.bold ||
		rampColor(amber, 20) != amber.pale {
		t.Errorf("amber ramp stops drifted: %s %s %s %s",
			rampColor(amber, 0), rampColor(amber, 11),
			rampColor(amber, 16), rampColor(amber, 20))
	}

	cases := []struct {
		style uv.Style
		want  string
	}{
		{uv.Style{}, "f11"},                                              // default fg, page bg
		{uv.Style{Attrs: uv.AttrBold}, "f16"},                            // bare bold is bright
		{uv.Style{Fg: ansi.Red}, "f11"},                                  // basic -> normal
		{uv.Style{Fg: ansi.Red, Attrs: uv.AttrBold}, "f16"},              // bold basic -> bright
		{uv.Style{Fg: ansi.BrightRed}, "f16"},                            // bright basic -> bold
		{uv.Style{Fg: ansi.Black}, "f0"},                                 // black is the background
		{uv.Style{Fg: ansi.Black, Attrs: uv.AttrBold}, "f16"},            // bright black is bold
		{uv.Style{Bg: ansi.Blue}, "f11 b11"},                             // basic bg -> normal
		{uv.Style{Attrs: uv.AttrReverse}, "f0 b11"},                      // reverse swaps defaults
		{uv.Style{Fg: ansi.IndexedColor(196)}, "f8"},                     // 256-colour via amberscale
		{uv.Style{Fg: ansi.IndexedColor(196), Attrs: uv.AttrBold}, "f8"}, // bold leaves explicit colour
		{uv.Style{Fg: ansi.RGBColor{R: 255}}, "f8"},                      // truecolour via amberscale
		{uv.Style{Underline: uv.UnderlineSingle}, "f11 ul1"},
		{uv.Style{Attrs: uv.AttrItalic | uv.AttrStrikethrough}, "f11 ul0st it"},
		{uv.Style{Attrs: uv.AttrFaint}, "f11 dim"},
	}
	for _, tc := range cases {
		if got := cellClass(tc.style); got != tc.want {
			t.Errorf("cellClass(%+v) = %q, want %q", tc.style, got, tc.want)
		}
	}
}

func writePrerenderFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"index.md": `---
title: Fixture Home
description: Fixture description.
---

# Fixture Home

A [linked page](sub/page.md#details), an
[external](https://example.com) link, an [anchor](#fixture-home),
an image ![alt text](pic.png), a sidenote[^n1], and
<angle> & ampersand.

[^n1]: Endnote body text.

<details>
<summary>Folded summary</summary>

Fold body, unfolded in the prerender.

</details>
`,
		"sub/page.md": "# Linked Page\n\nBack [home](../index.md).\n\n## Details\n\nDetail text.\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func prerenderFixture(t *testing.T) (string, string, string) {
	t.Helper()
	src := writePrerenderFixture(t)
	out := filepath.Join(t.TempDir(), "out")
	cfg := Config{GlamourStyle: "dark", GlamourMaxWidth: 80, Version: "2.17.0"}
	written, err := Prerender(cfg, filepath.Join(src, "index.md"),
		PrerenderOptions{OutputDir: out})
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 2 {
		t.Fatalf("written = %v, want entry plus linked page", written)
	}
	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(out, "sub", "page.html"))
	if err != nil {
		t.Fatal(err)
	}
	return out, string(index), string(page)
}

// B49: the whole linked set in one pass, hrefs rewritten to
// .html siblings, heading ids, TOC anchors, endnotes,
// unfolded folds, images as link text, no JavaScript.
func TestPrerenderLinkedSet(t *testing.T) {
	_, index, page := prerenderFixture(t)

	for _, want := range []string{
		"<title>Fixture Home</title>",
		`<meta name="description" content="Fixture description.">`,
		`<meta property="og:title" content="Fixture Home">`,
		`href="sub/page.html#details"`,             // internal link rewritten, fragment kept
		`href="https://example.com"`,               // external untouched
		`href="#fixture-home"`,                     // anchor untouched
		`href="pic.png"`,                           // image as link text
		`href="#zogg-endnote-1"`,                   // sidenote marker to endnote
		"Endnote body text.",                       // endnote present
		"Fold body, unfolded",                      // folds unfolded
		`id="fixture-home"`,                        // heading id from anchor map
		`<a href="#fixture-home">Fixture Home</a>`, // TOC anchor
		"&amp; ampersand",                          // escaped
		`data-theme="amber"`,
		`src:url("fonts/berkeley-mono-variable.woff2")`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	if strings.Contains(index, "<script") {
		t.Error("index.html contains JavaScript")
	}
	if strings.Contains(index, "\x1b]66") || strings.Contains(index, "\x1b") {
		t.Error("index.html contains escape sequences (OSC 66 or raw ANSI)")
	}
	for _, want := range []string{
		`href="../index.html"`, // relative path preserved upward
		`id="details"`,
		`src:url("../fonts/berkeley-mono-variable.woff2")`, // font resolves from subdir
	} {
		if !strings.Contains(page, want) {
			t.Errorf("sub/page.html missing %q", want)
		}
	}
}

// B49: deterministic output — same input, same bytes.
func TestPrerenderDeterministic(t *testing.T) {
	src := writePrerenderFixture(t)
	cfg := Config{GlamourStyle: "dark", GlamourMaxWidth: 80, Version: "2.17.0"}
	var pages []string
	for i := 0; i < 2; i++ {
		out := filepath.Join(t.TempDir(), "out")
		if _, err := Prerender(cfg, filepath.Join(src, "index.md"),
			PrerenderOptions{OutputDir: out}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(out, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, string(data))
	}
	if pages[0] != pages[1] {
		t.Error("prerender output differs between runs")
	}
}

// B49: theme selection and validation.
func TestPrerenderTheme(t *testing.T) {
	src := writePrerenderFixture(t)
	cfg := Config{GlamourStyle: "dark", GlamourMaxWidth: 80}
	out := filepath.Join(t.TempDir(), "out")
	if _, err := Prerender(cfg, filepath.Join(src, "index.md"),
		PrerenderOptions{OutputDir: out, Theme: "green"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `data-theme="green"`) {
		t.Error("green theme not selected")
	}
	if _, err := Prerender(cfg, filepath.Join(src, "index.md"),
		PrerenderOptions{OutputDir: out, Theme: "chartreuse"}); err == nil {
		t.Error("unknown theme accepted")
	}
}

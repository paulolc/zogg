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
	runs := rowRuns("ab \x1b[38;5;196mcd\x1b[0m <&> コン😀", nil, true)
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
		`src:url("fonts/berkeley-mono-variable.woff2")`,
		`src:url("fonts/jetbrains-mono-variable.woff2")`,
		`font-family:"Berkeley Mono","JetBrains Mono"`,
		`background:#000000`, // untinted default: xterm.js background
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	if strings.Contains(index, "data-tint") {
		t.Error("untinted index.html carries a data-tint")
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
		`src:url("../fonts/jetbrains-mono-variable.woff2")`,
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

// v2.17.1: tint selection and validation. No tint is
// untinted full colour; an unknown tint errors.
func TestPrerenderTint(t *testing.T) {
	src := writePrerenderFixture(t)
	cfg := Config{GlamourStyle: "dark", GlamourMaxWidth: 80}
	out := filepath.Join(t.TempDir(), "out")
	if _, err := Prerender(cfg, filepath.Join(src, "index.md"),
		PrerenderOptions{OutputDir: out, Tint: "green"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `data-tint="green"`) {
		t.Error("green tint not selected")
	}
	if !strings.Contains(string(data), "--p11:#00c853") {
		t.Error("green tint variables not on :root")
	}
	if _, err := Prerender(cfg, filepath.Join(src, "index.md"),
		PrerenderOptions{OutputDir: out, Tint: "chartreuse"}); err == nil {
		t.Error("unknown tint accepted")
	}
}

// v2.17.1/v2.17.2: untinted colour resolution — xterm.js
// palette, exact indexed/truecolour passthrough, bold as
// font-weight (brightening basic foregrounds), reverse
// swaps resolved defaults.
func TestPrerenderUntinted(t *testing.T) {
	cases := []struct {
		style     uv.Style
		wantClass string
		wantStyle string
	}{
		{uv.Style{}, "", ""}, // defaults need no declarations
		{uv.Style{Attrs: uv.AttrBold}, "bold", ""},
		{uv.Style{Fg: ansi.Red}, "", "color:#cc0000;"},
		{uv.Style{Fg: ansi.Red, Attrs: uv.AttrBold}, "bold", "color:#ef2929;"},
		{uv.Style{Fg: ansi.BrightRed}, "", "color:#ef2929;"},
		{uv.Style{Fg: ansi.Black}, "", "color:#2e3436;"},
		{uv.Style{Bg: ansi.Blue}, "", "background:#3465a4;"},
		{uv.Style{Attrs: uv.AttrReverse}, "", "color:#000000;background:#d0d0d0;"},
		// Explicit brightest white is not the page default
		// (#d0d0d0), so it is always declared (v2.17.2).
		{uv.Style{Fg: ansi.RGBColor{R: 0xff, G: 0xff, B: 0xff}}, "", "color:#ffffff;"},
		{uv.Style{Fg: ansi.IndexedColor(196)}, "", "color:#ff0000;"},
		{uv.Style{Fg: ansi.IndexedColor(240)}, "", "color:#585858;"},
		{uv.Style{Fg: ansi.RGBColor{R: 0x12, G: 0x34, B: 0x56}}, "", "color:#123456;"},
		{uv.Style{Underline: uv.UnderlineSingle, UnderlineColor: ansi.Green}, "ul1", "--tdc:#4e9a06;"},
		{uv.Style{Attrs: uv.AttrItalic | uv.AttrFaint}, "it dim", ""},
	}
	for _, tc := range cases {
		class, style := cellStyleUntinted(tc.style)
		if class != tc.wantClass || style != tc.wantStyle {
			t.Errorf("cellStyleUntinted(%+v) = %q, %q; want %q, %q",
				tc.style, class, style, tc.wantClass, tc.wantStyle)
		}
	}
	if got := xtermIndexedHex(16); got != "#000000" {
		t.Errorf("xtermIndexedHex(16) = %q, want #000000", got)
	}
	if got := xtermIndexedHex(231); got != "#ffffff" {
		t.Errorf("xtermIndexedHex(231) = %q, want #ffffff", got)
	}
}

// v2.17.1: the medium triangles substitute to the black
// triangles in HTML only, at the same one-cell width, in
// both colour modes; block chars beside them keep their
// columns.
func TestPrerenderTriangles(t *testing.T) {
	for _, tinted := range []bool{true, false} {
		runs := rowRuns("⏵─⏷│▶▼", nil, tinted)
		var text strings.Builder
		total := 0
		for _, r := range runs {
			text.WriteString(r.text)
			total += r.width
		}
		if text.String() != "▶─▼│▶▼" {
			t.Errorf("tinted=%v triangles = %q, want ▶─▼│▶▼", tinted, text.String())
		}
		if total != 6 {
			t.Errorf("tinted=%v width = %d, want 6", tinted, total)
		}
	}
}

// v2.17.3: one scroller, the page. No overflow container
// around the document (nested scrollbars captured the
// wheel); layout max-content centred with a reachable left
// edge; TOC sticky top and left.
func TestPrerenderOneScroller(t *testing.T) {
	_, index, _ := prerenderFixture(t)
	for _, want := range []string{
		".zogg-layout{display:flex;justify-content:center;align-items:flex-start;gap:4ch;padding:1em 0;width:max-content;min-width:100%;margin-inline:auto}",
		".zogg-toc{position:sticky;top:1em;left:0;z-index:1;background:#000000;",
		".zogg-doc{width:max-content;",
		"scroll-margin-top:1em",
		"<main><div class=\"zogg-doc\">",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	for _, banned := range []string{"zogg-scroll", "overflow-x:auto"} {
		if strings.Contains(index, banned) {
			t.Errorf("index.html still contains %q (nested scroller)", banned)
		}
	}
}

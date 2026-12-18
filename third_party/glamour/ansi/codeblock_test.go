package ansi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// chromaTestStyle returns a style whose code blocks differ only in the color
// given to every token, by way of the chroma text and name entries.
func chromaTestStyle(color string) StyleConfig {
	var s StyleConfig
	s.CodeBlock.Chroma = &Chroma{}
	s.CodeBlock.Chroma.Text.Color = &color
	s.CodeBlock.Chroma.Name.Color = &color
	return s
}

func renderCodeBlock(s StyleConfig) (string, error) {
	md := goldmark.New()
	ar := NewRenderer(Options{WordWrap: 80, Styles: s})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

	var buf bytes.Buffer
	err := md.Convert([]byte("```go\nfmt.Println(x)\n```\n"), &buf)
	return buf.String(), err
}

// TestCodeBlockChromaStyleIsPerRender renders the same code block with
// different chroma styles in one process. Each render must carry its own
// colors, not those of whichever style was rendered first.
func TestCodeBlockChromaStyleIsPerRender(t *testing.T) {
	// terminal256 writes #ff0000 as color 196 and #00ff00 as color 46.
	red := chromaTestStyle("#ff0000")
	green := chromaTestStyle("#00ff00")

	for i, tc := range []*struct {
		name string
		s    StyleConfig
		has  string
		not  string
	}{
		{"red first", red, "38;5;196", "38;5;46"},
		{"green second", green, "38;5;46", "38;5;196"},
		{"red again", red, "38;5;196", "38;5;46"},
	} {
		got, err := renderCodeBlock(tc.s)
		if err != nil {
			t.Fatalf("%d %s: %v", i, tc.name, err)
		}
		if !strings.Contains(got, tc.has) {
			t.Errorf("%d %s: no %q in %q", i, tc.name, tc.has, got)
		}
		if strings.Contains(got, tc.not) {
			t.Errorf("%d %s: found %q from another style in %q", i, tc.name, tc.not, got)
		}
	}
}

// TestCodeBlockChromaStyleBadColor checks that a chroma color chroma cannot
// parse is returned as an error and does not panic. An ANSI number or a color
// name is valid elsewhere in a style, but not in a chroma section.
func TestCodeBlockChromaStyleBadColor(t *testing.T) {
	// A good style first, so that the bad one is not the first of the process.
	if _, err := renderCodeBlock(chromaTestStyle("#ff0000")); err != nil {
		t.Fatal(err)
	}

	for _, color := range []string{"203", "red", "#ggg"} {
		t.Run(color, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic: %v", r)
				}
			}()
			if _, err := renderCodeBlock(chromaTestStyle(color)); err == nil {
				t.Error("no error for a color chroma cannot parse")
			}
		})
	}
}

// TestCodeBlockBackgroundApplied (fork v2.2.6): a stylesheet
// code block background — outer background_color and
// chroma.background.background_color — reaches the rendered
// code lines. Chroma's terminal formatters clear the
// Background pseudo-token, so the background must be
// propagated into the token entries.
func TestCodeBlockBackgroundApplied(t *testing.T) {
	bg := "#f3f3f3"
	// terminal256 writes #f3f3f3 as background color 255.
	for _, tc := range []struct {
		name  string
		style func() StyleConfig
	}{
		{"chroma background", func() StyleConfig {
			s := chromaTestStyle("#d0d0d0")
			s.CodeBlock.Chroma.Background.BackgroundColor = &bg
			return s
		}},
		{"outer background", func() StyleConfig {
			s := chromaTestStyle("#d0d0d0")
			s.CodeBlock.BackgroundColor = &bg
			return s
		}},
		{"outer background with theme", func() StyleConfig {
			var s StyleConfig
			s.CodeBlock.Theme = "dracula"
			s.CodeBlock.BackgroundColor = &bg
			return s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderCodeBlock(tc.style())
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "48;5;255") {
				t.Errorf("no background SGR 48;5;255 in %q", got)
			}
		})
	}

	// No background in the stylesheet: none invented.
	got, err := renderCodeBlock(chromaTestStyle("#d0d0d0"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "48;") {
		t.Errorf("background SGR invented in %q", got)
	}
}

// TestCodeBlockBackgroundFill (fork v2.2.8, replacing the
// v2.2.7 framed panel): a stylesheet background fills every
// cell of every block line to the block width, with no
// frame characters.
func TestCodeBlockBackgroundFill(t *testing.T) {
	bg := "#434343"
	var s StyleConfig
	s.CodeBlock.BackgroundColor = &bg
	s.CodeBlock.Chroma = &Chroma{}
	out, err := renderCodeBlock(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"╭", "╮", "╰", "╯"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("frame character %q in %q", unwanted, out)
		}
	}
	if !strings.Contains(out, "48;2;67;67;67") {
		t.Errorf("background SGR missing in %q", out)
	}
	// No background: upstream rendering, no fill invented.
	out, err = renderCodeBlock(chromaTestStyle("#ff0000"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "48;") {
		t.Errorf("background invented in %q", out)
	}
}

// TestCodeBlockBackgroundEveryLine (fork v2.2.9): a plain
// fence is one chroma token, so the highlighter emits its
// SGR once for the whole block. Every rendered line must
// nevertheless carry the background before its first
// glyph, or a consumer painting lines independently shows
// lines after the first on the default ground.
func TestCodeBlockBackgroundEveryLine(t *testing.T) {
	bg := "#434343"
	var s StyleConfig
	s.CodeBlock.BackgroundColor = &bg
	s.CodeBlock.Chroma = &Chroma{}
	md := goldmark.New()
	ar := NewRenderer(Options{WordWrap: 80, Styles: s})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))
	var buf bytes.Buffer
	src := "```\n┌────┐\n│ aa │\n└────┘\n```\n"
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatal(err)
	}
	for _, ln := range strings.Split(buf.String(), "\n") {
		plain := ln
		for strings.Contains(plain, "\x1b[") {
			i := strings.Index(plain, "\x1b[")
			j := strings.Index(plain[i:], "m")
			if j < 0 {
				break
			}
			plain = plain[:i] + plain[i+j+1:]
		}
		if !strings.ContainsAny(plain, "┌│└") {
			continue
		}
		bgAt := strings.Index(ln, "48;")
		glyphAt := strings.IndexAny(ln, "┌│└")
		if bgAt < 0 || bgAt > glyphAt {
			t.Errorf("line lacks background before first glyph: %q", ln)
		}
	}
}

// TestCodeBlockPadding (fork v2.2.10): 1-char padding all
// around code blocks — blank line above and below, one
// space either side — background-coloured when a
// background is set.
func TestCodeBlockPadding(t *testing.T) {
	if got, want := padCodeBlock("aa\nb\n"), "\n aa \n b \n\n"; got != want {
		t.Errorf("padCodeBlock = %q, want %q", got, want)
	}
	bg := "#434343"
	var s StyleConfig
	s.CodeBlock.BackgroundColor = &bg
	s.CodeBlock.Chroma = &Chroma{}
	out, err := renderCodeBlock(s)
	if err != nil {
		t.Fatal(err)
	}
	// The padding blank lines carry the background fill.
	if !strings.Contains(out, "48;2;67;67;67") {
		t.Errorf("background SGR missing in %q", out)
	}
}

// TestExpandCodeTabs (fork v2.2.11; zogg v2.9.9): tabs
// expand to 8-cell stops from the code line's start,
// escape sequences uncounted, so measured width equals
// painted width and the background edge is straight.
func TestExpandCodeTabs(t *testing.T) {
	if got, want := expandCodeTabs("\tx\n"), "        x\n"; got != want {
		t.Errorf("leading tab = %q, want %q", got, want)
	}
	if got, want := expandCodeTabs("ab\tc"), "ab      c"; got != want {
		t.Errorf("mid tab = %q, want %q", got, want)
	}
	// SGR sequences do not advance the column; the
	// expansion spaces inherit the active state.
	if got, want := expandCodeTabs("\x1b[31mab\tc\x1b[0m"),
		"\x1b[31mab      c\x1b[0m"; got != want {
		t.Errorf("styled tab = %q, want %q", got, want)
	}
	if got := expandCodeTabs("no tabs"); got != "no tabs" {
		t.Errorf("tab-free line changed: %q", got)
	}
	// A rendered tabbed block: no tab survives, every
	// background line the same width.
	bg := "#434343"
	var s StyleConfig
	s.CodeBlock.BackgroundColor = &bg
	s.CodeBlock.Chroma = &Chroma{}
	md := goldmark.New()
	ar := NewRenderer(Options{WordWrap: 80, Styles: s})
	md.SetRenderer(renderer.NewRenderer(
		renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))
	var buf bytes.Buffer
	src := "```go\nfunc f() {\n\treturn someLongCall(argumentOne, argumentTwo)\n\t}\n}\n```\n"
	if err := md.Convert([]byte(src), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\t") {
		t.Errorf("tab survived rendering: %q", buf.String())
	}
	widths := map[int]bool{}
	for _, ln := range strings.Split(buf.String(), "\n") {
		if strings.Contains(ln, "48;") {
			widths[ansi.StringWidth(ln)] = true
		}
	}
	if len(widths) != 1 {
		t.Errorf("background line widths ragged: %v", widths)
	}
}

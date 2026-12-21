package ui

import (
	"strings"
	"testing"
)

func TestGlamourRenderTextSizing(t *testing.T) {
	t.Setenv("ZOGG_TEXT_SIZING", "on")

	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
		},
		styles: newStyles(true),
		width:  80,
		height: 24,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md"}
	m.setSize(80, 24)

	out, err := glamourRender(m, "# Hello\n\n## World\n")
	if err != nil {
		t.Fatal(err)
	}
	// The dark style's H1 has a background color, which renders broken when
	// scaled, so it is left at normal size. H1 renders in ALL CAPS
	// (v1.2.0).
	if strings.Contains(out.content, "\x1b]66;s=3;") {
		t.Errorf("expected H1 with background to not be scaled, got %q", out.content)
	}
	if !strings.Contains(out.content, "HELLO") {
		t.Errorf("expected H1 text in ALL CAPS in pager output, got %q", out.content)
	}
	if !strings.Contains(out.content, "\x1b]66;s=2;World\x1b\\") {
		t.Errorf("expected H2 at 2x scale in pager output, got %q", out.content)
	}
	if strings.Contains(out.content, "\x1b]6666;") {
		t.Errorf("expected no leftover markers in pager output, got %q", out.content)
	}
}

func TestCentredIndent(t *testing.T) {
	tt := []struct {
		name      string
		termWidth int
		textWidth int
		maxIndent int
		want      int
	}{
		{
			// Terminal wider than the text, the cap not reached: the
			// indent is half the difference.
			name: "cap not reached", termWidth: 120, textWidth: 80, maxIndent: 50, want: 20,
		},
		{
			// Half the difference passes the default cap: the indent
			// equals the configured max.
			name: "default cap reached", termWidth: 300, textWidth: 80, maxIndent: 50, want: 50,
		},
		{
			// A terminal narrower than the text column: flush left.
			name: "terminal narrower than text", termWidth: 60, textWidth: 80, maxIndent: 50, want: 0,
		},
		{
			// A terminal exactly the text width: nothing to centre.
			name: "terminal exactly text width", termWidth: 80, textWidth: 80, maxIndent: 50, want: 0,
		},
		{
			// An odd surplus rounds down.
			name: "odd surplus rounds down", termWidth: 85, textWidth: 80, maxIndent: 50, want: 2,
		},
		{
			// A non-default cap below half the difference.
			name: "non-default cap", termWidth: 200, textWidth: 80, maxIndent: 12, want: 12,
		},
		{
			// A non-default cap above half the difference: half the
			// difference wins.
			name: "non-default cap not reached", termWidth: 100, textWidth: 80, maxIndent: 30, want: 10,
		},
		{
			// A zero cap disables centring altogether.
			name: "zero cap", termWidth: 200, textWidth: 80, maxIndent: 0, want: 0,
		},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			if got := centredIndent(tc.termWidth, tc.textWidth, tc.maxIndent); got != tc.want {
				t.Errorf("centredIndent(%d, %d, %d) = %d, want %d",
					tc.termWidth, tc.textWidth, tc.maxIndent, got, tc.want)
			}
		})
	}
}

func TestPagerCentredIndentCapped(t *testing.T) {
	// A 300-col terminal with the 80-col column would centre at indent
	// (300-80)/2 = 110; the cap must hold the margin down. Every
	// rendered line carries the margin prefix, and a blank line is the
	// prefix alone — so a line of exactly the margin proves the cap.
	render := func(maxIndent uint) string {
		t.Helper()
		common := &commonModel{
			cfg: Config{
				GlamourEnabled:  true,
				GlamourStyle:    "dark",
				GlamourMaxWidth: 80,
				MaxIndent:       maxIndent,
			},
			styles: newStyles(true),
			width:  300,
			height: 24,
		}
		m := newPagerModel(common)
		m.currentDocument = markdown{Note: "test.md"}
		m.setSize(300, 24)
		out, err := glamourRender(m, "# Hello\n\nSome prose.\n")
		if err != nil {
			t.Fatal(err)
		}
		return out.content
	}

	for _, tc := range []struct {
		maxIndent int
	}{
		{50}, // the default cap
		{12}, // a non-default cap
	} {
		margin := strings.Repeat(" ", tc.maxIndent+textGutter)
		lines := strings.Split(render(uint(tc.maxIndent)), "\n") //nolint:gosec
		exactBlank := false
		for i, ln := range lines {
			plain := buildPlainMap(ln).plain
			if !strings.HasPrefix(plain, margin) {
				t.Fatalf("max-indent %d: line %d lacks the margin prefix: %q", tc.maxIndent, i, plain)
			}
			if plain == margin {
				exactBlank = true
			}
		}
		if !exactBlank {
			t.Errorf("max-indent %d: no line is the margin alone, so the margin is not exactly %d",
				tc.maxIndent, tc.maxIndent)
		}
	}
}

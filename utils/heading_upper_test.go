package utils

import (
	"os"
	"path/filepath"
	"testing"
)

// Tests for HeadingUpperFlags (design B1, v1.9.2): the flags
// mirror glamour's heading-style cascade — the per-level
// block's `upper` wins over the base heading block's.

func writeStyle(t *testing.T, json string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "style.json")
	if err := os.WriteFile(path, []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHeadingUpperFlagsBaseUppercasesAllLevels(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t, `{"heading": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if !flags[level] {
			t.Errorf("level %d: upper = false, want true (base heading upper)", level)
		}
	}
}

func TestHeadingUpperFlagsPerLevelOverrideWins(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t,
		`{"heading": {"upper": true}, "h2": {"upper": false}, "h4": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	if flags[2] {
		t.Error("level 2: the per-level upper:false must win over the base upper:true")
	}
	for _, level := range []int{1, 3, 4, 5, 6} {
		if !flags[level] {
			t.Errorf("level %d: upper = false, want true", level)
		}
	}
}

func TestHeadingUpperFlagsSingleLevelOnly(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t, `{"h3": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if got := flags[level]; got != (level == 3) {
			t.Errorf("level %d: upper = %v, want %v", level, got, level == 3)
		}
	}
}

func TestHeadingUpperFlagsBuiltinStyles(t *testing.T) {
	// The built-in styles set no heading `upper`; the pager's
	// H1 uppercase comes from the renderer option, not the
	// style, and is modelled by the caller.
	flags, err := HeadingUpperFlags("dark")
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if flags[level] {
			t.Errorf("level %d: dark style upper = true, want false", level)
		}
	}
}

// TestDefaultHeadingBold (v2.4.5): with an empty stylesheet
// headings get bold and no foreground colour — the terminal
// default shows. A stylesheet-specified heading colour
// (Paulo's amber) and an explicit bold:false win untouched.
func TestDefaultHeadingBold(t *testing.T) {
	cfg, err := styleConfigFor(writeStyle(t, `{}`), false)
	if err != nil {
		t.Fatal(err)
	}
	for level, block := range map[int]struct {
		bold  *bool
		color *string
	}{
		1: {cfg.H1.Bold, cfg.H1.Color}, 2: {cfg.H2.Bold, cfg.H2.Color},
		3: {cfg.H3.Bold, cfg.H3.Color}, 6: {cfg.H6.Bold, cfg.H6.Color},
	} {
		if block.bold == nil || !*block.bold {
			t.Errorf("empty stylesheet h%d bold = %v, want true", level, block.bold)
		}
		if block.color != nil {
			t.Errorf("empty stylesheet h%d colour = %q, want none (default fg)",
				level, *block.color)
		}
	}
	if cfg.Heading.Color != nil {
		t.Errorf("empty stylesheet heading colour = %q, want none",
			*cfg.Heading.Color)
	}

	amber, err := styleConfigFor(writeStyle(t,
		`{"heading": {"upper": true, "color": "214"}, "h2": {"bold": false}}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if amber.Heading.Color == nil || *amber.Heading.Color != "214" {
		t.Errorf("amber heading colour = %v, want 214 preserved", amber.Heading.Color)
	}
	if amber.H2.Bold == nil || *amber.H2.Bold {
		t.Errorf("explicit bold:false overridden: %v", amber.H2.Bold)
	}
	if amber.H1.Bold == nil || !*amber.H1.Bold {
		t.Errorf("unspecified bold with amber colour = %v, want true", amber.H1.Bold)
	}
}

// Package utils provides utility functions.
package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/mitchellh/go-homedir"
)

// RemoveFrontmatter removes the front matter header of a markdown file.
func RemoveFrontmatter(content []byte) []byte {
	if frontmatterBoundaries := detectFrontmatter(content); frontmatterBoundaries[0] == 0 {
		return content[frontmatterBoundaries[1]:]
	}
	return content
}

var yamlPattern = regexp.MustCompile(`(?m)^---\r?\n(\s*\r?\n)?`)

func detectFrontmatter(c []byte) []int {
	if matches := yamlPattern.FindAllIndex(c, 2); len(matches) > 1 {
		return []int{matches[0][0], matches[1][1]}
	}
	return []int{-1, -1}
}

// ExpandPath expands tilde and all environment variables from the given path.
func ExpandPath(path string) string {
	s, err := homedir.Expand(path)
	if err == nil {
		return os.ExpandEnv(s)
	}
	return os.ExpandEnv(path)
}

// WrapCodeBlock wraps a string in a code block with the given language.
func WrapCodeBlock(s, language string) string {
	return "```" + language + "\n" + s + "```"
}

var markdownExtensions = []string{
	".md", ".mdown", ".mkdn", ".mkd", ".markdown",
}

// IsMarkdownFile returns whether the filename has a markdown extension.
func IsMarkdownFile(filename string) bool {
	ext := filepath.Ext(filename)

	if ext == "" {
		// By default, assume it's a markdown file.
		return true
	}

	for _, v := range markdownExtensions {
		if strings.EqualFold(ext, v) {
			return true
		}
	}

	// Has an extension but not markdown
	// so assume this is a code file.
	return false
}

var htmlExtensions = []string{".html", ".htm", ".xhtml"}

// IsHTMLFile returns whether the filename has an HTML
// extension (.html/.htm/.xhtml, any case): a local HTML
// file opens through the same conversion route as a web
// page (v2.9.3).
func IsHTMLFile(filename string) bool {
	ext := filepath.Ext(filename)
	for _, v := range htmlExtensions {
		if strings.EqualFold(ext, v) {
			return true
		}
	}
	return false
}

// GlamourStyleForPager is GlamourStyle as used by the TUI pager, with one
// change: the code block's own margin is removed, so code starts at the
// same left edge as prose (the document margin still applies to both).
// zogg's centred column depends on that shared edge (design F3). The
// CLI print path keeps GlamourStyle unchanged.
func GlamourStyleForPager(style string) glamour.TermRendererOption {
	return pagerStyle(style, false)
}

// GlamourStyleForPagerDiagram is GlamourStyleForPager for a
// diagram rendered by the external mermaid renderer (v2.4.7,
// Paulo Dec 13, 2026): the stylesheet's code_block style does
// not apply to externally rendered diagrams, and the diagram
// text takes the terminal's default colours, independent of
// code blocks. The document margin stays, so the diagram
// aligns with the prose; only colour-bearing properties go.
func GlamourStyleForPagerDiagram(style string) glamour.TermRendererOption {
	return pagerStyle(style, true)
}

func pagerStyle(style string, diagram bool) glamour.TermRendererOption {
	return func(tr *glamour.TermRenderer) error {
		styleConfig, err := styleConfigFor(style, false)
		if err != nil {
			return err
		}
		if TextSizingEnabled() {
			AddHeadingSizeMarkers(&styleConfig)
		}
		zero := uint(0)
		styleConfig.CodeBlock.Margin = &zero
		if diagram {
			styleConfig.CodeBlock = ansi.StyleCodeBlock{}
			styleConfig.CodeBlock.Margin = &zero
			styleConfig.Document.Color = nil
			styleConfig.Document.BackgroundColor = nil
		}
		if err := glamour.WithStyles(styleConfig)(tr); err != nil {
			return fmt.Errorf("glamour: error applying styles: %w", err)
		}
		return nil
	}
}

// DocumentMargin reports the document margin (cells on each
// side) of the style the pager renders with, zero when the
// style sets none. The wide-table width arithmetic (v2.4.7)
// needs it: a table's available width is the column width
// less the section indent and both document margins.
func DocumentMargin(style string) (int, error) {
	cfg, err := styleConfigFor(style, false)
	if err != nil {
		return 0, err
	}
	if cfg.Document.Margin == nil {
		return 0, nil
	}
	return int(*cfg.Document.Margin), nil //nolint:gosec // style margins are small
}

// LinkUnderline reports whether links carry the resting
// underline (v2.6.0): true unless the style's link block sets
// "underline": false explicitly. Absent or true keeps the
// underline affordance; a stylesheet that turns it off is
// respected by the pager painting.
func LinkUnderline(style string) bool {
	cfg, err := styleConfigFor(style, false)
	if err != nil {
		return true
	}
	return cfg.Link.Underline == nil || *cfg.Link.Underline
}

// LinkTextStyleANSI returns the on/off SGR sequences a
// non-selected body link's text carries under the style
// (v2.13.3): the stylesheet's link_text colour and
// attributes, converted the way glamour's styleText
// converts them, so the docnote editor can format a
// passage reference exactly as a resting hyperlink.
// underline reports whether link_text itself underlines
// (the pager's resting underline is separate, above).
func LinkTextStyleANSI(style string) (on, off string, underline bool) {
	cfg, err := styleConfigFor(style, false)
	if err != nil {
		return "", "", false
	}
	rules := cfg.LinkText
	var onCodes, offCodes []string
	if rules.Color != nil {
		if c := sgrColor(*rules.Color, false); c != "" {
			onCodes = append(onCodes, c)
			offCodes = append(offCodes, "39")
		}
	}
	if rules.BackgroundColor != nil {
		if c := sgrColor(*rules.BackgroundColor, true); c != "" {
			onCodes = append(onCodes, c)
			offCodes = append(offCodes, "49")
		}
	}
	attr := func(set *bool, onCode, offCode string) {
		if set != nil && *set {
			onCodes = append(onCodes, onCode)
			offCodes = append(offCodes, offCode)
		}
	}
	attr(rules.Bold, "1", "22")
	attr(rules.Italic, "3", "23")
	attr(rules.Underline, "4", "24")
	attr(rules.Blink, "5", "25")
	attr(rules.Inverse, "7", "27")
	attr(rules.CrossedOut, "9", "29")
	underline = rules.Underline != nil && *rules.Underline
	if len(onCodes) > 0 {
		on = "\x1b[" + strings.Join(onCodes, ";") + "m"
	}
	if len(offCodes) > 0 {
		off = "\x1b[" + strings.Join(offCodes, ";") + "m"
	}
	return on, off, underline
}

// sgrColor converts a stylesheet colour — an ANSI 256
// number ("35") or a hex value ("#ff5f87", "#f58") — to
// its SGR parameter, foreground or background.
func sgrColor(color string, background bool) string {
	base := "38"
	if background {
		base = "48"
	}
	color = strings.TrimSpace(color)
	if strings.HasPrefix(color, "#") {
		hex := color[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) != 6 {
			return ""
		}
		var r, g, b int
		if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
			return ""
		}
		return fmt.Sprintf("%s;2;%d;%d;%d", base, r, g, b)
	}
	n := 0
	for _, c := range color {
		if c < '0' || c > '9' {
			return ""
		}
		n = n*10 + int(c-'0')
	}
	if color == "" || n > 255 {
		return ""
	}
	return fmt.Sprintf("%s;5;%d", base, n)
}

// HeadingUpperFlags resolves the style the pager renders with and
// reports, for heading levels 1–6 (indexed by level; index 0 is
// unused), whether that level's text is rendered in ALL CAPS.
// Glamour resolves a heading's style by cascading the base heading
// block with the per-level block, the per-level value winning where
// it is set; the flags mirror that resolution for the style's
// `upper` property. The pager's source analysis needs them to
// locate headings in the rendered text (design B1): a heading whose
// rendered form is uppercased is searched for in that form.
func HeadingUpperFlags(style string) ([7]bool, error) {
	cfg, err := styleConfigFor(style, false)
	if err != nil {
		return [7]bool{}, err
	}
	blocks := [7]ansi.StyleBlock{1: cfg.H1, 2: cfg.H2, 3: cfg.H3, 4: cfg.H4, 5: cfg.H5, 6: cfg.H6}
	var flags [7]bool
	for level := 1; level <= 6; level++ {
		upper := blocks[level].Upper
		if upper == nil {
			upper = cfg.Heading.Upper
		}
		flags[level] = upper != nil && *upper
	}
	return flags, nil
}

// GlamourStyle returns a glamour.TermRendererOption based on the given style.
func GlamourStyle(style string, isCode bool) glamour.TermRendererOption {
	return func(tr *glamour.TermRenderer) error {
		styleConfig, err := styleConfigFor(style, isCode)
		if err != nil {
			return err
		}
		if !isCode && TextSizingEnabled() {
			AddHeadingSizeMarkers(&styleConfig)
		}
		if err := glamour.WithStyles(styleConfig)(tr); err != nil {
			return fmt.Errorf("glamour: error applying styles: %w", err)
		}
		return nil
	}
}

func styleConfigFor(style string, isCode bool) (ansi.StyleConfig, error) {
	if !isCode {
		if style == "auto" {
			style = styles.DarkStyle
		}
		if cfg, ok := styles.DefaultStyles[style]; ok {
			out := *cfg
			defaultHeadingBold(&out)
			return out, nil
		}
		cfg, err := styleConfigFromFile(style)
		if err != nil {
			return cfg, err
		}
		defaultHeadingBold(&cfg)
		return cfg, nil
	}

	// If we are rendering a pure code block, we need to modify the style to
	// remove the indentation.
	switch style {
	case "auto":
		if lipgloss.HasDarkBackground(os.Stdin, os.Stdout) {
			style = styles.DarkStyle
		} else {
			style = styles.LightStyle
		}
	case styles.TokyoNightStyle:
		style = styles.DraculaStyle
	case styles.DarkStyle, styles.LightStyle, styles.PinkStyle,
		styles.NoTTYStyle, styles.DraculaStyle:
	default:
		return styleConfigFromFile(style)
	}

	styleConfig := *styles.DefaultStyles[style]

	var margin uint
	styleConfig.CodeBlock.Margin = &margin

	return styleConfig, nil
}

func styleConfigFromFile(path string) (ansi.StyleConfig, error) {
	jsonBytes, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return ansi.StyleConfig{}, fmt.Errorf("glamour: error reading file: %w", err)
	}

	var styleConfig ansi.StyleConfig
	if err := json.Unmarshal(jsonBytes, &styleConfig); err != nil {
		return ansi.StyleConfig{}, fmt.Errorf("glamour: error parsing style file: %w", err)
	}
	return styleConfig, nil
}

// defaultHeadingBold gives headings their default weight
// (v2.4.5): a heading whose effective style — the base
// heading block cascaded with its level block, as glamour
// resolves it — does not specify bold renders bold. No
// foreground colour is ever injected: with an empty
// stylesheet the (uppercase) headers render bold in the
// terminal's default foreground, and a stylesheet-specified
// heading colour (Paulo's amber) or an explicit bold:false
// still wins untouched.
func defaultHeadingBold(cfg *ansi.StyleConfig) {
	blocks := []*ansi.StyleBlock{
		&cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6,
	}
	for _, block := range blocks {
		if block.Bold == nil && cfg.Heading.Bold == nil {
			bold := true
			block.Bold = &bold
		}
	}
}

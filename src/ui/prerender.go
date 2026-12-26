package ui

import (
	"fmt"
	"html"
	"image/color"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/paulolc/zogg/src/utils"
)

// HTML prerender (design B49, v2.17.0): a headless mode that
// renders a Markdown document — and, recursively, every
// internal Markdown document it links to — to static HTML
// exactly as zogg shows it in the terminal, with no
// JavaScript in the output. The source is the full rendered
// document (the pager's cleanContent with resting link
// styling), never a viewport frame: every line, unclipped,
// wide code and table lines at full extent, scrolling
// horizontally in the page as panning does in the terminal.
//
// Colour has two modes. With a tint (--tint amber, green,
// white, pink or purple) the page matches the tty phosphor
// terminal: amberscale (tty-site src/main.js) is ported
// here — ANSI colours map to the tint normal/bold,
// truecolour and 256-colour reduce to luminance on the tint
// ramp, bold is brighter, not heavier. Luminance is
// quantized into classes driven by CSS variables per tint,
// so a picker recolours the static page by setting
// data-tint and the initial tint needs no JavaScript.
// Without a tint the page is a regular terminal in full
// colour: truecolour and 256-colour pass through exact,
// default foreground/background and the ANSI palette are
// xterm.js's defaults, and bold is font-weight bold. No
// terminal is probed in either mode; the output is
// deterministic and diffable.
//
// The font stack is Berkeley Mono primary with JetBrains
// Mono second: Berkeley lacks much of the symbol range
// (box-drawing corners, geometric shapes), JetBrains
// covers it, and both advance 0.6em, so per-glyph fallback
// keeps the one-cell grid. Neither has ⏵/⏷, which
// browsers would fall back to a double-width emoji glyph
// for, so the emitter substitutes ▶/▼ (present in both
// fonts at one cell); terminal rendering is unchanged.
//
// Capability matching with the guest terminal (xterm.js, fit
// addon only): headings unscaled (no OSC 66), images as link
// text (no sixel). Where hiding content would defeat a
// fallback page, the prerender diverges: sidenotes render
// as endnotes and folds are all unfolded. These modes are
// forced for the prerender render only; interactive
// defaults are unchanged.

// PrerenderOptions selects the output directory, the font
// URLs the emitted @font-face rules reference, and the
// phosphor tint.
type PrerenderOptions struct {
	// OutputDir receives the generated .html files, mirroring
	// the source tree relative to the linked set's common
	// ancestor directory. Empty selects the current directory.
	OutputDir string
	// FontURL is referenced by the emitted @font-face. A
	// relative path is resolved against the output root, so
	// pages in subdirectories reference it correctly; an
	// absolute URL or path is used as given. Empty selects
	// fonts/berkeley-mono-variable.woff2, the tty site's
	// layout — the font file itself is supplied by the site.
	FontURL string
	// FontURLJetBrains is the JetBrains Mono fallback font,
	// resolved like FontURL. Empty selects
	// fonts/jetbrains-mono-variable.woff2.
	FontURLJetBrains string
	// Tint is the phosphor tint: amber, green, white, pink
	// or purple. Empty (the default) is untinted full
	// colour with the xterm.js default palette.
	Tint string
}

const (
	prerenderDefaultFont          = "fonts/berkeley-mono-variable.woff2"
	prerenderDefaultFontJetBrains = "fonts/jetbrains-mono-variable.woff2"
)

// prerenderVirtualWidth is the width of the virtual terminal
// the document renders for: wide enough that wide tables
// render at the width they need instead of clipping at a
// guessed terminal edge (they scroll in the page instead),
// with the centring margin forced to zero so the column
// starts at the gutter exactly as the CSS centres it.
const prerenderVirtualWidth = 4096

type prerenderDoc struct {
	srcPath string // absolute source path
	outRel  string // output path relative to OutputDir, slash-separated
	title   string
	desc    string
	image   string
	content string // cleanContent with resting link styling
	links   []docLink
	anchors map[string]int
	toc     []tocEntry
	width   int // text column width in cells
}

// Prerender renders entry (a Markdown file, or a directory
// holding one) and its recursively linked internal Markdown
// documents to static HTML under opts.OutputDir, returning
// the written paths in generation order, entry first.
func Prerender(cfg Config, entry string, opts PrerenderOptions) ([]string, error) {
	if opts.OutputDir == "" {
		opts.OutputDir = "."
	}
	if opts.FontURL == "" {
		opts.FontURL = prerenderDefaultFont
	}
	if opts.FontURLJetBrains == "" {
		opts.FontURLJetBrains = prerenderDefaultFontJetBrains
	}
	if opts.Tint != "" {
		if _, ok := phosphorThemes[opts.Tint]; !ok {
			return nil, fmt.Errorf("prerender: unknown tint %q (amber, green, white, pink, purple; omit --tint for full colour)", opts.Tint)
		}
	}
	entryPath, err := prerenderEntryPath(entry)
	if err != nil {
		return nil, err
	}

	// Headings are unscaled in the guest terminal; suppress
	// OSC 66 sizing (and its terminal probe) for the render.
	restore := utils.SuppressTextSizing()
	defer restore()

	// Collect the linked set breadth-first, in link order, so
	// generation order is deterministic.
	var docs []*prerenderDoc
	seen := map[string]*prerenderDoc{}
	queue := []string{entryPath}
	for len(queue) > 0 {
		src := queue[0]
		queue = queue[1:]
		if _, ok := seen[src]; ok {
			continue
		}
		doc, err := renderPrerenderDoc(cfg, src)
		if err != nil {
			return nil, err
		}
		seen[src] = doc
		docs = append(docs, doc)
		for _, l := range doc.links {
			if target, ok := prerenderLinkTarget(src, l); ok {
				if _, done := seen[target]; !done {
					queue = append(queue, target)
				}
			}
		}
	}

	// Output paths mirror the source tree relative to the
	// set's common ancestor, so relative links between pages
	// keep their shape and a link above the entry still lands
	// inside the output directory.
	root := commonAncestorDir(docs)
	byOut := map[string]string{}
	for _, doc := range docs {
		rel, err := filepath.Rel(root, doc.srcPath)
		if err != nil {
			return nil, err
		}
		doc.outRel = strings.TrimSuffix(filepath.ToSlash(rel), filepath.Ext(rel)) + ".html"
		if prev, dup := byOut[doc.outRel]; dup {
			return nil, fmt.Errorf("prerender: %s and %s both generate %s", prev, doc.srcPath, doc.outRel)
		}
		byOut[doc.outRel] = doc.srcPath
	}

	var written []string
	for _, doc := range docs {
		page := emitPrerenderPage(cfg, doc, seen, opts)
		out := filepath.Join(opts.OutputDir, filepath.FromSlash(doc.outRel))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(out, []byte(page), 0o644); err != nil {
			return written, err
		}
		written = append(written, out)
	}
	return written, nil
}

func prerenderEntryPath(entry string) (string, error) {
	abs, err := filepath.Abs(entry)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("prerender: %w", err)
	}
	if info.IsDir() {
		for _, name := range []string{"index.md", "README.md", "Readme.md", "readme.md"} {
			p := filepath.Join(abs, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
		return "", fmt.Errorf("prerender: no index.md or README.md in %s", entry)
	}
	if !utils.IsMarkdownFile(abs) {
		return "", fmt.Errorf("prerender: %s is not a Markdown document", entry)
	}
	return abs, nil
}

// renderPrerenderDoc renders one document headlessly through
// the pager's own pipeline: glamourRender for the canonical
// full document, applyFolds with every fold forced open for
// the display derivation, resting link styling on top.
func renderPrerenderDoc(cfg Config, srcPath string) (*prerenderDoc, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	meta := parseFrontmatter(string(raw))
	body := string(utils.RemoveFrontmatter(raw))

	cfg.Sidenotes = "endnotes"
	cfg.SixelSupported = false
	cfg.ShowImages = false
	cfg.ShowLineNumbers = false
	cfg.GlamourEnabled = true
	cfg.MaxIndent = 0 // the CSS centres the column; no baked margin
	if cfg.GlamourMaxWidth == 0 {
		cfg.GlamourMaxWidth = 80
	}
	if cfg.GlamourStyle == "" || cfg.GlamourStyle == "auto" {
		cfg.GlamourStyle = "dark"
	}
	// Nothing session-shaped may leak into a build artifact:
	// no state, notes, bookmarks or annotations are loaded.
	cfg.StateFile = ""
	cfg.NotesDir = ""
	cfg.BookmarksFile = ""
	cfg.HypothesisToken = ""
	cfg.JoplinToken = ""

	common := &commonModel{
		cfg:    cfg,
		styles: newStyles(true),
		width:  prerenderVirtualWidth,
		height: 24,
	}
	m := newPagerModel(common)
	if m.watcher != nil {
		defer func() { _ = m.watcher.Close() }()
	}
	m.currentDocument = markdown{localPath: srcPath, Note: srcPath, Body: body}
	m.viewport.SetWidth(prerenderVirtualWidth)
	m.viewport.SetHeight(24)

	build, err := glamourRender(m, body)
	if err != nil {
		return nil, fmt.Errorf("prerender: %s: %w", srcPath, err)
	}
	m.canonContent = build.content
	m.canonLines = strings.Split(build.content, "\n")
	m.canonLinks = build.links
	m.canonAnchors = build.anchors
	m.canonToc = build.headings
	m.canonSrcMap = build.srcMap
	m.canonNotes = build.notes
	m.canonImages = build.images
	m.srcLines = build.srcLines
	m.margin = build.margin
	m.foldables = m.buildFoldables(build.details, build.paragraphs)
	// Folds all unfolded, details included: hidden content in
	// a fallback page defeats its purpose.
	m.foldState = map[string]bool{}
	for _, f := range m.foldables {
		m.foldState[f.key] = false
	}
	m.applyFolds()

	content := m.cleanContent
	if len(m.links) > 0 {
		content = applyFragStyles(content, linkFragStyles(m.links, -1, m.linkUnderline))
	}

	doc := &prerenderDoc{
		srcPath: srcPath,
		desc:    meta["description"],
		image:   meta["image"],
		content: content,
		links:   m.links,
		anchors: m.anchors,
		toc:     m.toc,
		width:   int(cfg.GlamourMaxWidth),
	}
	if doc.desc == "" {
		doc.desc = meta["summary"]
	}
	if doc.image == "" {
		doc.image = meta["og_image"]
	}
	if doc.image == "" {
		doc.image = meta["cover"]
	}
	doc.title = meta["title"]
	if doc.title == "" {
		for _, e := range doc.toc {
			if e.level == 1 {
				doc.title = e.text
				break
			}
		}
	}
	if doc.title == "" && len(doc.toc) > 0 {
		doc.title = doc.toc[0].text
	}
	if doc.title == "" {
		base := filepath.Base(srcPath)
		doc.title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return doc, nil
}

// parseFrontmatter reads the scalar keys the prerender uses
// (title, description, summary, image, og_image, cover) from
// a leading YAML frontmatter block. It is deliberately a
// scalar-only reader, not a YAML parser.
func parseFrontmatter(s string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return out
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.ToLower(key))
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		if value != "" {
			out[key] = value
		}
	}
	return out
}

func commonAncestorDir(docs []*prerenderDoc) string {
	root := filepath.Dir(docs[0].srcPath)
	for _, doc := range docs[1:] {
		dir := filepath.Dir(doc.srcPath)
		for {
			rel, err := filepath.Rel(root, dir)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				break
			}
			parent := filepath.Dir(root)
			if parent == root {
				break
			}
			root = parent
		}
	}
	return root
}

// splitDest splits a link destination into its path part and
// fragment (fragment without the leading #).
func splitDest(dest string) (string, string) {
	if i := strings.Index(dest, "#"); i >= 0 {
		return dest[:i], dest[i+1:]
	}
	return dest, ""
}

// prerenderLinkTarget resolves a link to an internal
// Markdown document in the linked set: a relative (or
// absolute) path naming an existing Markdown file, or a
// directory holding an index/README document.
func prerenderLinkTarget(srcPath string, l docLink) (string, bool) {
	if l.kind != kindFile {
		return "", false
	}
	pathPart, _ := splitDest(l.dest)
	if pathPart == "" || schemeRe.MatchString(pathPart) || strings.HasPrefix(pathPart, "//") {
		return "", false
	}
	if unesc, err := url.PathUnescape(pathPart); err == nil {
		pathPart = unesc
	}
	target := pathPart
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(srcPath), filepath.FromSlash(pathPart))
	}
	target = filepath.Clean(target)
	info, err := os.Stat(target)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		for _, name := range []string{"index.md", "README.md", "Readme.md", "readme.md"} {
			p := filepath.Join(target, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
		return "", false
	}
	if !utils.IsMarkdownFile(target) {
		return "", false
	}
	return target, true
}

// prerenderHref is the href a link carries in the emitted
// page: internal Markdown documents rewrite to their
// prerendered .html sibling (relative path preserved,
// fragment kept), anchors and external destinations pass
// through as authored, and non-Markdown files keep their
// authored relative path — the output tree mirrors the
// source tree, so it still resolves. Links with no static
// meaning (fold stops, annotations, passage references,
// site search) get no href.
func prerenderHref(doc *prerenderDoc, l docLink, set map[string]*prerenderDoc) string {
	switch l.kind {
	case kindAnchor, kindExternal:
		return l.dest
	case kindFile:
		if target, ok := prerenderLinkTarget(doc.srcPath, l); ok {
			if td, inSet := set[target]; inSet {
				_, frag := splitDest(l.dest)
				href := prerenderRelSlash(path.Dir(doc.outRel), td.outRel)
				if frag != "" {
					href += "#" + frag
				}
				return href
			}
		}
		return l.dest
	}
	return ""
}

// prerenderRelSlash is path.Rel for slash-separated output paths.
func prerenderRelSlash(fromDir, to string) string {
	rel, err := filepath.Rel(filepath.FromSlash(fromDir), filepath.FromSlash(to))
	if err != nil {
		return to
	}
	return filepath.ToSlash(rel)
}

// --- phosphor colour (amberscale port) ---

type phosphorTheme struct{ bg, normal, bold, pale string }

// The five tty themes (tty-site src/theme.js), amber default.
var phosphorThemes = map[string]phosphorTheme{
	"amber":  {bg: "#0a0600", normal: "#ffa000", bold: "#ffd54f", pale: "#ffe082"},
	"green":  {bg: "#000a02", normal: "#00c853", bold: "#69f0ae", pale: "#b9f6ca"},
	"white":  {bg: "#0a0a0a", normal: "#c8c8c8", bold: "#ffffff", pale: "#ffffff"},
	"pink":   {bg: "#0a0006", normal: "#ff5fa2", bold: "#ff9ec7", pale: "#ffd3e8"},
	"purple": {bg: "#06000f", normal: "#9d6bff", bold: "#c4a6ff", pale: "#e6dcff"},
}

var phosphorThemeOrder = []string{"amber", "green", "white", "pink", "purple"}

// Luminance is quantized into levels 0..20. The theme ramp
// stops land on levels exactly: bg 0, normal 11 (0.55),
// bold 16 (0.8), pale 20 — so default, normal, bold and
// black are ordinary levels, not special cases.
const (
	phosphorLevels = 20
	levelBG        = 0
	levelNormal    = 11
	levelBold      = 16
)

// phosphorLevel is amberscale's luminance: Rec. 709 luma,
// gamma 0.6, foreground floored at 0.25 so explicit dark
// colours stay visible, quantized to a level.
func phosphorLevel(r, g, b uint8, isBg bool) int {
	y := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
	y = math.Pow(y, 0.6)
	if !isBg && y < 0.25 {
		y = 0.25
	}
	level := int(math.Round(y * phosphorLevels))
	return min(max(level, 0), phosphorLevels)
}

// palette256 is tty-site's 256-colour palette, verbatim.
func palette256(n int) (uint8, uint8, uint8) {
	if n < 16 {
		table := [16][3]uint8{
			{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0},
			{0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
			{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
			{0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
		}
		c := table[n]
		return c[0], c[1], c[2]
	}
	if n >= 232 {
		v := uint8(8 + (n-232)*10)
		return v, v, v
	}
	n -= 16
	c := func(v int) uint8 {
		if v == 0 {
			return 0
		}
		return uint8(55 + v*40)
	}
	return c(n / 36), c((n / 6) % 6), c(n % 6)
}

func hexRGB(s string) (uint8, uint8, uint8) {
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return uint8(n >> 16), uint8(n >> 8), uint8(n)
}

// rampColor interpolates the theme ramp at a luminance
// level, as amberscale's ramp does per colour.
func rampColor(theme phosphorTheme, level int) string {
	stops := []struct {
		y   float64
		hex string
	}{{0, theme.bg}, {0.55, theme.normal}, {0.8, theme.bold}, {1, theme.pale}}
	y := float64(level) / phosphorLevels
	for i := 1; i < len(stops); i++ {
		if y <= stops[i].y {
			y0, y1 := stops[i-1].y, stops[i].y
			r0, g0, b0 := hexRGB(stops[i-1].hex)
			r1, g1, b1 := hexRGB(stops[i].hex)
			t := (y - y0) / (y1 - y0)
			mix := func(a, b uint8) int {
				return int(math.Round(float64(a) + (float64(b)-float64(a))*t))
			}
			return fmt.Sprintf("#%02x%02x%02x", mix(r0, r1), mix(g0, g1), mix(b0, b1))
		}
	}
	return theme.pale
}

// colourLevel maps one cell colour to a phosphor level.
// Basic ANSI colours stay with the theme (normal, bright
// bold, black is the background), as xterm's theme does;
// indexed and true colours go through amberscale, as the
// tty output rewrite does. Bold brightens a basic or
// default foreground (drawBoldTextInBrightColors, weight
// normal) and leaves explicit colours alone.
func colourLevel(c color.Color, isBg, bold bool) (int, bool) {
	if c == nil {
		return 0, false
	}
	switch col := c.(type) {
	case ansi.BasicColor:
		switch {
		case col == ansi.Black:
			if bold && !isBg {
				return levelBold, true // bright black is theme bold
			}
			return levelBG, true
		case col < ansi.BrightBlack:
			if bold && !isBg {
				return levelBold, true
			}
			return levelNormal, true
		default:
			return levelBold, true
		}
	case ansi.IndexedColor:
		r, g, b := palette256(int(col))
		return phosphorLevel(r, g, b, isBg), true
	default:
		r, g, b, _ := c.RGBA()
		return phosphorLevel(uint8(r>>8), uint8(g>>8), uint8(b>>8), isBg), true
	}
}

// cellRun is one merged run of same-style cells on a row.
type cellRun struct {
	text  string
	width int
	class string
	style string // extra inline declarations (untinted colours)
	href  string
}

// cellClass resolves a cell's style to its CSS classes:
// foreground and background phosphor levels (reverse video
// swapped, defaults resolved), underline style and colour,
// and the attribute classes. Bold never becomes font-weight.
func cellClass(st uv.Style) string {
	bold := st.Attrs&uv.AttrBold != 0
	fg, fgSet := colourLevel(st.Fg, false, bold)
	if !fgSet {
		fg = levelNormal
		if bold {
			fg = levelBold // bare bold is bright, as the tty rewrite makes it
		}
	}
	bg, bgSet := colourLevel(st.Bg, true, false)
	if !bgSet {
		bg = levelBG
	}
	if st.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	classes := []string{fmt.Sprintf("f%d", fg)}
	if bg != levelBG {
		classes = append(classes, fmt.Sprintf("b%d", bg))
	}
	strike := st.Attrs&uv.AttrStrikethrough != 0
	if st.Underline != uv.UnderlineNone || strike {
		ul := "ul" + strconv.Itoa(int(st.Underline))
		if strike {
			ul += "st"
		}
		classes = append(classes, ul)
		if uc, ok := colourLevel(st.UnderlineColor, false, false); ok {
			classes = append(classes, fmt.Sprintf("u%d", uc))
		}
	}
	if st.Attrs&uv.AttrItalic != 0 {
		classes = append(classes, "it")
	}
	if st.Attrs&uv.AttrFaint != 0 {
		classes = append(classes, "dim")
	}
	if st.Attrs&(uv.AttrBlink|uv.AttrRapidBlink) != 0 {
		classes = append(classes, "blink")
	}
	if st.Attrs&uv.AttrConceal != 0 {
		classes = append(classes, "conceal")
	}
	return strings.Join(classes, " ")
}

// --- untinted full colour (xterm.js defaults) ---

// The xterm.js default theme (ThemeService.ts in
// @xterm/xterm 5.5.0): background #000000, selection
// rgba(255,255,255,0.3), and the ANSI palette below.
// The default foreground is deliberately not xterm.js's
// #ffffff: body text carries no stylesheet colour, so it
// would collide with headings' explicit brightest white
// and kill the normal/brightest hierarchy (Paulo,
// Dec 26, 2026). #d0d0d0 is the stylesheet's own
// normal-text grey, as a real terminal's softer default
// foreground behaves. Indexed colours 16-231 use the cube steps
// 0,95,135,175,215,255 and 232-255 greys 8+10n, as
// xterm.js generates them.
var xtermANSI16 = [16]string{
	"#2e3436", "#cc0000", "#4e9a06", "#c4a000",
	"#3465a4", "#75507b", "#06989a", "#d3d7cf",
	"#555753", "#ef2929", "#8ae234", "#fce94f",
	"#729fcf", "#ad7fa8", "#34e2e2", "#eeeeec",
}

const (
	untintedDefaultFg = "#d0d0d0"
	xtermDefaultBg    = "#000000"
	xtermSelection    = "rgba(255,255,255,0.3)"
)

func xtermIndexedHex(n int) string {
	if n < 16 {
		return xtermANSI16[n]
	}
	if n >= 232 {
		v := 8 + (n-232)*10
		return fmt.Sprintf("#%02x%02x%02x", v, v, v)
	}
	steps := [6]int{0, 95, 135, 175, 215, 255}
	n -= 16
	return fmt.Sprintf("#%02x%02x%02x",
		steps[n/36], steps[(n/6)%6], steps[n%6])
}

// colourHex resolves one cell colour to an exact hex value
// for the untinted page. Bold brightens a basic foreground
// (xterm.js drawBoldTextInBrightColors, its default);
// indexed and true colours pass through exact.
func colourHex(c color.Color, isBg, bold bool) (string, bool) {
	if c == nil {
		return "", false
	}
	switch col := c.(type) {
	case ansi.BasicColor:
		n := int(col)
		if bold && !isBg && n < 8 {
			n += 8
		}
		return xtermANSI16[n], true
	case ansi.IndexedColor:
		return xtermIndexedHex(int(col)), true
	default:
		r, g, b, _ := c.RGBA()
		return fmt.Sprintf("#%02x%02x%02x", uint8(r>>8), uint8(g>>8), uint8(b>>8)), true
	}
}

// cellStyleUntinted resolves a cell's style for the
// untinted page: colours as inline declarations (omitted
// when they are the page defaults), bold as font-weight
// via the bold class, the attribute classes shared with
// the tinted page.
func cellStyleUntinted(st uv.Style) (string, string) {
	bold := st.Attrs&uv.AttrBold != 0
	fg, fgSet := colourHex(st.Fg, false, bold)
	if !fgSet {
		fg = untintedDefaultFg
	}
	bg, bgSet := colourHex(st.Bg, true, false)
	if !bgSet {
		bg = xtermDefaultBg
	}
	if st.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	var style strings.Builder
	if fg != untintedDefaultFg {
		style.WriteString("color:" + fg + ";")
	}
	if bg != xtermDefaultBg {
		style.WriteString("background:" + bg + ";")
	}
	var classes []string
	if bold {
		classes = append(classes, "bold")
	}
	strike := st.Attrs&uv.AttrStrikethrough != 0
	if st.Underline != uv.UnderlineNone || strike {
		ul := "ul" + strconv.Itoa(int(st.Underline))
		if strike {
			ul += "st"
		}
		classes = append(classes, ul)
		if uc, ok := colourHex(st.UnderlineColor, false, false); ok {
			style.WriteString("--tdc:" + uc + ";")
		}
	}
	if st.Attrs&uv.AttrItalic != 0 {
		classes = append(classes, "it")
	}
	if st.Attrs&uv.AttrFaint != 0 {
		classes = append(classes, "dim")
	}
	if st.Attrs&(uv.AttrBlink|uv.AttrRapidBlink) != 0 {
		classes = append(classes, "blink")
	}
	if st.Attrs&uv.AttrConceal != 0 {
		classes = append(classes, "conceal")
	}
	return strings.Join(classes, " "), style.String()
}

// triangleSubstitute maps the medium triangles to the
// black triangles for HTML only: neither embedded font
// has ⏵/⏷, so browsers render them double-width from an
// emoji fallback and break the cell grid; ▶/▼ are in both
// fonts at exactly one cell.
var triangleSubstitute = strings.NewReplacer("⏵", "▶", "⏷", "▼")

// rowRuns decomposes one rendered line into merged runs.
// hrefAt maps cell columns to link hrefs (the link map's
// fragments); an OSC 8 target on the cell is the fallback.
// tinted selects phosphor classes; untinted resolves exact
// colours inline.
func rowRuns(line string, hrefAt map[int]string, tinted bool) []cellRun {
	// StyledString.Lines clips against its empty bounds in
	// this ultraviolet version (one cell survives), so draw
	// into an exact-width buffer instead — same cells, same
	// wcwidth method the pager measures with.
	ss := uv.NewStyledString(line)
	buf := uv.NewScreenBuffer(max(1, ss.WcWidth()), 1)
	ss.Draw(buf, buf.Bounds())
	if len(buf.Lines) == 0 {
		return nil
	}
	var runs []cellRun
	col := 0
	for _, cell := range buf.Lines[0] {
		if cell.Width == 0 && cell.Content == "" {
			continue // wide-cell placeholder; the wide cell carries the width
		}
		text := triangleSubstitute.Replace(cell.Content)
		width := cell.Width
		if text == "\t" {
			width = 8 - col%8
			text = strings.Repeat(" ", width)
		}
		href := hrefAt[col]
		if href == "" {
			href = cell.Link.URL
		}
		var class, style string
		if tinted {
			class = cellClass(cell.Style)
		} else {
			class, style = cellStyleUntinted(cell.Style)
		}
		if n := len(runs); n > 0 && runs[n-1].class == class && runs[n-1].style == style && runs[n-1].href == href {
			runs[n-1].text += text
			runs[n-1].width += width
		} else {
			runs = append(runs, cellRun{text: text, width: width, class: class, style: style, href: href})
		}
		col += width
	}
	return runs
}

// --- page emission ---

func emitPrerenderPage(cfg Config, doc *prerenderDoc, set map[string]*prerenderDoc, opts PrerenderOptions) string {
	// Cell column -> href, per line, from the link fragments.
	hrefs := map[int]map[int]string{}
	for _, l := range doc.links {
		href := prerenderHref(doc, l, set)
		if href == "" {
			continue
		}
		for _, f := range l.frags {
			if hrefs[f.line] == nil {
				hrefs[f.line] = map[int]string{}
			}
			for c := f.cstart; c < f.cend; c++ {
				hrefs[f.line][c] = href
			}
		}
	}
	// Anchor ids per line, deterministic order; the heading
	// slug leads its line so the row id is the TOC target.
	idsAt := map[int][]string{}
	{
		slugs := make([]string, 0, len(doc.anchors))
		for slug := range doc.anchors {
			slugs = append(slugs, slug)
		}
		sort.Strings(slugs)
		for _, slug := range slugs {
			line := doc.anchors[slug]
			idsAt[line] = append(idsAt[line], slug)
		}
	}
	tocSlugs := tocHeadingSlugs(doc)

	resolveFont := func(u string) string {
		if !schemeRe.MatchString(u) && !strings.HasPrefix(u, "/") {
			if depth := strings.Count(doc.outRel, "/"); depth > 0 {
				return strings.Repeat("../", depth) + u
			}
		}
		return u
	}
	fontURL := resolveFont(opts.FontURL)
	fontURLJetBrains := resolveFont(opts.FontURLJetBrains)

	var b strings.Builder
	tinted := opts.Tint != ""
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\"")
	if tinted {
		b.WriteString(" data-tint=\"" + html.EscapeString(opts.Tint) + "\"")
	}
	b.WriteString(">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(doc.title) + "</title>\n")
	if doc.desc != "" {
		b.WriteString("<meta name=\"description\" content=\"" + html.EscapeString(doc.desc) + "\">\n")
	}
	b.WriteString("<meta property=\"og:title\" content=\"" + html.EscapeString(doc.title) + "\">\n")
	b.WriteString("<meta property=\"og:type\" content=\"article\">\n")
	if doc.desc != "" {
		b.WriteString("<meta property=\"og:description\" content=\"" + html.EscapeString(doc.desc) + "\">\n")
	}
	if doc.image != "" {
		b.WriteString("<meta property=\"og:image\" content=\"" + html.EscapeString(doc.image) + "\">\n")
	}
	if cfg.Version != "" {
		b.WriteString("<meta name=\"generator\" content=\"zogg " + html.EscapeString(cfg.Version) + " (prerender)\">\n")
	}
	b.WriteString("<style>\n" + prerenderCSS(doc.width+textGutter, fontURL, fontURLJetBrains, opts.Tint) + "</style>\n")
	b.WriteString("</head>\n<body>\n<div class=\"zogg-layout\">\n")

	if len(doc.toc) > 0 {
		b.WriteString("<nav class=\"zogg-toc\" aria-label=\"Contents\">\n<ul>\n")
		for i, e := range doc.toc {
			slug := tocSlugs[i]
			if slug == "" {
				continue
			}
			fmt.Fprintf(&b, "<li class=\"lvl%d\"><a href=\"#%s\">%s</a></li>\n",
				e.level, html.EscapeString(slug), html.EscapeString(e.text))
		}
		b.WriteString("</ul>\n</nav>\n")
	}

	b.WriteString("<main><div class=\"zogg-doc\">\n")
	lines := strings.Split(doc.content, "\n")
	for i, line := range lines {
		b.WriteString("<div class=\"r\"")
		ids := idsAt[i]
		if len(ids) > 0 {
			b.WriteString(" id=\"" + html.EscapeString(ids[0]) + "\"")
		}
		b.WriteString(">")
		for _, extra := range ids[min(1, len(ids)):] {
			b.WriteString("<span id=\"" + html.EscapeString(extra) + "\"></span>")
		}
		for _, run := range rowRuns(line, hrefs[i], tinted) {
			style := fmt.Sprintf("width:calc(%d*1ch);%s", run.width, run.style)
			class := "s"
			if run.class != "" {
				class += " " + run.class
			}
			if run.href != "" {
				fmt.Fprintf(&b, "<a class=\"%s\" style=\"%s\" href=\"%s\">%s</a>",
					class, style, html.EscapeString(run.href), html.EscapeString(run.text))
			} else {
				fmt.Fprintf(&b, "<span class=\"%s\" style=\"%s\">%s</span>",
					class, style, html.EscapeString(run.text))
			}
		}
		b.WriteString("</div>\n")
	}
	b.WriteString("</div></main>\n</div>\n</body>\n</html>\n")
	return b.String()
}

// tocHeadingSlugs pairs each TOC entry with its anchor slug:
// the slugger's slug for the heading text when it resolves
// to the entry's line, else the anchor recorded at that line.
func tocHeadingSlugs(doc *prerenderDoc) []string {
	out := make([]string, len(doc.toc))
	slugs := &slugger{}
	byLine := map[int]string{}
	for slug, line := range doc.anchors {
		if cur, ok := byLine[line]; !ok || slug < cur {
			byLine[line] = slug
		}
	}
	for i, e := range doc.toc {
		slug := slugs.slug(e.text)
		if line, ok := doc.anchors[slug]; ok && line == e.line {
			out[i] = slug
		} else {
			out[i] = byLine[e.line]
		}
	}
	return out
}

// prerenderCSS is the whole stylesheet: the two @font-face
// rules and the font stack (Berkeley Mono primary,
// JetBrains Mono symbol fallback, then the tty fallbacks),
// the centred column with vw font scaling on narrow
// screens, the sticky TOC, and the colour mode — tint
// variables and phosphor level classes when tinted, the
// xterm.js defaults when not. cols is the row width in
// cells (text column plus the fold gutter).
func prerenderCSS(cols int, fontURL, fontURLJetBrains, tint string) string {
	tinted := tint != ""
	var b strings.Builder
	esc := func(u string) string { return strings.ReplaceAll(u, "\"", "%22") }
	fmt.Fprintf(&b, "@font-face{font-family:\"Berkeley Mono\";src:url(\"%s\") format(\"woff2\");font-weight:100 900;font-style:normal;font-display:swap}\n", esc(fontURL))
	fmt.Fprintf(&b, "@font-face{font-family:\"JetBrains Mono\";src:url(\"%s\") format(\"woff2\");font-weight:100 800;font-style:normal;font-display:swap}\n", esc(fontURLJetBrains))
	if tinted {
		// The initial tint's variables sit on :root so the
		// page is correct with no JavaScript; the other
		// tints are data-tint overrides for a picker.
		for _, name := range phosphorThemeOrder {
			theme := phosphorThemes[name]
			selector := ":root"
			if name != tint {
				selector = fmt.Sprintf(":root[data-tint=\"%s\"]", name)
			}
			b.WriteString(selector + "{")
			for level := 0; level <= phosphorLevels; level++ {
				fmt.Fprintf(&b, "--p%d:%s;", level, rampColor(theme, level))
			}
			b.WriteString("}\n")
		}
	}
	pageBg, pageFg, tocFg, tocHover, hover, selection := xtermDefaultBg, untintedDefaultFg,
		untintedDefaultFg, untintedDefaultFg, "", xtermSelection
	if tinted {
		pageBg, pageFg = "var(--p0)", fmt.Sprintf("var(--p%d)", levelNormal)
		tocFg, tocHover = pageFg, fmt.Sprintf("var(--p%d)", levelBold)
		hover = fmt.Sprintf("color:var(--p%d)", levelBold)
		selection = fmt.Sprintf("color-mix(in srgb,var(--p%d) 28%%,transparent)", levelNormal)
	} else {
		hover = "background:" + xtermSelection
	}
	// Both embedded fonts advance 0.6em; the narrow-screen
	// font size fits the whole column to the viewport width
	// instead of reflowing it. One scroller, the page: no
	// overflow container around the document (overflow-x
	// alone makes overflow-y compute to auto, nesting a
	// second scrollbar that captures the wheel). The layout
	// is max-content wide with min-width:100%, so it centres
	// when it fits and its left edge stays reachable when
	// wide lines extend the page; the TOC sticks top and
	// left, over the panned text, on the page background.
	fmt.Fprintf(&b, `*{box-sizing:border-box}
html{background:%s}
body{margin:0;background:%s;color:%s;font-family:"Berkeley Mono","JetBrains Mono","Terminus (TTF)","WebPlus IBM VGA 8x16","Glass TTY VT220",ui-monospace,Menlo,Consolas,monospace;font-size:16px;font-weight:normal;line-height:1}
@media (max-width:%dpx){body{font-size:min(16px,calc(100vw/%.1f))}}
.zogg-layout{display:flex;justify-content:center;align-items:flex-start;gap:4ch;padding:1em 0;width:max-content;min-width:100%%;margin-inline:auto}
.zogg-toc{position:sticky;top:1em;left:0;z-index:1;background:%s;width:32ch;max-height:calc(100vh - 2em);overflow:auto;flex:none}
.zogg-toc ul{list-style:none;margin:0;padding:0}
.zogg-toc li{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.zogg-toc .lvl2{padding-left:2ch}.zogg-toc .lvl3{padding-left:4ch}
.zogg-toc .lvl4{padding-left:6ch}.zogg-toc .lvl5{padding-left:8ch}.zogg-toc .lvl6{padding-left:10ch}
.zogg-toc a{color:%s;text-decoration:none}
.zogg-toc a:hover{color:%s}
@media (max-width:%dpx){.zogg-toc{display:none}}
.zogg-doc{width:max-content;min-width:calc(%d*1ch)}
.r{display:block;height:1em;white-space:pre;scroll-margin-top:1em}
@media print{.zogg-toc{display:none}.zogg-layout{width:auto;min-width:0}}
.s{display:inline-block;height:1em;vertical-align:top;overflow:visible;font-weight:normal;text-decoration-line:var(--tdl,none);text-decoration-style:var(--tds,solid);text-decoration-color:var(--tdc,currentColor)}
.s.bold{font-weight:bold}
a.s{color:inherit}
a.s:hover{%s}
a.s:focus-visible{outline:1px solid %s;outline-offset:-1px}
::selection{background:%s}
`,
		pageBg, pageBg, pageFg,
		int(float64(cols)*0.6*16), float64(cols)*0.6,
		pageBg, tocFg, tocHover,
		int(float64(cols+36)*0.6*16),
		cols, hover, tocHover, selection)
	if tinted {
		for level := 0; level <= phosphorLevels; level++ {
			fmt.Fprintf(&b, ".f%d{color:var(--p%d)}.b%d{background:var(--p%d)}.u%d{--tdc:var(--p%d)}\n",
				level, level, level, level, level, level)
		}
	}
	underlines := []string{"none", "solid", "double", "wavy", "dotted", "dashed"}
	for i, style := range underlines {
		if i == 0 {
			b.WriteString(".ul0st{--tdl:line-through}\n")
			continue
		}
		fmt.Fprintf(&b, ".ul%d{--tdl:underline;--tds:%s}.ul%dst{--tdl:underline line-through;--tds:%s}\n",
			i, style, i, style)
	}
	b.WriteString(`.it{font-style:italic}
.dim{opacity:.55}
.conceal{color:transparent}
.blink{animation:zogg-blink 1.06s steps(1) infinite}
@keyframes zogg-blink{0%,49%{opacity:1}50%,100%{opacity:0}}
@media (prefers-reduced-motion:reduce){.blink{animation:none}}
`)
	return b.String()
}

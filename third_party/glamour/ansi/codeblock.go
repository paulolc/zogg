package ansi

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/styles"
)

const (
	// The name given to the chroma style built from a style's own chroma
	// section. It is not registered, so it is not looked up by name.
	chromaStyleTheme = "charm"

	// The chroma formatter name used for rendering.
	chromaFormatter = "terminal256"
)

// A CodeBlockElement is used to render code blocks.
type CodeBlockElement struct {
	Code     string
	Language string

	// SectionIndent is the section indentation of the code block. It is
	// zero for code blocks nested inside other blocks, which the
	// enclosing block already indents.
	SectionIndent int
}

func chromaStyle(style StylePrimitive) string {
	var s string

	if style.Color != nil {
		s = *style.Color
	}
	if style.BackgroundColor != nil {
		if s != "" {
			s += " "
		}
		s += "bg:" + *style.BackgroundColor
	}
	if style.Italic != nil && *style.Italic {
		if s != "" {
			s += " "
		}
		s += "italic"
	}
	if style.Bold != nil && *style.Bold {
		if s != "" {
			s += " "
		}
		s += "bold"
	}
	if style.Underline != nil && *style.Underline {
		if s != "" {
			s += " "
		}
		s += "underline"
	}

	return s
}

// Render renders a CodeBlockElement.
func (e *CodeBlockElement) Render(w io.Writer, ctx RenderContext) error {
	bs := ctx.blockStack

	var indentation uint
	var margin uint
	formatter := chromaFormatter
	rules := ctx.options.Styles.CodeBlock
	if rules.Indent != nil {
		indentation = *rules.Indent
	}
	if rules.Margin != nil {
		margin = *rules.Margin
	}
	if len(ctx.options.ChromaFormatter) > 0 {
		formatter = ctx.options.ChromaFormatter
	}

	var style *chroma.Style
	if rules.Chroma != nil {
		// Build the style for this render. Registering it under a fixed
		// name would keep the first style built in the process.
		var err error
		style, err = chroma.NewStyle(chromaStyleTheme,
			chroma.StyleEntries{
				chroma.Text:                chromaStyle(rules.Chroma.Text),
				chroma.Error:               chromaStyle(rules.Chroma.Error),
				chroma.Comment:             chromaStyle(rules.Chroma.Comment),
				chroma.CommentPreproc:      chromaStyle(rules.Chroma.CommentPreproc),
				chroma.Keyword:             chromaStyle(rules.Chroma.Keyword),
				chroma.KeywordReserved:     chromaStyle(rules.Chroma.KeywordReserved),
				chroma.KeywordNamespace:    chromaStyle(rules.Chroma.KeywordNamespace),
				chroma.KeywordType:         chromaStyle(rules.Chroma.KeywordType),
				chroma.Operator:            chromaStyle(rules.Chroma.Operator),
				chroma.Punctuation:         chromaStyle(rules.Chroma.Punctuation),
				chroma.Name:                chromaStyle(rules.Chroma.Name),
				chroma.NameBuiltin:         chromaStyle(rules.Chroma.NameBuiltin),
				chroma.NameTag:             chromaStyle(rules.Chroma.NameTag),
				chroma.NameAttribute:       chromaStyle(rules.Chroma.NameAttribute),
				chroma.NameClass:           chromaStyle(rules.Chroma.NameClass),
				chroma.NameConstant:        chromaStyle(rules.Chroma.NameConstant),
				chroma.NameDecorator:       chromaStyle(rules.Chroma.NameDecorator),
				chroma.NameException:       chromaStyle(rules.Chroma.NameException),
				chroma.NameFunction:        chromaStyle(rules.Chroma.NameFunction),
				chroma.NameOther:           chromaStyle(rules.Chroma.NameOther),
				chroma.Literal:             chromaStyle(rules.Chroma.Literal),
				chroma.LiteralNumber:       chromaStyle(rules.Chroma.LiteralNumber),
				chroma.LiteralDate:         chromaStyle(rules.Chroma.LiteralDate),
				chroma.LiteralString:       chromaStyle(rules.Chroma.LiteralString),
				chroma.LiteralStringEscape: chromaStyle(rules.Chroma.LiteralStringEscape),
				chroma.GenericDeleted:      chromaStyle(rules.Chroma.GenericDeleted),
				chroma.GenericEmph:         chromaStyle(rules.Chroma.GenericEmph),
				chroma.GenericInserted:     chromaStyle(rules.Chroma.GenericInserted),
				chroma.GenericStrong:       chromaStyle(rules.Chroma.GenericStrong),
				chroma.GenericSubheading:   chromaStyle(rules.Chroma.GenericSubheading),
				chroma.Background:          chromaStyle(rules.Chroma.Background),
			})
		if err != nil {
			return fmt.Errorf("glamour: error building chroma style: %w", err)
		}
	} else if len(rules.Theme) > 0 {
		style = styles.Get(rules.Theme)
	}

	// Code block background (fork v2.2.6): a stylesheet
	// background — chroma.background.background_color, or
	// the code_block block's own background_color — never
	// reached the terminal. Chroma's terminal formatters
	// deliberately clear the Background pseudo-token before
	// formatting, and the block primitive styles only the
	// prefix/suffix, not the highlighted text. Propagate
	// the effective background into every token entry that
	// does not set its own, so it survives formatting.
	// Stylesheets setting neither background render
	// byte-identically to upstream.
	bg := rules.BackgroundColor
	if rules.Chroma != nil && rules.Chroma.Background.BackgroundColor != nil {
		bg = rules.Chroma.Background.BackgroundColor
	}
	if style != nil {
		if bg != nil {
			if colour := chroma.ParseColour(*bg); colour.IsSet() {
				builder := style.Builder()
				types := append(style.Types(), chroma.Text)
				for _, tt := range types {
					if tt == chroma.Background {
						continue
					}
					entry := builder.Get(tt)
					// Get inherits the Background entry, so
					// an unset own background still reports
					// the inherited one; only a token whose
					// resolved background differs from the
					// effective one carries its own. With a
					// theme (no chroma section) the differing
					// background is the theme's ground, which
					// the stylesheet's explicit outer
					// background overrides.
					if rules.Chroma != nil && entry.Background.IsSet() && entry.Background != colour {
						continue
					}
					entry.Background = colour
					builder.AddEntry(tt, entry)
				}
				if built, err := builder.Build(); err == nil {
					style = built
				}
			}
		}
	}

	iw := NewIndentWriter(w, int(indentation+margin)+e.SectionIndent, func(_ io.Writer) {
		_, _ = renderText(w, bs.Current().Style.StylePrimitive, " ")
	})
	defer iw.Close() //nolint:errcheck

	// Code line wrapping (fork v2.2.5): the code_block
	// style's "wrap" option — "body" at the text body
	// width, "wide" at the terminal edge, "none" (the
	// default) never. The option widths are total rendered
	// line widths; the document margin and this block's
	// indent prefix come off them here.
	wrapLimit := 0
	if rules.Wrap != nil {
		switch *rules.Wrap {
		case "body":
			wrapLimit = ctx.options.CodeBlockWrapBodyWidth
		case "wide":
			wrapLimit = ctx.options.CodeBlockWrapWideWidth
		}
	}
	if wrapLimit > 0 {
		docMargin := 0
		if ctx.options.Styles.Document.Margin != nil {
			docMargin = int(*ctx.options.Styles.Document.Margin)
		}
		wrapLimit -= docMargin + int(indentation+margin) + e.SectionIndent
		if wrapLimit < 8 {
			wrapLimit = 0
		}
	}
	writeCode := func(s string) error {
		s = ctx.injectCodeLinks(s)
		s = expandCodeTabs(s)
		if wrapLimit > 2 {
			// The 1-char padding below comes inside the
			// wrap width.
			s = wrapCodeLines(s, wrapLimit-2)
		}
		s = padCodeBlock(s)
		if bg != nil {
			// Background fill (fork v2.2.8, replacing the
			// v2.2.7 framed panel): the background covers
			// every cell of every block line to the block
			// width, not merely the glyphs.
			fillWidth := ctx.options.CodeBlockWrapBodyWidth
			if fillWidth > 0 {
				docMargin := 0
				if ctx.options.Styles.Document.Margin != nil {
					docMargin = int(*ctx.options.Styles.Document.Margin)
				}
				fillWidth -= docMargin + int(indentation+margin) + e.SectionIndent
			}
			s = fillCodeBackground(s, *bg, fillWidth)
		}
		_, err := io.WriteString(iw, s)
		return err
	}

	if style != nil {
		_, _ = renderText(iw, bs.Current().Style.StylePrimitive, rules.BlockPrefix)

		var code bytes.Buffer
		err := highlight(&code, e.Code, e.Language, formatter, style)
		if err != nil {
			return fmt.Errorf("glamour: error highlighting code: %w", err)
		}
		if err := writeCode(code.String()); err != nil {
			return fmt.Errorf("glamour: error writing code: %w", err)
		}
		_, _ = renderText(iw, bs.Current().Style.StylePrimitive, rules.BlockSuffix)
		return nil
	}

	// fallback rendering
	var code bytes.Buffer
	el := &BaseElement{
		Token: e.Code,
		Style: rules.StylePrimitive,
	}
	if err := el.Render(&code, ctx); err != nil {
		return err
	}
	if err := writeCode(code.String()); err != nil {
		return fmt.Errorf("glamour: error writing code: %w", err)
	}
	return nil
}

// expandCodeTabs expands tab characters in rendered code
// to spaces at 8-cell tab stops from the code line's
// start (fork v2.2.11; zogg v2.9.9). Every width in the
// pipeline — ansi.StringWidth here, the pager's cell
// math and pan cut — counts a tab as zero cells, while
// the terminal expands it to the next multiple-of-8
// screen column: a tabbed line (most Go/C/Rosetta Code
// listings) rendered wider than its measured width by an
// amount varying with its tabs' positions, so the
// background fill's right edge came out ragged, extending
// unevenly past the block edge, worse under horizontal
// panning where the tab stops re-align to the screen.
// Expanding before wrap/pad/fill makes measured width
// and painted width the same cells. Escape sequences
// pass through uncounted; the spaces inherit the SGR
// state at the tab, background included.
func expandCodeTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	lines := strings.Split(s, "\n")
	for li, line := range lines {
		if !strings.Contains(line, "\t") {
			continue
		}
		var b strings.Builder
		col := 0
		for i := 0; i < len(line); {
			switch {
			case line[i] == '\x1b':
				seq, next := scanEscape(line, i)
				b.WriteString(seq)
				i = next
			case line[i] == '\t':
				n := 8 - col%8
				b.WriteString(strings.Repeat(" ", n))
				col += n
				i++
			default:
				_, size := utf8.DecodeRuneInString(line[i:])
				if size == 0 {
					size = 1
				}
				b.WriteString(line[i : i+size])
				col += ansi.StringWidth(line[i : i+size])
				i += size
			}
		}
		lines[li] = b.String()
	}
	return strings.Join(lines, "\n")
}

// padCodeBlock adds 1-char padding all around a code block
// (fork v2.2.10, Paulo Dec 16, 2026): a blank line above and
// below, one space either side of every line. The blank
// lines are empty here; fillCodeBackground pads them to the
// block width when a background is set, so the padding is
// background-coloured too.
func padCodeBlock(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	var b strings.Builder
	b.WriteString("\n")
	for _, ln := range lines {
		b.WriteString(" " + ln + " \n")
	}
	b.WriteString("\n")
	return b.String()
}

// wrapCodeLines wraps each line of rendered code to limit
// cells (fork v2.2.5). Newlines in the code are always
// respected — each original line wraps independently — and
// every wrapped continuation line carries a "↳ " marker in
// its first two cells, so it cannot be mistaken for a new
// code line. ANSI sequences are preserved across breaks.
func wrapCodeLines(s string, limit int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if ansi.StringWidth(line) <= limit {
			continue
		}
		wrapped := strings.Split(ansi.Wrap(line, limit, " "), "\n")
		var out []string
		out = append(out, wrapped[0])
		for _, cont := range wrapped[1:] {
			// The marker takes two cells: rewrap the
			// continuation to fit beside it.
			for _, sub := range strings.Split(ansi.Wrap(cont, limit-2, " "), "\n") {
				out = append(out, "↳ "+sub)
			}
		}
		lines[i] = strings.Join(out, "\n")
	}
	return strings.Join(lines, "\n")
}

// highlight writes code to w, colored with style. It chooses the lexer and
// the formatter as quick.Highlight does, but takes the style itself rather
// than the name of a registered one.
func highlight(w io.Writer, code, language, formatter string, style *chroma.Style) error {
	l := lexerFor(language, code)
	l = chroma.Coalesce(l)

	f := formatters.Get(formatter)
	if f == nil {
		f = formatters.Fallback
	}

	it, err := l.Tokenise(nil, code)
	if err != nil {
		return fmt.Errorf("glamour: error tokenizing code: %w", err)
	}
	if err := f.Format(w, style, it); err != nil {
		return fmt.Errorf("glamour: error formatting code: %w", err)
	}
	return nil
}

// fillCodeBackground pads every line of rendered code to
// the block width with background-coloured spaces (fork
// v2.2.8). The block width is the widest line, extended to
// width (the text body width) when that is larger. A reset
// inside a line — the highlighter's line-end reset, a link
// injection's — would drop the ground for the cells after
// it, so the background is re-applied after every reset.
// The background and the SGR state active at each line's
// end are also re-asserted at the next line's start (fork
// v2.2.9): a plain fence is one chroma token, so the
// highlighter emits its SGR once for the whole block, and
// a consumer painting lines independently — a viewport, a
// cell-buffer renderer, a horizontal pan cut — otherwise
// shows every line after the first on the default ground.
func fillCodeBackground(s, bg string, width int) string {
	trailing := strings.HasSuffix(s, "\n")
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	inner := 0
	for _, ln := range lines {
		if w := ansi.StringWidth(ln); w > inner {
			inner = w
		}
	}
	if width > inner {
		inner = width
	}
	styled := func(text string) string {
		return styleText(StylePrimitive{BackgroundColor: &bg}, text)
	}
	bgSeq := styled(" ")
	bgSeq = bgSeq[:len(bgSeq)-len(" ")-len(ansi.ResetStyle)]
	var b strings.Builder
	active := ""
	for _, ln := range lines {
		// Re-assert the ground and the carried SGR state at
		// the line start, then track the state this line
		// leaves active for the next.
		b.WriteString(bgSeq)
		b.WriteString(active)
		ln = strings.ReplaceAll(ln, ansi.ResetStyle, ansi.ResetStyle+bgSeq)
		// Chroma resets with \x1b[0m, not ansi.ResetStyle
		// (\x1b[m): the block's last line — a whitespace
		// token for the trailing newline, padded either
		// side — left the cell after that reset on the
		// default ground, a notch in the bottom-left
		// corner (zogg v2.9.5).
		ln = strings.ReplaceAll(ln, "\x1b[0m", "\x1b[0m"+bgSeq)
		b.WriteString(ln)
		active = sgrStateAfter(active, ln, bgSeq)
		if pad := inner - ansi.StringWidth(ln); pad > 0 {
			b.WriteString(styled(strings.Repeat(" ", pad)))
		}
		b.WriteString("\n")
	}
	out := b.String()
	if !trailing {
		out = strings.TrimRight(out, "\n")
	}
	return out
}

// sgrStateAfter returns the SGR sequences in effect after
// line, given those active before it: a reset clears the
// state to the re-applied background, any other SGR
// accumulates. Replaying the result at the next line's
// start reproduces the highlighter's carried state there.
func sgrStateAfter(active, line, bgSeq string) string {
	for i := 0; i < len(line); i++ {
		if line[i] != 0x1b || i+1 >= len(line) {
			continue
		}
		if line[i+1] == ']' { // OSC: skip to BEL or ST
			j := i + 2
			for j < len(line) && line[j] != '\a' &&
				!(line[j] == 0x1b && j+1 < len(line) && line[j+1] == '\\') {
				j++
			}
			i = j
			continue
		}
		if line[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(line) && !(line[j] >= 0x40 && line[j] <= 0x7e) {
			j++
		}
		if j >= len(line) {
			break
		}
		if line[j] == 'm' {
			params := line[i+2 : j]
			if params == "" || params == "0" ||
				strings.HasPrefix(params, "0;") {
				active = bgSeq
			} else {
				active += line[i : j+1]
			}
		}
		i = j
	}
	return active
}

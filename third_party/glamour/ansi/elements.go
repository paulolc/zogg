package ansi

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"

	"charm.land/glamour/v2/internal/autolink"
	east "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

// ElementRenderer is called when entering a markdown node.
type ElementRenderer interface {
	Render(w io.Writer, ctx RenderContext) error
}

// StyleOverriderElementRenderer is called when entering a markdown node with a specific style.
type StyleOverriderElementRenderer interface {
	StyleOverrideRender(w io.Writer, ctx RenderContext, style StylePrimitive) error
}

// ElementFinisher is called when leaving a markdown node.
type ElementFinisher interface {
	Finish(w io.Writer, ctx RenderContext) error
}

// An Element is used to instruct the renderer how to handle individual markdown
// nodes.
type Element struct {
	Entering string
	Exiting  string
	Renderer ElementRenderer
	Finisher ElementFinisher
}

// NewElement returns the appropriate render Element for a given node.
func (tr *ANSIRenderer) NewElement(node ast.Node, source []byte) Element {
	ctx := tr.context

	switch node.Kind() {
	// Document
	case ast.KindDocument:
		// Each render starts a new document: reset the section state
		// so content preceding the first heading is not indented.
		ctx.resetSection()
		e := &BlockElement{
			Block:  &bytes.Buffer{},
			Style:  ctx.options.Styles.Document,
			Margin: true,
		}
		return Element{
			Renderer: e,
			Finisher: e,
		}

	// Heading
	case ast.KindHeading:
		n := node.(*ast.Heading)
		he := &HeadingElement{
			Level: n.Level,
			First: node.PreviousSibling() == nil,
		}
		if isTopLevel(node) {
			// Headings are indented at their own level.
			he.SectionIndent = int(headingSectionIndent(n.Level, ctx.options.SectionIndentStep))
		}
		return Element{
			Exiting:  "",
			Renderer: he,
			Finisher: he,
		}

	// Paragraph
	case ast.KindParagraph:
		if node.Parent() != nil {
			kind := node.Parent().Kind()
			if kind == ast.KindListItem {
				if ctx.options.ListItemParagraphSeparation &&
					node.PreviousSibling() != nil {
					return Element{Entering: "\n\n"}
				}
				return Element{}
			}
		}
		pe := &ParagraphElement{
			First: node.PreviousSibling() == nil,
		}
		if isTopLevel(node) {
			pe.SectionIndent = int(ctx.sectionIndent())
		}
		return Element{
			Renderer: pe,
			Finisher: &ParagraphElement{},
		}

	// Blockquote
	case ast.KindBlockquote:
		s := cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.BlockQuote, false)
		e := &BlockElement{
			Block:  &bytes.Buffer{},
			Style:  s,
			Margin: true,
		}
		if isTopLevel(node) {
			// The section indent is carried on the element, not folded
			// into the style's indent: the style's indent is a count of
			// indent tokens (the quote bar), so folding would repeat
			// the bar once per section column.
			e.SectionIndent = int(ctx.sectionIndent())
		}
		return Element{
			Entering: "\n",
			Renderer: e,
			Finisher: e,
		}

	// Lists
	case ast.KindList:
		s := ctx.options.Styles.List.StyleBlock
		if s.Indent == nil {
			var i uint
			s.Indent = &i
		}
		nested := false
		n := node.Parent()
		for n != nil {
			if n.Kind() == ast.KindList {
				i := ctx.options.Styles.List.LevelIndent
				s.Indent = &i
				nested = true
				break
			}
			n = n.Parent()
		}
		if !nested {
			// A top-level list gets the configurable base indent,
			// on top of which the per-level nesting indent applies
			// unchanged.
			s.Indent = addStyleIndent(s.Indent, uint(max(ctx.options.ListBaseIndent, 0)))
		}

		e := &BlockElement{
			Block:   &bytes.Buffer{},
			Style:   cascadeStyle(ctx.blockStack.Current().Style, s, false),
			Margin:  true,
			Newline: true,
		}
		if !nested && isTopLevel(node) {
			e.SectionIndent = int(ctx.sectionIndent())
		}
		return Element{
			Entering: "\n",
			Renderer: e,
			Finisher: e,
		}

	case ast.KindListItem:
		var l uint
		var e uint
		l = 1
		n := node
		for n.PreviousSibling() != nil && (n.PreviousSibling().Kind() == ast.KindListItem) {
			l++
			n = n.PreviousSibling()
		}
		if node.Parent().(*ast.List).IsOrdered() {
			e = l
			if node.Parent().(*ast.List).Start != 1 {
				e += uint(node.Parent().(*ast.List).Start) - 1
			}
		}

		post := "\n"
		if (node.LastChild() != nil && node.LastChild().Kind() == ast.KindList) ||
			node.NextSibling() == nil {
			post = ""
		}

		if node.FirstChild() != nil &&
			node.FirstChild().FirstChild() != nil &&
			node.FirstChild().FirstChild().Kind() == astext.KindTaskCheckBox {
			nc := node.FirstChild().FirstChild().(*astext.TaskCheckBox)

			return Element{
				Exiting: post,
				Renderer: &TaskElement{
					Checked: nc.IsChecked,
				},
			}
		}

		return Element{
			Exiting: post,
			Renderer: &ItemElement{
				IsOrdered:   node.Parent().(*ast.List).IsOrdered(),
				Enumeration: e,
			},
			Finisher: &ItemElement{
				IsOrdered:   node.Parent().(*ast.List).IsOrdered(),
				Enumeration: e,
			},
		}

	// Text Elements
	case ast.KindText:
		n := node.(*ast.Text)
		s := string(n.Segment.Value(source))

		if n.HardLineBreak() || n.SoftLineBreak() {
			s += "\n"
		}
		text := html.UnescapeString(s)
		if ctx.options.extraLinkIndex != nil && !isInsideLinkText(node) {
			// The caller supplied extra links: match them in this
			// text and render the matches as links.
			if elements := ctx.splitByExtraLinks(text); elements != nil {
				return Element{
					Renderer: &CompoundElement{Elements: elements},
				}
			}
		}
		return Element{
			Renderer: &BaseElement{
				Token: text,
				Style: ctx.options.Styles.Text,
			},
		}

	case ast.KindEmphasis:
		n := node.(*ast.Emphasis)
		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}
		return Element{
			Renderer: &EmphasisElement{
				Level:    n.Level,
				Children: children,
			},
		}

	case astext.KindStrikethrough:
		n := node.(*astext.Strikethrough)
		s := string(n.Text(source)) //nolint: staticcheck
		style := ctx.options.Styles.Strikethrough

		return Element{
			Renderer: &BaseElement{
				Token: html.UnescapeString(s),
				Style: style,
			},
		}

	case ast.KindThematicBreak:
		return Element{
			Entering: "",
			Exiting:  "",
			Renderer: indentedElement(ctx, node, &BaseElement{
				Style: ctx.options.Styles.HorizontalRule,
			}),
		}

	// Links
	case ast.KindLink:
		n := node.(*ast.Link)
		// When destinations are hidden, table links render inline: the
		// numbered reference list that their [N] suffixes point at is
		// suppressed, so the suffixes would dangle.
		isFooterLinks := !ctx.options.InlineTableLinks &&
			ctx.options.LinkDestinationPolicy != LinkDestinationsHidden &&
			isInsideTable(node)

		var children []ElementRenderer
		content, err := nodeContent(node, source)

		if isFooterLinks && err == nil {
			text := string(content)
			tl := tableLink{
				content:  text,
				href:     string(n.Destination),
				title:    string(n.Title),
				linkType: linkTypeRegular,
			}
			text = linkWithSuffix(tl, ctx.table.tableLinks)
			children = []ElementRenderer{&BaseElement{Token: text}}
		} else {
			nn := n.FirstChild()
			for nn != nil {
				children = append(children, tr.NewElement(nn, source).Renderer)
				nn = nn.NextSibling()
			}
		}

		return Element{
			Renderer: &LinkElement{
				BaseURL:  ctx.options.BaseURL,
				URL:      string(n.Destination),
				Children: children,
				SkipHref: isFooterLinks,
			},
		}
	case ast.KindAutoLink:
		n := node.(*ast.AutoLink)
		u := string(n.URL(source))
		isFooterLinks := !ctx.options.InlineTableLinks &&
			ctx.options.LinkDestinationPolicy != LinkDestinationsHidden &&
			isInsideTable(node)

		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}

		if len(children) == 0 {
			children = append(children, &BaseElement{Token: u})
		}

		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(u), "mailto:") {
			u = "mailto:" + u
		}

		var renderer ElementRenderer
		if isFooterLinks {
			domain := linkDomain(u)
			tl := tableLink{
				content:  domain,
				href:     u,
				linkType: linkTypeAuto,
			}
			if shortned, ok := autolink.Detect(u); ok {
				tl.content = shortned
			}
			text := linkWithSuffix(tl, ctx.table.tableLinks)

			renderer = &LinkElement{
				Children: []ElementRenderer{&BaseElement{Token: text}},
				URL:      u,
				SkipHref: true,
			}
		} else {
			isEmail := n.AutoLinkType == ast.AutoLinkEmail
			renderer = &LinkElement{
				Children: children,
				URL:      u,
				SkipText: !isEmail, // For non-email links, skip text (show only href)
				SkipHref: isEmail,  // For email links, skip href (hide mailto: URL)
			}
		}
		return Element{Renderer: renderer}

	// Images
	case ast.KindImage:
		n := node.(*ast.Image)
		text := string(n.Text(source)) //nolint: staticcheck
		isFooterLinks := !ctx.options.InlineTableLinks &&
			ctx.options.LinkDestinationPolicy != LinkDestinationsHidden &&
			isInsideTable(node)

		if isFooterLinks {
			if text == "" {
				text = linkDomain(string(n.Destination))
			}
			tl := tableLink{
				title:    string(n.Title),
				content:  text,
				href:     string(n.Destination),
				linkType: linkTypeImage,
			}
			text = linkWithSuffix(tl, ctx.table.tableImages)
		}

		return Element{
			Renderer: &ImageElement{
				Text:     text,
				BaseURL:  ctx.options.BaseURL,
				URL:      string(n.Destination),
				TextOnly: isFooterLinks,
			},
		}

	// Code
	case ast.KindFencedCodeBlock:
		n := node.(*ast.FencedCodeBlock)
		l := n.Lines().Len()
		s := ""
		for i := 0; i < l; i++ {
			line := n.Lines().At(i)
			s += string(line.Value(source))
		}
		return Element{
			Entering: "\n",
			Renderer: &CodeBlockElement{
				Code:          s,
				Language:      string(n.Language(source)),
				SectionIndent: sectionIndentOf(ctx, node),
			},
		}

	case ast.KindCodeBlock:
		n := node.(*ast.CodeBlock)
		l := n.Lines().Len()
		s := ""
		for i := 0; i < l; i++ {
			line := n.Lines().At(i)
			s += string(line.Value(source))
		}
		return Element{
			Entering: "\n",
			Renderer: &CodeBlockElement{
				Code:          s,
				SectionIndent: sectionIndentOf(ctx, node),
			},
		}

	case ast.KindCodeSpan:
		n := node.(*ast.CodeSpan)
		s := string(n.Text(source)) //nolint: staticcheck
		return Element{
			Renderer: &CodeSpanElement{
				Text:  html.UnescapeString(s),
				Style: cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.Code, false).StylePrimitive,
			},
		}

	// Tables
	case astext.KindTable:
		table := node.(*astext.Table)
		te := &TableElement{
			table:  table,
			source: source,
		}
		if isTopLevel(node) {
			te.SectionIndent = int(ctx.sectionIndent())
		}
		return Element{
			Entering: "\n",
			Exiting:  "\n",
			Renderer: te,
			Finisher: te,
		}

	case astext.KindTableCell:
		n := node.(*astext.TableCell)
		var children []ElementRenderer
		nn := n.FirstChild()
		for nn != nil {
			children = append(children, tr.NewElement(nn, source).Renderer)
			nn = nn.NextSibling()
		}

		r := &TableCellElement{
			Children: children,
			Head:     node.Parent().Kind() == astext.KindTableHeader,
		}
		return Element{
			Renderer: r,
		}

	case astext.KindTableHeader:
		return Element{
			Finisher: &TableHeadElement{},
		}
	case astext.KindTableRow:
		return Element{
			Finisher: &TableRowElement{},
		}

	// HTML Elements
	case ast.KindHTMLBlock:
		n := node.(*ast.HTMLBlock)
		if ctx.options.ImageProtocol != ImageProtocolNone {
			if el := parseHTMLImages(ctx, string(n.Text(source))); el != nil { //nolint: staticcheck
				return Element{Renderer: indentedElement(ctx, node, el)}
			}
		}
		return Element{
			Renderer: indentedElement(ctx, node, &BaseElement{
				Token: ctx.SanitizeHTML(string(n.Text(source)), true), //nolint: staticcheck
				Style: ctx.options.Styles.HTMLBlock.StylePrimitive,
			}),
		}
	case ast.KindRawHTML:
		n := node.(*ast.RawHTML)
		if ctx.options.ImageProtocol != ImageProtocolNone {
			if el := parseHTMLImages(ctx, string(n.Text(source))); el != nil { //nolint: staticcheck
				return Element{Renderer: el}
			}
		}
		return Element{
			Renderer: &BaseElement{
				Token: ctx.SanitizeHTML(string(n.Text(source)), true), //nolint: staticcheck
				Style: ctx.options.Styles.HTMLSpan.StylePrimitive,
			},
		}

	// Definition Lists
	case astext.KindDefinitionList:
		s := cascadeStyle(ctx.blockStack.Current().Style, ctx.options.Styles.DefinitionList, false)
		e := &BlockElement{
			Block:   &bytes.Buffer{},
			Style:   s,
			Margin:  true,
			Newline: true,
		}
		if isTopLevel(node) {
			e.SectionIndent = int(ctx.sectionIndent())
		}
		return Element{
			Renderer: e,
			Finisher: e,
		}

	case astext.KindDefinitionTerm:
		return Element{
			Entering: "\n",
			Renderer: &BaseElement{
				Style: ctx.options.Styles.DefinitionTerm,
			},
		}

	case astext.KindDefinitionDescription:
		return Element{
			Exiting: "\n",
			Renderer: &BaseElement{
				Style: ctx.options.Styles.DefinitionDescription,
			},
		}

	// Handled by parents
	case astext.KindTaskCheckBox:
		// handled by KindListItem
		return Element{}
	case ast.KindTextBlock:
		return Element{}

	case east.KindEmoji:
		n := node.(*east.Emoji)
		return Element{
			Renderer: &BaseElement{
				Token: string(n.Value.Unicode),
			},
		}

	// Unknown case
	default:
		fmt.Println("Warning: unhandled element", node.Kind().String())
		return Element{}
	}
}

// isTopLevel reports whether node is a direct child of the document, i.e.
// a block whose lines the section indentation option indents.
func isTopLevel(node ast.Node) bool {
	p := node.Parent()
	return p != nil && p.Kind() == ast.KindDocument
}

// sectionIndentOf returns the section indentation of a top-level node, and
// zero for nested ones, which the enclosing block already indents.
func sectionIndentOf(ctx RenderContext, node ast.Node) int {
	if !isTopLevel(node) {
		return 0
	}
	return int(ctx.sectionIndent())
}

// isInsideLinkText reports whether node lies inside an existing link,
// autolink or image: text inside an existing explicit link is never
// re-matched as an extra link.
func isInsideLinkText(node ast.Node) bool {
	for n := node.Parent(); n != nil; n = n.Parent() {
		switch n.Kind() {
		case ast.KindLink, ast.KindAutoLink, ast.KindImage:
			return true
		}
	}
	return false
}

// indentedElement wraps a renderer so that every line it renders is
// indented by the node's section indentation. Blocks that render through
// their own margin writer apply the indentation themselves; this is for
// elements that write directly into the enclosing block.
func indentedElement(ctx RenderContext, node ast.Node, r ElementRenderer) ElementRenderer {
	indent := sectionIndentOf(ctx, node)
	if indent == 0 {
		return r
	}
	return &indentedRenderer{renderer: r, indent: indent}
}

// An indentedRenderer renders its delegate through an indent writer.
type indentedRenderer struct {
	renderer ElementRenderer
	indent   int
}

// Render renders the indented element.
func (e *indentedRenderer) Render(w io.Writer, ctx RenderContext) error {
	iw := NewIndentWriter(w, e.indent, nil)
	if err := e.renderer.Render(iw, ctx); err != nil {
		_ = iw.Close() //nolint:errcheck
		return err
	}
	if err := iw.Close(); err != nil {
		return fmt.Errorf("glamour: error closing indent writer: %w", err)
	}
	return nil
}

package ansi

import (
	"fmt"
	"io"
	"net/url"

	east "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// HyperlinkMode controls how hyperlinks are rendered.
type HyperlinkMode int

const (
	// HyperlinkModeAuto renders link text followed by the URL in parentheses,
	// with an OSC 8 hyperlink sequence applied to the URL.
	HyperlinkModeAuto HyperlinkMode = iota
	// HyperlinkModeInline renders only the link text, underlined, with an
	// OSC 8 hyperlink sequence applied to it. The URL is hidden.
	// Use this when the terminal is known to support OSC 8 hyperlinks.
	HyperlinkModeInline
)

// LinkDestinationPolicy controls whether link destinations are rendered as
// visible text.
type LinkDestinationPolicy int

const (
	// LinkDestinationsShown is the default: destinations are rendered
	// exactly as upstream glamour does.
	LinkDestinationsShown LinkDestinationPolicy = iota
	// LinkDestinationsHidden suppresses link destinations as visible text:
	// the destination appended after inline link text, the numbered
	// reference lists printed after tables, and the destinations of links
	// and images inside tables. Link text, styling and OSC 8 hyperlink
	// sequences are unaffected.
	LinkDestinationsHidden
)

// TableFrame selects how a table's frame is rendered.
type TableFrame int

const (
	// TableFrameDefault is upstream glamour's rendering: no outer border,
	// no separators between rows.
	TableFrameDefault TableFrame = iota
	// TableFrameHeavyBox renders a complete box grid: a heavy outer border
	// and header separator, light inner column separators and light
	// separators between rows, with the junction glyphs of the glowex
	// reference sample.
	TableFrameHeavyBox
)

// ImageProtocol is the graphics protocol used to render images inline.
type ImageProtocol int

const (
	// ImageProtocolNone renders images as styled text and links only.
	ImageProtocolNone ImageProtocol = iota
	// ImageProtocolKitty renders images using the Kitty graphics protocol.
	ImageProtocolKitty
	// ImageProtocolSixel renders images using the Sixel graphics format.
	ImageProtocolSixel
	// ImageProtocolKittyPlaceholders renders images using the Kitty
	// graphics protocol with Unicode placeholders. The image is transmitted
	// out-of-band (see [ANSIRenderer.GraphicsCommands]) and displayed via
	// Unicode placeholder characters that anchor the image to the text
	// grid. This is meant for full-screen TUI applications whose
	// cell-based renderers would drop raw graphics escape sequences, and
	// makes images move naturally with the text when scrolling, without
	// re-transmitting the image data.
	ImageProtocolKittyPlaceholders
)

// Options is used to configure an ANSIRenderer.
type Options struct {
	BaseURL          string
	WordWrap         int
	TableWrap        *bool
	InlineTableLinks bool
	PreserveNewLines bool
	Styles           StyleConfig
	ChromaFormatter  string
	HyperlinkMode    HyperlinkMode
	ImageProtocol    ImageProtocol

	// MaxImageColumns and MaxImageRows limit the number of terminal cells an
	// image may occupy, in addition to the constraints of the surrounding
	// blocks. Zero means no limit.
	MaxImageColumns int
	MaxImageRows    int

	// MaxImagePixels limits the number of pixels of images that are decoded
	// and displayed. Images exceeding the limit are skipped, since decoding
	// them can exhaust memory. The limit is checked against the image header
	// before any pixel decoding. Zero applies [DefaultMaxImagePixels]; a
	// negative value means no limit.
	MaxImagePixels int

	// LoadRemoteImages enables loading images referenced by http(s) URLs.
	// It is disabled by default: fetching remote images reveals the
	// reader's IP address to the image's host and uses bandwidth, much
	// like a tracking pixel would.
	LoadRemoteImages bool

	// RemoteImageNotLoadedNote is appended right after the URL of a remote
	// image that was not loaded because LoadRemoteImages is disabled. A nil
	// value renders a generic note; an empty string renders none, which is
	// useful for applications that load the images in a second pass and
	// don't want to claim they were not loaded in between.
	RemoteImageNotLoadedNote *string

	// LinkDestinationPolicy controls whether link destinations are rendered
	// as visible text. The zero value preserves upstream behaviour.
	LinkDestinationPolicy LinkDestinationPolicy

	// TableFrame selects how tables are framed. The zero value preserves
	// upstream behaviour.
	TableFrame TableFrame

	// SectionIndentStep indents a heading at level L by
	// (L - 1) * step, capped at MaxSectionIndent; section body content is
	// indented one column more than its heading. Zero or negative
	// disables the feature.
	SectionIndentStep int

	// ListBaseIndent is an extra base indent added to top-level lists, on
	// top of which the per-level nesting indent applies unchanged.
	ListBaseIndent int

	// ListItemParagraphSeparation separates a list item's
	// second and later paragraphs from what precedes them
	// with a blank line. Upstream renders them flush
	// against the previous paragraph, merging the text.
	ListItemParagraphSeparation bool

	// CodeBlockWrapBodyWidth and CodeBlockWrapWideWidth are
	// the total rendered line widths (document margin and
	// code indent included) the code_block style's "wrap"
	// option wraps at: "body" the text body width, "wide"
	// the terminal edge (fork v2.2.5). Zero disables that
	// wrap mode. The style default is "none", so setting
	// the widths alone changes nothing.
	CodeBlockWrapBodyWidth int
	CodeBlockWrapWideWidth int

	// H1Uppercase renders H1 heading text in ALL CAPS.
	H1Uppercase bool

	// ExtraLinks are text-to-destination pairs the renderer treats as
	// links: every occurrence of Text found in the document's text is
	// rendered as a link to Destination. Text inside an existing explicit
	// link is never re-matched.
	ExtraLinks []ExtraLink

	// LinksInCodeBlocks lets [ExtraLinks] match inside fenced and indented
	// code blocks. Inline code spans are never matched.
	LinksInCodeBlocks bool

	// BrokenDestinations are destinations that render with the broken link
	// style (see [StyleConfig.BrokenLink]).
	BrokenDestinations []string

	// extraLinkIndex and brokenDestinationSet are derived from the fields
	// above by NewRenderContext.
	extraLinkIndex       *extraLinkIndex
	brokenDestinationSet map[string]struct{}

	// caches holds the renderer's image caches. It is set by
	// NewRenderContext; a nil value means images are loaded without
	// caching.
	caches *imageCaches
}

// ANSIRenderer renders markdown content as ANSI escaped sequences.
type ANSIRenderer struct { //nolint: revive
	context RenderContext
}

// NewRenderer returns a new ANSIRenderer with style and options set.
func NewRenderer(options Options) *ANSIRenderer {
	return &ANSIRenderer{
		context: NewRenderContext(options),
	}
}

// GraphicsCommands returns the out-of-band graphics protocol sequences
// (image transmission and placement commands) collected during the last
// render. Callers using [ImageProtocolKittyPlaceholders] must write these
// sequences to the terminal before displaying the rendered document, since
// the document itself only contains Unicode placeholders referencing them.
func (r *ANSIRenderer) GraphicsCommands() []string {
	return *r.context.graphicsCommands
}

// RegisterFuncs implements NodeRenderer.RegisterFuncs.
func (r *ANSIRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	// blocks
	reg.Register(ast.KindDocument, r.renderNode)
	reg.Register(ast.KindHeading, r.renderNode)
	reg.Register(ast.KindBlockquote, r.renderNode)
	reg.Register(ast.KindCodeBlock, r.renderNode)
	reg.Register(ast.KindFencedCodeBlock, r.renderNode)
	reg.Register(ast.KindHTMLBlock, r.renderNode)
	reg.Register(ast.KindList, r.renderNode)
	reg.Register(ast.KindListItem, r.renderNode)
	reg.Register(ast.KindParagraph, r.renderNode)
	reg.Register(ast.KindTextBlock, r.renderNode)
	reg.Register(ast.KindThematicBreak, r.renderNode)

	// inlines
	reg.Register(ast.KindAutoLink, r.renderNode)
	reg.Register(ast.KindCodeSpan, r.renderNode)
	reg.Register(ast.KindEmphasis, r.renderNode)
	reg.Register(ast.KindImage, r.renderNode)
	reg.Register(ast.KindLink, r.renderNode)
	reg.Register(ast.KindRawHTML, r.renderNode)
	reg.Register(ast.KindText, r.renderNode)
	reg.Register(ast.KindString, r.renderNode)

	// tables
	reg.Register(astext.KindTable, r.renderNode)
	reg.Register(astext.KindTableHeader, r.renderNode)
	reg.Register(astext.KindTableRow, r.renderNode)
	reg.Register(astext.KindTableCell, r.renderNode)

	// definitions
	reg.Register(astext.KindDefinitionList, r.renderNode)
	reg.Register(astext.KindDefinitionTerm, r.renderNode)
	reg.Register(astext.KindDefinitionDescription, r.renderNode)

	// footnotes
	reg.Register(astext.KindFootnote, r.renderNode)
	reg.Register(astext.KindFootnoteList, r.renderNode)
	reg.Register(astext.KindFootnoteLink, r.renderNode)
	reg.Register(astext.KindFootnoteBacklink, r.renderNode)

	// checkboxes
	reg.Register(astext.KindTaskCheckBox, r.renderNode)

	// strikethrough
	reg.Register(astext.KindStrikethrough, r.renderNode)

	// emoji
	reg.Register(east.KindEmoji, r.renderNode)
}

func (r *ANSIRenderer) renderNode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	writeTo := io.Writer(w)
	bs := r.context.blockStack

	// children get rendered by their parent
	if isChild(node) {
		return ast.WalkContinue, nil
	}

	e := r.NewElement(node, source)
	if entering { //nolint: nestif
		// everything below the Document element gets rendered into a block buffer
		if bs.Len() > 0 {
			writeTo = io.Writer(bs.Current().Block)
		}

		_, _ = io.WriteString(writeTo, e.Entering)
		if e.Renderer != nil {
			err := e.Renderer.Render(writeTo, r.context)
			if err != nil {
				return ast.WalkStop, fmt.Errorf("glamour: error rendering: %w", err)
			}
		}
	} else {
		// everything below the Document element gets rendered into a block buffer
		if bs.Len() > 0 {
			writeTo = io.Writer(bs.Parent().Block)
		}

		// if we're finished rendering the entire document,
		// flush to the real writer
		if node.Type() == ast.TypeDocument {
			writeTo = w
		}

		if e.Finisher != nil {
			err := e.Finisher.Finish(writeTo, r.context)
			if err != nil {
				return ast.WalkStop, fmt.Errorf("glamour: error finishing render: %w", err)
			}
		}

		// flush any remaining image sequences at the end of the document
		if node.Type() == ast.TypeDocument {
			if err := r.context.flushPendingImages(w); err != nil {
				return ast.WalkStop, err
			}
		}

		_, _ = io.WriteString(bs.Current().Block, e.Exiting)
	}

	return ast.WalkContinue, nil
}

func isChild(node ast.Node) bool {
	for n := node.Parent(); n != nil; n = n.Parent() {
		// These types are already rendered by their parent
		switch n.Kind() {
		case ast.KindCodeSpan, ast.KindAutoLink, ast.KindLink, ast.KindImage, ast.KindEmphasis, astext.KindStrikethrough, astext.KindTableCell:
			return true
		}
	}

	return false
}

func resolveRelativeURL(baseURL string, rel string) string {
	if baseURL == "" {
		return rel
	}
	u, err := url.Parse(rel)
	if err != nil {
		return rel
	}
	if u.IsAbs() {
		return rel
	}

	base, err := url.Parse(baseURL)
	if err != nil {
		return rel
	}
	return base.ResolveReference(u).String()
}

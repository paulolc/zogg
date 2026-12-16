package glamour

import (
	"fmt"

	"charm.land/glamour/v2/ansi"
)

// This file carries the glowex fork's additions to glamour's public API:
// renderer options that are strictly opt-in (a consumer that sets none of
// them renders byte-identically to upstream v2.1.0) and the rendered link
// map. See docs/glowex-fork.md for the full documentation.

// A Link describes one link in rendered output: its destination and the
// fragments that locate its visible text.
type Link = ansi.Link

// A LinkFragment is the span of one visible piece of a rendered link: a
// wrapped link has one fragment per line it occupies.
type LinkFragment = ansi.LinkFragment

// An ExtraLink supplies an implicit link: a text-to-destination pair that
// the renderer treats as a link during rendering.
type ExtraLink = ansi.ExtraLink

// LinkDestinationPolicy controls whether link destinations are rendered as
// visible text. See [WithLinkDestinationPolicy].
type LinkDestinationPolicy = ansi.LinkDestinationPolicy

// TableFrame selects how a table's frame is rendered. See [WithTableFrame].
type TableFrame = ansi.TableFrame

// defaultSectionIndentStep is the heading indentation per level used by
// [WithSectionIndentation] when it is enabled with a zero step.
const defaultSectionIndentStep = 3

// WithLinkDestinationPolicy sets how link destinations are rendered.
// [ansi.LinkDestinationsShown] (the default) renders destinations exactly as
// upstream glamour does; [ansi.LinkDestinationsHidden] suppresses them
// everywhere the renderer would print them: the destination appended after
// inline link text, the numbered reference lists printed after tables, and
// the destinations of links and images inside tables (whose [N] reference
// suffixes are dropped along with the lists they point at). Link text, link
// styling and OSC 8 hyperlink sequences are unaffected, so a pager can
// still show a selected link's destination from the hyperlink sequence or
// the rendered link map (see [TermRenderer.RenderWithLinkMap]).
func WithLinkDestinationPolicy(policy LinkDestinationPolicy) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.LinkDestinationPolicy = policy
		return nil
	}
}

// WithTableFrame sets how tables are framed. [ansi.TableFrameDefault] (the
// default) is upstream glamour's rendering. [ansi.TableFrameHeavyBox] draws
// a complete box grid: a heavy outer border and header separator, light
// inner column separators and light separators between rows, with the
// junction glyphs of the glowex reference sample. Column widths, cell
// padding and alignment are computed as in the default rendering — by the
// same resizer over the same cell content — with the two columns of outer
// border taken out of the table's width budget, so a framed table fits its
// block exactly as an unframed one does. The style's separator characters
// (row_separator, column_separator, center_separator) are ignored in this
// mode.
func WithTableFrame(frame TableFrame) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.TableFrame = frame
		return nil
	}
}

// WithSectionIndentation indents sections with a hanging scheme: a heading
// at level L is indented (L-1) * step columns, capped at 12, and the
// section's body content (paragraphs, lists, tables, code, ...) is indented
// one column more than its heading. H1 sections therefore have their heading
// at 0 and body at 1, H2 at step and step+1, H3 at 2*step and 2*step+1, and
// so on. Content before the first heading is not indented.
// The indentation composes with word wrap (wrapped lines are indented too,
// and the wrap width shrinks accordingly) and with the table frame option.
// A step of zero selects the default step of 3.
func WithSectionIndentation(step int) TermRendererOption {
	return func(tr *TermRenderer) error {
		if step < 0 {
			return fmt.Errorf("glamour: negative section indentation step: %d", step)
		}
		if step == 0 {
			step = defaultSectionIndentStep
		}
		tr.ansiOptions.SectionIndentStep = step
		return nil
	}
}

// WithListBaseIndent adds a base indent to lists that are not nested inside
// other lists, on top of which the renderer's per-level nesting indent
// applies unchanged. glowex uses 2.
func WithListBaseIndent(indent int) TermRendererOption {
	return func(tr *TermRenderer) error {
		if indent < 0 {
			return fmt.Errorf("glamour: negative list base indent: %d", indent)
		}
		tr.ansiOptions.ListBaseIndent = indent
		return nil
	}
}

// WithListItemParagraphSeparation separates a list item's
// second and later paragraphs from what precedes them with
// a blank line, instead of upstream's flush merge. zogg's
// inline <details> regions become summary and body
// paragraphs inside the item and need the separation.
func WithListItemParagraphSeparation() TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.ListItemParagraphSeparation = true
		return nil
	}
}

// WithCodeBlockWrapWidths supplies the widths the
// code_block style's "wrap" option wraps code lines at
// (fork v2.2.5): body is the text body width ("wrap":
// "body"), wide the terminal edge ("wrap": "wide"), both
// as total rendered line widths including the document
// margin and the code block's own indent. The style
// default "none" never wraps, so supplying widths alone
// renders byte-identically to upstream; wrapped
// continuation lines carry a "↳ " marker, and newlines
// in the code are always respected.
func WithCodeBlockWrapWidths(body, wide int) TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.CodeBlockWrapBodyWidth = body
		tr.ansiOptions.CodeBlockWrapWideWidth = wide
		return nil
	}
}

// WithH1Uppercase renders H1 heading text in ALL CAPS. This is a rendering
// option only; it does not affect anchor or slug semantics.
func WithH1Uppercase() TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.H1Uppercase = true
		return nil
	}
}

// WithExtraLinks supplies extra links — text-to-destination pairs — that
// the renderer must treat as links during rendering: every occurrence of
// the text is styled and hyperlinked like link text. Extra links are
// glowex's mechanism for implicit filesystem links: the text is often the
// file's name and the destination an absolute path. Text inside an
// existing explicit link is never re-matched, and the link's destination is
// never printed as text; callers retrieve it from the OSC 8 sequence or
// the rendered link map (see [TermRenderer.RenderWithLinkMap]). Where
// definitions overlap, the longest text wins at each position.
func WithExtraLinks(links ...ExtraLink) TermRendererOption {
	return func(tr *TermRenderer) error {
		for _, l := range links {
			if l.Text == "" {
				return fmt.Errorf("glamour: extra link with empty text")
			}
			if l.Destination == "" {
				return fmt.Errorf("glamour: extra link %q with empty destination", l.Text)
			}
		}
		tr.ansiOptions.ExtraLinks = append(tr.ansiOptions.ExtraLinks, links...)
		return nil
	}
}

// WithLinksInCodeBlocks lets the extra links supplied via
// [WithExtraLinks] match inside fenced and indented code blocks, where the
// matched text is re-styled as a link. Inline code spans are never matched.
func WithLinksInCodeBlocks() TermRendererOption {
	return func(tr *TermRenderer) error {
		tr.ansiOptions.LinksInCodeBlocks = true
		return nil
	}
}

// WithBrokenDestinations marks the given destinations as broken: links to
// them — explicit or extra — render with the broken link style, the style
// config's broken_link entry, or a built-in default (red, crossed out)
// when the style defines none. Destinations are compared after resolving
// them against the base URL (see [WithBaseURL]).
func WithBrokenDestinations(destinations ...string) TermRendererOption {
	return func(tr *TermRenderer) error {
		for _, d := range destinations {
			if d == "" {
				return fmt.Errorf("glamour: empty broken destination")
			}
		}
		tr.ansiOptions.BrokenDestinations = append(tr.ansiOptions.BrokenDestinations, destinations...)
		return nil
	}
}

// RenderWithLinkMap renders the markdown and returns the rendered string
// alongside its link map: one entry per link in the output, in document
// order, carrying the link's destination and the fragments that locate its
// visible text — every wrapped piece of the link is one fragment, with its
// zero-based line index and its half-open range of cell columns
// ([LinkFragment.Start], [LinkFragment.End]). Consumers can locate every
// rendered link from the map without searching the text: the fragment
// containing a given cell is the link the cursor is on, and the entry's
// destination is where it leads.
//
// Every OSC 8 hyperlink region of the output is reported, which covers
// explicit links, autolinks, images, links injected via [WithExtraLinks]
// (including inside code blocks when [WithLinksInCodeBlocks] is set), and
// the numbered reference lists printed after tables. Links whose URL is
// only an anchor (rendered without an OSC 8 sequence) are not reported.
func (tr *TermRenderer) RenderWithLinkMap(in string) (string, []Link, error) {
	b, err := tr.RenderBytes([]byte(in))
	if err != nil {
		return "", nil, err
	}
	out := string(b)
	return out, ansi.ExtractLinks(out), nil
}

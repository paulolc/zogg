# Design: glowex

A fork of glow (charmbracelet/glow, v3 line at commit `8b0600f`) that turns
the pager into a browser: hyperlinks you can walk with the cursor keys,
destinations in the status bar instead of inline, and prose wrapped in a
centred 80-column column.

Decisions were settled in three grilling rounds with Paulo (2026-11-28).
Round/Question references (Q1–Q8, R2Q1–R2Q8, D1–D6) point at those
settlements.
Terms are defined in `../GLOSSARY.md`. The architecture is recorded in
`adr/0002-renderer-layer-in-glamour-fork.md`, which supersedes
`adr/0001-link-spans-by-post-processing.md`.

## Objective

glow already lists a directory's markdown files and opens one for viewing,
but the viewing is static: links are dead text, and glamour appends each
link's URL right after its text, breaking the reading line. glowex makes the
pager behave like a browser while remaining, underneath, an unmodified-as-
possible glow. Its flagship feature (F0) goes further than a browser:
strings in a document become links *implicitly*, derived from the
filesystem layout that mirrors the document's own heading tree — no link
syntax in the source at all.

Success is a reader who can open a directory of interlinked notes, walk the
links of a page with the arrow keys, see where each link leads before
following it, follow it, and come back — with prose sitting in a calm
centred column and code left unwrapped.

## Scope

Four features, all in the TUI pager only. The CLI print path keeps glow's
existing behaviour when it is used — but launching glowex on a single
file now opens the TUI by default (Paulo, 2026-11-28): when both stdin
and stdout are terminals, a file argument routes to the TUI without
needing `-t`. Printing remains the behaviour when either stream is not
a terminal (pipes, redirection, scripts), for `-` (stdin), and when a
pager (`-p`) is requested.

- **F0 — Implicit links** (round D, D1–D6): the flagship feature
- **F1 — Link walking and following** (Q2–Q5, R2Q2–R2Q4, R2Q7, R2Q8)
- **F2 — Destination in the status bar; no URL in the text** (feature ask 2,
  R2Q5)
- **F3 — Centred column** (feature ask 3, Q6, R2Q6)

Out of scope: the mdh end-of-document link-catalog syntax (glowex derives
its implicit links from the filesystem instead — F0); fetching remote
content; horizontal scrolling; editing; any removal of upstream glow
features (Q7).

## Facts from the source (verified 2026-11-28)

- glow has **no link code at all**; links are glamour's. Upstream glamour
  renders a link as `text` + space + destination as printable characters
  (except bare `#anchor` destinations, which get no suffix), wrapped in
  OSC 8 escapes.
- Since v1.2.0 glowex consumes the glowex fork of glamour (ADR 0002):
  the renderer hides link destinations, frames tables, indents sections
  and reports every rendered link through a link map. The upstream facts
  below describe the baseline the fork extends.
- The pager (`ui/pager.go`) is a bubbles viewport over glamour's rendered
  string; it already has a 1-line status bar (document note, scroll %,
  help hint) plus a transient status-message mode.
- Glamour never wraps code-block lines; glow truncates long lines only in
  its line-number path. The pager has no horizontal scrolling; ←/→/esc in
  the pager return to the listing.
- Width today: flag/config `width`, default resolving to terminal width
  capped at 120, else 80. Config file `glow.yml` (viper); template already
  carries `width: 80`.

## F0 — Implicit links

The feature glowex exists for. A document's strings become links without
any link syntax in the source, because the filesystem already encodes the
catalog: directories mirror the document's heading tree, and a file's name
is the string it links.

### The convention

- Opening a document `…/<name>.md` defines its **link root**: the sibling
  directory `…/<name>/`, if it exists. No link root, no implicit links.
- Every position in the document belongs to a **section path**: the
  heading texts of the headings above that position, outermost first,
  using heading text verbatim (trimmed) as the components. Text before
  the first heading (the preamble) has an empty path.
- **Path compression** (amended Nov 28, 2026, replacing the orphan-level
  rule): the path is built only from headings that actually exist — a
  skipped or missing heading level contributes no component at all. A
  section under an H2 with no H1 above it has the one-component path of
  that H2; a section under H1 → H3 has a two-component path. Known
  trade-off, accepted: level position is not preserved, so the same
  heading text at two different levels under one parent resolves to the
  same directory.
- For a section with path `H1/…/Hn`, the **candidate set** is the set of
  markdown files (glow's extensions) sitting directly in
  `<link root>/H1/…/Hn/` — no recursion (D3). The scan is taken fresh at
  each render, so a file created while reading appears on the next
  render/reload.
- A candidate's name without its extension is a **match string**. Every
  occurrence of a match string within that section is an implicit link to
  that file (D1).

Worked example (Paulo's): `./bible-books.md` is open; the file
`./bible-books/Books of the Bible/Jeremiah.md` exists. Every `Jeremiah`
inside the H1 section "Books of the Bible" links to that file; a
`Jeremiah` anywhere else in the document does not. If "Books of the
Bible" were an H2 with no H1 above it, the path would be the same —
compression contributes no component for the missing H1.

### Matching (D1)

- Case-sensitive; the string must match the filename exactly.
- Word-bounded: a boundary is any character that is not a letter or
  digit. Box-drawing characters, punctuation and whitespace all delimit —
  which is what makes names inside box diagrams matchable.
- When candidates overlap at a position (`John`, `John Mark`), the
  longest match wins.
- **Implicit matching reaches into fenced and indented code blocks.**
  This is deliberate: the bible-books box diagram is a code block, and its
  book names are the links that matter most. It does *not* reach into
  inline code spans in prose (D5).

### Exclusions (D4)

- Text already inside an explicit markdown link is never implicitly
  matched — no double links; the explicit link wins.
- Heading lines themselves are never matched: a heading is structure.

### Properties

- An implicit link is always of file kind. Its destination *as authored*,
  for the status bar (F2), is the path relative to the document's
  directory, e.g. `bible-books/Books of the Bible/Jeremiah.md`.
- Implicit links join the same link table as explicit links and are
  indistinguishable from them downstream: same page-local walk (F1), same
  status-bar display (F2), same follow and history behaviour.
- Configuration (`glow.yml`): `implicit_links` (default `true`; `false`
  disables the feature) (D6). The link-root convention itself is fixed
  in v1. (The `no_parent_dirname` key from the original D2/D6 design
  was removed with the orphan-level rule on Nov 28, 2026.)

## F1 — Link walking and following

### Link extraction and spans (shared with F2)

On each render, the pager builds the document's link table:

1. Parse the source with goldmark; collect `*ast.Link` nodes in document
   order. This yields inline, reference and autolink links (Q5), and by
   construction excludes images (`*ast.Image`). Explicit links never
   occur inside code spans or blocks — but those regions are still
   scanned for implicit links (F0), whose matches are merged into the
   same table; an implicit match overlapping an explicit link's text is
   dropped (D4). Final walk order is rendered document order, after span
   location.
2. For each link keep: text (plain), destination **as authored**, and kind
   (file / anchor / external) derived from the destination.
3. Locate spans from the renderer's link map (ADR 0002): the fork's
   `RenderWithLinkMap` returns each link's destination and its fragments
   — a wrapped link yields several cell-column fragments. No text search
   is involved, so duplicate texts, transformed case and clipped
   destinations cannot confuse the table. Anchor-only links (`#slug`)
   carry no OSC 8 sequence and are therefore absent from the map; their
   spans are located by text, in source order, with the same
   whitespace-tolerant match as before.
4. The fork suppresses appended destinations while rendering
   (`WithLinkDestinationPolicy(LinkDestinationsHidden)`), so there is no
   text-side suffix to strip. Implicit links are supplied to the renderer
   as extra links (`WithExtraLinks`) and appear in the same map as
   explicit links.

The link table is rebuilt on every re-render (resize, reload), and the
selection is preserved by link index when the table is identical.

### The walk (R2Q2, as amended by Paulo; positional amendment 2026-11-28)

The walk is **page-local** and **positional**. The selection never jumps
to an off-screen link. Each cursor key moves the selection to the
nearest visible link in that direction; a link's position is its first
fragment's (line, column):

- **↓** selects the visible link on the nearest line below the selected
  link's line; if several links share that line, the one whose column is
  nearest the selected link's column. **↑** mirrors it.
- **→** selects the next visible link to the right **on the same line**;
  if there is none, it does nothing. **←** mirrors it.
- **With no selection:** ↓ selects the first visible link, ↑ the last
  visible link; ←/→ do nothing.
- **↓/↑ with no visible link in that direction** line-scroll one line
  instead (the reading-flow falloff): repeated presses keep scrolling,
  and links entering the page become selectable as they appear. ←/→
  never scroll.
- Selection follows scrolling only in this sense: when the selected link's
  span leaves the page (by any scroll), the selection clears. *(Ada's
  default, flagged for review: the alternative — remembering the link and
  reselecting on return — fights the page-local rule.)*
- `j`/`k`, PgUp/PgDn, space, `u`/`d`, `g`/`G` and the mouse wheel scroll as
  in glow today (R2Q2). In a document with no links at all, ↑/↓ scroll
  lines, so the arrows are never dead (R2Q2).
- The selected link is drawn in reverse video across all its span
  fragments, over glamour's link styling (R2Q4) and over the underline
  every link carries at rest (F2). Selecting a link scrolls
  nothing by itself: by construction the selected link is always visible.

### Following (Q2, R2Q7)

Enter follows the selected link:

- **Relative file destination:** resolve against the current document's
  directory. If the file exists and is a markdown file (glow's extensions:
  `.md .mdown .mkdn .mkd .markdown`), open it in the pager and push
  history. A `#fragment` suffix also applies the anchor rule after opening.
  Missing file, or a non-markdown target: status-bar message, no
  navigation.
- **Anchor destination (`#slug`):** scroll so the heading with that slug
  (GitHub-style slugification of heading text) is at the top; push history.
  Unknown slug: status-bar message, no movement.
- **External (`http:`, `https:`, `mailto:`, any other scheme):** never
  fetched. Enter hands the destination to the OS opener (`open` /
  `xdg-open` / `start`). Failure to open: status-bar message.

### History (Q3)

- **shift+←** goes back, **shift+→** goes forward (plain ←/→ move the
  link selection positionally — see The walk; these replace the pager's
  original "← exits to listing"; esc keeps that meaning). The status bar
  carries a left-anchored hint after the logo: `⇧←/⇧→ history`.
- Entries record document path, scroll offset, and selected link index, so
  back restores the page as it was. Cap 100 entries; a new follow truncates
  the forward chain, as in a browser.
- Back from the oldest entry returns to the listing.

### Mouse (Paulo, 2026-11-28)

Mouse support is on by default in the TUI (the `mouse` config key, or
`--mouse=false`, disables it; upstream glow defaulted it off).

- The wheel scrolls the viewport. As with any scroll, a selection whose
  link leaves the page clears.
- Clicking a link follows it, exactly like Enter. Clicks elsewhere do
  nothing. (Some terminals — Windows Terminal via ConPTY — report a
  press with the motion bit set when the pointer moved to the cell
  first, and the event decoder classifies such a press as a motion
  event rather than a click; the pager therefore also treats a
  left-button motion event as a press, once per cell. The wheel is
  exempt from the motion bit, which is why scrolling worked in those
  terminals while clicks appeared dead.)

## F2 — Destination in the status bar

- The text-side half is F1 step 4: no URL appears in the rendered document.
  The fork's hidden-destination policy suppresses the destination after
  inline link text, the numbered reference lists after tables (and their
  `[N]` markers), and link/image destinations inside table cells; an
  autolink keeps its URL because the URL is its link text, and an image
  without alt text keeps its URL because that is all the reader would see.
  Links keep glamour's link styling (and its OSC 8 wrapping), and at rest
  every link additionally carries an **underline**, so a link is
  identifiable without being selected (Paulo, 2026-11-28). The underline
  is deliberately uncoloured: it was briefly grey via the SGR 58
  underline-colour sequence, but terminals without SGR 58 support can
  apply its `;5;` parameter on its own — the blink attribute — and the
  links flashed. The underline therefore takes the link text's colour.
  The selected link adds reverse video over the underline.
- While a link is selected, the status bar's note area shows
  `<index>/<total>  <destination as authored>` (R2Q5), e.g.
  `3/17  bible-books/genesis.md`. The scroll percentage stays. With no
  selection, the note area shows glow's original document note; the
  `⇧←/⇧→ history` hint by the logo is always present (F1).
- A destination longer than the bar is truncated from the left (the tail of
  a URL is the informative part), with a `…` marker. *(Ada's default,
  flagged for review.)*

## F3 — Centred column

- Column width = the configured `width`; **default 80**. In the TUI this
  replaces glow's "terminal width capped at 120" resolution (R2Q6).
  `glow.yml`, `--width`, and `GLOW_WIDTH` keep working with the same key.
- If the terminal is wider than the column, every rendered line is prefixed
  with a left margin of `(terminalWidth − columnWidth) / 2` spaces, capped
  at the configured `max-indent` (**default 50**; `--max-indent` / the
  `max-indent` key in `glow.yml`), prose having been wrapped by glamour at
  the column width. The status bar spans the full terminal width (it is
  chrome, not text). *(Status-bar width: Ada's default, flagged for
  review.)*
- If the terminal is narrower than the column, there is no margin and prose
  wraps at the terminal width, as today.
- **Code blocks:** never wrapped, never clipped at the column. A code
  line starts at the column's left edge (same margin prefix as prose)
  and runs right past the column edge if it is longer, clipped only by
  the terminal's right edge (Q6). No horizontal scrolling in v1.
  The shipped glowex glamour style sets code-block indent to match the
  text's left edge, so code and prose share one left edge.
  *Implementation note (Nov 28, 2026; updated for v1.2.0):* glamour v2 in
  fact applies its word wrap to code blocks too — the original "glamour
  does not wrap code" assumption was wrong, and wrapped code lines also
  overflowed the terminal and garbled the pager's frame. glowex therefore
  renders in segments: prose at the column width, fenced code blocks with
  wrapping disabled (natural width), and hard-clips every emitted line at
  the terminal width minus the margin, so no line ever exceeds the
  terminal. The fork's section indentation is per render, so a segment
  that starts at a top-level heading lets the fork indent it natively;
  continuation segments (preamble, prose after a code block) are rendered
  at the section's reduced wrap width and indented by the pager, and code
  segments are rendered unwrapped and prefixed with their section's
  indent. A link whose text is clipped away is dropped from the walk
  table, per the F1 rule; link provenance itself comes from the link map,
  so clipping cannot make one link consume another's text.

## v1.2.0 rendering round

The round implements the version bump and five rendering behaviours (no
visible link addresses, indented header sections, heavy-box table frames,
lists with a small inside indent, H1 in ALL CAPS), plus the documentation
that records them. Everything behavioural is in the TUI pager only; the
CLI print path keeps upstream glow behaviour. The requirements were
final; every open choice is recorded in the assumptions register at the
end of this document.

### Dependency: the glowex glamour fork

The rendering behaviours and the reliable link table live in glamour, so
v1.2.0 reverses ADR 0001 and consumes a fork (ADR 0002): the `glowex`
branch of `github.com/paulolc/glamour`, module path unchanged
(`charm.land/glamour/v2`). The fork is a strict superset of upstream
v2.1.0 — every addition is an opt-in renderer option whose zero value
preserves upstream rendering.

The fork is checked into `third_party/glamour/` and consumed with a
relative directory replace:

```
replace charm.land/glamour/v2 => ./third_party/glamour
```

so a fresh clone builds with the documented toolchain and `go build ./...`
alone — no external checkout, no submodule initialisation, no network
fetch of the fork. The fork's full contract is
`third_party/glamour/docs/glowex-fork.md`.

### V1 — Version

The release is glowex 1.2.0 (semantic versioning). The source default of
the `Version` variable in `main.go` is `1.2.0`, so a build from source
reports `glowex version 1.2.0`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

### V2 — No visible link addresses

The pager configures the renderer with
`WithLinkDestinationPolicy(LinkDestinationsHidden)`. The policy suppresses
the destination after inline and reference link text, the numbered
reference lists printed after tables together with their `[N]` markers,
and link and image destinations inside table cells. Autolinks keep their
URL — for an autolink the URL is the link text and appears exactly once —
and an image without alt text keeps its URL, because otherwise the image
would be invisible.

Link provenance comes from the two-way link interface: the pager supplies
implicit links with `WithExtraLinks` (and `WithLinksInCodeBlocks`) and
reads every rendered link's destination and fragments from
`RenderWithLinkMap`. Images also appear in that map because the renderer
hyperlinks them; the pager drops them against the source image list, so
an image is still not a link. No rendered text is searched for explicit,
autolink or implicit links, and no appended-destination suffix is stripped.

### V3 — Indented header sections (backlog B4)

*(Superseded by the v1.2.1 hanging scheme — see "V3 (superseded)" under
the v1.2.1 rendering round.)* A section's content is indented inside the
centred column by
(heading level − 1) × 2 spaces: H1 sections at 0, H2 at 2, H3 at 4, capped
at 8. The heading line itself is indented at its own level. Content
before the first heading is level 0. The indent consumes column width:
the fork wraps the section at the reduced width, and the pager renders a
continuation segment at the same reduced width before prefixing it. Code
blocks shift with their section and still start at its left edge and run
to the terminal's right edge. The renderer is configured with
`WithSectionIndentation(0)`, whose zero step selects the default 2.

### V4/V5 — Heavy-box table frames

*(Amended by the v1.2.1 alignment fix — see "V4/V5 (amended)" under the
v1.2.1 rendering round.)* Tables render as a complete box grid (`WithTableFrame(TableFrameHeavyBox)`):
a heavy outer border and heavy header separator, light column separators
and light separators between rows, with the normative junction glyphs
(`┏ ┳ ┓ ┣ ╇ ┫ ┗ ┷ ┛`, heavy `━ ┃`; `┠ ┼ ┨`, light `─ │`). Column widths,
padding and alignment are computed by the same lipgloss resizer over the
same cell content as upstream; the frame takes its two outer-border
columns out of the table's width budget, so a framed table fits its block
without being re-wrapped. A table wider than the available width keeps
the existing terminal-edge clipping.

### V6 — Lists with a small inside indent

The renderer is configured with `WithListBaseIndent(2)`: top-level lists
sit 2 spaces inside their section's text edge, on top of the section
indent, and nested lists keep upstream's per-level nesting indent.
Wrapped continuation lines keep glamour's existing alignment.

### V7 — H1 in ALL CAPS

The renderer is configured with `WithH1Uppercase()`, the fork's rendering
option for the same `upper` transform a style sheet can set. It covers
everything textual in the H1 line, including emphasis, inline code and
link texts. Slugs are still computed from the source and lowercased, so
anchors are unchanged; links inside an H1 are walked and displayed in
their rendered uppercase form.

## v1.2.1 rendering round

The follow-up that consumes the fork's v2.2.1. The vendored copy in
`third_party/glamour/` is refreshed to the `glowex` branch at `2b1db06`
(upstream v2.1.0 plus the v2.2.0 options plus two fixes: the framed
table's left alignment and the hanging section indentation); the pager
adopts the new scheme; the release is glowex 1.2.1. Everything
behavioural is in the TUI pager only; the CLI print path keeps upstream
glow behaviour. The fork's API is unchanged — the option names and
signatures stand — so the pager's renderer configuration is untouched;
what changes is the arithmetic of the pager's own mirror of the scheme.

### V3 (superseded) — Hanging section indentation

`WithSectionIndentation(0)` now selects a hanging scheme: a heading at
level L is indented (L − 1) × 3 columns, capped at 12, and the section's
body content — paragraphs, lists, tables, code blocks, block quotes —
one column deeper. Levels 1-3 give heading indents 0 / 3 / 6 and body
indents 1 / 4 / 7; levels 5-6 reach the heading cap 12 and body indent
13. Content before the first heading stays unindented. This supersedes
the v1.2.0 uniform (level − 1) × 2 scheme (cap 8, headings at their
body's indent); the settled requirement — sections read as indented
blocks inside the column, the indent consuming wrap width — is
unchanged.

The pager's source model follows the fork: `lineIndent` (ui/implicit.go)
now carries the section's **body** indent. The fork applies heading and
body indents natively to a segment that starts at a top-level heading;
the pager indents everything else — continuation prose and code
segments — to the same body column, and the body indent drives the
reduced wrap width. Code blocks still start at their section's text edge
and run to the terminal's right edge, so under an H1 the shared
code/prose left edge moves one column right, to the body indent.

### V4/V5 (amended) — Framed table aligned with the text column

The framed table's left border now aligns with the surrounding paragraph
text column: the fork applies the section indent to the table as a whole,
frame border included, at the top level and inside a section (the table's
rows previously bypassed the indent, leaving the border at the document
margin). The normative frame glyphs, the resizer and the wrap behaviour
are unchanged; the resizer's budget narrows by the section indent exactly
as a paragraph's does, so a framed table under an H1 is one column
narrower than in v1.2.0 and still fits its block. The pager's continuation
segments prefix every rendered line — frame lines included — with the
same body indent, so the alignment holds there too, whether the fork or
the pager applied the indent.

### V1 — Version

The release is glowex 1.2.1 (semantic versioning). The source default of
the `Version` variable in `main.go` is `1.2.1`, so a build from source
reports `glowex version 1.2.1`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

## v1.2.2 fix round

Four defects found against v1.2.1, fixed without behaviour changes
elsewhere. The vendored fork is refreshed to v2.2.2 (see the fork's
`docs/glowex-fork.md` for its three fixes); the fourth fix is the
pager's own.

- **Width-0 initial render.** A document loaded directly from the
  command line could stay rendered at terminal width 0 — first segment
  unwrapped and clipped, continuation segments wrapped at one column —
  when the initial render, issued before the first size message,
  finished after the correctly-sized render it raced. Renders are
  asynchronous and can land out of order, so `contentRenderedMsg` now
  carries the viewport width it was rendered for, and the pager drops
  a result whose width no longer matches its viewport; the size
  message that set the current width has already issued the fresh
  render that supersedes it.
- **Blockquote bars (fork).** A blockquote inside a section repeated
  its bar once per section column and its lines overflowed the column;
  container blocks now apply the section indent as spaces.
- **List-item `block_suffix` (fork).** The item style's block suffix
  fired immediately after the bullet; items now render in enter/exit
  halves, so it lands after the item's content.
- **Wrapped-link highlight (fork).** A link wrapped inside a table
  cell or a blockquote was two link-map entries — two walk stops, each
  highlighting only its own fragment; the link-map scanner now merges
  those fragments into one entry.

The release is glowex 1.2.2 (semantic versioning). The source default
of the `Version` variable in `main.go` is `1.2.2`, so a build from
source reports `glowex version 1.2.2`; release tooling may still
override the value via ldflags. No git tag is created before
acceptance.

## v1.3.0 — mouse text selection

A left-button drag over the rendered document selects a range of the
rendered text, painted in reverse video in the same single styling
pass as the link fragments (both address the clean content, so their
offsets compose). The selection is anchored in content coordinates —
rendered line and cell column, margins included — the space link
fragments use. Dragging to the first or last viewport row scrolls
one line per motion event, the drag end following the edge. `y`
copies the selection — plain text, one line per rendered line,
trailing padding trimmed — by the same two routes `c` uses for the
whole document (OSC 52 and the system clipboard). Esc, any other
key, a wheel scroll, or a new document dismisses it; starting a drag
clears the link-walk selection, and a new press supersedes an
existing selection.

One behaviour moved: click-to-follow now completes on the release,
not the press. A press records the anchor and follows nothing; a
release on the press's own cell is the click. Terminals that report
a press with the motion bit set (Windows Terminal via ConPTY) still
work: a press-less motion event is treated as the press, as before.

Verification exposed a latent defect in the shared styling pass,
fixed in the same round: `applyFragStyles` re-asserted a fragment's
styling only after the reset spelling `\x1b[0m`, but glamour also
emits `\x1b[m` (and leads combined sequences with a reset), so a
long fragment's highlight — a selection, or a link fragment
spanning a style boundary — died at the first such reset. Resets
are now recognised in all three spellings and re-asserted after.

Out of scope: keyboard visual mode, double-click word and
triple-click line selection, selection in the file listing.
`mouse: false` disables text selection with the rest of the mouse
handling, leaving the terminal's native selection.

The release is glowex 1.3.0 (semantic versioning: a new capability
is a MINOR bump). The source default of the `Version` variable in
`main.go` is `1.3.0`, so a build from source reports
`glowex version 1.3.0`; release tooling may still override the value
via ldflags. No git tag is created before acceptance.

## v1.3.1 — copy on release, selection confined to the text

Two refinements to the v1.3.0 selection, from first use. First, a
completed drag copies on the release itself, the way a terminal's
copy-on-select does; `y` remains as a re-copy of the current
selection. A plain click still copies nothing.

Second, the selection is confined to each rendered line's text.
The highlight never paints the margins, and the copy drops the
margin the selected lines share — the centring and document
margins — while keeping the lines' indentation relative to one
another: each copied line starts at its first text cell, less the
smallest first-text offset among the lines the selection covers
from their left edge, so a quote or nested-list line keeps its
extra indent over body text. A selection starting inside a line's
text keeps that start. All-space lines contribute an empty line
to the copy and no highlight.

The release is glowex 1.3.1 (semantic versioning: a behaviour
refinement is a PATCH bump). The source default of the `Version`
variable in `main.go` is `1.3.1`, so a build from source reports
`glowex version 1.3.1`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

## v1.4.0 — anchor jumps as first-class history stops (backlog B6)

History stops are uniform. Every anchor jump — in-document
(`#heading`), cross-file (`other.md#section`), or to the same file
named by filename — is its own stop storing path, scroll offset,
and selection, exactly like a file navigation; Shift+←/→ (and Esc,
below) step through file and anchor stops in the order they
happened. A cross-file anchor stop records the anchor's position
when it is created, not offset 0 with the anchor applied to the
view only. An anchor jump always scrolls the heading to the top
of the page; the one exception to stop creation is the no-op — a
jump to the anchor already at the top changes nothing and creates
no stop. Repeated follows of the same anchor create repeated
stops (browser behaviour).

Anchor stops carry an `anchor` mark. Arriving at one via
back/forward with no stored selection selects the first link at
or after the stop's position on the page it lands on; a selection
the reader made before leaving the stop is stored on departure
and restored as usual. The history cap is the `history_size`
config value (default 100), enforced on the combined sequence by
dropping the oldest stops.

Esc is history Previous (Paulo, at implementation): in the pager
it steps one stop back, and at the oldest stop it returns to the
file listing, as before. The status bar's history hint reads
"ESC - Previous"; the Shift+←/→ bindings remain and are shown in
the help view. This supersedes the v1.3.0 note that Esc only
dismisses a text selection: Esc still clears a selection — as
part of going back, or when it dismisses the "Copied selection"
status message.

The release is glowex 1.4.0 (semantic versioning: a new
capability is a MINOR bump). The source default of the `Version`
variable in `main.go` is `1.4.0`, so a build from source reports
`glowex version 1.4.0`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

## v1.4.1 — resume the previous session (backlog B11)

Starting glowex with no file argument reopens the previous
session where it left off, when the `resume` config switch is on
(the default; `resume: false` restores the file-browser start). A
file argument is unaffected, and piped content is unaffected.

The full history stack persists: every stop (path, note, scroll
offset, selection, anchor mark) plus the position within it, in a
JSON state file (`glowex-state.json`) beside the config file.
The pager writes it on every navigation — after each render that
settles a navigation, on same-page history moves and anchor
jumps, and when the pager unloads back to the listing — capturing
the live offset and selection of the current stop at write time,
so a crash loses nothing past the last navigation. Scrolling
without navigating is not separately recorded; the next
navigation captures it.

On a resume start the top-level model opens the saved current
stop's document and the pager adopts the saved stack on its first
render, restoring the current stop through the B6 restore path
(offset, stored selection, or the anchor-arrival selection).
Stops whose files no longer exist are dropped when the state is
loaded; the position falls back to the nearest surviving stop at
or before it, and if nothing survives the start falls back to
the file browser. Adoption is capped by `history_size` like any
other stack.

The release is glowex 1.4.1, as numbered by Paulo. The source
default of the `Version` variable in `main.go` is `1.4.1`, so a
build from source reports `glowex version 1.4.1`; release tooling
may still override the value via ldflags. No git tag is created
before acceptance.

## v1.5.0 — Mermaid diagrams via an external renderer (backlog B14)

A fenced block tagged `mermaid` is rendered before glamour sees
the document: glowex hands the block's source to an external
mermaid-to-text command — figurehead, a Rust Mermaid-to-ASCII
utility — and substitutes its Unicode output, wrapped in a plain
fence so it displays as preformatted text. The substitution is a
pre-render step at the glowex layer (`ui/mermaid.go`, called from
`glamourRender`); the glamour fork is untouched, per the layering
rule (process execution is a side effect, hence glowex's).

The command is the `mermaid_renderer` config value (default
`figurehead`, resolved on PATH; an absolute path may be given;
empty disables rendering). It is invoked as
`<renderer> convert --color never` with the diagram source on
stdin and a 15-second timeout; colour is disabled so the output
is plain text. A renderer that is missing, exits non-zero, or
produces empty output leaves the source block exactly as it was.
Rendered diagrams are cached by a hash of the renderer path and
the diagram source, under the user's cache directory
(`glow/glowex-mermaid`), so re-renders (resizes, reloads) do not
re-run the renderer; a renderer upgrade at the same path does
not invalidate the cache. Diagram width is whatever the renderer
produces — preformatted blocks are not wrapped, so a wide diagram
runs to the terminal's right edge like a wide code block (B9's
territory). The CLI print path is unchanged: it prints the
mermaid source.

The release is glowex 1.5.0 (semantic versioning: a new
capability is a MINOR bump). The source default of the `Version`
variable in `main.go` is `1.5.0`, so a build from source reports
`glowex version 1.5.0`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

## v1.6.0 — Reference-definition links (backlog B5)

A standard Markdown reference definition, `[label]: destination`,
makes the label itself linkable text: occurrences of the label
become walkable, followable links with no link syntax at the
point of use (`ui/refdefs.go`). The label is matched the way
implicit links match — case-sensitive, word-bounded, longest
match wins, every occurrence linked — and the links ride the
same extra-links pipeline as implicit links, ahead of them, so
precedence is explicit link > reference definition > implicit
filesystem link. The definition lines are dropped from the
rendering by the Markdown parser itself, as in standard
Markdown. Bracketed reference uses (`[label]`, `[text][label]`)
keep their standard, document-global semantics; the scope below
governs the bare-label matching B5 adds.

Scope is per section, not document-global. A definition binds
occurrences in the section block where it sits — from its
heading to just before the next heading of the same or a higher
level, subsections included, occurrences before the definition
included. A block of definitions (a run separated only by blank
lines) placed immediately after a fenced code block — blank
lines allowed between the block and the definitions — is scoped
to that block instead: its labels bind only inside the code
block, not elsewhere in the section. Defaults settled at
implementation: duplicate labels in one scope — the first
definition wins; a destination that does not resolve is not
specially styled (following it gives the usual missing-target
message).

Two exclusions. Rendered mermaid diagrams carry no links
(Paulo, Dec 8, 2026): occurrences inside substituted diagram art
never bind, and a definition block after a mermaid block — or
after a diagram whose rendering failed — falls back to section
scope rather than binding the diagram. And a definition block
after a figure (a standalone image paragraph) is scoped to the
figure, whose only text is its alt text; the renderer renders
that text as the image's own hyperlink and extra links are never
matched inside it, so such definitions bind nothing as bare
text — they do not leak into the section either.

The release is glowex 1.6.0 (semantic versioning: a new
capability is a MINOR bump). The source default of the `Version`
variable in `main.go` is `1.6.0`, so a build from source reports
`glowex version 1.6.0`; release tooling may still override the
value via ldflags. No git tag is created before acceptance.

## v1.6.1 — three rendering fixes (bugs enumerated Dec 9, 2026)

A patch release fixing three defects Paulo found reading
converted Wikipedia articles. The glamour fork moves to v2.2.3
for the third.

1. **A linked image with empty alt rendered as its raw URL.**
   `[![ ](thumb-url)](file-page)` produced six walkable links:
   the outer link carrying the URL's first wrapped line as its
   text, and the image's own hyperlink as one link per wrapped
   line — and one fragment's overrun range made the pager's
   underline pass splice into the middle of an SGR sequence,
   printing its tail (`38;5;252m`) as literal text. The
   construct is an image, and images are not links: the source
   analysis now records a link whose whole content is an
   empty-alt image (`linkedImages`), and `buildLinkBuild` drops
   link-map entries by containment — an entry whose text is a
   fragment of a no-alt image's URL, under the image's own
   destination or under the wrapping link's destination. The
   URL still shows as text, exactly as a bare no-alt image's
   does; a linked image with alt text keeps its one real link.
   As a defence in depth, the fragment-styling pass now snaps
   its splice offsets out of escape sequences
   (`snapOutOfEscapes`), so a bad range can never again sever
   one.
2. **Citation anchors were not clickable.** Anchor-only links
   are located by searching the rendered text for the link's
   source text, but the extraction kept CommonMark's quoting
   backslashes: `[\[1\]](#cite_note-…)` was searched as `\[1\]`
   and never matched the rendered `[1]`. `nodeText` now resolves
   backslash escapes (`unescapeMarkdown`: a backslash quotes an
   ASCII punctuation character and is dropped; any other
   backslash is literal), so extracted text is the text as
   rendered — for link text, image alt text and heading text
   alike. Following a citation still lands nowhere when the
   document has no matching target (the converted notes carry
   no linkable anchor), which is the standing dangling-anchor
   behaviour; the links themselves are now walkable and
   clickable like any other.
3. **A wrapped blockquote shed a word outside its bar** on the
   unindented render path (a preamble, a continuation segment, a
   headingless document). In the fork, the width budget charged
   the quote token's extra cell only when section indentation
   was enabled, leaving upstream's one-cell under-charge in
   place on that path; a line filling the budget exactly shed
   its last word past the quote's inner wrap. The charge now
   also applies when link destinations are hidden — the pager's
   other always-on option — so every pager render is covered,
   while a render with fully default options stays
   byte-identical to upstream (fork v2.2.3).

Regression tests: `ui/bugs161_test.go` (citations walkable,
unescape rules, the linked-image construct produces no walkable
link and no escape tail, image variants unchanged, the quote
keeps its bar in the pager, escape snapping) and, in the fork,
`TestBlockquoteHiddenDestinationsKeepsBarOnWrap`.

The release is glowex 1.6.1 (a fix is a PATCH bump). The source
default of the `Version` variable in `main.go` is `1.6.1`. No
git tag is created before acceptance.

## v1.7.0 — Horizontal scrolling of the whole text area (backlog B9)

Code and preformatted lines are never wrapped; before this
release they were hard-clipped at the terminal's right edge and
their overflow could not be read at all. B9 makes the whole
text area horizontally scrollable on the `less -S` model, as
refined with Paulo on Dec 9, 2026: one horizontal offset per
document, applied to every rendered line at display time.
There is no per-block focus — code blocks, preformatted
paragraphs and rendered Mermaid diagrams all qualify by
construction, and wrapped prose lines shift with everything
else. The status bar never shifts.

The canonical content now keeps every line's full extent
(`glamourRender` no longer clips), so link fragments, text
selection and copying address true positions. The pan
transform (`ui/pan.go`) is the last step in `refreshContent`,
after the fragment styling: each line is shifted left by the
offset, clipped to the viewport width, and the escape sequences
preceding the cut are replayed in order so the SGR and OSC 8
state at the cut point survives; when the window cuts a styled
line's tail, the hyperlink close and a reset are appended so
no state bleeds past the line's end.

Controls and memory, as settled: the Left/Right keys are
shared with link navigation exactly as the vertical keys are
shared with scrolling — with a selection, a press first moves
to the next/previous link on the selected link's line and pans
on fall-through; with no selection, Left/Right pan (they never
select). Shift+wheel pans by the same step (bubbletea reports
the modifier on the wheel message). The step is 8 columns by
default (`pan_step`). The offset is per document and always
remembered: across vertical scrolling, in the history entry,
and in the B11 session state; a newly opened document starts
at 0, and the offset is clamped to the widest line's overflow.
Selecting a link outside the horizontal window auto-pans the
minimum that reveals its fragment, leaving room for an edge
indicator when the fragment still fits with it; a manual pan
that moves the selected link entirely out of the window clears
the selection, the horizontal mirror of the vertical rule. On
a history/session restore the remembered offset wins over a
stored selection the (possibly narrower) window no longer
contains; an anchor stop's arrival selection, a fresh selection
act, still auto-pans.

Overflow indicators: a line continuing past the right edge
shows `pan_indicator_right` (default `" >"`) over its last
visible cells; a line cut on the left shows
`pan_indicator_left` (default `"< "`) over its first cells —
but only when the offset exceeds that line's own leading blank
cells, so the mark means content actually lost, not merely a
shifted margin (Paulo's correction). An empty configured value
disables that side; the line is still clipped.

Tests: `ui/pan_test.go` (the transform with escapes intact,
both indicators and the left mark's per-line cut rule,
clamping, the step default, Left/Right fall-through in all
three states, auto-pan on selection, selection clearing on a
manual pan, shift+wheel, the offset riding history and the
session state) and the updated
`TestPagerCodeLinesClipAtTerminalEdge`, which now asserts the
two-level contract — full lines in the canonical content,
clipped lines with the indicator in the display.

The release is glowex 1.7.0 (a new capability is a MINOR bump;
the version was named by Paulo). The source default of the
`Version` variable in `main.go` is `1.7.0`. No git tag is
created before acceptance.

## v1.8.0 — Web pages in the pager (backlog B3)

Following an http(s) link loads the target into the pager
instead of handing it to the OS opener, reversing the F1 rule
for http(s) only: mailto and every other scheme keep the
opener, and the CLI print path gained no URL input. The
refinement was a grill-with-docs round with Paulo on Dec 9,
2026 — every recommendation accepted except caching, which is
Paulo's own ruling below. The machinery lives in `ui/web.go`;
the pager carries a remote document's base URL in
`pagerModel.remoteBase`.

The fetch is glowex's own: a plain GET — no cookies, no auth
headers — with a 15-second client timeout, a 5 MiB response
cap, and a `glowex/<version>` User-Agent. Redirects are
followed (the client's default limit), and the document's
identity is the final URL after them: it is the stop's path in
history and the session state, and the note in the status bar.
An HTTP error status is a failed fetch. Classification is by
content type first (`text/html` converts; `text/markdown` and
`text/plain` render directly), falling back to the path
extension when the type is absent or generic; nothing is
sniffed beyond that.

HTML is converted by the external command named by the
`html_converter` config value, in B14's invocation shape: the
final URL as argument, the HTML on stdin, Markdown on stdout,
15 seconds. An empty value disables HTML loading only — the
URL returns to the OS opener — while Markdown targets still
load. A missing, failing or empty converter, a failed fetch,
or an over-cap response produces a status-bar message and no
navigation; there is no raw-HTML fallback.

Inside a remote document, relative destinations resolve
against the base URL at follow time (`net/url`
ResolveReference); the converted source is never rewritten. A
destination that cannot resolve against the base is inert —
`file:` URLs report that they cannot be opened from a remote
document — and no destination in a remote document can reach
the local filesystem: a root-relative path resolves against
the remote host, never the disk. Implicit links do not apply
(they are filesystem-rooted); reference-definition links do.
The file watcher never arms for a remote document, reload
(`r`) re-fetches and re-converts, and the editor refuses one.

The cache holds the resulting Markdown, keyed by the final
URL (Paulo's ruling, replacing the in-memory recommendation).
By default it is on disk in a wget-style layout —
`<web_cache_dir>/<host>/<path>` — where a directory URL takes
an `index` leaf, a query becomes a sanitised `@` suffix
(truncated, plus a short hash of the full query), the leaf
carries `.md` unless it already ends in one, and every segment
is sanitised so no URL can escape the cache root.
`web_cache: memory` keeps entries in memory only. Loads are
cache-first — history restores and session resumes included —
and reload bypasses and refreshes the entry. Remote stops
survive `loadSession`'s existence filter and drop only when
neither cache nor fetch yields the document: at resume the
pager falls to the next candidate stop, and a failed history
restore drops the stop and stays put.

Tests: `ui/web_test.go` (redirect identity, classification,
fetch limits and HTTP errors, the converter contract and its
failures, the no-converter opener fallback, the User-Agent,
the disk layout with server hit counts, memory mode writing
nothing, reload refresh, cache-path escape, follows from local
and remote documents, relative and root-relative resolution,
the inert `file:` link, failure without navigation, the
history-restore drop, session survival with cache restore
while the server is down, and the resume fall-to-next).

The release is glowex 1.8.0 (a new capability is a MINOR bump;
the version was named by Paulo). The source default of the
`Version` variable in `main.go` is `1.8.0`. No git tag is
created before acceptance.

## v1.9.0 — Table-of-contents side panel (backlog B1) and the URL argument

The panel lists the document's headings in document order,
indented by level — two cells per level — every entry a
clickable link. The panel collapses; the tree never folds, and
the hierarchy is indentation alone: no heading numbers, no
drawn connector glyphs, and long titles truncate plainly at
the panel's edge. B13 (a collapsible hierarchical table of
contents) merged into B1 on Dec 9, 2026, and the semantics were
settled in a grill round with Paulo the same day. The
machinery lives in `ui/toc.go`; the heading data comes from
the source analysis (`headingInfo` now carries each heading's
level and whether it is document-level), and `buildLinkBuild`'s
heading loop records an entry at the rendered line each
heading's anchor resolved to, alongside the margin the content
was rendered with. A document without headings — a code
document included — has no panel and no strip.

The entry for the currently visible section is highlighted in
bold: the deepest heading whose rendered line is at or above
the viewport's top line — the same heading B12's breadcrumb
bar will end at — and the highlight tracks scrolling. The
entry the link walk is on is reverse video, as a selected link
is, and the status bar's note names it with its position, as
it names a selected link's destination.

The space rule: when the left margin is at least
`toc_min_margin` columns (new config, default 50), the panel
is open by default occupying the margin — its width is the
margin — and the text does not move. Below that the panel
collapses to a highlighted clickable single column at the left
edge (a `›` marker per row; it sits inside the margin when a
margin exists, otherwise it takes one column from the text),
and expanding it opens it over the text (overlay mode), as
wide as the margin it would need, capped by the terminal. `t`
toggles the panel in any state; a manual toggle overrides the
space rule for that document until it is closed, is not stored
in history or the session state, and a resize does not
override a manual choice.

The panel is composited at View time, over the viewport's
painted lines, after the pan transform (B9): it occupies the
margin/strip columns independently of the horizontal offset
and stays fixed while the text pans beneath it. In margin mode
the text layout is identical whether the panel is open or
closed. The walk's horizontal window starts past the panel's
occlusion — a link fragment under the panel is not visible,
and selecting an off-window link pans it to the panel's edge.

The panel scrolls independently of the text, over the
viewport's height: its offset follows the highlighted entry as
the text scrolls and the walk selection as it moves, and the
mouse wheel over the panel scrolls the panel alone — the
wheel there never scrolls the text. A manual panel scroll
holds until the current section changes or the walk enters the
panel, then re-anchors. The offset is not persisted.

While the panel is open, its entries are walk stops at their
screen positions. Down and up move entry to entry when the
selection is in the panel (clamped at the ends); left from a
text link enters the panel at the entry nearest that row —
replacing the horizontal pan the key would otherwise fall
through to — and right from an entry returns to the nearest
text link on that row without following it. Enter or a click
follows an entry: an anchor jump (B6) by heading line, not
slug, so duplicate headings land on their own instance.
Selection is exclusive: a panel selection clears the text
selection and vice versa, and scrolling the text ends a panel
selection. The collapsed strip is a click target only and
never joins the walk. In overlay mode the panel collapses when
the walk leaves it, when an entry is followed, on Esc
(dismiss-first, before Esc can mean history Previous), and on
a click on the text — the dismissing press consumes the whole
click, so nothing is selected or followed through it.
Scrolling does not collapse it.

The URL argument (Paulo, Dec 9, 2026) extends B3: `glowex
<http(s) URL>` as the sole argument opens the pager on that
URL, loaded exactly as a clicked external link is —
cache-first, fetched, classified, converted — becoming the
first history stop under its final URL. A URL argument is
explicit, so session resume (B11) does not apply to it, as
with a file argument. B3's Q6 settlement rejected URL input
for the CLI print path and stands for print: an invocation
that would print (a pager requested, or either stream not a
terminal) fetches nothing and fails with an error on stderr
and a non-zero exit. A failed startup load reports `Cannot
load …` in an empty pager, from which Esc returns to the file
listing.

Tests: `ui/toc_test.go` (no headings — no panel or strip; wide
margin open by default, narrow margins collapsed to the
strip; the `toc_min_margin` default and threshold behaviour;
the highlight as the deepest heading at the top line, tracking
scrolling; the `t` toggle and the manual override surviving a
resize re-render; text layout identical open or closed in
margin mode; walk entry, movement, follow as an anchor stop
Esc returns from, and exit without following; duplicate
headings landing on their own lines; every overlay collapse
trigger and scrolling not collapsing it; the strip click
expanding; panel-independent scrolling, the selection kept
visible, the wheel over the panel not scrolling the text, and
re-anchoring on a section change; the pan leaving the panel
fixed, with a link under the panel not counting as visible),
`ui/url_argument_test.go` (a URL argument routes through
`newModel` to the remote load and becomes the first history
stop under the final URL after a redirect), and the root
package's `url_argument_test.go` (`isHTTPURL`, and a non-TTY
URL invocation erroring with zero fetches).

The release is glowex 1.9.0 (a new capability is a MINOR bump).
The source default of the `Version` variable in `main.go` is
`1.9.0`. No git tag is created before acceptance.

## v1.9.1 — Navbar refinements (backlog B1)

Six refinements to the v1.9.0 panel, settled with Paulo on
Dec 9, 2026 after his first hands-on use.

The Left chain is now: same-line link move → enter the navbar
→ pan. With no link selected, Left enters the panel instead of
panning; it pans only in documents with no headings (Right
keeps its fall-through to pan, so keyboard panning survives).
Entry also works in a document with no links at all, and Left
on the collapsed strip expands it — in overlay mode where the
margin cannot hold it — and enters it: the strip is no longer
click-only. Entering by any keyboard path remembers the text
selection current at that moment and lands the walk selection
on the current visible section's entry (the first entry when
the view precedes every heading), where v1.9.0 landed on the
entry nearest the link's row.

The current section's highlight is no longer bold alone: it
is white (colour 255, the colour Paulo's stylesheet gives
links), bold and underlined. The walk selection stays reverse
video; where the two marks coincide the selection style
shows, and the white-bold-underline mark reappears when the
selection moves off. Exiting the panel restores the
remembered text selection exactly — including there having
been none, where v1.9.0 selected the nearest link on the
entry's row. The restoring exits are Right and Esc-dismiss in
overlay mode; following an entry (a navigation) and clicking
the text do not restore. In margin mode Esc with the walk in
the panel remains history Previous.

Jumps land title-first. v1.9.0 located each heading by the
first occurrence of its text in the rendered plain text, and
a section's opening paragraph often names the subsections
below it — in `showcase.md`, "Installation" and
"Configuration" are both mentioned in Getting Started's first
paragraph — so the anchor and the panel entry resolved to
that prose line and the jump landed in the section text, the
title nowhere on screen. `buildLinkBuild` now locates
headings with `findHeading`, which prefers a match that
stands as its line's whole content behind nothing but the
indent and the markdown `#` prefix (a heading as glamour
renders it), then a match at such a line start, then the
first match of any kind. Navbar follows and in-text anchor
follows share the machinery, so both land on the title, and
B6's already-at-the-top no-op check compares against the
same line.

The panel is boxed: a light single-line border on all four
sides, full viewport height and the panel's width, drawn
inside the panel's width in margin mode (the text layout is
unchanged; the entry area is panel width − 4). Entry text is
padded one cell from the edges on every side inside the
border — a blank row under the top border and above the
bottom one — so the panel shows viewport height − 4 entry
rows, and its scrolling keeps the highlighted and selected
entries visible within that inner area. A panel under 5 cells
wide cannot hold a box and shows entries on every row, as
before. The collapsed strip is now a 3-wide box of the same
kind, full height, carrying a single ASCII `>` — styled as a
link, in the same white-bold-underline — on the vertically
middle row; it always takes its 3 columns, from the margin
when there is one and the rest from the text, and the walk's
occlusion follows it. Clicking it still expands the panel.

Tests: `ui/toc191_test.go` (the Left chain — no-selection
entry, entry in a link-less document, strip entry, panning in
a heading-less document, Right's pan fall-through intact;
entry landing on the current section, the selection covering
the current-section style and uncovering it on moving off;
heading lines resolving to the titles in a document whose
prose names its subsections first, navbar and anchor follows
landing title-first, and the repeated jump staying a no-op;
the overlay box's borders and padding; the strip `>`'s link
style; restore on Right and on Esc-dismiss, no restore on
follow, Esc with the walk in the text leaving its selection
untouched, and margin-mode Esc in the panel remaining history
Previous), with the v1.9.0 tests in `ui/toc_test.go` updated
to the new contract (strip width and shape, the entry rows'
offset inside the box, the current-section style, entry
landing on the current section, and the panel's visible-row
count).

The release is glowex 1.9.1 (a refinement of an existing
capability is a PATCH bump). The source default of the
`Version` variable in `main.go` is `1.9.1`. No git tag is
created before acceptance.

## v1.9.2 — Navbar fixes (backlog B1)

Seven items reported by Paulo against v1.9.1 on Dec 9, 2026;
the first and third share one root cause, diagnosed before
the round.

**Case-transformed headings (items 1 and 3).** Paulo's
stylesheet sets `upper: true` on the base `heading` style,
which glamour's cascade applies to every heading level, so
the render uppercases H2–H6 as well as H1. The source
analysis modelled that transform only for H1 — the pager's
own `WithH1Uppercase` — so `findHeading` searched the
rendered text for the authored mixed-case text of every
deeper heading, never found it, and the heading loop in
`buildLinkBuild` skipped both the heading's anchor and its
table-of-contents entry. A page whose headings are all H2+
(a wiki subpage) therefore produced an empty panel — the
"navbar empties on navigation" report — and every H2–H6
`#anchor` under the stylesheet was dead. A dropped heading
whose authored text occurred in prose survived through
`findHeading`'s first-match fallback, pointing at the prose
line. The fix threads the effective per-level `Upper` flags —
base `heading` block plus the `h1`–`h6` overrides, resolved
as glamour resolves them, by `utils.HeadingUpperFlags` — from
`glamourRender` into `analyzeSource`, which now records each
heading's rendered form at any flagged level (links inside
such headings are recorded in the rendered case too). TOC
entries, anchors and title-first landings are repaired
together. Headings inside blockquotes and list items remain
excluded from the TOC by design (`isSection` requires a
document-level heading); that rule was not changed.

**Separation column (item 2).** A blank column now sits
between the navbar box and the text, taken from the panel's
own footprint — the text never moves. In margin mode the box
is the margin minus one column (`tocPanelWidth`), and the
footprint the walk reads (`tocOcclusion`) is unchanged at
the full margin. The collapsed strip's footprint becomes
3 + 1: its box plus a blanked gap column beside it, occlusion
4. In overlay mode the box keeps its width and reserves
nothing — the text showing past the box is the separation
there.

**Resize follows the space rule (item 4).** The space rule
was evaluated when a document loaded and whenever state was
read, but a sticky override outlived its occasion: a strip
click, a walk entry, or an overlay dismissal set the same
override as the `t` key, so widening the terminal after
dismissing an overlay never reopened the panel. The override
is now split from the mandate: `tocManual` is set by the `t`
key alone, and a resize resets any non-manual override to
the space rule, which the re-render's fresh margin then
decides in both directions — the panel expands when the
margin reaches `toc_min_margin`, collapses when it falls
below, and a panel open as an overlay docks into the margin
when space appears. A walk selection inside the panel
survives docking; if the space rule instead collapses the
panel under the walk, the walk returns to the text with the
selection it held at entry restored (the strip never holds a
selection). A `t` toggle still wins over every resize until
the document closes.

**The `<` handle (item 5) and empty-area clicks (item 6).**
The open panel's right border carries a `<` at the
vertically middle row, styled as a link — the counterpart of
the strip's `>`, with no box of its own. Clicking it
collapses the panel. So does a click anywhere in the panel
that is not an entry: the border columns (even on an entry's
row), the padding, and the blank rows below the last entry
are empty area, while an entry's row inside the border
remains the entry. Both are non-navigating dismissals: when
the walk is in the panel they restore the text selection
remembered at entry, as Esc-dismiss does. A blank-area press
released outside the panel cancels, as a dragged-off entry
click does.

**Hover (item 7).** An entry under the mouse gains a double
underline (SGR 4:2) over its normal styling — on the current
section's entry the double underline replaces its single
one. Hover is a mouse-only visual: it never moves the walk
selection, and it clears when the pointer leaves the entry
or the panel. It needs no-button motion, so mouse reporting
moves from cell motion to all motion — the standard
renderer's `MouseModeAllMotion`, and the raw (text-sizing)
painter's enable sequence from 1002 to 1003. Button motion,
and with it click-to-follow and drag selection, is reported
exactly as before; a terminal that reports no motion simply
never shows a hover.

Tests: `ui/toc192_test.go` (mixed-case H2/H3 under an
uppercasing style reaching the TOC at their rendered heading
lines, their anchors resolving to the same lines, an anchor
follow jumping title-first, and a prose mention not
capturing an entry; the gap cell in the painted view in
margin and strip modes, and no gap reserved in overlay mode;
resize expanding and collapsing, overlay docking, reopening
after a dismissal, the `t` mandate surviving resizes, a
selection surviving docking and being restored when the
space rule collapses the panel under the walk; the `<`
handle's cell, link style, click collapse and selection
restore; empty-area collapse on a blank row and on the
border, with restore, and a dragged-out release cancelling;
hover's double underline on a plain and on the current
entry, clearing off the panel, and never moving a selection)
and `utils/heading_upper_test.go` (the flag cascade: base
upper, per-level override winning, a single flagged level,
the built-in styles). Two v1.9.0-era expectations moved to
the new contract (the margin-mode box width is the margin
minus the gap; the strip occlusion is 4), and the raw-paint
smoke test's fixture gained a real margin so its text is not
under the strip's new footprint.

The release is glowex 1.9.2 (fixes and refinements to an
existing capability are a PATCH bump). The source default of
the `Version` variable in `main.go` is `1.9.2`. No git tag
is created before acceptance.

## v1.9.3 — Navbar details (backlog B1)

Three refinements reported by Paulo against v1.9.2 on
Dec 9, 2026.

**Pan before panel on Left (item 1).** The Left chain is
reordered: same-line link move → pan left → enter/open the
navbar, the navbar reached only when the pan is at its left
limit (`hoff == 0`). This supersedes the v1.9.1 order (navbar
before pan): with the text panned right, Left kept entering
the navbar and the pan could never be undone by keyboard —
Right pans only rightward, so the reader was stuck at the
offset. The reorder is applied at all three Left fall-through
points in `moveLink` (no links at all, no live selection, and
the no-link-further-left falloff); a pan the key performs
keeps the existing B9 semantics exactly, selection pruning
included — it merely sits earlier in the chain. Entry at the
limit is the unchanged v1.9.1 behaviour, the collapsed strip
included: it expands and admits the walk only once the pan is
exhausted. Right's chain is unchanged.

**The handle chars are not underlined (item 2).** The
strip's `>` and the panel's `<` shipped styled as links —
white, bold and underlined. They are controls, not links:
both now carry a dedicated style, `tocHandleStyleOn` (colour
255, bold, no underline attribute). The current section's
entry keeps its white-bold-underline style untouched.

**The `<` handle moves inside the box (item 3).** In v1.9.2
the handle replaced the right border cell at the middle row.
It now sits one cell inside the panel — in the right padding
column, at the same vertically middle row — so the right
border is an unbroken `│` again. The handle's cell remains
the collapse click target with the v1.9.2 dismissal-and-
selection-restore semantics, and hit-testing still tests it
before the entry rows, so when the middle row is an entry
row a click on that cell collapses rather than follows.
Panels too narrow for a box (under 5 cells) still have no
handle.

Tests: `ui/toc193_test.go` (the chain order with and without
a selection, with no links at all, and at the collapsed
strip — each asserting the pan steps land before any entry
and that entry at the limit lands on the current section;
both handle chars' styling carrying no underline while the
current-section style keeps its own; the handle's new cell
against the unbroken border, its click precedence over an
entry on the same row, and the unboxed fallback having no
handle). Two v1.9.1/v1.9.2-era expectations moved to the new
contract (the strip arrow's style; the handle's painted cell
and click coordinates).

The release is glowex 1.9.3 (refinements to an existing
capability are a PATCH bump). The source default of the
`Version` variable in `main.go` is `1.9.3`. No git tag is
created before acceptance.

## v1.10.0 — Renderer command lines, timeouts, loading spinner, view source, print on exit (backlog B3/B14 amendment, B19, B20)

Five pieces ordered by Paulo on Dec 11, 2026, after a
discussion round the same day.

**External renderer command lines.** `html_converter` and
`mermaid_renderer` may be a full command line or a script
path, superseding the Dec 9 template-contract proposal. One
shared splitter (`ui/cmdline.go`) turns the value into argv:
whitespace separates, single quotes quote literally, double
quotes quote with backslash escapes, a backslash outside
quotes escapes the next character; no shell is run, so pipes,
redirection and expansion do not exist. HTML keeps its fixed
shape — final URL appended as the last argument, fetched HTML
on stdin, Markdown on stdout — so `mdream --origin` works
unwrapped and an absolute program path covers tools not on
PATH; self-fetching tools ignore stdin as before. Mermaid: a
bare program (one word) keeps the legacy invocation, glowex
appending figurehead's `convert --color never`, so existing
bare-path configs keep working; a command line with arguments
runs verbatim. The diagram cache key is the full command
string plus the source. An empty or all-whitespace value
keeps the disabled semantics on both sides.

**Configurable renderer timeouts.** `html_converter_timeout`
and `mermaid_renderer_timeout`, integer seconds, default 15;
zero, negative or invalid falls back to 15, so a hung
renderer cannot hang the pager indefinitely. The 15-second
web fetch timeout stays fixed. Both subprocess waits carry a
one-second `WaitDelay`: a renderer that spawns children (a
browser, say) leaves them holding the stdout pipe after the
timeout kill, and without the bound the wait outlasts the
timeout by the child's lifetime.

**Loading spinner and Esc cancel.** One loading state
(`ui/loading.go`, a tracker shared by every copy of the pager
model) covers web fetch and conversion, reload, the startup
URL load, a session-restore fetch, and a document render in
flight — Mermaid substitution included, since it runs inside
the render. Web and render loads hold separate slots in the
tracker: a resize render re-renders the document showing and
must not cancel the fetch it happens during — the first
WindowSizeMsg arrives while a startup URL load is in flight,
and PTY verification caught the single-slot tracker letting
it supersede the load into an empty pager. A render that
replaces the document (a local open, a reload) does cancel a
fetch in flight. Loads are identified by generation; a new
load supersedes and cancels the one of its kind in flight,
and a cancelled or superseded load's result is dropped when
it arrives, so following a second link while the first still
loads cannot land the reader on the first. The spinner
prefers the web load's label while both run, and a resize
during a startup or session-restore load renders no
placeholder stop for a document that has not landed. While a load runs past ~200 ms
the status bar's left end shows an ASCII spinner
(`| / - \`, ~100 ms frames — braille risks tofu in fonts
without coverage) and a label naming what is loading, the
URL for remote loads; the spinner wins the status bar, and
on completion or failure the existing status-message
behaviour takes over unchanged. Esc during a load cancels it
where a landing exists: a web load always (fetch and
converter contexts cancelled; back on the previous document,
the listing for a startup URL or session-restore load, the
came-from stop for a history restore with its target stop
kept), and a navigation render (back on the document it was
replacing, its renderer subprocesses killed through the
render's context). A same-document render — resize, reload,
first paint — is not Esc-cancellable; Esc keeps its ordinary
meaning there. A cancelled load adds no history stop and
surfaces no error. The spinner lives in the status bar only,
so the text-sizing raw paint path paints it like any other
frame content.

**View source (B19, basic).** `v` toggles between the
rendered document and its Markdown in original form: a local
file as read (read fresh on entry, frontmatter included),
piped input as piped (the CLI layer now hands the TUI the
input whole; frontmatter comes off for the render only), a
remote document's fetched or converted Markdown, never the
original HTML. Mermaid blocks show as authored fences. Plain
verbatim lines, no line numbers, landing at the top;
PgUp/PgDn and the other plain scroll keys move, long lines
pan under B9 (the pan fields swap with the view). Not a
history stop: `v` again or Esc restores the rendered
position exactly — scroll, link selection, pan, and a text
selection survives the round trip. The link walk, mouse
following and the TOC panel are off while the source shows;
the status bar note reads `[source] <note>`. A code-file
document makes `v` a no-op. A reload landing under source
view returns to the rendered view.

**Print location on exit (B20).** After the TUI tears down,
glowex prints one bare line to stdout: the current stop's
absolute file path as opened (symlinks not resolved) or a
remote document's final URL, with `#fragment` appended on an
anchor stop — the slug now rides the history entry and the
saved session, TOC follows resolving it by heading line.
Quitting from the file listing prints the browsed
directory's absolute path; piped input prints nothing; every
exit route prints, Ctrl+C included. Behind
`print_location_on_exit`, default on. The non-TTY print path
is unchanged. Purpose, in Paulo's words: the path or address
sits in the terminal after exiting, ready to copy and paste.

Tests: `ui/v1100_test.go` (splitter table incl. quotes and
escapes; timeout resolution; a converter stub requiring its
own argument before the URL; converter and renderer timeouts
against sleeping stubs; mermaid bare-path legacy versus
verbatim command line and the cache key; spinner delay,
frames, supersede; Esc cancel of a web follow, the startup
URL load, a history restore and a navigation render, each
against a blocking server or an unlanded render; view-source
toggle/restore/not-a-stop/Esc/code-document/remote/piped;
exit location for file, anchor, remote, piped, listing,
switch off, and the paintModel wrapper). Existing tests that
executed load commands directly learned to unwrap the batch
a tracked load returns (`runCmd` in `ui/loading_test.go`).

The release is glowex 1.10.0 (new capability is a MINOR
bump). The source default of the `Version` variable in
`main.go` is `1.10.0`. No git tag is created before
acceptance.

## v2.0.0 — Rename glowex to zogg (backlog B18)

Paulo did not like the name glowex. After a 27-candidate
survey with collision checks (`docs/renaming-glowex.md`,
Dec 12, 2026) he chose **zogg**, a tribute to ZOG, Carnegie
Mellon's 1972 frame-based hypertext system (McCracken and
Akscyn; frames with selections leading to other frames, later
KMS). Ada's ranking had xandu first and zogg second; the
choice was Paulo's. He accepted v1.10.0 and ordered the
rename the same day.

Scope, settled before implementation: rename plus migration
only. No feature rides along, so any regression in 2.0.0 is
attributable to the rename alone; features resume at v2.1.0.

What changed:

- Binary `zogg`; Go module `github.com/paulolc/zogg`;
  repository renamed to `paulolc/zogg` (GitHub redirects the
  old URLs). The glamour fork keeps its name and module path
  (`charm.land/glamour/v2`, vendored); only current-identity
  references in its fork docs were swept.
- Config home `~/.config/zogg/` holding `zogg.yml` and
  `zogg-state.json`; caches under `~/.cache/zogg/`
  (`web-cache` keeps its name, the mermaid cache becomes
  `zogg-mermaid`); log file `zogg.log`.
- Identity strings: version report `zogg version 2.0.0`,
  User-Agent `zogg/<version>`, help and config-command text,
  status-bar logo, README rewritten for zogg. Historical
  documents (this record's earlier sections, the renaming
  survey, backlog history) keep saying glowex where they
  describe the past.
- No compatibility shim: no `glowex` alias binary or symlink.

Migration (`migrate.go`, run before the config is read):
copy-only and one-shot. If `~/.config/zogg/` is absent and
`~/.config/glow/` exists, `glow.yml` is copied to `zogg.yml`
and `glowex-state.json` to `zogg-state.json`, so settings and
the resume history survive; the old directory is left
untouched as the rollback. Caches migrate the same way and
independently: if `~/.cache/zogg/` is absent and
`~/.cache/glow/` exists, `web-cache` and `glowex-mermaid`
(the latter as `zogg-mermaid`) are copied across. Each half
checks only its own directory's absence, entries that do not
exist are skipped, permission bits are preserved, symlinks
are followed, and a failed copy is logged, never fatal.

Environment variables are `ZOGG_`-prefixed
(`ZOGG_TEXT_SIZING`, `ZOGG_CONFIG_HOME`,
`ZOGG_ENABLE_GLAMOUR`, viper overrides). In 2.0.0 the
`GLOW_` spelling is honoured as a fallback when the `ZOGG_`
spelling is unset — implemented by copying each known
`GLOW_<key>` into `ZOGG_<key>` before anything reads the
environment, plus a direct fallback in the text-sizing
override — and the fallback is dropped in 2.1.0. Viper's
`max-indent` key maps to `ZOGG_MAX_INDENT` (the hyphenated
form AutomaticEnv derived before was never a usable variable
name).

Tests: `migrate_test.go` (copy of config/state/caches with
the old directories untouched; no-op when the zogg directory
exists; nothing created without a legacy directory; partial
legacy migrates what it has; env fallback fills unset and
never overrides set), the text-sizing override tests moved
to `ZOGG_TEXT_SIZING` with one legacy-spelling case, and the
version test updated to `zogg version` / `2.0.0`.

The release is zogg 2.0.0 (a breaking rename is a MAJOR
bump). The source default of the `Version` variable in
`main.go` is `2.0.0`. No git tag is created before
acceptance.

## v2.1.0 — Breadcrumb bar, navbar marks, logo, env fallback dropped (backlog B12, B1)

Orientation round, settled by Paulo on Dec 12, 2026 and
ordered the same day.

**Breadcrumb bar (B12).** A one-line bar frozen at the top of
the pager (`ui/breadcrumb.go`) showing the heading chain
governing the first visible line. The nearest (deepest)
heading comes first, in full, white and bold; its ancestors
follow in ascending order, dimmed, separated by ` > `,
authored heading text. Ancestors absorb all the compression:
each may be abbreviated by cutting its middle (`Overview &
Foun...onal Identity`), the remaining width shared by
water-filling — each ancestor takes the lesser of its natural
width and an equal share, leftovers redistributed to those
still cut — so the chain fits to the edge of the screen. When
even minimal middle-cuts (five cells) do not fit, the highest
ancestors drop behind a trailing ` > ...` marker; nearest and
parent are the last to go. Only when the nearest heading
alone exceeds the screen is it middle-cut too, with the
ancestors dropped. (The settled text said the dropped levels
go behind a *leading* `... > `; as built the marker trails,
since the nearest heading anchors the left edge and the
dropped ancestors are the ones that would have followed it.)

The bar takes a row from the viewport, full terminal width;
the TOC panel, painted inside the viewport, shrinks with it.
It is present whenever the document has headings — blank
before the first heading, so the layout never jumps while
scrolling — and absent for headingless documents (code files
included) and in source view, the row returned in both cases.
The row is taken or returned the moment headings install or
source view toggles. Segments are clickable, jumping to
their heading as a normal anchor history stop, by heading
line so duplicates land on their own instance (the TOC
follow's semantics); the keyboard walk is unchanged and
segments do not join it. On by default; `breadcrumb: false`
disables; no toggle key. The bar never shifts with
horizontal panning. The chain derives from the same heading
set as the TOC panel (container-nested headings excluded):
scanning back from the current section's heading, each
heading of strictly lower level is an ancestor. Mouse rows
translate past the bar; a press on the bar's row is claimed
by it, and the wheel over it does nothing.

**Navbar title and marks (B1).** The panel carries a bold
"Table of Contents" title in the box's top padding row,
entries scrolling beneath it, absent in the collapsed strip
(and in the too-narrow unboxed fallback); clicking the title
is a no-op, not an empty-area collapse. The marks change:
hover bolds (v1.9.2's double underline goes), the walk entry
is inverse video, and the current section, when not under
the walk, is underlined plainly (v1.9.1's white bold
underline goes). Inverse wins outright where marks combine;
hover over the current section is bold plus underline. The
`<`/`>` handles are unchanged: white, bold, not underlined.

**Status-bar logo.** The bottom-left ` Zogg ` is reverse
video with respect to the status bar's colours — the bar's
background as foreground, its note foreground as background,
bold — replacing upstream glow's yellow on fuchsia. The stash
header logo shares the style and changes with it.

**Environment fallback dropped.** The `GLOW_`-prefixed
fallback honoured in 2.0.0 is removed, as scheduled in the
rename settlement: `ZOGG_` is the only prefix, for viper
overrides and the text-sizing override alike. First-run
directory migration from the glow-era directories stays.

Tests: `ui/breadcrumb_test.go` (chain construction including
skipped levels and sibling subtrees, middle-cut, water-
filling allocation, layout fitting/level-dropping/nearest-
overflow, bar presence and row accounting across headings,
headingless, disabled and source view, segment click as a
history stop, navbar title and mark precedence, logo
colours); the v1.9.x mark assertions updated to the new
scheme; env tests now assert the `GLOW_` spelling is
ignored. The release is zogg 2.1.0; no git tag before
acceptance.

## v2.1.1 — Breadcrumb/navbar adjustments (backlog B12, B1)

Five adjustments from Paulo's screenshot review of v2.1.0,
ordered Dec 12, 2026. The breadcrumb chain is left-aligned to
where the text body starts — the rendered column's margin —
and still extends to the screen's right edge, ancestors
middle-cutting into the remaining width; segment hit-testing
follows the offset. A blank row sits between the bar and the
text while the bar is visible, taken from the text viewport
only: the panel is painted one row taller than the viewport,
keeping its v2.1.0 height and geometry, its top one row above
the text's; no blank row when the bar is absent. Mouse rows
translate separately into panel and text coordinates. The
"Table of Contents" title is centred, white and bold. Hover
is white bold — bold alone on the dim entry colour was barely
perceptible — and hover over the current section is white
bold plus underline. The current section's underline spans
the entry text only, indent and padding plain; the walk's
inverse video still covers the whole row and wins outright.
Tests extended in `ui/breadcrumb_test.go` (offset and segment
hit-testing, blank-row accounting and panel geometry, title
centring/colour, hover colour, underline span). The release
is zogg 2.1.1; no git tag before acceptance.

## v2.2.0 — Save As and breadcrumb adjustments (backlog B16, B12)

Save As (B16, settled Dec 12, 2026): `s` opens a modal bottom
input line (`ui/saveas.go`, textinput with virtual cursor)
replacing the status bar and naming the armed form. Tab
toggles source/rendered, the pre-filled name's extension
following; Enter writes, Esc cancels; an existing target
prompts `overwrite? y/N` in the dialog, `n` or Enter
returning to editing. Document view arms rendered, source
view arms source. Defaults: the document's directory and
name (`.txt` rendered), working directory for piped input
(`zogg.md`/`zogg.txt`) and remote documents (name from the
URL's last path segment, `index` for a root URL); a typed
`~/` expands. The rendered form derives from the clean
content — colour/style escapes stripped via the plain map,
every textual element preserved as rendered (table frames,
box-drawing lines, section indentation, uppercase headings,
diagram art; Paulo: "stripping only colored styling,
everything textual should remain as is including lines and
caps"), centring margin removed, trailing padding trimmed,
full unclipped lines, one final newline, no chrome. The
source form is view-source's definition (B19). Success and
failure both close the dialog and report in the status bar,
naming the path. Mouse input is claimed while the dialog is
open. Not available in the file browser.

Breadcrumb adjustments (Paulo, Dec 12, 2026, from his
screenshot): the nearest segment retains the styled CAPS —
the heading as rendered, ancestors as authored — and carries
the heading's rendered indentation relative to the text
column, sitting where the heading sat. Bar and heading are
never visible together: a heading becomes the nearest
segment only once it has scrolled wholly out of sight
(wrapped headings by their last line), the parent showing
meanwhile; the navbar's current-section mark is unchanged.
Ancestors are underlined to hint clickability and hover
white bold, underline retained, as navbar entries. Heading
entries now carry render text, end line and indent from the
link build. Tests in `ui/saveas_test.go` and
`ui/breadcrumb_test.go`. The release is zogg 2.2.0; no git
tag before acceptance.

## v2.3.0 — Source copy, login shell, search (backlog B10, B17, B15)

Three items collapsed into one release at Paulo's order
(Dec 12, 2026).

Source copy (B10, design settled Dec 12, 2026): the selection
gesture and visuals are unchanged; copy-on-release copies
rendered text as before, releasing with Shift held copies the
Markdown source, and `Y` with a selection active does the
same as the fallback for terminals that seize Shift+mouse.
The status bar confirms `copied N source lines`. The mapping
is structural and whole-source-line: a rendered-line to
source-range map is built at render time (`ui/sourcemap.go`)
from the segmented renderer's segment ranges, monotonic word
alignment within prose segments (generated words — table
borders, image prefixes — skipped by confirmation scoring),
code segments mapping to their whole fence, and mermaid art
mapping through the substitution to the original mermaid
fence. A selection expands to the union of the source ranges
it touches: fences whole even when barely touched, table
rows verbatim and only the selected rows (no header
prepended), headings with their `#` in original case, links
as their whole source line with destination, images as their
`![alt](url)` line. All source, nothing rendered; nothing
selectable is unmappable. Remote and piped documents map
against the fetched/converted or piped Markdown; source view
is unchanged. Frontmatter is outside the rendered body and
so outside the map. Tests in `ui/sourcemap_test.go`.

Login shell (B17, route settled Dec 12, 2026): zogg as a
user's login shell under the system sshd — no built-in
server, no anonymous access; sshd does transport,
authentication and PTY allocation. Shell mode enters via
`--shell` (ForceCommand, authorized_keys `command=`) or a
login-shell argv0 (`-zogg`); a `-c` command request is
refused in main with one browse-only line and exit 1.
Confinement (`ui/shell.go`): root from `shell_root`, default
the home directory; paths are resolved through symlinks and
checked at the listing, at link-follow and at history
restore; hidden files and directories are not shown; links
outside the root do not resolve. Restrictions: editor and
Save As disabled, OS-opener hand-offs inert, external
renderers off unless `shell_renderers: true`, web fetching
off unless `shell_web: true` (Paulo directed it enabled in
the setup to be created). Quit and Ctrl+C confirm
`Log off? y/N`; print-location-on-exit is suppressed;
resume and history persist in the user's own
`~/.config/zogg`, a saved stop outside the root not resumed
into; start is the browser over the root or the
`shell_start` document. The three sshd setups are documented
in the README; the `shell_*` keys in the default config.
Account creation on lifthrasir follows delivery. Tests in
`ui/shell_test.go` and `shell_test.go`.

Search (B15, settled Dec 9 and Dec 12, 2026): `/` opens a
bottom input line with incremental highlighting as typed —
every occurrence on a yellow ground, the current one green
bold — Enter confirms to the nearest occurrence at or after
the current view, Esc from the input cancels restoring the
pre-search scroll and pan. `n`/`N` step while active, wrap
with a `Search wrapped` status notice; the status bar shows
`3/17` and the string; no occurrences reports and changes
nothing. Smart-case: an all-lowercase query matches any case,
a query with capitals is case-sensitive. The string is
remembered for the session and pre-fills the next `/`;
leaving the document clears the active search, the string
kept; starting a search clears any text selection, and a
text selection paints over highlights. Esc precedence:
load-cancel, input-cancel, active-search clear, source-view
exit, history Previous (a showing status message dismisses
before the search clears). Search works in source view over
the source text; toggling view clears it. Breadcrumb and
navbar are unchanged, occurrence jumps update the current
section as any scroll does, and an off-window occurrence
auto-pans minimally. Jumps are not history stops. The search
is over rendered text including code blocks; hidden link
destinations are not searched. Tests in `ui/search_test.go`.

The release is zogg 2.3.0; no git tag before acceptance.

## v2.3.1 — -c refusal regardless of argv0 (backlog B17)

Bug found live Dec 12, 2026, with the zogg account created:
sshd runs a command for a login-shell account as
`/usr/local/bin/zogg -c <command>` with argv0 set to the
shell path, not `-zogg`, so shell-mode detection missed it
and cobra answered `Error: unknown shorthand flag: 'c'`
(exit 1, wrong message; interactive login worked). Fix: any
invocation carrying `-c` is refused in main before cobra
parsing with the browse-only line, regardless of argv0 or
`--shell` — the normal CLI has no `-c`, so nothing
legitimate is refused. Tests in `shell_test.go`.

## v2.3.2 — Ephemeral session history (B21) and the empty listing

Paulo, Dec 12, 2026, after logging into the zogg account:
returning from a page to the starting file list showed it
empty, and concurrent ssh users of the shared account need
per-session histories discarded at logoff. (He ordered it
"as 2.3.1"; that number had shipped the -c fix, so this is
2.3.2.) A directory browser was raised and deferred by
Paulo — the listing stays flat and recursive.

Empty listing: `Init` only ran `findLocalFiles` when
starting in the stash, so a resume-into-document (or direct
file/URL) start never populated it. The search now runs at
startup unconditionally, async alongside the render/load;
root resolution in `findLocalFiles` handles a document
path: a file roots the listing at its directory, a URL or
piped start at the working directory, shell mode at the
root as before. 'r' refresh in the listing is unchanged.

Ephemeral history: `session_persistence: disk | memory`
(`ui/session.go` resolver, enforced at the resume gate in
`newModel` and in `saveSession`, so no caller can bypass
it). Explicit values win in either mode; unset or invalid
selects disk normally and memory in shell mode — viper
therefore gets no default for the key, since unset must
stay distinguishable from explicit disk, and the generated
default config carries the key commented out for the same
reason. Memory mode reads/writes no state file and does
not resume; web/mermaid caches unchanged. Tests in
`ui/session232_test.go`.

## v2.3.3 — Centred modal dialogs (backlog B16, B17)

Paulo, Dec 12, 2026: "the save and quit dialogs should be
proper modal dialogs in the middle of the screen." Save As
(B16) was a bottom input line replacing the status bar; the
shell logoff confirmation (B17) was a status-bar prompt.
Both are now a bordered box centred over the page
(`ui/modal.go`), the background visible around it, sized to
content with a capped width — a long Save As path scrolls
in the input, the overwrite target left-truncates — and
clamped to narrow/short terminals. The box composites into
the frame string at View time, splicing rows into the
painted lines as the TOC panel does, with the pre-splice
style replayed after each row, so both paint paths
(bubbletea's renderer and the text-sizing raw painter,
which paints the same View content) show it identically;
every row carries its own opaque ground, re-asserted after
embedded resets, so nothing beneath bleeds through. Save As
shows title (the armed form), path input with cursor and a
keys hint, the overwrite prompt inside the same modal; the
status bar stays underneath. The logoff modal composites
last at the root model, above pager or listing — and above
a Save As modal Ctrl+C interrupted — and claims the mouse
as it claims the keyboard. All key semantics are unchanged;
search (B15) stays a bottom bar, Paulo having named save
and quit only. Tests in `ui/modal_test.go`.

## v2.4.0 — Open dialog (backlog B22)

Paulo, Dec 12, 2026: an input dialog with history and
autocomplete for a file path or URL, the URL sanitised to
browser limits. `o` in pager or listing opens a centred
modal (`ui/opendialog.go`, on the v2.3.3 machinery) at the
root model, since it serves both views; it owns keyboard and
mouse, Esc cancels, Ctrl+C behaves as with Save As. Kind
inferred: `#anchor` jumps in the current document (pager
only), a scheme makes a URL loaded through the B3 pipeline
(fragment through the pending-anchor machinery), anything
else is a path — absolute, `~/…`, or relative to the current
document's directory resp. the listing root — opened as a
history stop. Rejections (directory, missing, non-Markdown,
bad anchor, invalid URL, outside the shell root, web off in
shell mode) keep the dialog open with the reason; confinement
is checked before stat so the dialog cannot confirm what
exists outside the root.

URL sanitising is dialog-only: 2048 characters maximum, RFC
3986 characters with well-formed percent-escapes, http/https,
host present; rejected, never encoded. Tab completes paths
(common prefix, trailing `/` for directories, ambiguous sets
listed in the modal; a directory outside the shell root is
not listed at all; hidden names only for a dot prefix or
`all`) and URL input from history. Recorded opens are
most-recent-first, deduplicated, capped at 100, Up/Down
recall; they persist as `openHistory` in the session state
file — recording merges with the saved stack, `saveSession`
carries the history back — and are RAM-only under
`session_persistence: memory` (B21). Recording happens when
the open lands (`openDocMsg` at the root model, which also
routes dialog opens from the listing into the pager), under
the final identity (final URL, absolute path); failures
record nothing, and a failed URL load from the listing
reopens the dialog with the reason since the pager's status
bar is not showing there. Anchor jumps are not recorded.
Tests in `ui/opendialog_test.go`.

## Commands

```
Build:  go build ./...
Test:   go test ./...
Run:    go run . <directory-or-file>
Lint:   go vet ./...   (plus the repo's existing Taskfile checks where runnable)
```

Go 1.26.7 toolchain (go.mod). The glamour fork is checked in, so the
commands above work on a fresh clone with no extra setup. Development in
Ada's clone; test binary built on lifthrasir into Paulo's checkout at
`~/dev/glowex/glowex` (R2Q1).

## Project structure (changes against upstream glow)

```
ui/
  links.go        NEW: link table from the renderer's link map, segmented
                  rendering, fragment styling (v1.2.0: section-aware
                  segments, no text search or suffix stripping)
  implicit.go     NEW: section paths, link-root scan, implicit matching (F0)
                  v1.2.0: rendered-text forms (H1 caps), section indents
                  v1.2.1: lineIndent carries the section *body* indent
  links_test.go   NEW: fixtures for the map adapter and fragment styling
  implicit_test.go NEW: fixtures for section paths, path compression, matching
  walk_test.go    NEW: page-local walk state machine tests
  render20_test.go NEW (v1.2.0): fixtures for the v1.2.0 behaviours
                  v1.2.1: expectations moved to the hanging scheme
  render121_test.go NEW (v1.2.1): hanging indents (0/3/6, 1/4/7) and
                  framed-table alignment, continuation segments included
  pager.go        selection state, arrow-key handling, follow, history hooks,
                  status-bar destination, margin prefixing; v1.2.0 renderer
                  configuration and link-map pipeline
  ui.go           history stack lives on the top-level model (document chain)
utils/
  textsize.go     v1.2.0: TextSizingLineShift keeps link lines aligned when
                  scaled headings add terminal rows
third_party/
  glamour/        v1.2.0: checked-in glowex fork of glamour (ADR 0002)
                  v1.2.1: refreshed to the fork's v2.2.1 (2b1db06)
GLOSSARY.md       NEW (this project's language)
docs/             NEW: this design + adr/
main.go           v1.2.1: Version source default "1.2.1"
```

Everything else is upstream glow, untouched (Q7).

## Testing strategy

- **Unit — extraction/spans:** fixtures covering inline, reference and
  autolink links located through the renderer's link map; an anchor-only
  link (located by text because the map omits it); duplicate texts with
  different destinations; a link text that wraps (several map fragments);
  a fenced code block and a code span containing `[x](y)` (not links); an
  image (hyperlinked by the renderer but not walked); a link inside a
  rendered segment that needs line-number shifting.
- **Unit — implicit links:** fixtures over a synthetic directory tree:
  section-path construction (nested headings, preamble, skipped levels
  compressed away); candidate sets per section; matching
  (case sensitivity, word boundaries against box-drawing characters,
  longest-wins); matches inside a fenced code block; no match inside an
  inline code span, a heading, or an explicit link's text; the same string
  linked in one section and plain in another.
- **Unit — walk:** the page-local, positional rules of F1 as a state
  machine over synthetic link tables and viewports: first selection,
  directional moves (nearest below/above, same-line right/left, no-move
  at a line's end), boundary scroll, selection clearing off-page,
  no-link documents.
- **Unit — history:** push/back/forward/truncate/cap, restore of scroll
  and selection.
- **Unit — v1.2.0 rendering:** no visible destinations (inline, reference,
  spaced and autolink forms); section indents per level, cap, setext
  headings, wrap width consumed by the indent; list inside indent and
  wrap; H1 caps with slugs from source and walkable links inside H1s;
  heavy-box frames line by line, wrapped rows, junction alignment and
  clipping preserved for wide tables; link-map provenance (a link that
  exists only in the map becomes walkable) and link line numbers across
  segment boundaries and text-sized headings.
- **Manual/PTY:** build, run against an interlinked corpus (the mdh
  `bible-books.md` set serves: many file links plus a wide box diagram for
  F3's code/verbatim behaviour), walk it end to end, follow, go back,
  resize the terminal mid-document.

## Boundaries

- **Always:** build and test before every commit; keep the diff against
  upstream glow reviewable (features isolated in `links.go` plus surgical
  pager changes); update this design before changing settled behaviour;
  keep the checked-in glamour fork in step with its documented source
  (ADR 0002).
- **Ask first:** any new dependency beyond goldmark and the checked-in
  glamour fork; rebasing the fork on a new upstream glamour release;
  changing a behaviour settled in the grilling rounds.
- **Never:** remove or disable an upstream glow feature; fetch remote
  content when following a link; wrap a code line.

## Success criteria

1. In the pager, the cursor keys move the selection between the visible
   links of a test corpus positionally (nearest link in the pressed
   direction; →/← stay on the line), underlined at rest and
   reverse-video highlighted when selected, never selecting an
   off-screen link; with no link below on the page, ↓ scrolls one line.
2. No rendered document shows a URL after link text; with a link selected,
   the status bar shows `i/n` and the as-authored destination.
3. Enter on a relative link opens the target document; shift+← returns
   to the previous document at its prior scroll and selection; shift+→
   goes forward again. Enter on a missing target changes nothing and
   shows a message.
4. On a 120-column terminal with default config, prose wraps at 80 and the
   column is centred (20-space margins: (120−80)/2);
   a 100-char code line starts at the prose left edge, unwrapped, clipped
   at the terminal edge.
5. `go test ./...` passes, including the new fixture suites; upstream
   glow's own tests still pass unmodified.
6. In `bible-books.md`, every `Jeremiah` inside the "Books of the Bible"
   section — including inside the box-diagram code block — is a walkable
   link to `bible-books/Books of the Bible/Jeremiah.md`, and a `Jeremiah`
   outside that section is plain text. An H2 section with no H1 parent
   resolves its files through the compressed path — the H2's own
   directory directly under the link root.

## Open questions

None blocking. Three Ada defaults are flagged inline for Paulo's review:
selection clearing when a link scrolls off-page (F1), left-truncation of
long destinations (F2), full-width status bar under a centred column (F3).

## Assumptions register (v1.2.0 rendering round)

Every choice the requirements left open, as implemented. Each entry names
the requirement it settles. "Deviation" marks a reading that differs from
the superseded post-processing delegation, recorded rather than silently
chosen.

1. **Fork consumption (Task 1, ADR 0002).** The fork is consumed as a
   checked-in copy under `third_party/glamour/` with a relative directory
   replace, not as a module version from a proxy, an absolute replace, or
   a git submodule. Rationale: a fresh clone builds with `go build ./...`
   and no external checkout or submodule step, the build is deterministic
   and offline after ordinary module downloads, and the module path stays
   `charm.land/glamour/v2`. The copy was the `glowex` branch at
   `5edb017` (fork documentation says its first release is v2.2.0); the
   v1.2.1 round refreshes it to `2b1db06` (see the v1.2.1 register);
   the require line names `v2.1.0`, the upstream baseline the fork is
   a superset of, because a directory replace ignores the require
   version. Updating the fork is a deliberate copy-and-review step,
   recorded in Boundaries; no git tag is created for glowex.
2. **Renderer configuration (Task 2).** The pager renderer sets
   `WithLinkDestinationPolicy(LinkDestinationsHidden)`,
   `WithTableFrame(TableFrameHeavyBox)`,
   `WithSectionIndentation(0)` (default step 2, cap 8),
   `WithListBaseIndent(2)` and `WithH1Uppercase()`, plus
   `WithLinksInCodeBlocks()` and the segment's extra links. The CLI print
   path is untouched: it keeps upstream glamour styling and visible
   destinations, as the brief scopes the behaviour to the pager.
3. **Hidden destinations include images and table endnotes (V2).**
   The fork's policy also hides image URLs (except images with no alt
   text, whose URL is the only visible content) and removes the numbered
   reference lists under tables together with their `[N]` markers. The
   superseded reference kept image URLs and printed `[1]: text` endnotes
   without destinations. Both are destination-hiding by motivation; the
   fork's behaviour is the intended glowex combination, so this is a
   deliberate deviation. Autolinks still show their URL once, because the
   URL is the link text.
4. **Link map is the only provenance for non-anchor links (Task 3).**
   Explicit, autolink, image and implicit links come from
   `RenderWithLinkMap`; the pager does not search rendered text for them
   and does not strip appended destinations. Anchor-only links (`#slug`)
   are rendered without an OSC 8 sequence and are absent from the fork's
   map, so those are still located by a whitespace-tolerant text search
   in source order. This is the one remaining text search; it is limited
   to anchor-only links, whose rendered text is not transformed except
   for H1 uppercase (handled in source analysis). The fork also reports
   images in the map (it hyperlinks them); the pager drops those entries
   by matching the source images' alt text or URL and destination, so
   images stay non-walkable as before.
5. **Implicit links use the existing filesystem-derived set (Task 3).**
   `scanImplicitLinks` still computes the set exactly as before (word-
   bounded, case-sensitive, longest candidate first, code blocks
   included, heading lines and explicit link text excluded). The set is
   supplied per segment to `WithExtraLinks`, filtered by source byte
   range so a name that resolves differently in different sections keeps
   its destination. Consequences of using the fork's matcher, recorded as
   deviations: the renderer matches an extra link's text as an exact
   substring anywhere in a text node, so it can also match inside a
   longer word (`Jeremiahs`) or an occurrence the source scan rejected;
   and an extra link supplied for a prose occurrence in a segment can
   also match the same string in a heading inside that segment, because
   the fork does not know the scan excluded heading lines. Inline code
   spans and text inside existing explicit links are never re-matched, as
   the fork guarantees. No current fixture exposes the difference; if it
   matters, the renderer's link map must be filtered (which would leave
   the fork's styling in place) or the scan extended, not patched in the
   pager's text.
6. **Segmented rendering is retained (F3, Task 3).** Split points are
   fenced code blocks and top-level section-indent transitions. A segment
   that starts at a top-level heading is rendered at the full column width
   with the fork's native section indentation. A continuation segment
   (preamble, prose after a code block) is rendered at the reduced width
   and prefixed with its section indent by the pager. A code segment is
   rendered with word wrap disabled and prefixed with its section indent,
   so code keeps its natural width and is clipped only at the terminal
   edge. A document with one prose segment is rendered in one pass, as
   upstream. Joining segments normalises inter-block spacing to one blank
   line, so `--preserve-new-lines` keeps source newlines within a segment
   but not across a segment boundary. Continuation wrap width is clamped
   to at least 1.
7. **Section indentation source model (V3).** Only top-level headings
   (direct children of the document) open sections; setext headings
   count; content before the first heading is level 0; the cap is 8. The
   pager's per-line indent table drives segment boundaries and manual
   indentation. The fork tracks the most recent heading during a render,
   so in principle a heading nested inside a blockquote or list could
   change the section level seen by later top-level blocks of that same
   segment; the source model deliberately does not let such a heading
   re-indent the document. No fixture exercises the difference; splitting
   at nested headings would remove it if it matters.
8. **Table frame widths (V4/V5).** The fork takes the two outer-border
   columns out of the table's width budget, so a framed table occupies
   the same total width as the unframed table and its column widths can
   be up to 2 columns narrower than the superseded frame, which kept
   glamour's widths and added borders around them. The normative heavy
   outer border, heavy header separator, light inner lines and junction
   glyphs are unchanged; width differences are a deliberate consequence
   of computing the frame in the renderer. Table reference endnotes are
   absent (entry 3). Wide tables keep terminal-edge clipping.
9. **H1 caps are a renderer option (V7).** `WithH1Uppercase()` forces the
   same `upper` transform a style can set, covering emphasis, inline code
   and link texts. Slugs still come from the source and are unchanged;
   heading anchors are located by their rendered uppercase form, and
   links inside an H1 are walked by their uppercase text. The CLI path
   does not enable the option.
10. **Text sizing and link lines.** `ApplyTextSizing` enlarges headings by
    inserting terminal rows. `TextSizingLineShift` maps the pre-sizing
    line numbers (from the link map) to post-sizing line numbers, so
    links below a scaled heading still point at their text. The mapping
    assumes a link does not start inside a wrapped heading's scaled rows;
    links inside headings themselves are mapped by their line's first
    row.
11. **Version template (V1).** The source default is `"1.2.0"`. The
    version template also reports `glowex version …` rather than cobra's
    default command name (`glow`), because the stated outcome is a
    glowex version report; the command name and usage text are
    unchanged, and the existing `unknown (built from source)` fallback
    remains for an explicitly emptied override. No git tag.
12. **Ported tests.** Tests asserting behaviour rather than the
    superseded mechanism were ported: destinations, section indents,
    setext/sibling headings, list indent and wrapping, H1 caps and H1
    links, heavy-box frames, wrapped rows and clipping. Tests of suffix
    stripping, post-processed frame redrawing, and style-resolution
    plumbing were dropped with that mechanism; new fixtures cover
    link-map provenance and link line numbers across segment boundaries
    and text-sized headings. Table-frame expectations use the fork's
    column widths (entry 8), and the no-destinations fixture expects no
    table endnote (entry 3).

## Assumptions register (v1.2.1 rendering round)

Every choice the v1.2.1 brief left open, as implemented. The refresh and
the adoption landed as one commit (vendor + pager), because the suite
is red between them: the vendored fork changes rendering the pager tests
pin, and the pager's own indent bookkeeping must follow in the same
step.

1. **Fork refresh (Task 1, ADR 0002).** `third_party/glamour/` is a
   clean copy of the `glowex` branch at `2b1db06` — 270 tracked files,
   no `.git` — taken with `git archive`, so modes and content match the
   fork exactly. The module path (`charm.land/glamour/v2`), the require
   line (`v2.1.0`, the upstream baseline) and the relative directory
   replace are unchanged; the fork's version is declared in its own
   documentation (`third_party/glamour/docs/glowex-fork.md`, v2.2.1)
   and in this register, not by a tag. The two consumed commits are
   the framed-table left-alignment fix and the hanging section
   indentation scheme.
2. **The pager tracks the body indent, not both (Task 2).** The fork
   renders heading and body indents natively inside a segment that
   starts at a top-level heading, so the pager's `lineIndent` needs
   only the section's **body** indent: it drives the reduced wrap width
   and the manual prefix of continuation and code segments, and
   segment boundaries still fall at heading lines because the body
   indent changes there. Consequence: two heading levels that share a
   body indent (5 and 6, both 13) no longer open separate segments; the
   fork renders both natively within one segment, which is correct. No
   fork API changed, so the pager's renderer configuration is
   untouched apart from its comments.
3. **Framed-table widths follow the budget (V4/V5 amendment).** The
   section indent narrows the resizer's budget exactly as it narrows a
   paragraph's, so a framed table under an H1 is one column narrower
   than in v1.2.0; the loss lands on the last expandable column (the
   regenerated golden in `TestBoxedTableFrame`), and alignment and
   padding rules are unchanged. The pager's continuation segments
   prefix frame lines with the same body indent as prose, so the
   border/paragraph alignment holds whether the fork or the pager
   applied the indent — pinned by `TestFramedTableAlignsAfterCodeSegment`.
4. **Test arithmetic made exact (Task 4).**
   `TestSectionIndentConsumesWidth` now repeats 3-cell words: the body
   indent difference is exactly the step (3), but 2-cell words round
   at word boundaries and can lose 4 cells — a property of wrapping,
   not of the indent. The shared code/prose left edge in the walk
   corpus moved from column 22 to 23 (the H1 body indent); the
   shared-edge property itself is unchanged. The new fixtures live in
   `ui/render121_test.go`, named after the round, and look headings up
   by text rather than style prefixes so they hold with and without
   the process-wide text-sizing detection.
5. **Version template (V1).** The source default is `"1.2.1"`; the
   template and the `unknown (built from source)` fallback are
   unchanged from v1.2.0. No git tag, per the brief.

## v2.4.2 — Partial revert of v2.4.1; Open-dialog autocomplete dropdown

Paulo did not accept v2.4.1 (Dec 12, 2026): the autocomplete
dropdown he asked for was for the Open dialog, not in-page
search, and the dialog-button/quit-dialog direction is to be
discussed before any redo. v2.4.2 therefore reverts the
search dropdown (B15 back to the v2.4.0 bottom bar) and all
dialog buttons and quit-dialog changes (Save As, Open and
the shell logoff back to the v2.3.3 centred modals with hint
lines, `Log off? y/N` shell-only, q quitting immediately
outside shell mode, Esc in the listing as v2.4.0), removing
the button-row machinery cleanly rather than keeping it for
later. The one v2.4.1 item kept is the breadcrumb (B12)
separator fix: the ` > ` between ancestor segments is dim
only, the underline covering the hyperlinked segment text
alone, hover included.

The dropdown lands in the Open dialog (B22): while typing, a
fixed 6-row area under the input shows up to 6 best
completions, recomputed per keystroke — history matches
first (prefix, then basename for a bare fragment; URL input
from history by prefix), recency order, then filesystem
matches alphabetical with directories slashed, shell
confinement and hidden rules as B22. The highlighted row is
the selection, or the first when none is selected. Tab
completes to the first (or selected) suggestion; clicking a
row or pressing Enter on a selection completes to it;
typing alone never completes. This supersedes the v2.4.0
Tab common-prefix completion. Up/Down are shared with
history recall: Down enters and moves the selection, Up
moves up and clears it, Up with no selection recalls older
history, and while recalling Down walks newer — both stay
reachable, editing being what switches from recall to
suggestions. The fixed-height dropdown area avoids stale
rows from the renderer's scroll-region optimisation (the
v2.4.1 search dropdown's lesson). Tests: breadcrumb in
`ui/v242_test.go`, dropdown in `ui/opendialog_test.go`.

## v2.4.3 — Logo black on brightest white

Paulo, Dec 13, 2026 (from his amber-on-black screenshot): the
` Zogg ` logo at the status bar's bottom-left is black text on
the brightest white background (colour 255), bold — replacing
v2.1.0's reverse-video-of-the-status-bar scheme. The stash
header logo renders through the same `zoggLogoView`, so it
matches. Nothing else changes: a first instruction not to
override the terminal's foreground/background outside the
status bar was withdrawn the same morning — stylesheet-forced
colours are fine ("I forgot the stylesheet. Of course if its
the stylesheet that is forcing the colors then it is ok").

## v2.4.4 — Logo in explicit RGB

v2.4.3 not accepted (Paulo, Dec 13, 2026, screenshot): the logo
rendered yellow/amber on white, because palette colour 0
resolves through the terminal theme. The logo style now uses
explicit truecolor RGB — foreground `#000000`, background
`#ffffff`, bold — overriding the palette ("Zogg should
override the default terminal colors and be black over white
not yellow/amber over white"). On lower colour profiles the
renderer downsamples to the nearest palette entries.

## v2.4.5 — Default terminal colour; dialog design

Two patch-queue items (Paulo, Dec 13, 2026, explicit notice
the same day; fixes/adjustments, no B numbers).

**Default terminal colour, bold.** With an empty stylesheet
the "Table of Contents" title, navbar mouseover highlight,
navbar open/close arrow (`<`/`>`), the first (nearest)
breadcrumb and uppercase headers forced white (colour 255).
They now render in the default terminal foreground, bold,
with no foreground colour SGR (`tocTitleStyleOn`,
`tocHoverStyleOn`, `tocCurrentHoverOn`, `tocHandleStyleOn`,
`crumbNearestStyleOn`, `crumbHoverStyleOn` are bold —
plus underline where they had it — and nothing else). The
navbar current-section underline and the walk entry's
inverse video stay; ancestor breadcrumbs stay dim+underline,
their hover bold in the default colour with the underline
retained; the logo stays explicit RGB black on white
(v2.4.4). Uppercase headers: only the forced-white default
is removed. `utils.defaultHeadingBold` gives a heading
whose effective style (base heading block cascaded with its
level block) does not specify bold a bold default and
injects no colour, so an empty stylesheet renders headers
bold in the terminal default, while stylesheet-specified
heading colours (Paulo's amber) and an explicit
`bold: false` win untouched.

**Dialog design** (chosen design in
`docs/dialog-wireframes.md`, from Paulo's reference image).
Every dialog is a framed box with rounded borders, centred,
opaque, in the terminal's default colours (the v2.3.3
coloured modal ground is gone); the title is centred in
CAPS in the top border; the body is left-aligned; the two
buttons are centred equal-width rounded boxes splitting the
dialog width, the default/focused button in reverse video,
shortcut letters underlined in the labels; there is no help
text in any dialog; Esc closes. The exit dialog is the same
in both modes — title `EXIT`, body `Exit Zogg?`, buttons
`EXIT` (E) / `STAY` (S), STAY default — superseding the
shell-only `Log off? y/N` confirmation (B17); no quit/logoff
wording remains anywhere, help text included. It appears on
`q`, on Ctrl+C (over a modal input too, STAY returning to
it), and on Esc from the file listing, where a filter —
being edited or applied — clears first; pager Esc remains
history Previous (B6). Arrows and Tab/Shift+Tab move between
the buttons, Enter activates, E/S are shortcuts, and clicks
activate. Save As (B16) is titled `SAVE RENDERED` /
`SAVE SOURCE` with the path input in the frame and
`SAVE`/`CANCEL` buttons; its overwrite state shows
`OVERWRITE`/`CANCEL` with CANCEL the focused default, so
Enter there returns to editing and Esc closes the dialog.
Open (B22) is titled `OPEN`, input and autocomplete
dropdown in the frame, `OPEN`/`CANCEL` buttons. In both,
the input has focus by default and Tab keeps its role while
it does (Save form toggle, Open completion), cycling the
buttons while they are focused instead; Enter is the
action, Esc cancels, buttons are clickable, and Down from
the input focuses the buttons — Left/Right, Enter and the
shortcut letters work while focused, Up returns to the
input. Down in Open is one walk down the stack: it enters
and moves the dropdown selection, past the last suggestion
it reaches the buttons, while recalling history it walks
newer, and with neither dropdown nor recall it goes
straight to the buttons, so all three stay reachable. The
search bar (B15) is unchanged.

## v2.4.6 — index.md root, paste, navbar title, corner frame

Patch release from the next-patch queue, built Dec 13, 2026
on Paulo's explicit notice. Startup precedence: resumed
history, else `index.md` in the start directory as the
history root, else the file browser. Bracketed paste
(Shift+Insert) reaches the Open/Save/search inputs — they
were routed only key presses while the paste message fell
through to the listing's find input, which is why that one
worked; pasted text is flattened to one line. The navbar
title is `TABLE OF CONTENTS` with an empty line below it.
A corner frame hugs the text body's top-left — horizontal
arm in the breadcrumb's blank row, vertical arm in the
navbar separation column, each about half the screen
dimension, fading by dimming and lighter line characters
toward the far end, default terminal colour; vertical only
without the blank row, skipped in overlay mode. Dialog
button reverse video covers the interior only, not the
frame.

## v2.4.7 — source selection, diagram style, wide tables

Patch release from the next-patch queue, built Dec 14, 2026
on Paulo's explicit notice. Text selection and copy work in
view source exactly as in the rendered view — drag, reverse
video, copy-on-release, `y`/`Y`, edge auto-scroll, pan
translation — copying the source text as shown; each view
holds its own selection, the rendered one restored on
toggle back. The corner frame does not draw in source view.
Externally rendered mermaid diagrams render in a style
variant with the stylesheet's `code_block` block cleared
and the document colour dropped, so diagram text takes the
terminal's default colours while ordinary code blocks keep
stylesheet styling; a failed renderer still leaves the
source fence styled as code. Wide tables: when a top-level
table's headers need more width than the column offers
(column less section indent and document margins; need is
header plain widths plus padding and frame borders), the
table splits into its own render segment at
min(need, terminal width), centred on the text column and
clamped to the terminal edges, its lines omitting part of
the centring-margin prefix; link fragments shift with it.
Body-cell overflow alone does not trigger it, and tables
fitting the column render unchanged.

## v2.4.8 — wide table alignment, source wrap, source entry position

Patch release from the next-patch queue, built Dec 14, 2026
on Paulo's explicit notice. Wide tables are left-aligned
with the text body: the frame starts where an unextended
table starts (centring margin, section indent and document
margin included) and extends right only, capped at the
terminal's right edge, superseding the v2.4.7 centring.
Source view wraps lines to the text width; display segments
partition each original line exactly (a word-wrap break
keeps its space at the segment's end, longer words
hard-break), so selection/copy and search map back to the
original source with nothing inserted or dropped, and a
resize re-wraps in place. Entering source view lands at the
rendered top line's source line through the source map
(frontmatter delta accounted, proportional fallback without
a map); leaving restores the rendered position exactly.

## v2.5.0 — B2 collapsible sections

Feature release, built Dec 14, 2026 on Paulo's explicit
notice; design settled the same day in a chat grill (all
rulings Paulo's). Every heading is foldable — its section,
up to the next heading of the same or higher level — and
`<details>`/`<summary>` regions fold the same way, to the
summary line; `<details open>` starts unfolded, plain
`<details>` folded, and the body renders as Markdown (the
region is rewritten to a bold summary paragraph plus body
before rendering, source copy mapping back to the original
tags). The fold indicator is hidden at rest (blank cells
left of the heading text) and is a stop in the navigation
walk, painted in reverse video with its `▾`/`▸` glyph only
while selected; Enter or a click on it toggles, inner folds
keeping state. `x` expands the selected section and every
fold inside it; `z` collapses every fold below the selected
heading (descendants, not the section itself); `X`/`Z`
expand/collapse all document folds. A folded heading
section — not a details region — is boxed across the text
width with the hidden-line count on the heading; the navbar
marks a folded section with `-` left of its entry title,
minus only and only when folded (two cells reserved on
every entry so titles align). Default all unfolded;
fold state rides history stops and the session, and
`persist_folds: true` (default false) persists it per
document across sessions in the state file. Anchor jumps,
search hits and navbar clicks into folded content reveal
it (including opening the target heading itself); hidden
content is not walkable; breadcrumb and current-section
skip hidden headings; copying a selection over a collapsed
section copies its full contents in both rendered and
source forms, fold chrome excluded. Save As rendered form
is the whole document, folds expanded.

Implementation: the canonical render always holds the full
document; `applyFolds` (ui/fold.go) derives the display
content and remaps links (fold stops ride in the link list
as kindFold), anchors, TOC entries, the source map and
search occurrences (search runs over the canonical text).
Arrival selection skips fold stops. A nil-watcher guard in
watchFile rides along: watcher creation failure (fd
exhaustion) panicked the full test suite.

## v2.5.1 — inline details, source entry, fold adjustments

Patch release from the next-patch queue, built Dec 14, 2026
on Paulo's explicit notice. Inline `<details>` regions — a
one-line `<details><summary>Answer</summary>…</details>`
inside a list item — fold like block regions: the transform
rewrites them to summary and body paragraphs indented into
the item, and the glamour fork's new
`WithListItemParagraphSeparation` (fork v2.2.4, vendored)
renders a list item's later paragraphs on their own lines
instead of upstream's flush merge, so numbering stays
intact. Source-view entry no longer lands at the end: the
source map's word alignment matched repeated boilerplate —
the same table in section after section, wrapped cell
continuations repeating words the pointer had passed — far
ahead and dragged the pointer with it; the match window is
now capped at a few dozen words, widening only on a
sustained unmatched streak to resync after large source
skips, with a distance penalty on candidates. Fold
adjustments: indicator glyphs are `-`/`+` (unfolded/
folded, tree convention); collapsing a header groups its
child sections under it, each keeping its own fold state
(`z` collapses the folds below, re-expanding restores
children as they were); top-level paragraphs are fold
stops, collapsing one hiding everything after it until the
end of its section; a collapsed region carries a separator
line below it instead of the v2.5.0 box.

## v2.6.0 — wikilinks (B23) and the Dec 15–16 queue

Minor release built Dec 16, 2026 on Paulo's explicit notice:
everything in the patch queue plus B23 wikilinks support.

**B23 wikilinks.** `[[target]]`, `[[target|display]]`,
`[[target#heading]]`, `[[#heading]]` and `![[file]]` embeds
are rewritten to standard Markdown links/images before
rendering (ui/wikilinks.go), line-preserving so the source
map and source copy keep addressing the original text; they
walk, click, underline and report the resolved destination
in the status bar like authored links. Display defaults to
the target (with `› heading` when an anchor is present);
the alias wins. Resolution: target as a path relative to
the document's directory, `.md` appended when extensionless;
failing that, a recursive search of the document directory
tree for `<basename>.md`, exact name then case-insensitive,
shallowest winning, shell confinement respected. Remote
documents resolve as a relative URL path. A broken target
stays a link to the authored path; following it reports
"Cannot open …" without navigating. Fenced code and code
spans are untouched. Precedence: a wikilink is an explicit
link, so its text is excluded from implicit (F0) and
reference-definition (B5) matching.

**Queue.** F5 and Ctrl+R reload like `r` (and refresh the
listing). `README.md` loads as history root when no
`index.md` exists; index has priority. The Open dialog
input sits in a pill box at fixed dialog width and scrolls
horizontally; the dialog no longer expands with the string.
Fold keys: `C` collapses all document folds (old `Z`), `E`
expands all (old `X`); `Z`/`X` collapse/expand all sections
at the selected header level within the parent section
only, children's states untouched (with no indicator
selected, the heading governing the view top is used). A
stylesheet `"link": {"underline": false}` removes the
resting link underline; the walk mark stays reverse video.

## v2.6.1 — the Dec 16 queue

Patch release built Dec 16, 2026 on Paulo's explicit notice.
Glamour fork v2.2.5 vendored.

**Fold stops inside tables/lists (bug).** In
bp-24-open-topics.md a details fold stop appeared mid-table
with a separator and could not fully uncollapse; same class
in a list. Root cause: the source map's monotonic word
alignment. A rendered table interleaves cells line by line
while source rows are whole, so cell words fall behind the
pointer; the unmatched streak widens the match window until
an identical phrase later in the document — the details
answer repeating the table's wording — steals the pointer,
dragging the map (and the details fold stops mapped through
it) into the table. Fix: rendered table lines align
structurally to the source row their words best overlap
(continuation lines stay with their table; repeated
identical tables resolve at/after the pointer), and
details/paragraph foldable mapping is monotonic in document
order. No fold stop is created inside a table; details in
list items keep their legitimate stop on the summary line.

**Walked link highlight (bug).** A selected link in a table
cell showed no reverse video: fragment byte offsets
addressed the canonical content but were painted onto the
display content (separator lines, count suffixes, indicator
shifts). applyFolds now recomputes fragment byte offsets
from display line and cell columns.

**Paragraph collapse scope.** Collapsing a paragraph hides
only that paragraph's remaining lines, its first line
staying as head with count and separator (supersedes the
v2.5.1 collapse-to-section-end semantics). A one-line
paragraph has nothing to hide and gets no fold stop.

**Code block style + wrap.** The `code_block` style is
observed whenever no external renderer handles the fence;
externally rendered diagrams (mermaid today) remain exempt.
New style option `"code_block": {"wrap": ...}`: `body`
wraps code lines at the text body width, `wide` at the
terminal edge, `none` (default) never wraps. Newlines in
the code are always respected, wrapped continuation lines
carry a `↳ ` marker, and the block's left edge stays aligned
with the text body in every mode. Implemented in the glamour
fork (v2.2.5): the style field plus
`WithCodeBlockWrapWidths(body, wide)` supplying total
rendered line widths; zogg computes them per segment
(column width / terminal edge, less centring margin and
segment indent).

## v2.6.2 — code block background

Patch release built Dec 16, 2026 on Paulo's explicit notice.
Glamour fork v2.2.6 vendored.

**Code block background_color (bug).** Paulo's style set
`code_block.background_color: "#f3f3f3"` and
`chroma.background.background_color: "#f3f3f3"`; the rendered
YAML block kept the terminal black ground, confirmed after
restart. Root cause in the fork's code block render: chroma's
terminal formatters (`terminal256`, `terminal16m`)
deliberately clear the Background pseudo-token before
formatting, so a background set only there is discarded, and
the code_block block primitive styles only the
prefix/suffix, never the highlighted text. Fix (fork
v2.2.6): the effective background — chroma.background first,
else the outer background_color — is propagated into every
chroma token entry that does not set its own; an explicit
outer background also overrides a theme's ground. A
stylesheet setting neither background renders as before;
built-in styles set a chroma background, so their code
blocks gain the specified ground. The pager also selects
the `terminal16m` chroma formatter (v2.6.2), so stylesheet
hex colours render truecolor as authored instead of
quantised to 256 colours. Externally rendered diagrams
(mermaid) remain exempt from the code_block style.

## v2.7.0 — native HTML conversion, lexer subset, framed code panels

Minor release built Dec 16, 2026 on Paulo's explicit notice,
carrying the patch queue plus B24 and B25 as designed in the
grill the same day. Glamour fork v2.2.7 vendored.

**B24 native HTML conversion.** `html_converter` unset or
`"native"` converts in-process: readeck/go-readability
extraction feeding JohannesKaufmann/html-to-markdown (base,
commonmark, table, strikethrough plugins), frontmatter from
readability metadata (title, byline, source), full-page
fallback when extraction yields under 200 characters of text.
An external command still wins when configured; `""` disables
HTML loading. Shell mode: external commands stay gated by
`shell_renderers`, the native converter is available whenever
`shell_web` is on. Per-site declarative rules deferred.

**B25 compile-time lexer subset.** `-tags
zogg_minimal_lexers` (fork v2.2.7) compiles a curated chroma
subset — yaml, json, toml, ini, xml, go, python, bash, diff,
sql, rust, c, cpp, java, javascript, typescript, html, css,
dockerfile, makefile — vendored as XML in the fork plus
hand-written Go/Markdown lexers; unknown languages fall back
to plain text. Default build keeps the full registry.
Documented build commands carry strip flags
(`-trimpath -ldflags="-s -w"`).

**Code block framed panel** (patch queue; fork v2.2.7): a
stylesheet background frames the block in a rounded-corner
box filled with that background, extending to the text body
width; wrap widths account for the frame. No background, no
frame.

**Reference definitions after a code block** (patch queue,
bug): definitions rendered as visible text and internal
anchor targets reported missing in the philosophy showcase.
Two causes: `referenceDefinitions` collected every
definition-shaped line, including a footnote-style
`[^1]: ...` prose line, and appending that invalid line to
each render segment poisoned the whole block; and
anchor-destination extra links (reference-definition labels
pointing at `#section`) were never located in the rendered
text, since only authored anchor links were. Fix: collect
only definitions that parse, and locate anchor candidates
from authored plus extra links in source order.

**Cleanup and changelog.** All Go source moved under `src/`.
`CHANGELOG.md` created retroactively to v1.2.0 from the
backlog, this design record and git history, with the
standing rule (repo `AGENTS.md`) to update it at every
release.

## v2.7.1 — code background fill, anchor links in code

Patch release built Dec 16, 2026 on Paulo's explicit
notice, carrying the two-item patch queue. Glamour fork
v2.2.8 vendored.

**Frame removed, background complete.** Paulo rejected the
v2.7.0 rounded frame the same day: background was patchy
behind glyphs and lost under horizontal panning. The fork
now pads every code line to the block width (widest line,
extended to the text body width) with background-coloured
spaces and re-applies the background after every reset in
the line, so no cell of the block lacks the ground; the
pan transform replays escape state at the cut, carrying
the ground across the window.

**Internal-anchor refdef links in code.** In the showcase
diagram, Socrates/Plato/Aristotle (`#section` destinations)
were not rendered as links nor walkable; external names
were. Cause: `makeHyperlink` suppresses OSC 8 for
anchor-only destinations (upstream prose behaviour), and
inside code the OSC 8 sequence is the only link record —
the pager's anchor-candidate pass then located the names
on earlier prose mentions. Fix: the fork emits OSC 8 for
anchor destinations in code blocks, and the pager counts
map-reported anchors so no duplicate stop is added.

## v2.7.2 — code background re-asserted per line

Patch release built Dec 16, 2026 on Paulo's explicit
notice, carrying the one-item patch queue. Glamour fork
v2.2.9 vendored.

**Background patchy in shell rendering, lost on pan.**
Paulo reported the showcase diagram block still patchy
with black bands in the zogg SSH shell session, background
removed by horizontal scrolling — conditions the v2.7.1
PTY check had not reproduced (its fixture was a YAML
block, whose per-line tokens each carry SGR). Reproduced
in shell mode under PTY: background present only from a
varying offset on each diagram line. Cause: a plain fence
is a single chroma token, so the highlighter emits its
foreground/background SGR once at the block start and
relies on terminal state carrying across newlines; the
viewport and cell-buffer renderer paint lines
independently, and the pan transform replays only escapes
before the cut within the line, so later lines had no
ground at all. Fix in the fork's background fill: prepend
the background and the SGR state active at the previous
line's end to every line. Verified in shell-mode PTY at
100x40: background runs span the full block width on
every diagram line, before and after panning right.

## v2.7.3 — code padding, collapsed indicator, dialog and conversion fixes

Patch release built Dec 16, 2026 on Paulo's explicit
notice, carrying the six-item patch queue. Glamour fork
v2.2.10 vendored. B26 (narrow CSS hidden-element filter)
and B27 (page info dialog) were registered undesigned in
the backlog the same evening and rode along unimplemented.

**Code block padding.** 1-char padding all around code
blocks (fork): blank line above and below, one space
either side, background-coloured where a background is
set — the fill pads the blank lines to the block width.
The pager's segment trimmer treats a background-filled
blank line as content, not spacing, so the padding lines
survive segment joining. Wrap widths account for the side
padding; glyphs sit one cell inside the block edge, which
still aligns with the text body.

**Collapsed indicator always visible.** Paulo: a collapsed
section/paragraph "should have the - always visible".
Glyph semantics kept (`+` folded, `-` unfolded): the
collapsed `+` now shows at rest in the display content;
unfolded indicators stay hidden until walked upon.

**Remote cite-anchor URL.** On Wikipedia, citation links
showed `https://en.wikipedia.org#cite_note-…` — native
conversion resolved fragment-only destinations against
scheme+host. The converter base is now the full final
page URL, so cite links keep the article path.

**Open dialog artifacts.** Dotted horizontal lines
extended right from the Open dialog across the screen.
Cause: the modal splice replayed the escape state in
effect *before* the box after it; a link underline opened
before the box and closed inside the spliced region
replayed as still-on over the trailing spaces. The splice
now replays the state at its end.

**Open dialog protocol-less host.** `en.wikipedia.org`
typed in the Open dialog said "no such file". Now: when
no file by that name exists and the input is host-shaped
(dotted hostname, optional port/path/query/fragment), it
loads as a web page with `http://` added, sanitised and
recorded in history as the full URL. An existing file
still wins; shell confinement is not probed (a host input
outside the root is treated as a page, gated by
`shell_web` as any URL).

**HTML infobox table.** The Integrated_circuit infobox
rendered as run-together label/value lines with raw image
URLs. Cause: html-to-markdown's table plugin abandons a
table whose cells contain newlines (infobox image +
caption cell) to fallback text. Native conversion now
uses newline-preserving table conversion (`<br />` in
cells) with minimal cell padding, and fills alt-less
images with a readable alt (title attribute, else the
filename) so they render as image Markdown, not bare URL
text. The infobox title row is not promoted; the first
label row becomes the table header, as the plugin selects
it.

## v2.7.4 — page info dialog (B27) and H1 reinsertion

Patch release built Dec 16, 2026 on Paulo's explicit
notice ("make it a patch release and implement") after
the B27 grill, recommendations accepted.

**B27 page info dialog.** `i` opens a PAGE INFO modal in
the v2.4.5 dialog design with a single CLOSE button (the
modal machinery generalised from two buttons to n).
Rows: title (frontmatter, else first heading), source —
the URL for web pages, the root-relative path for files
(shell root in shell mode, else listing root; a path
outside the root shows its base name only, the full path
is never shown) — lines, chars, words, reading time
(200 wpm), headings, links internal/external (fragments
and same-host destinations internal), modified/fetched
time when known, conversion route for web pages (native /
external / none, the external command itself not shown).
The source value is underlined; clicking it or Enter
copies it (OSC 52 + native clipboard) with a "Copied."
confirmation in the dialog. Esc or `i` closes; `c` is
the CLOSE shortcut. In the file listing `i` shows root
info: directory (`.`), file count, total size.

**Page H1.** Native conversion reinserted no heading:
readability drops Wikipedia's firstHeading, leaving the
title only in frontmatter. The converted document now
opens with `# <title>` from the readability title (or
the page's first `<h1>` when metadata has none), unless
the Markdown already carries an H1 outside fenced code.

## v2.7.5 — original H1 node, same-document hash links

Patch release built Dec 16, 2026 on Paulo's explicit
notice ("yes build patch").

**Original H1.** v2.7.4 synthesised the opening heading
from title metadata; Paulo objected — the `<h1>` is in
the page and should be kept, as Edge Reader Mode keeps
it. Native conversion now lifts the actual `<h1>` node
and converts it, preserving markup and links. The first
`<h1>` in document order is often the site title (IEP),
so the readability title arbitrates: exact text match,
then an `<h1>` the title extends with a separator suffix
("Just War Theory | Internet Encyclopedia of
Philosophy"), then the first `<h1>` with text. Title
synthesis remains only when the page has no `<h1>`.

**Hash links.** Same-document fragment links did not
jump (IEP justwar `#H4`): conversion dropped `id`/`name`
targets, and the pager resolved only heading slugs.
Conversion now plants `<!--zogg-anchor:ID-->` markers at
legacy `<a name>` anchors, heading ids, and `id`s some
link in the page references (an empty `<a name>` is
replaced by its marker instead of converting to an
empty link); a custom converter renderer carries the
markers through, glamour renders them invisibly, and
the pager scans them — plus raw-HTML `id`/`name` in
authored documents — into the anchor table beside the
heading slugs, resolved through the source map. A hash
link spelled as the page's own absolute URL jumps in
place as an anchor history stop instead of reloading.

## v2.7.6 — external-converter fragment links, URL+anchor

Patch release built Dec 16, 2026 on Paulo's explicit
notice ("fix"). Two reports on IEP justwar after v2.7.5:
the in-page table of contents rendered as a plain
numbered list, its links gone; and opening the URL with
`#H4` did not jump to the anchor after loading.

**Root causes.** Paulo's configured converter is external
(mdream minimal), and it strips fragment-only links and
their `id`/`name` targets outright — v2.7.5's anchor
preservation only covered native conversion, so the TOC
entries and the `#H4` target never reached the pager.
Separately, a URL argument's fragment was never split
off: the whole `.../justwar/#H4` became the document
identity and no pending anchor was armed.

**Fix.** External-converter output is repaired from the
HTML zogg fetched itself (`restoreFragmentLinks`): a
fragment link whose text survives as a whole list item
is re-wrapped as a link to the page URL plus fragment,
and a heading carrying an anchor target gets the same
`zogg-anchor` marker native conversion plants. Only
exact whole-item / whole-heading text matches are
touched; already-linked or already-marked content is
left alone, and restoration is idempotent. The web
cache layout gained a `v2` segment
(`<root>/v2/<host>/<path>`) so entries converted before
the fix are orphaned rather than served. A URL argument
with a fragment arms the pending anchor and loads the
bare URL (the document identity), and the pending
anchor now applies on the first render, recording the
first stop as an anchor stop.

## v2.7.7 — code-span links after anchor markers

Patch release built Dec 16, 2026 on Paulo's explicit
notice ("go ahead"). On MDN, links whose text is a code
span — [`input`](url), [`options` Optional](url) —
rendered as literal Markdown with brackets and URL.

**Root cause.** Not the code span: a plain code-span link
renders fine. The converted MDN page plants a
`zogg-anchor` marker comment (v2.7.5) glued to the start
of the parameter line, and a line starting with an HTML
comment opens a raw HTML block in goldmark, so the rest
of the line is literal text.

**Fix.** Markers are stripped from prose segments at
render time (`stripAnchorMarkers` in `renderWithSegments`,
both the single-segment and per-segment paths). The
anchor table is scanned from the source analysis before
rendering, so targets still resolve; code segments keep
their text verbatim. The link renders as a link, the code
span keeps its code styling, the whole span is a walk
stop, and the destination shows in the status bar.


## v2.8.0 — inline images (B28) and sidenotes (B8)

Minor release built Dec 17, 2026 on Paulo's explicit
notice ("Yes go for 2.8.0"), designs grilled the same
night with his amendments.

**B28 images.** Sixel only in v1 of the feature (kitty
inline-base64 later): DA1 probe for attribute 4,
`ZOGG_SIXEL` override. Placeholder-link model per
Paulo: `show_images` config, default false; click/Enter
loads a thumbnail into reserved rows in the flow
(scaled to text width, 20-row cap, alt line below),
click/Enter on the thumbnail opens full-screen, Esc
returns; `show_images: true` loads during render.
Encoder quantises to a 6x6x6 cube plus grey ramp;
sequences paint through tea.Raw over the reserved rows
(the cell renderer discards DCS), repainted on scroll.
Local sources are document-relative and shell-confined;
remote sources fetch and cache beside the web cache,
shell mode only with `shell_web`. PNG/JPEG/GIF first
frame/WebP decode; SVG stays alt text (no rasteriser
wired). No sixel: document untouched, alt text as
before. Judgement calls: cell size assumed 10x20 px;
a linked image's placeholder follows the image, the
outer destination is recorded but not followed.

**B8 sidenotes.** Definitions (`[^label]`, `[&label]`,
`[&>right]`, `[&<left]`, indented continuations) lift
out line-preservingly; markers are walk stops. Tooltip
overlay on walk/mouseover with pin affordance; `p` or
Enter pins to the margin (right by default, left for
`[&<]` when the margin fits), stacking without
overlap, session-scoped; unpin returns to tooltip.
`sidenotes: tooltip | pinned | endnotes`, default
tooltip; endnotes append a Notes list with anchor
targets. Markers inside folded sections hide with
them (display derivation). Judgement: tooltip pin is
keyboard/click-on-marker, not a clickable pin glyph.

## v2.8.1 — sixel repaint persistence

Paulo's Windows Terminal test (Dec 17, 2026): sixel
works over ssh (img2sixel), but a loaded thumbnail
flashed and disappeared. The cell renderer repaints
text over the reserved rows and the terminal clears
sixel graphics under written cells; painting once via
tea.Raw is not enough. While any image shows, the
root model schedules a deferred repaint (30 ms tick,
generation-debounced so only the latest paints) after
every update, re-emitting the sixel sequences past the
frame paint. Covers scroll, selection, resize and
full-screen. Pixel rendering in Windows Terminal
remains Paulo's to confirm.

## v2.8.2 — sixel artifact fix

Paulo's Windows Terminal test of v2.8.1 (Dec 17, 2026):
the image persisted but bled behind other screens and
stacked in copies. The root model is now the sole
sixel painter (direct paint calls removed) and tracks
the painted rectangles. Each deferred sync computes
the desired set — full-screen image, or thumbnails
fully inside the viewport; nothing under overlays
(dialogs, source view, help) or in the listing. A
moved/vanished set is cleared first (erase-in-line
per painted row, then ClearScreen so the frame heals
any text underneath), and only the next sync paints
the new set, once, at its reserved position. An
unchanged set whose frame rows are unchanged is not
re-emitted (repainting every update flooded the
terminal: 48 emissions on load in PTY). Image sizing
uses the real cell size from a CSI 16t probe in the
same session as the DA1 sixel probe
(`ZOGG_CELL_SIZE=WxH` override, 10x20 fallback), so
the image fits its reserved rows. Pixel persistence
in Windows Terminal remains Paulo's to confirm.

## v2.8.3 — image overlay frame

Paulo's verdict on v2.8.2 (Dec 17, 2026): working, but
not well. In-flow thumbnail painting is replaced by a
centred bordered frame overlaying the text. The
placeholder click/Enter loads the image into the
frame; scrolling and all other keys are blocked while
it is visible; Enter/Esc/click closes, the sixel is
cleared and the text underneath restored exactly;
`z` zooms full-screen centred, `z`/Esc returns to the
frame, Enter closes from zoom. The root model remains
sole sixel painter, now with a single desired
rectangle (frame interior or centred zoom); the row
signature covers only the image's own cells, so text
outside the frame changing does not repaint it.
`show_images: true` reading: preload/decode at render
so the frame opens at once; no overlay auto-opens on
document open. Pixel rendering in Windows Terminal
remains Paulo's to confirm.

## v2.9.0 — B30 history tab + BACK, B32 site search, queue

B30 (grill Dec 17, 2026, all yes; `h` opens history,
tabs walkable, BACK added by Paulo): HISTORY | CONTENTS
tabs replace the panel title row. `h` repurposed from
unload-to-listing (Delete keeps it). Walk focus is an
explicit state (body/contents/history/back); Left from
the body enters CONTENTS, then HISTORY, then BACK;
Right reverses. History labels use titles captured at
render. A history-only panel (headingless document)
does not auto-open by the space rule and reserves no
strip; `h` opens it. BACK overlays the breadcrumb
line's left cells, or the first row when no bar shows.

B32: detection at fetch time, form cached beside the
web cache (`.search.json` sidecar) so cache hits keep
it. `S` dialog is a modal in the v2.4.5 pattern.
Templates expand in the Open dialog before the scheme
test. POST-only forms open the dialog with the
unsupported note.

Queue: readability list-heavy fallback (extracted text
and links both under a fifth of a page with 50+ links
→ full page minus header/nav/footer/aside/form/script
chrome; Rosetta category verified 839 → 32k chars with
lists, Gutenberg book unchanged). Performance profiled
on Gutenberg pg45304 (1.6 MB HTML, 22385 rendered
lines, 1885 links, 1326 anchors): refresh was ~118 ms
(SetContent re-wrap ~85 ms, pan scan, restyle);
refresh cache + selection View overlay brings
selection+view to ~3 ms. Anchor index replaces
O(anchors × lines); applyFolds builds one plain map
instead of one per foldable; buildPlainMap bulk-copies
runs; tocCurrent binary-searches. Esc in the listing
returns to the last document (stop restored), stays
with none — superseding Esc-opens-exit-dialog there.

## v2.9.1 — image/BACK queue

Zoom fills the screen (minus caption row) keeping aspect,
upscaling small images (`fillImageSize`; frame sizing
unchanged, never upscales). Closing the image frame left
a hole: the sixel clear and full repaint were batched, so
the erase could land after the repaint; they are now
sequenced erase-then-repaint. BACK is reverse video,
never underlined, labelled `< BACK ( ESC )` (bold while
walked). The modal splice resets underline before the
inserted box, so underlined text touching a dialog no
longer draws across it; state after the box still replays.

## v2.9.2 — image hole/zoom frame, BACK, site search message

The v2.9.1 heal still left a hole in Windows Terminal:
erase and ClearScreen were separate writes and the
identical frame was not forced back. A moved/vanished
sixel set now clears and repaints every frame row by
absolute cursor positioning in one raw write, then the
next sync paints the new set — exiting zoom returns to
the overlay dialog, closing restores the text, no hole.
Zoom is framed like the dialog: frame around the
maximised image, image inside it (fill minus border and
padding). BACK is reverse video normally, un-reversed
when selected, hidden with no previous page; `( ESC )`
is plain text outside the button and its walk/click.
After load, an available site search shows "Site search
is available. Press 'S' to enter search term(s)." in
the unpopulated breadcrumb line; once breadcrumbs
populate it disappears and returns only on reload.

## v2.9.3 — local HTML, ssh deep-linking/RESTART, box tabs

The Dec 17-18, 2026 queue. Local `.html`/`.htm`/`.xhtml`
files open through the web conversion route (B3/B24:
native by default, external converter wins, empty
`html_converter` refuses) in the listing (patterns added),
the Open dialog, followed links, the start document and
the CLI print path. The converter receives the file path
where a web load passes the final URL, so relative
destinations stay relative and resolve against the file's
directory; the document identity stays its path, view
source shows the original HTML, and no site-search form is
detected for a local file. `index.html` does not become a
start-directory root (index.md/README.md only, unchanged).

SSH deep-linking: a `-c` command request is accepted only
as a single whitespace-free token that is an http(s) URL
(Open-dialog sanitising; still gated by `shell_web`, so a
deep link is not an SSRF route around the operator's web
policy) or an existing path inside the served root
(absolute, `~/`, or relative to the root; hidden and
symlink-escaping paths refused by the usual servedPath
check), with shell mode forced and the deep link winning
over `shell_start`. Everything else — real commands, scp,
multi-word forms, other schemes — keeps the browse-only
refusal. The `-c` pair is stripped before cobra; a
`--shell-root` value is captured for validation. Paths
outside the root and `file://` URLs are refused in shell
mode everywhere (deep link, followed link, Open dialog,
images, history restore), audited route by route; a start
path outside the root falls back to the root browser as a
backstop.

RESTART: the shell-mode Exit dialog is EXIT/RESTART/STAY
(STAY default, R shortcut, click and arrow cycling);
RESTART exits 75 (EX_TEMPFAIL), EXIT 0.
`scripts/zogg-shell.sh` is the documented login-shell
wrapper: a while loop passing arguments through (`--shell`
forced), restarting on 75 and disconnecting, propagating
the code, on anything else; `ZOGG_BIN` overrides the
binary path. A deep-linked session restarts at its deep
link. Deploying the wrapper as the account shell is a
release-time operator step, not done by the code.

Navbar: HISTORY and TOC are left-aligned square-corner
box tabs sharing a wall, attached to the panel's top edge
(the showing tab open into the panel, the other's bottom
the panel's top border; three rows where border/title/
empty sat, so entry geometry is unchanged). The tabs are
not walk stops and carry no inverse/underline: `h` opens
the history panel, Tab (and the kept `[`/`]` alias)
toggles panels with the walk landing on the entries, tab
clicks switch. Walk order is PREVIOUS <-> panel entries
<-> body; Left from the body enters the showing panel.
BACK is renamed PREVIOUS (`< PREVIOUS ( ESC )`), CONTENTS
renamed TOC.

## v2.9.4 — source view Markdown, search pill, navbar entry

The Dec 18, 2026 queue. Source view always shows the
Markdown source, never the document source: a local
HTML/XHTML file reconverts fresh on entry (edits since
opening show, as a local Markdown file's do) and falls
back to the loaded body when the file vanished or no
longer converts; Save As source form follows the same
route through documentSource.

The site-search dialog input joins the Open dialog's pill
frame (shared inputPillRows): rounded border at fixed
dialog width, horizontal scrolling inside, and the input
text area — padding included — in reverse video in both
dialogs.

Entering the navbar from the body lands the walk on the
section where the cursor was (tocCursorEntry: deepest
visible heading at or above the selected stop's line, so
a header's fold icon lands on that header's entry), not
the viewport top's section; Tab from HISTORY uses the
remembered body selection the same way. No cursor: the
visible section, as before.

## v2.9.5 — code corner, tab white, entry tab, search detection

The Dec 18, 2026 queue. Code-block background: chroma
resets with `\x1b[0m`, which fillCodeBackground did not
follow with the ground re-application (only `\x1b[m`);
the block's last line — a whitespace token for the
trailing newline, padded either side — left the cell
after that reset ungrounded, a notch at the bottom-left.

The selected HISTORY/TOC tab title is full white
(explicit RGB, bold). Entering the navbar from the body
lands on the last-used tab whether the panel is open or
collapsed (v2.9.3 required HISTORY open, so entry after
collapsing it always landed TOC); `t` opens the navbar
on TOC — from HISTORY showing it switches rather than
closes — and `h` opens it on HISTORY.

Search-form detection generalised, no site special case:
cumulative scoring over role=search, search words
(search/query/keyword/find/lookup/seek) in form and
input name/id/class/placeholder/aria-label/title,
type=search, query-ish parameter names (q, s, query,
keyword, term, wd, ...), search-ish action paths, and
Search/Go submit buttons; password/email fields and
login/signup/subscribe/newsletter/checkout/account
actions reject outright; hidden fields ride into the
search URL. The gutenberg.org Quick search form scores
on every axis — it went undetected because the page was
cached before B32, with no search sidecar: a cached
page without a sidecar now refetches once for detection
(falling back to the cache if the fetch fails), and
detection writes a negative marker when no form is
found, so the refetch happens once, not per visit.

## v2.9.6 — tab dim/underline, collapsed line

The Dec 18, 2026 queue. The unselected HISTORY/TOC tab
label is dim (faint); each label's first letter — the
focus key, H or T — is underlined, selected (full
white bold) and unselected alike, the underline reset
after the letter so the rest keeps the tab style.

The collapsed navbar loses its vertical box: only a
vertical line down the left edge, with the bold `>`
beside it on the middle row. The 3-cell footprint,
separation column and click area are unchanged, so
layout and mouse behaviour do not move.

## v2.9.7 — TOC focus, selection overlay, PREVIOUS/(ESC)

The Dec 18, 2026 queue. Selecting a TOC section
(Enter or click) moves the focus to the document body
in that section: the walk leaves the navbar, and the
cursor lands on the section's first visible stop, as
on an anchor arrival — including when the heading
already tops the page and the jump itself is a no-op.

Text selection was sluggish on book-size documents
(Gutenberg pg1497: 24,259 lines, 12.9 MB rendered):
every drag motion restyled, re-panned and re-wrapped
the whole document, ~182 ms a motion. The selection
now paints as a View overlay over the visible rows
only, like the link-walk selection since v2.9.0, and
is no longer a refresh input; copy-on-release builds
plain text per needed line instead of whole-document
plain maps. Drag motion + frame: ~2.2 ms on pg1497.

PREVIOUS gains one reverse-video cell right of the
word ("< PREVIOUS " reverse, un-reversed while the
walk stands on it); the key hint beside it is now
"(ESC)", dimmed, outside the button.

## v2.9.8 — history across sessions, search panel, BACK/FORWARD

The Dec 18, 2026 queue. An explicit file/URL start (or a
directory's index/README root) no longer destroys the
saved history: the stack loads, forward stops truncate
after the saved index, and the loaded document appends —
no duplicate when it is the saved current stop (its
position restores; a fragment appends an anchor stop).
Persistence is independent of the resume switch;
`session_persistence: memory` still reads and writes
nothing; piped input adds no stop and does not clobber;
a failed explicit load leaves the saved stack untouched
on disk.

Site search gains an in-page panel: non-collapsible
chrome at the top of the page, above the top header,
inside the text body, scrolling with the page. It holds
a display-only pill search box (host, or the last query)
— a walk stop; Enter/click opens the `S` dialog — and
the message that `S` searches at any time on the page,
replacing the breadcrumb message. Panel lines are
chrome: excluded from source view, copy, `/` search,
folds, TOC/breadcrumb and page-info counts. GET forms
only.

Readability fallback generalised: extraction keeping
under a third of a link-rich page's text and links, or
any conversion (native or external) rendering under a
quarter of a substantial page's words, drops to the
full-page render — news.ycombinator.com came up empty
(title alone) and now renders its stories.

PREVIOUS becomes `< BACK` with a `FORWARD >` beside it:
equal size, first letters underlined, reverse video
dimmed when unselected and bold when the walk stands on
the button, each hidden with no stop behind it. Keys
`b`/`f`; `(ESC)` is gone — Esc is the exit key, opening
the exit dialog, and Esc in the dialog closes it. Esc
precedence for load-cancel, search input/active search,
source view, status dismissal and overlay-panel
collapse is unchanged.

## v2.9.9 — button spacing, panel typing, code tabs, pan chrome, navbar paging

The Dec 18, 2026 queue, five fixes/adjustments.

BACK/FORWARD move to the right end of the breadcrumb
line as a pair: one blank cell between them, FORWARD
right-aligned to the text column's right edge (margin +
text column width, capped by the viewport), BACK one
blank cell to its left. Equal size, first letters
underlined, dimmed reverse unselected, each hidden with
no stop behind it — and the slots are stable, a hidden
button's slot staying empty so the shown button never
moves. Click geometry follows the rects (the blank cell
claims no button); the walk order BACK <-> FORWARD <->
panel entries <-> body is unchanged. The breadcrumb
chain compresses into the width left of the buttons'
slots, one blank cell before BACK, so ancestors
middle-cut sooner on narrow terminals. Without a
breadcrumb line the buttons paint over the first row at
the same rects.

The site-search panel box takes inline typing: Enter or
click on the box focuses it — every shortcut mutes,
letters type into the box, Enter submits the site
search, Esc leaves focus discarding the draft (the box
shows the last submitted query again, as the dialog's
Esc discards). `S` still opens the dialog from anywhere,
prefilled. The focused input paints as a View overlay
over the panel pill (reverse-video field, cursor cell
un-reversed, value windowed to the cursor, clipped to
the navbar occlusion and viewport edges), so keystrokes
never rebuild the display content; panel lines remain
chrome, excluded from `/` search, copy, source view,
folds, TOC and page-info. A click elsewhere leaves
focus and is claimed; wheel/motion are inert while
focused; Ctrl+C still opens the exit dialog over it, as
over the other modal inputs. Judgement: walk selection
alone does not focus the box — arrows keep walking;
Enter/click is the focus act.

Code-block background ragged on Rosetta Code: root
cause was tabs. Every width in the pipeline —
`ansi.StringWidth` in the fork's fill, the pager's cell
math, the pan cut — counts a tab as zero cells, while
the terminal expands it to the next multiple-of-8 screen
column. A tabbed line therefore painted wider than its
measured width by an amount varying with its tabs'
positions, so the background fill's right edge extended
unevenly past the block edge, worse under panning where
the tab stops re-align to the screen. Fix in the fork
(v2.2.11): `expandCodeTabs` expands tabs to spaces at
8-cell stops from the code line's start, after link
injection and before wrap/pad/fill, escape sequences
uncounted and the spaces inheriting the SGR state at
the tab. Measured width and painted width are then the
same cells in every mode (wrap body/wide/none, pan,
copy). Regression: the showcase asm block plus
tab-indented Go in `v299_test.go`, fork unit test in
`codeblock_test.go`.

Horizontal pan chrome: while panned (`hoff > 0`) there
is no corner frame at all — the body's left edge is out
of view and the arm floated over clipped text. The left
pan indicator now paints at the visible left edge of
the text area, right of the navbar panel/strip
occlusion where it used to hide underneath, on lines
whose glyphs actually fall left of that edge and which
still show past the marker column — the mirror of the
right indicator's overflow rule. A line panned wholly
out of view carries no marker and is not extended by
one. Source view's visible edge is the window's (no
panel there).

PgUp/PgDn while walking the navbar page its entries by
one panel-full (`tocVisibleRows`), clamped at the ends,
body scroll untouched; from a BACK/FORWARD button the
page lands on the showing panel's entries. In the body
they page the body through the viewport as before.

## v2.9.10 (Dec 18, 2026)

BACK/FORWARD pair left-aligned at the text column,
FORWARD text right-aligned inside its button (v2.9.9's
pair-right was a wrong reading); breadcrumb chain
starts after the shown buttons. Typing with the
site-search panel box selected focuses it inline and
types — printable keys never fire shortcuts there, `S`
included; the dialog opens only when the box is not
selected. Selection reverse covers the panel field's
text area only, not the pill frame (bleed fix).
Near-empty cached conversions (<5 words past
frontmatter) refetch/reconvert instead of serving,
fetch failure falling back to the cache — the HN
28-byte title-only entry predated the v2.9.8 fallback
and the cache path was untested. `--no-cache` disables
web, search-form, mermaid and image caches read and
write. Layout tables (border="0", presentation role,
or headerless with layout attributes/nesting; data
tables with th/caption/wikitable/infobox/positive
border excluded) are marked in native conversion with
`<!--zogg-borderless-table-->` and render as their own
segment with box characters replaced by spaces, frame
rows kept as blank rows — exact spacing preserved.

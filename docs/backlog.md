# glowex backlog

Proposed work, in no priority order, split in two parts: items
still to be implemented, and items already implemented, kept
for the record with the version that delivered them. Every
entry is a first draft: the description records the current
understanding of the feature so it can be reviewed and
refined before any design or implementation starts. Status
values: `proposed` (described, awaiting refinement), `noted`
(one line, not yet described), `designed`, `in progress`,
`done`.

`BXX` items are features. Fixes and small adjustments are not
backlog items: they queue for the next patch release in the
section below (Paulo, Dec 13, 2026). Nothing is implemented
or released without Paulo's explicit notice.

## Next patch release queue

Fixes and small adjustments awaiting Paulo's explicit notice
to build the next patch release:

- (Empty. The Dec 26, 2026 prerender nested-scrollbars
  fix — one scroller, the page; inner overflow container
  removed, TOC sticky top and left — shipped in v2.17.3.)
- (The Dec 26, 2026 untinted-default-foreground
  fix — page default #d0d0d0 instead of xterm.js #ffffff,
  restoring the normal/brightest-white hierarchy —
  shipped in v2.17.2.)
- (The Dec 26, 2026 prerender patch — triangles
  ⏵/⏷→▶/▼ in HTML, `--theme` renamed `--tint` with
  untinted full colour as the no-tint default, JetBrains
  Mono symbol fallback — shipped in v2.17.1.)
- (UX robustness R1–R29, grilled and approved
  Dec 21, 2026, shipped in v2.16.0. The Dec 21, 2026
  combined patch — B29
  annotation surface (dialog grammar, single layer,
  hyperlink extra field, mockup tooltip, ANNOTATIONS
  panel, `A` visibility toggle) and seven quirks
  (breadcrumb bookmark star, single-click EXPLORE,
  two-cell text gutter, Left-from-committed-body to
  TOC, editor Left never exits, source-default copy,
  logical-line source view) — shipped in v2.15.1.)

## Contents

Still to be implemented:

- **B7 — Form widgets:** interactive form controls rendered in
  the page.
  - **B7.1 — Checkboxes:** toggleable checkmark boxes.
  - **B7.2 — Option circles:** radio buttons, one of a group.
  - **B7.3 — Text inputs:** editable text fields.
  - **B7.4 — Buttons:** pressable buttons that do something.
  - **B7.5 — Dropdowns:** select one value from a list.
- **B26 — Narrow CSS hidden-element filter:** unneeded
  (Dec 17, 2026; native readability covers the case).
- **B29 — Annotations:** brief explanations on snippets,
  layers as sets, global/specific; designed Dec 20, 2026.
- **B46 — References rework:** hypothes.is passage
  references replacing B41 creation; designed Dec 20, 2026.
- **B31 — Inline WYSIWYG editing:** edit Markdown in
  place, rendered on the spot.
- **B35 — Savepoint/restore:** resume where I left, with
  a message to future self; study sessions carry their
  own history and bookmarks.
- **B36 — Search history entries.**
- **B37 — Bookmarks:** folders and search; accordion
  EXPLORE navigation (v2.14.0).
- **B39 — ASCII-art math:** LaTeX to Diagon translator,
  Diagon layout engine, Unicode inline.
- **B42 — Focus mode.**
- **B43 — AI assistant/discussion.**
- **B44 — PDF support.**
- **B45 — EPUB support.**
- **B47 — Anonymous ephemeral shell storage:** local
  storage/memory features for anonymous shell users,
  deleted at the end of the session.
- **B48 — Free trial authenticated shell mode.**
- **Also noted:** one-line undescribed items carried from the
  mdh plan (link-catalog diagnostics, `--root` confinement,
  broken-link styling, `--ascii`, `mdh.style`, `mdhed`).

Already implemented:

- **B49 — HTML prerender** (v2.17.0): full document and
  its linked Markdown set rendered to static
  no-JavaScript HTML exactly as in the terminal, phosphor
  colours, sticky TOC; designed Dec 26, 2026.
- **B41 — Docnotes and passage references** (v2.13.0):
  one docnote per document identity, snapshot-pinned
  text-fragment references replacing citation capture;
  filesystem store `~/.local/share/zogg/docnotes/`,
  read-only `SNAPSHOT-<16HEX>` snapshot files.
- **B1 — TOC side panel:** the headings tree in the left
  margin or over the text, the visible section underlined
  (v1.9.0; title row and mark scheme v2.1.0).
- **B3 — Web loading:** http(s) links load in the pager, HTML
  converted by an external program; a URL argument opens the
  pager the same way (v1.8.0; URL argument v1.9.0;
  command-line converter, configurable timeout and loading
  spinner v1.10.0).
- **B4 — Indented sections:** headings and their bodies
  indented by level, at the renderer layer (v1.2.0).
- **B5 — Out-of-place links:** reference definitions make
  their labels linkable text where they are defined (v1.6.0).
- **B6 — Anchor history:** intra-page anchor jumps are
  history stops; Esc is Previous; `history_size` configurable
  (v1.4.0).
- **B9 — Horizontal panning:** the whole text area pans
  sideways, `less -S` style (v1.7.0).
- **B11 — Session resume:** a no-argument start resumes the
  previous session's full history stack (v1.4.1).
- **B12 — Breadcrumb bar:** the heading chain of the visible
  text frozen at the top, nearest heading first, ancestors
  dimmed, clickable and middle-cut to fit (v2.1.0; CAPS
  nearest, visibility handover, indent, underlined ancestors
  v2.2.0).
- **B14 — Mermaid diagrams:** rendered to text by an external
  mermaid-to-text program (v1.5.0; command-line renderer,
  configurable timeout and loading spinner v1.10.0).
- **B16 — Save As:** `s` writes the current page to a file,
  as source Markdown or as rendered text with colour stripped
  and every textual element preserved (v2.2.0; centred modal
  dialog v2.3.3).
- **B19 — View source:** `v` toggles between the rendering
  and the document's Markdown in its original form (v1.10.0).
- **B20 — Print location on exit:** quitting prints the full
  path or address of what was being shown, to stdout
  (v1.10.0).
- **B18 — Rename glowex to zogg:** binary, repo, config and
  caches renamed, with first-run migration from the glow-era
  directories (v2.0.0).
- **B10 — Source copy:** Shift-release or `Y` copies a
  selection's Markdown source, structurally mapped (v2.3.0).
- **B15 — In-page search:** `/` incremental search,
  smart-case, `n`/`N`, source-view search (v2.3.0).
- **B17 — SSH login shell:** browse-only login shell under
  system sshd, confined root, exit confirmation (v2.3.0;
  centred modal v2.3.3; EXIT/STAY dialog v2.4.5).
- **B21 — Ephemeral session history:** `session_persistence:
  memory` keeps the history stack in RAM only; the shell-mode
  default, since concurrent ssh users share one account
  (v2.3.2). A directory browser was considered alongside and
  deferred by Paulo, Dec 12, 2026 — the listing remains the
  flat recursive one.
- **B22 — Open dialog:** `o` opens a centred modal taking a
  file path or a URL, Tab completion, Up/Down history recall;
  URLs sanitised to browser limits (2048 characters, RFC 3986
  characters, http/https, host required) (v2.4.0).
- **B2 — Collapsible sections:** every heading, every
  `<details>` region (inline too) and every paragraph
  folds; the fold indicator is a hidden walk stop
  (`-`/`+`), Enter toggles, x/z inside/below, X/Z at level
  within parent, E/C whole document, collapsed regions
  carry a hidden-line count and a separator line below,
  navbar minus, navigation reveals, copy takes full
  contents (v2.5.0; v2.5.1 adjustments; keys v2.6.0).
- **B24 — Native HTML conversion:** readability extraction +
  HTML→Markdown in Go; external converter still wins when
  configured, empty disables (v2.7.0).
- **B25 — Compile-time lexer subset:** `zogg_minimal_lexers`
  build tag, curated subset, default full (v2.7.0).
- **B27 — Page info dialog:** `i` shows title, source
  (clickable URL / root-relative path), counts and times;
  source row copies; listing shows root info (v2.7.4).
- **B23 — Wikilinks:** `[[target]]`, `[[target|display]]`,
  `[[target#heading]]`, `[[#heading]]`, `![[file]]` embeds
  as walkable links, resolved relative to the document
  then by directory-tree search (v2.6.0).
- **B28 — Inline images:** sixel image in a centred bordered
  modal frame, Enter/Esc/click closes, `z` zooms full-screen
  (v2.8.0; frame redesign v2.8.3).
- **B8 — Sidenotes:** footnotes `[^label]` and `[&label]`
  aliases, tooltip on walk/mouseover, pin to margin,
  `sidenotes: tooltip|pinned|endnotes` (v2.8.0).
- **B30 — Navbar browse history tab + BACK button:**
  HISTORY | CONTENTS tabs, walkable, `h` opens history,
  `[`/`]` switch; BACK top-left on the breadcrumb line;
  walk order BACK <-> HISTORY <-> CONTENTS <-> body
  (v2.9.0).
- **B38 — Notepad sidebar:** right collapsible notes
  panel (`m`), centralized mirrored store, snapshots,
  citation capture, index on `M` (v2.10.0).
- **B33 — Navbar file explorer tab:** EXPLORE tab, one
  virtual-explorer engine, filesystem provider
  (v2.12.0).
- **B34 — Joplin TUI client:** Joplin provider for the
  B33 explorer plus Joplin-backed zogg notes in
  `Zogg/Notes` (v2.12.0).
- **B40 — Notes editor keybindings:** selection/undo
  core, `notes_editor_keys: msedit|vim`, bottom status
  line; collapsed-if-no-note and directory storage
  with title-named note file rode along (v2.11.0).
- **B32 — Site search:** detected search form, `S`
  dialog, per-site remembered query, Open-dialog
  templates `w:`/`r:` configurable (v2.9.0).
- **Default terminal colour for chrome and headers** (fix,
  v2.4.5): the "Table of Contents" title, navbar mouseover,
  open/close arrow, first breadcrumb and uppercase headers
  render bold in the default terminal colour, no forced
  white; stylesheet-specified heading colours still win.
- **Dialog design** (adjustment, v2.4.5): rounded framed
  dialogs, title centred in CAPS in the top border, body
  left-aligned, equal-width rounded buttons with the
  default/focused in reverse video, shortcut letters
  underlined, no help text, Esc closes, terminal default
  colours; the same EXIT/STAY exit dialog in both modes
  (no quit/logoff wording); Save As/Open follow the pattern.

## Still to be implemented

### Open items for discussion

Every open question from the items below, collected for later
discussion with Paulo. Nothing here is decided; each entry points
at the backlog item it belongs to.


- **B7 (form widgets), family-wide:** source syntax — native
  Markdown where it exists, HTML forms, a glowex convention, or a
  mix? State — presentational only, in-memory, persisted per
  document, or written back into the file? Does a submission
  concept exist, and if so what is its target? Do widgets join the
  link walk or get their own navigation cycle?
- **B7.1 (checkboxes):** does toggling ever write back to the file?
- **B7.2 (option circles):** the grouping rule, given Markdown has
  no radio construct.
- **B7.3 (text inputs):** single-line or multi-line? A masked
  (password) variant? Length limits?
- **B7.4 (buttons):** what actions exist — link, anchor jump,
  widget toggle, submission?

### B26 — Narrow CSS hidden-element filter

Status: **unneeded** (Paulo, Dec 17, 2026). Rationale:
native readability already drops the motivating case
(Wikipedia's language list); the observed conversion
failure since is extraction removing too much (Rosetta
Code category lists), the opposite problem. A CSS
filter adds fetch/cascade complexity for a leak class
not seen since native conversion landed. Original
registration: Dec 16, 2026. Motivation: static HTML conversion leaks
content hidden by served CSS (menus, modals, banners — e.g.
Wikipedia's language list under mdream; native readability
already drops that case). Approach: fetch linked + inline
stylesheets, parse (douceur), match selectors (cascadia),
cascade only `display`/`visibility` (plus zero-area clip /
zero-scale checks, cf. Cogent Core htmlcore/css as
reference), drop hidden subtrees before readability /
conversion. Not a layout engine; JS-built or JS-unhidden
content remains out of reach.

### B28 — Inline images (sixel)

Status: implemented in v2.8.0 (Dec 17, 2026). Sixel first (Windows Terminal, passes ssh);
kitty inline-base64 later. Capability probe at startup.
Config `images` display-by-default option, **default
false** (Paulo): image hidden behind a clickable link;
clicking loads a thumbnail in the document flow;
clicking the thumbnail opens full-screen view, Esc
returns. With display-by-default on, thumbnails show
immediately. Sources: local relative to document,
remote fetched/cached; shell confinement, remote only
with `shell_web`. PNG/JPEG/GIF first frame/WebP; SVG
only via configured renderer. No sixel → alt text.

### B29 — Annotations

Status: implemented in v2.15.0 (Dec 20, 2026). Designed Dec 20, 2026 (use-case first, then grill;
Paulo approved all 12 items, item 7 amended). Supersedes
the Dec 17 registration and Dec 18 mechanics draft; the
local-store-first, frozen-version,
study/review-mode and field-set draft is not the design.
Full record: `~/.local/share/zogg/design/zogg-annotations-usecase.md`.

Use case (Paulo): reading dense texts (e.g. the Vishnu
Purana, flooded with names and epithets), attach brief
explanations to words/passages not understood — character
names, concepts, abbreviations, acronyms — popping up on
hover or keyboard walk. Brief first; detail on demand.

Definition: an annotation is a brief explanation attached
to a text snippet, shown where the snippet occurs.

Mechanism, three parts and nothing else:

- A hypothes.is annotation: local anchor on one occurrence,
  body is the explanation. Same object as a reference
  (see B46), distinguished by tag.
- Layer membership: a layer is just a set of annotations
  active at a given time. Layers are enabled/disabled;
  annotations in active layers show/react. The mechanism
  does not know what a glossary, a meaning, a person, or
  an important passage is; those are sets the user names.
  Reading-depth use (glossary layer of brief global
  annotations when beginning/returning, contextual layer
  of specific deeper ones when deep in the text) encodes
  itself without special machinery.
- Scope flag: specific (its occurrence) or global (shown
  on all occurrences of the word/text in the document).
  The hypothes.is annotation is always local; global is a
  zogg-side marking.

Settled grill (Dec 20, 2026):

1. Membership in several layers at once; stored as
   hypothes.is tags `zogg-annotation`,
   `zogg-layer:<name>`, `zogg-global`. No local database.
2. Active layers remembered per document; new document
   starts with the last-used set.
3. Global scope stops at the document in v1;
   cross-document glossary is a later question.
4. Global matching: exact text, whole-snippet boundaries,
   case-sensitive. Variants get their own annotation.
5. Brief and detail are one body: first paragraph is the
   brief in the tooltip, the rest detail shown expanded.
6. Creation: select text in body, one key (`a` if free in
   body bindings, to verify), small editor with snippet
   shown; choose layer (existing or new name), toggle
   global. Defaults: last-used active layer; specific,
   except single-word selections default global.
7. Visibility (Paulo's amendment): an option makes
   annotations invisible or hyperlinked (snippet in link
   style). Either way, annotations in enabled layers
   always activate when walked over or hovered: brief in
   tooltip, Enter/click expands to full body and edit.
   Open detail: option global or per layer.
8. Several active annotations on one snippet stack briefs
   in the tooltip, in layer order.
9. Always private, unlike references. Another person's
   comments would be their own layer; automatic
   annotations are a layer, inactive by default, accepted
   by moving into one's own layer.
10. Navbar: ANNOTATIONS section in the EXPLORE accordion,
    layers with toggles and counts; selecting a layer
    lists its annotations in document order, Enter jumps
    to the occurrence.
11. Offline: same reserve of pre-created hypothes.is IDs
    as references; empty reserve means clear status,
    nothing provisional.
12. Deleting deletes the hypothes.is annotation; removing
    from a layer only drops the tag. Anonymous shell: no
    creation, none shown.

Amendment (Dec 21, 2026, v2.15.1 surface patch):
single layer per annotation for now, superseding item
1's multiple membership (Default = no layer tag,
always exists, first in the panel; legacy multi-tag
annotations read as their first layer and save back
single). Optional hyperlink attribute stored as the
namespaced hypothes.is extra field `zogg_hyperlink`.
Dialog in the shared grammar; tooltip per Paulo's
mockups (`docs/mockups/annotations.txt` on lifthrasir);
visibility is one global `A` toggle (item 7's open
detail settled global; per-layer invisibility
withdrawn), hidden links still walkable/hoverable.

Relation to B43: the Dec 18 AI chatbot panel draft is not
part of this design; B43 remains its own open item.

### B30 — Navbar browse history tab

Status: implemented in v2.9.0 (Dec 17, 2026); reworked
v2.9.3 (Dec 18, 2026): tabs are left-aligned
square-corner box tabs attached to the panel, renamed
HISTORY/TOC, no longer walkable — `h` opens the history
panel, Tab toggles panels; BACK renamed PREVIOUS; walk
order PREVIOUS <-> panel entries <-> document body.
Original v2.9.0 form: tabs `CONTENTS | HISTORY` across
navbar top, click or `[`/`]` switches; **`h` opens
history** (Paulo). Tabs were walkable links in the navbar
walk (Paulo, Dec 17, 2026). **BACK button** top-left
edge, above navbar, same line as breadcrumbs, walkable
link, standing left of navbar tabs (Paulo, Dec 17,
2026). Entries newest first, current stop marked,
forward stops dimmed. Label title, fallback path/URL
basename; anchor stops `title › heading`. Enter/click
jumps restoring scroll/selection/folds.
Shell/ephemeral: session history.

### B31 — Markdown editor

Status: registered Dec 17, 2026, undesigned; grill before
building. **Inline editing, WYSIWYG approximation**
(Paulo, Dec 17, 2026): not a separate editor — edit/write
Markdown in place and it renders on the spot. Open:
cursor/block model, raw syntax visibility at cursor,
keybindings (vim?), save/write-back rules, shell mode
read-only, remote documents, undo, structural edits
(headings, lists, tables, links).

### B32 — Site search

Status: implemented in v2.9.0 (Dec 17, 2026).
Independent of B7. `S` opens search dialog when a search
form is detected; status hint when available. Detection:
GET form, text/search input, `role=search` preferred,
else action/input name containing search/query. Submit
loads results as history stop; query remembered per site,
prefilled. Open-dialog templates `w:` Wikipedia, `r:`
Rosetta, configurable. POST-only unsupported, dialog
says so.

### B33 — Navbar file explorer tab

Status: **implemented in v2.12.0** (Dec 18, 2026, with
B34 in the same release at Paulo's direction).
Registered Dec 17, 2026; design grilled and accepted
by Paulo Dec 18, 2026 (items 1–30, item 23 revised).
B33 and B34 converge on one virtual-explorer engine
with providers, while remaining separate backlog
items. The two-release delivery split in item 30 was
superseded by Paulo's direct v2.12.0 build approval.

Explorer surface: one `EXPLORE` navbar tab between
`HISTORY` and `TOC` (order corrected v2.12.1; lowercase
`e` opens it), Tab cycling the three, with `Files`
and, when configured, `Joplin` roots. It uses the
existing navbar width and drag-resize behaviour,
remembered across tabs, overlaying on narrow terminals
rather than crushing the body below its minimum width.
Selection originally previewed after a short debounce
without creating a history stop, Enter committing and
Esc restoring; that preview model was superseded
Dec 18, 2026 (v2.12.1) by one navbar semantics for all
tabs: the cursor walks without loading anything into
the body, Enter loads a document (focus to body) or
expands/collapses a directory/collection in place,
Right leaves the navbar for the body. The old flat
file listing was disabled in the same release; startup
with no document opens EXPLORE over an empty body.
`/` filters the current
collection; `?` is provider search (recursive filename
search in `Files`, Joplin query search in `Joplin`).

Filesystem provider: `Files` starts at the current
document's directory, or the start directory when there is
no document. Personal mode may navigate upward to the
filesystem root; shell mode is confined to `shell_root`
by canonical path, so symlinks cannot escape it. The
tree is the default; the flat recursive Markdown listing
survived as an `All Markdown` virtual collection until
v2.13.4, when Paulo removed it — the tree and `?`
recursive filename search remain.
Show directories plus supported/previewable files only by
default: Markdown, HTML/XHTML, plain text/code/config/
data text, and images, detected by extension first and
content sniffing for extensionless text. Unsupported
files are hidden with a dimmed count and a reveal toggle.
Hidden/gitignore handling follows existing configuration
by default, `.` toggles hidden entries, and gitignored
entries are dimmed when shown. Directories sort first,
name by default, with a name/updated/size sort toggle
remembered per provider. Markdown/HTML preview rendered,
text/code as source, images through the image modal;
very large text loads a bounded prefix and binary
files metadata only. Symlinked directories are followed
with cycle detection; broken symlinks and unreadable
directories stay visible with an error badge. Phase 1 is
navigation/read-only: create, rename, move, and delete
wait for a later phase with explicit confirmations and
trash rather than permanent deletion where available.

### B34 — Joplin TUI client

Status: **implemented in v2.12.0** (Dec 18, 2026, with
B33 in the same release at Paulo's direction).
Registered Dec 17, 2026; design grilled and accepted
by Paulo Dec 18, 2026 (items 1–30, item 23 revised).
B34 is the Joplin provider for the B33 virtual
explorer, plus the Joplin-backed zogg notes store
below. Joplin object semantics remain
authoritative; file-explorer semantics are the navigation
model only, not a literal Markdown-file export.

Backend: Joplin Data API only. No direct Dropbox
sync-folder writes, no profile SQLite access, and no zogg
sync engine; Joplin owns sync, conflicts, revisions,
resources, trash, and encryption. A dedicated Joplin CLI
profile runs `joplin server start` as an external managed
service; zogg merely connects, localhost by default, with
API URL plus token file/environment configuration. Do not
share the existing archivist profile. Joplin is disabled
in anonymous shell mode and available only to personal
accounts. The dedicated service syncs periodically;
zogg shows connection/sync state when available and `r`
refreshes the explorer and current note from the API.
Zogg does not trigger sync in phase 1, and keeps no
persistent note-body cache.

Joplin roots are `Notebooks`, `Tags`, `Recent`, `Todos`,
`Search`, `Conflicts`, and `Trash`: notebooks and tags
expand as trees, the rest are virtual collections.
Notebooks sort alphabetically; notes sort newest-updated
first by default, with a title/created/updated sort
toggle. Rows show compact badges for todo, conflict,
trash, encryption, and attachment; virtual collections
also show the containing notebook. Duplicate titles are
disambiguated by notebook/date, never by exposing the
full ID in the row. `?` opens an inline Joplin search
input using Joplin query syntax; ranked results form a
virtual collection with notebook and snippet. Search
history waits for B36.

Identity is `joplin://note/<id>`; the collection a note
was opened from is context, not identity. History stores
note ID, collection context, scroll, folds, and
selection. Internal `:/<id>` links open the target note
in zogg and resource links resolve through the API.
Embedded images render through the sixel image path;
other attachments appear in page info and as an
expandable `Attachments` collection under the note, with
Enter opening/downloading by type. Browsing is read-only
in phase 1: no general create/edit/move/rename/tag/
todo/trash, and no resource deletion or replacement.
Those wait for phase 2, with note editing tied to B31 or
external-editor handoff. The zogg notes store below is
the phase-1 write exception.

Zogg notes backend: `notes_backend: auto|filesystem|
joplin`, default `auto`; in `auto`, configured Joplin
wins, otherwise the filesystem store is used, and
explicit `filesystem` remains available even when Joplin
is configured. When Joplin is the backend, newly created
sidepanel notes are stored in Joplin notebook
`Zogg/Notes/` instead of the filesystem. Lookup checks
Joplin first, then the existing filesystem store; an
existing local note still opens and edits locally, and
migration to Joplin is an explicit action, never
automatic. Auto-create `Zogg` and `Zogg/Notes` if absent.
The Joplin note title is the document title; it carries
tag `zogg-note`, `source_url` for web sources, and a
hidden zogg metadata block with source identity, content
hash/history, and snapshot reference. The sidepanel
editor shows only the user's note text. A local cache maps
source identity to Joplin note ID and is rebuildable by
scanning `Zogg/Notes`. Source snapshots are Markdown
resources attached to the note and referenced from the
metadata; a changed source creates a new snapshot
resource, old snapshots remaining until explicit cleanup.
Autosave is debounced API update; if Joplin is
unreachable the draft stays in a local outbox, not as a
filesystem note, with unsaved state shown and retry. A
pre-save check detects edits made elsewhere since load
and offers reload, overwrite, or keep both; never silent
overwrite. `M` opens the explorer at
`Joplin/Notebooks/Zogg/Notes`, newest first, under the
Joplin backend. Explicit note deletion moves the Joplin
note to trash; clearing the text leaves an empty note.
Reading an ordinary Joplin note, the sidepanel creates a
separate `Zogg/Notes` study note linked to the source
note ID and does not edit the source; when the current
document is itself a zogg note in `Zogg/Notes`, the
sidepanel edits that note directly.

### B35 — Savepoint/restore

Status: registered Dec 18, 2026, undesigned; grill before
building. Resume where I left (Paulo, Dec 18, 2026):
creating a savepoint asks for a message to your future
self, who will not remember what this was about — what
are you trying to accomplish, and in what state are you.
A savepoint / study session has its own history and
bookmarks associated.

### B36 — Search history entries

Status: registered Dec 18, 2026, undesigned; grill before
building. Search history entries (Paulo, Dec 18, 2026).

### B37 — Bookmarks

Status: registered Dec 18, 2026; design grilled and
approved Dec 20, 2026 (Paulo's amendments incorporated);
implemented in v2.14.0. Bookmarks with folders and search
(Paulo, Dec 18, 2026), delivered with the accordion
navigation restructure below as one release.

Design (approved Dec 20, 2026):

- A bookmark is a document identity — final URL exactly
  (query kept), absolute file path, or `joplin://note/<id>`
  — plus a user-owned title. Bookmarking at a heading
  anchor keeps the fragment; the default title is
  `Document › Heading`. No snapshot, hash or passage
  reference. A changed page title never auto-renames a
  bookmark. The same document may live in several folders,
  never twice in one folder; re-adding edits the existing
  entry.
- Navbar is EXPLORE | TOC only. EXPLORE is an accordion
  of sections in the order BOOKMARKS, FILES, NOTES
  (Joplin collections), HISTORY, one expanded at a time.
  `B` opens EXPLORE at BOOKMARKS, `h` at HISTORY, `e` at
  the last-used section, `t` TOC, Tab cycles the two
  tabs. `j`/`k` walk crosses section headers, Enter/`l`
  expands a header, Enter on a leaf loads and focuses the
  body, Right leaves for the body, Left toward
  BACK/FORWARD; existing navbar semantics preserved.
- Section titles are boxed between rules with shared
  walls and no top line over BOOKMARKS; expanded title
  full white, collapsed dim, selected reverse video;
  headers pinned, expanded rows scroll between rules.
  Root elements start at the leftmost column, indentation
  only below root. Glyphs are single-width text only:
  `⏵`/`⏷` closed/open (sections and folders), `·` leaf,
  `●` current document, `★` bookmarked, `↗` web, `✎`
  has-docnote, `…` cut row. No emoji icons.
- All panels (EXPLORE, TOC, docnote sidepanel) scroll
  vertically and horizontally with no scrollbars and no
  edge indicators beyond `…`: vertical by walk and wheel
  over the panel, horizontal by Shift+wheel, horizontal
  wheel and `Alt+←`/`Alt+→` with panel focus (plain
  arrows keep their meanings). Pan is per panel and
  resets on section change; long rows truncate and pan,
  never wrap.
- `Ctrl+B` in the body opens the add/edit bookmark dialog
  (title prefilled/editable, folder picker defaulting to
  the last folder used, new folder inline, Save/Cancel;
  an existing bookmark edits, with Remove). `★` in the
  status bar marks a bookmarked document. `Ctrl+B` on a
  selected HISTORY/FILES/NOTES entry bookmarks it; in
  text contexts `Ctrl+B` stays cursor-left; the navbar
  `Ctrl+B` page-up alias is dropped (PgUp remains).
- Folders nest, empty folders are kept, root bookmarks
  are allowed, sibling names are unique
  case-insensitively. In BOOKMARKS: `n` new folder, `F2`
  rename (and edit destination), `Del` delete with
  confirmation (a non-empty folder states the count and
  deletes its contents; no undo), `Ctrl+X`/`Ctrl+V`
  cut/paste move. Manual order is the default and is
  preserved; `Alt+↑`/`Alt+↓` reorder within a folder;
  `s` cycles manual/title/recently-added, remembered;
  folders above bookmarks.
- `/` is find and `?` is help, everywhere. `/` searches
  the expanded section: BOOKMARKS all folders (title,
  URL/path, folder path; breadcrumb results), FILES
  recursively under the current directory
  (current-directory matches first, relative paths),
  NOTES as Joplin query, HISTORY over titles/URLs. Live
  results, Enter loads, Esc clears and restores tree and
  selection. The old EXPLORE filter/`?`-search split is
  retired; `S` remains site search.
- Storage is one Markdown file,
  `~/.local/share/zogg/bookmarks.md` (config
  `bookmarks_file`): folders as nested headings,
  bookmarks as `- [Title](destination)`. External edits
  are picked up on open/`r`; unrecognised lines are
  preserved verbatim on rewrite. No Joplin backend, no
  browser import. Broken bookmarks stay visible with an
  error badge; `F2` edits the destination; no
  auto-reattach.
- Anonymous shell: BOOKMARKS and NOTES sections hidden,
  no `Ctrl+B`, no star; HISTORY and confined FILES
  remain. A personalized shell account has its own file.
- Out of scope: tags, descriptions, favicons, recent
  collection, link bookmarking, import, B35 session sets.

### B38 — Notepad sidebar

Status: **implemented in v2.10.0** (Dec 18, 2026),
with the BACK/FORWARD placement correction riding the
same release. Registered and grilled Dec 18, 2026;
design approved by Paulo with the amendments below;
explicit notice to build Dec 18, 2026. Notepad on a right collapsible sidebar for
taking notes while studying books (Paulo, Dec 18, 2026);
primary use is websites / Gutenberg books, not
filesystem documents, which are already editable.

Design (grill Dec 18, 2026):

- One continuous note per document/URL, structured by
  the reader; no note cards, no imposed dated entries.
- Centralized storage (Paulo's amendment; no sidecar
  files, nothing next to the web cache, so notes are
  not spread out and forgotten): one Markdown file per
  source under `~/.local/share/zogg/notes/`
  (`notes_dir` config override), in the web cache's
  wget-style mirrored layout (Paulo, Dec 18, 2026) so
  the note path itself identifies the source:
  `web/<host>/<path>.md` for URLs, `file/<absolute
  path>.md` for files. Two changes from the cache
  scheme: the root is the data dir, not the cache, and
  segment encoding is reversible (percent-encoding),
  not the cache's lossy sanitisation — a cache
  collision serves a wrong page, a notes collision
  silently merges two documents' notes. Frontmatter
  records title, canonical source (final URL without
  fragment; absolute path for files), created, updated.
  A generated `index.md` in the notes dir lists notes
  newest-updated first, linking each note and its
  source; `M` opens the index as a document. Per-URL
  identity: a whole-book Gutenberg URL is one note,
  chapter URLs are separate notes.
- Identity vs version (settled Dec 18, 2026):
  the note follows the document identity (URL/path),
  not a version — version-freezing is B29 annotations'
  job. Provenance recorded in frontmatter: source
  content hash, first/last seen, hash history on
  change; panel/index flag "source changed" when the
  hash differs. Moved file / redirected URL: orphaned
  note stays in the index marked source-missing, and
  a content-hash match on opening an unnoted document
  offers reattach. Deleted source: note remains,
  readable and editable, never auto-deleted. Source
  snapshot (Paulo's ruling): a copy of the source
  Markdown as displayed is stored with the note when
  the note is first created, on citation capture, and
  when a changed source is opened against an existing
  note, so the version each note was written against
  stays recoverable. URL identity keeps the final URL
  exactly, query included, fragment stripped only —
  no tracking-parameter stripping (Paulo's ruling).
- Type where the box is: opening the panel focuses a
  real multi-line editor in it (arrows, Home/End, wrap,
  click to place cursor, paste); shortcuts mute while
  typing; no dialog, no external editor.
- Autosave debounced on edit, no save command,
  saved/saving mark in the panel header; the note file
  is created on first character typed.
- Toggle `m`; collapsed state mirrors the navbar
  (Paulo's amendment): vertical line at the right edge
  with a `<` tab, always visible, click or `m` to
  expand. `Esc` while typing returns focus to the body,
  panel stays open. Collapsed state and width
  remembered across sessions.
- Layout: panel takes the right margin first; too
  narrow and the text column shrinks/reflows rather
  than the panel overlaying text; default width 42,
  drag border to resize; below a minimum terminal
  width the panel overlays.
- Focus decides scrolling (wheel, PgUp/PgDn); focused
  side shows it in its header; body scroll/selection
  preserved while typing.
- Citation capture: `m` with a body selection opens
  the panel and appends the selection as a blockquote
  under the current heading breadcrumb, cursor after
  it. Bridge to B29, not B29 itself.
- Generic right sidebar container: B29's
  annotation/AI panel later becomes another tab; only
  NOTES exists in v2.10.0, no visible tab chrome yet.
- Shell mode: notes disabled in the shared anonymous
  account. Anonymous mode is optional and off by
  default (Paulo's amendment): `shell_anonymous`
  config, default false, set true only in the shared
  account's config (with sshd none-auth) to declare it
  anonymous/shared; a shell account without it is
  personalized (own unix user/home, own notes dir,
  notes enabled) — the future ssh accounts model.
  Current deployment sets it true so behaviour is
  unchanged.
- Pinned sidenotes (B8) already occupy the right
  margin the panel takes: while the panel is open,
  pinned sidenotes fall back to tooltip/endnotes and
  return when it collapses (recommendation presented
  Dec 18, 2026, not separately ruled on; implemented
  as presented, reversible).
- Open: note opened as a document in its own right
  beyond the `M` index (panel-only vs full document);
  BACK/FORWARD queue item riding v2.10.0 vs v2.9.11.

### B39 — ASCII-art math rendering

Status: registered Dec 18, 2026 with design; grill before
building. Paulo: render everything in ASCII art. Diagon
does not take LaTeX; its Math syntax is its own
(`sum(1/n^2, n=1, infinity)`, matrices `[1,2;3,4]`), so
the feature is a LaTeX-to-Diagon translator with Diagon
as layout engine (external binary like figurehead, or
diagonjs WASM 1.15 MB embedded via wazero — open).
Spike Dec 18, 2026 on md2docx/math sample: translated
display math renders clean (Basel sum, Gaussian integral,
3x3 matrix); matrices work but bracket type lost (all
parentheses); `cases` degrades to column vector,
conditions dropped; `align`/`aligned` need line-wise
rendering aligned at `=`; `\prod`, `\oint`, `\hat`,
`\vec` unsupported; `\lim` works. Inline math,
`\text{}`, `\textcolor{}`, `\newcommand` are zogg-side:
Unicode conversion inline, strip/expand the rest;
source/Unicode fallback for the unsupported tail.

### B40 — Notes editor keybindings

Status: **implemented in v2.11.0** (Dec 18, 2026),
with the collapsed-panel and note-storage-directory
queue items riding the same release. Registered,
grilled and design approved by Paulo Dec 18, 2026
(all recommendations, with the status-line amendment
below); explicit notice to build Dec 18, 2026. Paulo:
the B38 notes editor needs real text-editor
capabilities, configurable between Vim bindings and
MS Edit bindings. Current
editor is the bubbles textarea: basic cursor motion,
word motion, delete-word, line start/end, paste; no
selection, no undo/redo, no find. Proposed scope
(Ada, Dec 18, 2026): a shared selection + undo/redo
core under both binding sets; `notes_editor_keys:
msedit|vim` config. MS Edit set: Shift-selection,
Ctrl+A/X/C/V, Ctrl+Z/Y undo/redo, Ctrl+F/H find and
replace in the note, Ctrl+G go to line, Esc to body
focus. Vim set, subset: normal/insert/visual modes,
hjkl/w/b/e/0/$/gg/G motions, d/c/y operators with
motions, x/dd/yy/p, u/Ctrl+R, i/a/A/o/O, Esc to
normal then Esc to body focus, / search in the note.
Full Vim (registers, counts beyond simple, text
objects, macros, ex commands) out of scope. Estimate:
one minor release, comparable to the B38 panel work;
the selection layer over the textarea (wrap mapping)
is the hard part, not the key tables.

Design (grill Dec 18, 2026, all approved):

- `notes_editor_keys: msedit|vim`, default `msedit`.
- Vim subset as above; visual mode reuses the shared
  selection; unnamed yank only, no macros, no ex
  commands.
- Esc layering: Vim insert -> normal -> body focus;
  MS Edit Esc straight to body focus.
- The panel header becomes a status line at the
  BOTTOM of the editor box (Paulo's amendment, for
  consistency with the status bar / Vim statusline):
  NOTES title, note filename, saved/saving mark,
  source-changed flag, and Vim mode
  (NORMAL/INSERT/VISUAL) all live there, not at the
  top of the panel.
- Ctrl+C/X act on the selection only; no copy-line.
- Undo coalesces typing into word-sized steps;
  history per note session, not persisted.
- Find/replace in the note only; document search
  stays `/` with body focus.

### B41 — Docnotes and passage references

Status: implemented in v2.13.0 (designed Dec 19, 2026,
Paulo's proposal, Ada's seven amendments accepted by
Paulo the same day; direct build approved by Paulo
Dec 19, 2026). Supersedes
the B29 passage-position scheme and the public/
universal Hypothesis reference designs discussed
Dec 18, 2026.

- A DOCNOTE is the one note associated with a document
  (file or webpage): the existing B38 sidepanel note,
  in both notes backends (filesystem store; Joplin
  `Zogg/Notes`). It is keyed by document identity —
  final URL exactly, absolute path, Joplin note ID —
  never by content hash: a changed document keeps its
  docnote, identical content at two identities keeps
  two. A docnote gets no docnote of its own; the
  anonymous shell has none. Opening the panel creates
  nothing; docnote and snapshot materialise on first
  write.
- Snapshots pin versions. Each docnote holds a
  content-addressed set of source snapshots (Markdown
  as displayed; Joplin resources under the Joplin
  backend), deduplicated by hash, old snapshots
  retained while referenced. The hash is the full
  SHA-256 hex of the stored snapshot Markdown, with
  converter version recorded in metadata, so a
  converter change creates a new version on recapture
  without breaking old references. If the document is
  deleted or moved, the snapshot remains: an orphaned
  docnote never loses its context.
- Filesystem storage naming (Paulo, Dec 19, 2026): the
  default store is `~/.local/share/zogg/docnotes/`
  (same mirrored layout inside), and snapshot files
  are named `SNAPSHOT-<16 uppercase hex>`, no
  extension, created read-only (0444), e.g.
  `~/.local/share/zogg/docnotes/web/https/www.gutenberg.org/cache/epub/1497/pg1497-images.html/SNAPSHOT-6CD5453C81D9A7A2`.
  No migration and no special behaviour: the old
  `notes/` store and lowercase `snapshot-*.md` form are
  simply no longer looked at, and the existing notes
  on lifthrasir are deleted when B41 lands. Joplin
  backend, config key names, and panel label unchanged;
  help, sample config, README, and backlog text updated
  to the new path and naming in the same release.
- A passage reference is stored on its own line in
  the docnote, in text-fragment form pinned to a
  snapshot:

      <snapshot-hash>#:~:text=[prefix-,]textStart[,textEnd][,-suffix]

  It replaces the B38 citation blockquote.
- Insertion: with a body selection left pending and
  the note panel focused (by `m` or click, identically),
  the reference line is inserted as its own paragraph
  at the cursor, cursor after it, at the moment
  writing first starts — first inserted character or
  paste in msedit; in Vim, first inserted text, not
  insert-mode entry; motions and operators never
  trigger. At insertion, a snapshot of the current
  document version is ensured (created if its hash is
  new) and the reference pins that hash. The panel
  status shows the pending reference by its opening
  words; clearing the selection before writing cancels
  it; navigating away clears it; the inserted line is
  its own undo step; duplicates are allowed.
- Matching: exact and case-sensitive after
  normalisation, over a plain-text extraction of the
  snapshot (markup stripped, link text kept, whitespace
  collapsed outside code, NFC), with a span map into
  the rendering for highlighting; selection text is
  mapped through the same span map so rendered-only
  characters (list markers, table borders, sidenote
  marks) never enter the fragment. Fragment generation
  percent-encodes delimiters, caps `textStart`/
  `textEnd` at whole words, and adds prefix/suffix only
  until the match is unique in the snapshot.
- Rendering and resolution: the stored line renders
  compactly as `¶` plus the opening words of
  `textStart`, with the heading breadcrumb derived
  from the match position. Resolution is against the
  snapshot found by hash only — live-file existence is
  irrelevant, so orphan references still link. A
  rebuildable hash-to-snapshot index across both
  backends lets a reference copied into another note
  resolve; resolution results cache per hash plus
  fragment. An unresolvable reference renders dimmed
  and marked broken, with the reason, never as plain
  text. References are walkable; Enter or click
  follows: the live document opens only if its current
  hash equals the pinned hash, otherwise the snapshot
  view, marked as snapshot, with the changed-source
  flag and a route to the live document. Following a
  reference to the already-open document scrolls and
  highlights without reloading; the highlight persists
  until navigation; back returns to the docnote cursor
  and panel state.
- Scope decision: the public, universal reference is
  abandoned for local exactness — hash plus fragment
  resolves only where the snapshot store exists.
  Reversible later: docnote metadata holds the source
  URL, so an export can rewrite `<hash>#:~:text=...`
  to `<url>#:~:text=...` for a browser-openable link,
  and Hypothesis publishing remains possible as
  export. Neither is part of B41.
- Open at implementation: snippet cap length, pending-
  reference status wording, broken-reference reason
  presentation.

### B42 — Focus mode

Status: registered Dec 19, 2026, undesigned; grill before
building. Focus mode (Paulo, Dec 19, 2026). Open: what
it hides or dims (chrome — navbar, breadcrumb, panels —
and/or everything outside the current paragraph, section
or line), toggle key, whether it persists across
documents and sessions, and how it interacts with
selection, search, docnotes and scrolling.

### B43 — AI assistant/discussion

Status: registered Dec 19, 2026, undesigned; grill before
building. AI assistant/discussion (Paulo, Dec 19, 2026).
Related: B29's mechanics draft already has an AI chatbot
panel right of the body, seeded with an annotation and
context, session independently logged and resumable.
Open: whether B43 is that panel generalised — discussion
of the document or a selected passage, independent of
annotations — or a separate surface; provider/model
choice and configuration; what context is sent (document,
selection, docnote) and the warn-once rule; session
logging, resumption and association (document, passage,
docnote); panel placement in the generic right sidebar;
toggle key; shell/anonymous availability.

### B44 — PDF support

Status: registered Dec 20, 2026, undesigned; grill before
building. PDF support (Paulo, Dec 20, 2026). Open: what
opening a PDF means in the pager — extracted text as a
document, page structure and outline/TOC, search, links,
images, scanned/image-only PDFs; conversion route
(native library vs external tool, as with HTML); local
files and web PDFs; identity, history, scroll position,
bookmarks and docnotes for a PDF; EXPLORE listing and
preview; shell confinement and anonymous availability.

### B45 — EPUB support

Status: registered Dec 20, 2026, undesigned; grill before
building. EPUB support (Paulo, Dec 20, 2026). Open: what
opening an EPUB means in the pager — spine/chapter
structure and TOC, internal links and anchors, images,
metadata (title, author); conversion route (native
unpacking/conversion vs external tool); local files and
web EPUBs; identity, history, scroll position, bookmarks
and docnotes for a book and for a chapter within it;
EXPLORE listing and preview; shell confinement and
anonymous availability. Related: B44 PDF support — shared
document-identity and conversion questions, designed
separately.

### B46 — References rework: hypothes.is passage references

Status: implemented in v2.15.0 (Dec 20, 2026). Designed Dec 20, 2026, closed on paper; Paulo
approved closure items 1-9 and amended item 10. A redesign
of B41's passage references, numbered B46 at Paulo's
instruction Dec 20, 2026. Docnotes (B41) stay. Full record with
examples: `~/.local/share/zogg/design/zogg-references-examples.md`.

Paulo's definition: so that it is possible to
unequivocally refer to a specific passage in a document
and return to it without question. References are
universal hyperlinks to passages in the text. The B41
model (identity, locator, stored form, rendered form,
insertion flow, resolution, scope) was rejected whole
Dec 20, 2026: "All of them are not OK."

Design essence: identity is a hypothes.is annotation URL;
meaning is the link's descriptive text. Neither does the
other's job; the cryptic ID is quarantined inside the
link target. "Cryptic stuff is a big no no" in editor
and Markdown source.

- Form: always quote + citation, inserted after the end
  of the line where the note cursor is; line never split.
  Blockquote quote in plain text, citation parenthetical
  hyperlinked. Standard descriptive form: provenance plus
  discriminator — author if known, title, then canonical
  locator where one exists, otherwise passage opening
  words in quotes. Wrap inside link text only.
- Creation is explicit only; automatic reference creation
  in the note is dropped completely (no pending reference,
  no insertion on first typed character, Alt+R dies).
  Ctrl+r writes: create from body selection, insert in
  note, focus to note after the reference (panel opens if
  closed). Ctrl+R collects: insert, focus returns/stays
  in text, closed panel stays closed, status confirms.
  No selection: status message, nothing created. Body
  reload stays `r`/F5. Vim Ctrl+r is redo only with no
  body selection. Implementation check: whether Paulo's
  Windows Terminal over ssh distinguishes Ctrl+R from
  Ctrl+r; fallback collect key chosen then if needed.
- Visibility follows document: public web, public
  reference; local file/Joplin/non-public, private.
  Config can force private always. No per-reference
  prompt.
- Annotation body carries standard citation, full exact
  quote, tag `zogg-reference`. Descriptive text generated
  from author metadata/byline, title, opening words;
  canonical locator never inferred, manual edit after.
- Local identity: file path for files, `joplin://note/<id>`
  for Joplin, always private. PDF/EPUB fingerprints join
  with B44/B45.
- Deduplication: same document + exact quote + context
  reuses the existing annotation. Reserve-spend duplicate
  reconciled at PATCH time.
- Offline reserve: 50 pre-created hypothes.is IDs,
  replenished online below half, private placeholders
  until spent, offline PATCH queue with pending count in
  status. Empty reserve offline: clear status, nothing
  inserted, no provisional form. PATCH retargeting
  verified in hypothesis/h source and live Dec 20, 2026
  (placeholder created, retargeted, read back, deleted).
  Reserve born in public group can be made private when
  spent, not vice versa.
- Resolution: fetch annotation, open document, anchor
  exact quote, then context, then position; highlight
  mid-screen. Changed: best anchor, inexact/orphaned in
  status. Moved/vanished: citation+quote card with
  original URI. No snapshot.
- Editor: ordinary Markdown link, descriptive text
  editable, walkable, Enter follows, no atomic token.
  Deleting link text does not delete the annotation.
- Config: token from `hypothesis_token_file` (Paulo's
  token file on lifthrasir, never in chat or memory);
  no token, Ctrl+r explains itself and does nothing.
  Anonymous shell creation disabled. Selection is
  contiguous rendered text incl. cross-paragraph/code/
  table; images not referenceable.
- Existing B41 references (Paulo's amendment): ignore
  them, leave them as they are. No migration or
  conversion; they keep rendering/following as now. Only
  creation machinery for new references is removed.

### B47 — Anonymous ephemeral shell storage

Status: registered Dec 20, 2026, undesigned; grill before
building. Anonymous/ephemeral storage/memory shell mode
(Paulo, Dec 20, 2026): enable the local storage/memory
features for anonymous shell users — the features
`shell_anonymous` currently disables, such as docnotes
and bookmarks — but everything created is deleted at the
end of the session. Open: which features are enabled
(docnotes, bookmarks, history/scroll memory, annotations,
references, AI chat if B43 lands); where the ephemeral
store lives (per-session directory, tmpfs, memory only);
isolation between simultaneous anonymous sessions sharing
one unix account; cleanup on crash or dropped connection,
not only on clean exit; quotas and abuse limits; what the
user is told about nothing persisting; whether anything
can be exported before the session ends; relation to
`shell_anonymous` (a third state, or its replacement) and
to B48 free trial authenticated shell mode.

### B48 — Free trial authenticated shell mode

Status: registered Dec 20, 2026, undesigned; grill before
building. Free trial authenticated shell mode (Paulo,
Dec 20, 2026): an authenticated shell account on a free
trial, between the anonymous shell (B47) and a full
personalised account. Open: identity and authentication
(ssh key, password, where signup happens); what the trial
limits (duration, storage, features, sessions); what
persists during the trial and after it; conversion to a
full account and what carries over; expiry behaviour
(read-only, grace period, data export, deletion); abuse
and multiple-trial prevention; relation to payment, if
any; relation to B47 ephemeral anonymous storage and to
personalised shell accounts.

### B49 — HTML prerender

Status: done, delivered v2.17.0 (designed Dec 26, 2026;
Paulo approved the design points, with point 2 replaced by
the two-mode shell, tty backlog item 19, and ordered the
build as 2.17 the same day; B43 slips). A headless
prerender mode (name open, `--prerender` proposed) that
renders a Markdown document to static HTML exactly as zogg
shows it in the terminal — full page, not the visible
viewport — with no JavaScript in the output. Purpose: the
unkernel homepage in two modes, terminal-first
(tty.paulolc.pt, static page as fallback for crawlers,
no-JS and boot failure) and static-first (blog/personal
page, static page primary, terminal summoned on demand).

Settled design:

- Source is the full rendered document (`cleanContent` plus
  resting link styling), never the `View()` frame: every
  line, canonical and unclipped, wide code/table lines at
  full extent (horizontal scroll in the page, as panning
  does in the terminal). No terminal chrome (status bar,
  breadcrumb, BACK/FORWARD); a sticky TOC sidebar from the
  TOC entries, anchor links, hidden on narrow screens.
- Cells via ultraviolet `StyledString` (already a Bubble
  Tea dependency): grapheme, width, fg/bg, underline,
  attributes, OSC 8 target. Adjacent same-style cells merge
  into runs; one row element per line; explicit run widths
  in cells so fallback glyphs cannot shift a row. Font is
  the site's embedded Berkeley Mono; 16px, line-height 1.0.
- Colour truth is the tty phosphor terminal, not full
  colour: port `amberscale` (tty-site `src/main.js`) into
  the emitter — ANSI colours to theme normal/bold,
  truecolour/256-colour reduced to luminance on the theme
  ramp, bold brighter not heavier. Luminance quantized
  into classes driven by CSS variables per theme (amber
  default, green/white/pink/purple), so the theme picker
  recolours the static page and amber needs no JavaScript.
  Default fg/bg and palette are explicit inputs; no
  terminal probing, output reproducible and diffable.
- Whole linked set in one build pass: internal Markdown
  links rewrite to prerendered `.html` siblings, heading
  `id`s from the anchor map, real `<a href>`, title/meta/
  Open Graph from frontmatter or H1, link hover and text
  selection in CSS matching zogg hover and theme selection
  colour. No hidden semantic duplicate of the body.
- Geometry: column only, at the width the guest zogg will
  use; CSS centres it and scales the font with `vw` on
  narrow screens instead of reflowing (reflow would break
  tables, code and box-drawing).
- Capability matching with the guest terminal (xterm.js
  5.5.0, FitAddon only): headings unscaled (no OSC 66),
  images as link text (no sixel). Diverge where hiding
  content would defeat the fallback: sidenotes as endnotes,
  folds all unfolded.
- Dedicated homepage stylesheet and zogg config in
  tty-site, consumed by both the guest image and the
  prerender step in the site build, so wrap and contrast
  structure cannot drift. Generated HTML committed or
  produced at deploy: open, diff noise only.
- The summon-to-zogg half depends on zogg in the guest
  (tty backlog item 9, aarch64 build); the prerender and
  static shells can ship before that lands.

### B7 — Form widgets

Status: proposed. A family of features, one subfeature per widget
type (B7.1–B7.5 below), each independently refinable and
implementable.

Markdown documents can contain form-like elements; today glowex
renders them as inert text (a task list's `[ ]` / `[x]` prints
literally). This feature family makes them live widgets in the
pager: rendered distinctly, reachable by the link walk or their own
navigation, and operable by keyboard and mouse. What a widget does
with its value — state, persistence, any notion of submission — is
the central open question for the whole family (see below); the
subfeatures differ only in the control itself.

#### B7.1 — Checkmark boxes (checkboxes)

A box that toggles between checked and unchecked when activated
(click, or Enter/Space while selected). The natural source syntax
is the task-list item (`- [ ]` / `- [x]`) that documents already
contain. Open: does toggling change only the pager's in-memory
state, offer to write the change back to the file, or neither
(read-only rendering of the box as a widget)?

#### B7.2 — Option circles (radio buttons)

A group of mutually exclusive options: activating one selects it
and clears the others in its group. Needs a grouping rule (adjacent
list items? a named group in the syntax?) and a source syntax —
Markdown has no native radio construct, so this likely requires a
glowex convention or an HTML form source.

#### B7.3 — Text input boxes

A single-line (or multi-line?) field the reader can type into,
with a visible cursor and editing keys while it holds focus.
Focus enters and leaves the pager key flow deliberately (typing
must not trigger pager commands). Open: initial content from the
document, maximum length, masked/password variant.

#### B7.4 — Buttons

A labelled, activatable element. The rendering and activation are
easy; the semantics are the feature: a button with no defined
action is decoration. Candidate actions to refine: follow a link
(a button-shaped link), jump to an anchor, toggle a widget group,
or a future submission concept.

#### B7.5 — Dropdowns (selects)

A collapsed field showing the current choice; activation opens a
list of options (overlay, like the proposed TOC in B1), arrow keys
move, Enter chooses, Esc cancels. Single-choice at first;
multi-choice is a separate question.

#### Family-wide questions to refine

- Source syntax: native Markdown where it exists (task lists),
  HTML forms (`<input>`, `<select>`, `<button>` — currently HTML is
  stripped to text), or a glowex-specific convention, or a mix.
- State: purely presentational, in-memory for the session,
  persisted per document, or written back into the file.
- Submission: is there one? A form with inputs and a button implies
  an action on submit; Markdown has no target concept, so this
  needs inventing (write values to a file? hand to an external
  command? nothing — widgets as a reading/note-taking aid only).
- Navigation: widgets join the existing link walk as stops, or get
  a separate Tab-style cycle; how the status bar describes a widget
  stop; mouse hit-testing reuses the link fragment machinery.

### B24 — Native HTML conversion (readability + html-to-markdown)

Status: done, v2.7.0 (designed Dec 16, 2026, grill).

Built-in HTML→Markdown conversion in Go, replacing the
external converter (currently Node + mdream via
`~/bin/html2md`): Mozilla Readability extraction
(`codeberg.org/readeck/go-readability/v2`) feeding
`github.com/JohannesKaufmann/html-to-markdown/v2`. Parity
assessment Dec 16, 2026: better article extraction than
mdream's isolateMain, equal conversion, loses Tailwind
class interpretation, no Node dependency; binary growth
~1–2 MB. Design: external `html_converter` command, when
configured, still wins; native is default when unset; empty
string disables HTML loading as today. Readability on by
default, fallback to full-page conversion when extraction
fails or yields too little. Frontmatter assembled from
readability metadata (title, byline). Per-site declarative
rules deferred to a follow-up item. Shell mode: native
conversion available when `shell_web` on.

### B25 — Compile-time chroma lexer subset

Status: done, v2.7.0 (designed Dec 16, 2026, grill).

Build tag `zogg_minimal_lexers` selecting a curated chroma
lexer subset imported instead of the full embedded
registry, for small/embedded systems; default build keeps
all lexers. Subset: yaml, json, toml, ini, xml, go, python,
bash, markdown, diff, sql, rust, c, cpp, java, javascript,
typescript, html, css, dockerfile, makefile. Unknown
languages fall back to plain text. Binary is 28 MB at
v2.6.2, chroma the largest part; strip flags
(`-ldflags="-s -w" -trimpath`) in documented build commands
for both variants; both binary sizes reported in release
notes.

### B8 — Sidenotes

Status: implemented in v2.8.0 (Dec 17, 2026). Syntax: footnotes `[^label]` + definitions,
`[&label]`/`[&>right]`/`[&<left]` aliases for side.
Hidden behind the marker by default: walk/mouseover
shows a tooltip overlaying text near the marker;
tooltip has a pin — pinned notes attach to the right
margin for the session, stacking without overlap,
unpin returns to tooltip. Config
`sidenotes: tooltip | pinned | endnotes`, default
tooltip. Marker walkable; notes hide with collapsed
sections.

Notes rendered in the margin beside the page column instead of
inline or collected at the end — the Tufte pattern: the marker
sits in the text, the note sits next to the passage it annotates.
Working description: on a terminal wide enough to have margins
beside the centred column, a note's text renders in the margin
area, vertically aligned with (or as close as possible to) the
line carrying its marker; the marker itself is a small number or
symbol in the prose. On a terminal too narrow for a usable margin,
the fallback is endnotes — the notes collected at the end of the
document, with markers that jump to them like anchor links.

The natural source is the footnote syntax documents already use
(`[^1]` in text, `[^1]: text` as the definition), which glowex
currently does not process at all: references print literally and
definitions print as plain paragraphs. B8 therefore also fixes
footnotes, by giving them somewhere real to go. Sidenotes as such
have no Markdown syntax of their own — the established convention
(Tufte CSS, the pandoc-sidenote filter) is to author footnotes and
let the renderer place them in the margin. Footnote syntax is the
one de facto standard (PHP Markdown Extra origin; Pandoc, GitHub,
Joplin and Obsidian all use it); Pandoc's inline form
`^[note text]` does not travel.

Syntax proposal (Paulo, Dec 11, 2026): `[&sidenote]`,
`[&>rightnote]`, `[&<leftnote]` — a bracket-sigil extension in
the same family as Pandoc citations `[@key]` and footnotes
`[^label]`, with explicit side control no existing syntax has.
It would make sidenotes a distinct authoring intent from
footnotes. The cost is portability: it means something only in
glowex, and renders as literal bracketed text in Joplin or on
GitHub — acceptable if the documents are files read in glowex,
not if they are Joplin notes. Two readings to choose between:
the label form (`[&foo]` in text, `[&foo]: note text` defined
elsewhere; prose stays clean, multi-paragraph notes inherit the
footnote indentation convention) and the inline form
(`[&>the note itself]` at the point of reference, like Pandoc's
inline footnotes; no definition block, but long notes break the
source paragraph and the content cannot contain an unescaped
`]`). Ada's recommendation: label form. Open rulings: direction
in the definition (`[&>foo]: ...`, marker always plain `[&foo]`
— direction as a property of the note, so two references cannot
disagree) or in the marker; default side for plain `[&foo]`
(recommended: right, since B1's panel owns the left margin, and
left notes need a fallback rule for when the panel is open —
flip to right, or drop to endnote); and whether `[&]` coexists
with `[^]` (the Tufte reading: `[^]` a numbered footnote,
`[&]` an unnumbered margin note) or replaces footnote syntax
entirely.

Current-code facts (checked Dec 11, 2026): glamour does not
enable goldmark's footnote extension (only GFM and definition
lists), so `[^1]` is not parsed as a footnote at all; the fork
registers renderers for footnote node kinds but nothing produces
those nodes. Definition lines `[^1]: ...` and `[&foo]: ...` are
exposed to reference-definition parsing — goldmark's, and B5's
scanner, whose regex matches labels `^1` and `&foo` — so B8 must
claim `^`- and `&`-prefixed labels before either sees them, or
note definitions will be eaten as link definitions. Markers
`[^1]` / `[&foo]` likewise parse in goldmark as shortcut
reference links until claimed.

To refine: the syntax rulings above; margin side (right, left,
or split by note parity?); minimum terminal width for sidenotes
and the exact fallback behaviour below it; how much of the
margin a note may take and how long notes wrap or truncate;
collision handling when several markers land close together;
whether markers join the link walk and what following one does
(highlight the note? jump in fallback mode only?); interaction
with `max-indent`, which already competes for the same margin
space, and with B1's panel on the left.

### Also noted (from the mdh plan; one line each, undescribed)

- Link-catalog diagnostics and a `check` command (mdh MDH001–007).
- Project-root confinement for navigation (`--root`, traversal and
  symlink escape rejected).
- Broken-link styling for explicit links whose target is missing.
- ASCII fallback rendering mode (`--ascii`).
- `mdh.style` stylesheet discovery (key=value; width, alignment,
  semantic colours) as an alternative to glamour styles.
- `mdhed`, a link-aware editor with link discovery and preview.

## Already implemented

### B1 — Table of contents: the side panel (B13 merged into this item)

Status: done (v1.9.0, Dec 9, 2026; navbar refinements in
v1.9.1 and v1.9.2, same day). B13 merged into B1 by
Paulo, Dec 9, 2026; the panel's behaviour and all its
refinement questions were settled the same day, Paulo
accepting Ada's recommendations.

Navbar adjustments (Paulo, Dec 12, 2026; done in v2.1.0):
a **"Table of Contents" title** in the panel; **mouse-over
an entry bolds it**; the entry under the **walk is inverse
video**; the **current section, when not under the walk, is
underlined**. This replaces the v1.9.1–v1.9.2 marks (current
section white bold underline; hover double underline). Mark
precedence: inverse wins outright; hover over the current
section is bold plus underline. The title sits in the box's
top padding row, entries scrolling beneath, absent in the
collapsed strip; clicking it is a no-op.

Also done in v2.1.0 (Paulo, Dec 12, 2026): the **status-bar
logo** (bottom-left ` Zogg `) is **reverse video with
respect to the status bar's colours**, no longer yellow on
pink. Amended v2.4.3 (Paulo, Dec 13, 2026): the logo is
**black text on the brightest white background**, bold, in
the status bar and the stash header alike; v2.4.4 makes it
explicit RGB `#000000` on `#ffffff`, since palette colour 0
resolved amber through Paulo's terminal theme.

v2.1.0 adjustments (Paulo, Dec 12, 2026, from his screenshot
of the delivered breadcrumb and navbar; done in v2.1.1):

- **Breadcrumb left-aligned to the text body**: the chain
  starts where the text column starts, not at the screen's
  left edge.
- **Empty line under the breadcrumb**: when the bar is
  visible, a blank row sits between it and the text; the
  navbar is not affected (its height/geometry unchanged).
- **"Table of Contents" title centred, white bold.**
- **Hover is white bold**, not bold alone — bold on the dim
  entry colour was barely perceptible.
- **Current-section underline spans the entry text only**,
  not the entire row (indent and padding excluded).

A table-of-contents side panel on the left of the pager: the
document's headings as a hierarchy, indented by level, every
entry a clickable link. It is the panel that is collapsible,
not the tree — entries are never folded; the hierarchy is shown
by indentation alone (this corrects B13's original
auto-collapsing-tree framing). The entry for the section
currently visible is highlighted: the deepest heading governing
the top visible line, the same heading B12's breadcrumb bar
ends at, so the panel always shows both the document's
structure and the reader's place in it.

Settled (Paulo, Dec 9, 2026): the panel lives in the left
margin when there is room. If the unused space on the left is
sufficient — 50 columns by default, configurable — the panel
stays open by default, occupying that space, and the text does
not move. If there is not sufficient space, the panel is
collapsed into a highlighted clickable single column on the
left edge; expanding it then opens it over the text. The link
walk runs to and from the panel normally with the cursor keys,
the panel's entries included; if the walk leaves the panel
while it is over the text, the panel collapses automatically.
Selecting an entry jumps to its heading (the anchor-jump
machinery, so jumps are history stops under B6). Under B9 the
horizontal offset shifts only the text area; the panel, like
the status bar, stays fixed.

Further settled (Paulo, Dec 9, 2026): the panel's width is the
margin itself; the config value `toc_min_margin` (default 50)
is the default-open threshold — the panel is open by default
when the left margin is at least that wide. `t` toggles the
panel in any state; a manual toggle overrides the space rule
for that document until it is closed, is not stored in history
or the session, and a resize does not override it. The
collapsed strip is a continuous highlighted column with a `›`
marker per row; it sits inside the margin when a margin
exists, otherwise it takes one column from the text; clicking
it expands the panel; a document without headings gets no
panel and no strip. In overlay mode the panel also collapses
when an entry is followed, on Esc (dismiss-first, before
history Previous), on a click on the text, and on `t`;
scrolling does not collapse it. The walk model: while the
panel is open its entries are walk stops at their screen
positions — Down/Up move entry to entry when the selection is
in the panel; Left from a text link enters the panel at the
entry nearest that row; Right from an entry returns to the
nearest text link on that row without following; Enter or a
click follows. The collapsed strip is a click target only and
does not join the walk. The panel has its own scroll offset,
independent of the text's, and its height is the viewport's:
it scrolls to keep the highlighted current entry visible as
the text scrolls, to keep the walk selection visible while
moving through entries, and by the mouse wheel when the
pointer is over the panel — the wheel there never scrolls the
text. A manual panel scroll holds until the current section
changes or the walk enters the panel, at which point the panel
re-anchors to the highlight or the selection. The panel's
offset is not persisted; it derives from those rules. Entries follow by heading line, not
by slug, so duplicate headings each land on their own
instance. Long titles truncate plainly at the panel's edge;
there are no heading numbers. There is no `glowex toc` CLI
form.

Refinements delivered in v1.9.1 (Paulo, Dec 9, 2026;
discussed and settled the same day, implemented the same
day):

1. With no link selected, Left enters the navbar. The Left
   chain becomes: same-line link move → enter the navbar →
   pan; Left therefore pans only in documents with no headings
   (Right keeps its fall-through to pan, so keyboard panning
   survives). Left on the collapsed strip expands it (overlay)
   and enters it — the strip is no longer click-only.
2. Entering the navbar places the walk selection on the
   current visible section's entry. The current-section
   highlight and the walk selection remain distinct marks; the
   highlight is white, bold and underlined (Paulo's styling,
   replacing v1.9.0's bold-only), the selection reverse video;
   where they coincide the selection style shows.
3. Jumps land title-first: the heading's own line becomes the
   first visible line. Fixed in the shared jump machinery, so
   navbar follows and in-text anchor follows (B6) alike land
   on the title; B6's already-at-the-top no-op check uses the
   same line.
4. The navbar is boxed: a light single-line border on all
   four sides, full viewport height and the panel's width,
   drawn inside the panel's width in margin mode (content
   width becomes panel width − 4). Entry text is padded 1 cell
   from the edges on every side, inside the border.
5. The collapsed navbar is a 3-wide box (borders included)
   with a single ASCII `>` on the vertically middle row; it
   always takes its 3 columns, from the margin when there is
   one and the rest from the text. The `>` is styled as a
   link; clicking the strip still expands the panel.
6. Exiting the navbar restores the text selection that was
   current when it was entered, exactly (or no selection, if
   none was). Restoring exits: Right, and Esc-dismiss in
   overlay mode. Following an entry and clicking the text do
   not restore — the first is a navigation, the second does
   its own work.

Fixes delivered in v1.9.2 (issues reported by Paulo against
v1.9.1, Dec 9, 2026; diagnosed and implemented the same day):

1. Navigating to another page empties the navbar instead of
   filling it with the loaded page's TOC. Diagnosed: same
   root cause as item 3 — the loaded page's H2–H6 headings
   are dropped at build time under Paulo's stylesheet, so a
   page whose headings are all H2+ (a wiki subpage) yields an
   empty TOC and no panel at all; the navigation and paint
   paths are innocent.
2. The navbar box sits immediately against the text; there
   should be at least one column of separation between the
   box and the left edge of the main text panel. As
   delivered: the gap is taken from the panel's footprint —
   in margin mode the box is the margin minus one and the
   walk's occlusion is unchanged; the strip's footprint is
   3 + 1 (occlusion 4); in overlay mode the box keeps its
   width and the text showing past it is the separation.
3. Some deeper subsections are missing from the navbar
   (evidence: Paulo's screenshot of his Knowledge Base Index
   — the panel lists Parts A–C but not the
   TELCO-AUTONOMOUS-NETWORKS subsection visible in the text
   under Part B). Diagnosed root cause (shared with item 1):
   Paulo's stylesheet sets `"upper": true` on the base
   `heading` style, which uppercases every heading level in
   the render, but the source analysis models that transform
   only for H1 (`headingInfo.renderText`, ui/implicit.go) — so
   findHeading never locates a mixed-case H2–H6 in the
   rendered text, and the heading loop in buildLinkBuild
   skips both the TOC entry and the anchor assignment. Side
   effects: every H2–H6 `#anchor` is dead under this
   stylesheet ("No such anchor"), and a dropped heading whose
   authored text occurs in prose survives via the first-match
   fallback pointing at the prose line (the screenshot's
   "work-assignment" entry — its jump lands on the prose
   occurrence, not the heading). Smallest fix surface: thread
   the effective per-level Upper flags from glamourRender
   into analyzeSource and uppercase renderText for any level
   whose effective style uppercases. Separately, headings
   inside blockquotes and list items are excluded from the
   TOC by design (isSection requires a Document parent) —
   changing that is a decision for Paulo, not part of this
   fix.
4. The navbar should expand automatically when the terminal
   resizes and there is now space to accommodate it — the
   space rule was evaluated only when a document loaded, and
   a transient override (a strip click, a walk entry, an
   overlay dismissal) stuck like a manual toggle. As
   delivered: on resize the panel follows the space rule in
   both directions for a document whose panel was never
   manually toggled, and a panel open as an overlay docks
   into the margin when space appears (a panel selection in
   progress survives docking; a space-rule collapse under
   the walk returns it to the text with its entry selection
   restored). The manual toggle that wins over resize until
   the document closes is the `t` key alone (`tocManual`);
   strip clicks, walk entries and dismissals are transient
   and are re-evaluated at the next resize.
5. The expanded navbar carries a `<` collapse handle — the
   counterpart of the strip's `>`, but with no box of its own.
   Interpretation (Ada's): the `<` sits on the panel's right
   border at the vertically middle row, styled as a link, in
   both margin and overlay mode; clicking it collapses the
   panel.
6. Clicking an empty area of the navbar — anywhere in the
   panel that is not a section entry — collapses it.
   Interpretation (Ada's): an entry's whole row inside the
   border counts as the entry (the established hit-testing);
   the border, the padding and blank rows below the last
   entry are empty area. Applies in both modes (to the strip
   in margin mode). As a non-navigating dismissal it restores
   the entry selection, like Esc-dismiss under the v1.9.1
   rules.
7. Hovering a navbar entry with the mouse should mark it the
   way a hyperlink is marked — Paulo suggests a double
   underline. Interpretation (Ada's): the hovered entry gains
   a double underline on top of its normal styling; hover is
   a mouse-only visual and does not move the walk selection.
   Feasibility note: hover needs the terminal to report
   no-button mouse motion (all-motion reporting); where the
   terminal does not, hover simply never appears and clicks
   are unaffected. Scope is the navbar's entries; text
   hyperlinks do not gain a hover state under this item.

Refinements delivered in v1.9.3 (Paulo, Dec 9, 2026;
implemented the same day):

1. On Left, panning has priority over entering the navbar.
   The Left chain becomes: same-line link move → pan left →
   enter/open the navbar, the navbar reached only when the
   pan is already at its left limit (hoff = 0). This
   supersedes the v1.9.1 order (navbar before pan): with the
   text panned right, Left kept entering the navbar and the
   pan could never be undone by keyboard — Right pans only
   rightward, so the reader was stuck at the offset. The rule
   holds with and without a selection; Right's chain is
   unchanged.
2. The collapse/expand chars are not underlined: the strip's
   `>` and the panel's `<` keep their white bold styling but
   lose the underline the link style gave them (this amends
   the v1.9.1/v1.9.2 styling of both chars).
3. The `<` collapse handle moves off the box: it sits one
   char inside the panel — in the right padding column, at
   the vertically middle row — so the right border is an
   unbroken `│` again. Its cell remains the collapse click
   target (a dismissal with selection restore, as before),
   including when the middle row is an entry row.

### B3 — http/s links: load web pages in the pager, HTML converted to Markdown

Status: done (v1.8.0, Dec 9, 2026).

Following an http(s) link loads and renders the target in the
pager, instead of handing the URL to the OS opener — reversing
the F1 rule for http(s) (mailto is unchanged, and the CLI print
path gained no URL input). Nothing but the document itself is
fetched — no images or other subresources.

Settled in refinement (Paulo, Dec 9, 2026; grill-with-docs —
all recommendations accepted except Q3, which is Paulo's own
ruling):

- **Converter contract (Q1):** glowex fetches the page itself,
  then runs the command named by `html_converter` with the
  page's final URL as its argument and the HTML on stdin;
  converted Markdown comes back on stdout. A 15-second converter
  timeout; a missing, failing or timing-out converter produces
  a status-bar message and no navigation. There is no raw-HTML
  fallback.
- **Relative links (Q2):** resolved by glowex at follow time
  against the remote document's base URL (its final URL after
  redirects). The converted source is never rewritten.
- **Caching (Q3, Paulo's ruling):** the cache holds the
  converted Markdown (HTML targets) or the fetched Markdown
  (Markdown targets), keyed by the final URL. Default is on
  disk in a wget-style `<site>/<path>` layout under the web
  cache directory (`web_cache_dir`, set by main to
  `glow/web-cache` under the user's cache directory); `web_cache:
  memory` selects memory-only. Loads are cache-first; reload
  (`r`) bypasses the cache and refreshes the entry. Leaf
  naming, as implemented: a directory URL takes an `index` leaf;
  a query string becomes a sanitised `@` suffix on the leaf
  (truncated, with a short hash of the full query); the leaf
  carries `.md` unless it already ends in one; every segment is
  sanitised, so no URL can make a cache path escape the root.
- **Redirects (Q4):** followed (the HTTP client's default
  limit); the document's identity and base URL are the final
  URL.
- **Authentication (Q5):** out of scope — a plain GET, no
  cookies, no auth headers. A login-walled page fails or yields
  its login page; failures surface as status messages.
- **Identity (Q7):** the final URL is the document's path in
  history stops and the session state, and its note in the
  status bar. Session resume loads a remote stop cache-first,
  else fetches; the stop drops only when neither yields the
  document — at resume the pager falls to the next candidate
  stop, and a failed history restore drops the stop and stays
  put.
- **Fetch limits (Q8):** 15-second fetch timeout, 5 MiB
  response cap, a `glowex/<version>` User-Agent. Over the cap
  or out of time: status message, no navigation. An HTTP error
  status is a failed fetch (settled at implementation).
- **Classification (Q9):** content type first (`text/html` →
  convert; `text/markdown`/`text/plain` → render directly);
  an absent or generic type falls back to the path extension
  (`.md`/`.markdown` direct, anything else HTML). No further
  sniffing.
- **Local links from remote documents (Q10):** inert. A
  destination that is not http(s), not a same-document anchor,
  and not resolvable against the remote base opens nothing —
  `file:` URLs report that they cannot be opened from a remote
  document, and no destination in a remote document can reach
  the local filesystem (a root-relative path resolves against
  the remote host, never the disk).
- **Reload (Q11):** `r` on a remote document re-fetches and
  re-converts it, bypassing and refreshing the cache.
- **Off switch (Q12):** an empty `html_converter` disables
  HTML loading only (those links return to the OS opener);
  Markdown targets still load.

Also settled at implementation: implicit links do not apply to
remote documents (they are filesystem-rooted), while
reference-definition links do; the file watcher never arms for
a remote document; a remote document cannot be opened in the
editor.

Extension (Paulo, Dec 9, 2026; v1.9.0): an http(s) URL as the
sole command-line argument opens the pager on that URL, loaded
exactly as a clicked link is under this item, becoming the
first history stop under its final URL. A URL argument is
explicit, so session resume (B11) does not apply to it, as with
a file argument. The settlement against URL input for the
CLI print path stands for print: an invocation that would
print (a pager requested, or either stream not a terminal)
fetches nothing and fails with an error and a non-zero exit.

Amendment ruled by Paulo, Dec 11, 2026 — implemented in
v1.10.0 the same day: the external renderer, for HTML here
and for Mermaid under B14,
can be specified with a full command line or a script. This
supersedes Ada's Dec 9 template-contract proposal (placeholders
`{url}` / `{html}` / `{stdin}`): the contract stays one fixed
shape — final URL appended as the last argument, fetched HTML
on stdin, Markdown on stdout — but the `html_converter` value
may carry its own arguments, so `mdream --origin` works with no
wrapper script (an absolute program path in the command line
covers tools not on PATH). Self-fetching tools (`web2md`,
`url-to-md`) keep working as before: they ignore stdin and
fetch the URL argument themselves, at the cost of glowex's
fetch being duplicated. A script path remains valid as the
escape hatch for anything a command line cannot express. As
built: the value is split shell-like (single/double quotes
and backslash escapes honoured; no shell execution, no pipes,
redirection or expansion), shared with B14 in
`ui/cmdline.go`.

Added to the same round (Paulo, Dec 11, 2026) and built with
it: a configurable timeout for the external renderers — this
converter and B14's Mermaid renderer, both fixed at 15
seconds before, which exposed `url-to-md`'s browser startup
— and a spinner in the status bar while loading. As built:
one timeout setting per renderer (`html_converter_timeout` /
`mermaid_renderer_timeout`, integer seconds, default 15,
zero or invalid falls back to 15); the 15-second web fetch
timeout stays fixed. The spinner is one loading state
covering web fetch and conversion, reload, the startup URL
load, a session-restore fetch, and a document render in
flight (Mermaid substitution included): ASCII frames
`| / - \` at ~100 ms at the status bar's left end, with a
label naming what is loading (the URL for remote loads),
appearing only after ~200 ms so fast loads never flash it,
winning the status bar while it shows. Esc during a load
cancels it — fetch and converter contexts cancelled —
landing back on the previous document, or the file listing
for a startup URL load, adding no history stop.

### B4 — Indented sections

Status: done (v1.2.0) — implemented at the renderer layer through the
checked-in glamour fork. See design V3 and ADR 0002; the per-line
indent model and the segmented-rendering boundary are in the design's
assumptions register.

Working interpretation, now settled: the rendered page shows the
document's hierarchy through indentation. The body of a section is
indented relative to its parent section, in proportion to heading depth,
so an H3's content sits visibly inside its H2, which sits inside its H1.
The indentation accumulates inside the centred column and so consumes
text width at depth; code blocks keep the existing rule (left edge shared
with their section's prose, running to the terminal's right edge).
Headings are indented at their own level; the step is 2 spaces per level,
capped at 8; content before the first heading is level 0.

The alternative interpretation — indentation only in the table of
contents (B1) — was not taken.

### B5 — "Out-of-place" links

Status: done (v1.6.0, Dec 8, 2026).

Links whose definition sits apart from their use. A definition
binds a label to a destination, and occurrences of that label
become navigable links, with no link syntax at the point of use.

Settled in refinement (Paulo, Dec 8, 2026):

- **Syntax: Standard Markdown reference definitions** —
  `[label]: destination`. The mdh catalog forms are dropped.
  The definition lines themselves are dropped from the rendered
  document, as standard Markdown renderers drop them; the label
  is the matchable text, matched the same way regular (implicit)
  hyperlinks match their text.
- **Scope: the section block where the definition sits.** A
  definition binds occurrences within its own section (the
  heading block containing it), not document-wide — a deliberate
  departure from standard Markdown, where reference definitions
  are global to the document.
- **Block scope:** a definition block placed *immediately after*
  a figure or a code block is scoped to that figure or block:
  its labels bind occurrences inside the block's content. (This
  is the mechanism that makes links inside code blocks and
  figures definable at all.)
- **Mermaid diagrams: no links** (Paulo, Dec 8, 2026,
  superseding the clickable-diagram provision): occurrences
  inside substituted diagram art never bind, and a definition
  block after a mermaid block falls back to section scope.

Working description: matched occurrences follow the same rules
as implicit links (word-bounded, longest match wins, every
occurrence linked); explicit inline links at the point of use
win over out-of-place definitions, and out-of-place definitions
win over implicit filesystem links.

Settled at implementation (v1.6.0): label matching is exact and
case-sensitive, like implicit links (the standard
case-insensitive label identity applies only to bracketed
reference uses, which keep their standard document-global
semantics — the section scope governs the bare-label matching);
duplicate labels within one scope — the first definition wins;
a missing destination is not styled as broken (following it
gives the usual missing-target message); a figure's scope is
its alt text, which the renderer renders as the image's own
hyperlink, so definitions after a figure bind nothing as bare
text in this version (linking inside alt text would need a
glamour fork change).

### B6 — History (previous/next) covers intra-page anchor jumps

Status: done (v1.4.0, Dec 8, 2026).

Extend link navigation history so that anchor navigation is a
first-class part of the previous/next (shift+← / shift+→) sequence,
uniformly. Today the coverage is partial: following a pure
in-document anchor link (`#heading`) does push a history stop and
back/forward restores the scroll position (there is a test for the
push), but the anchor case is not treated uniformly:

- A cross-file anchor follow (`other.md#section`) is folded into
  the target file's single history entry — the entry is created at
  offset 0 and the anchor applied afterwards — instead of being a
  distinct stop with its own position.
- Anchor stops store no selection (`sel` is -1), so arriving at an
  anchor stop via previous/next selects nothing, even when a link
  sits at the destination.
- The design's history cap of 100 entries is not enforced anywhere;
  anchor stops multiply entries, so the cap starts to matter.

Settled in discussion (Paulo, Dec 8, 2026):

- An anchor stop, arrived at via previous/next, selects the first
  link at or after the destination heading (page-local, the rule
  the walk uses when it enters a page).
- An anchor jump always scrolls the page so the anchor heading is
  at the top. A jump therefore creates a stop whenever it moves
  the view; the only no-op is a jump to the anchor already at the
  top, which creates none.
- The history cap is configurable (a config value; 100 remains
  the default), applied to the combined file+anchor sequence,
  dropping the oldest entries.

Working description of the finished behaviour: every anchor jump —
in-document or cross-file — is its own history stop storing path,
scroll offset, and selection, exactly like a file navigation;
previous/next steps through file and anchor stops in the order they
happened, restoring position (and selection, where one is stored)
at each; the configurable cap applies to the combined sequence.

Settled as well: repeated follows of the same anchor create
repeated stops — browser behaviour. The single exception is the
no-op jump (the anchor is already at the top of the page), which
creates no stop; a navigation that changes nothing is not a stop.

Added at implementation (Paulo, Dec 8, 2026): Esc is history
Previous — it loads the previous stop, and at the oldest stop it
returns to the file listing. The status bar shows "ESC - Previous"
in place of the Shift+←/→ hint (the bindings remain).

### B9 — Horizontal scrolling of the whole text area (`less -S`)

Status: done (v1.7.0, Dec 9, 2026).

Code and preformatted blocks are never wrapped and never clipped
at the column (settled rule); they run to the terminal's right
edge — and are hard-clipped there. A line longer than the
terminal is therefore cut off, and its overflow cannot be read
at all. This item makes the text area horizontally scrollable,
the way `less -S` chops long lines and shifts the whole view: a
single horizontal offset for the document view, applied to
every rendered line. There is no per-block focus — all blocks
qualify by construction: code blocks, preformatted paragraphs
and rendered Mermaid diagrams (B14's over-wide output) alike,
and wrapped prose lines shift with everything else.

Settled (Paulo, Dec 9, 2026): the Left/Right cursor keys pan,
shared with link navigation exactly as the vertical keys are
shared with scrolling — a press first moves the selection to an
adjacent link when one qualifies, and pans on fall-through, the
Down/Up pattern. Shift+wheel pans horizontally. The offset is
per document and always remembered: across vertical scrolling,
across history navigation (it rides the history entry), and
across sessions (it rides the B11 session state). Panning stops
at the widest line's end — the offset never exceeds what the
longest line needs. All links remain fully walkable and
clickable at any offset: the walk, the highlight, mouse
hit-testing and text selection all compute positions with the
offset applied.

Overflow indicator: a line that continues past the right edge
shows an indicator at its right edge. The indicator is
configurable; the default is `" >"`.

Settled in the final round (Paulo, Dec 9, 2026, accepting
Ada's recommendations): the pan step is 8 columns per keypress,
a config value (`pan_step`); a Shift+wheel notch pans the same
step. The Left/Right fall-through is the selected link's own
line only — the nearest link anywhere visible is Down/Up's
business — and with no selection Left/Right pan rather than
select. The offset shifts only the text area: the status bar
stays fixed, and the B12 breadcrumb and B1 side panel, if they
land, stay fixed for the same reason. Each indicator overwrites
the line's edge cells (for code lines there is no margin beyond
the edge to sit in). The shift is uniform — the offset applies
to every rendered line as displayed, the centred margin
included, so prose lines move left with everything else. The
left indicator's default is `"< "`, each side independently
configurable, an empty value disabling that side — and a line
counts as cut on the left only when the offset exceeds the
line's own leading blank cells: the mark means content actually
lost, not merely a shifted margin (Paulo's correction).
Selecting a link outside the horizontal window auto-pans the
minimum that reveals it; a manual pan that moves the selected
link entirely out of the window clears the selection.

### B11 — Resume where the previous session left off

Status: done (v1.4.1, Dec 8, 2026).

Starting glowex with no file argument currently opens the file
browser. Instead, it should reopen the previous session where it
left off — controlled by a config switch that chooses between
resuming and opening the file browser (the current behaviour).
A file argument on the command line is unaffected: it opens the
named file, as today.

Settled (Paulo, Dec 8, 2026): the full history stack persists —
every stop (path, scroll offset, selection, anchor mark) plus the
reader's position within it — so previous/next and Esc keep
working across a restart, on B6's stop model.

As built (v1.4.1): the state is a JSON file
(`glowex-state.json`) beside the config file, written on every
navigation and when the pager unloads to the listing, capturing
the current stop's live offset and selection at write time (a
scroll with no following navigation is captured by the next
navigation or the unload, not on its own). The config switch is
`resume` (default on; off restores the browser start). A stop
whose file no longer exists is dropped at load; the position
falls back to the nearest surviving stop at or before it, and to
the file browser when nothing survives. A document changed on
disk is simply re-read and re-rendered, its stops keeping their
recorded offsets.

### B12 — Breadcrumb bar: the header path of the visible text

Status: done (v2.1.0, Dec 12, 2026; Paulo, Dec 8, 2026,
design settled Dec 12, 2026 and ordered the same day). As
built, the dropped-levels marker trails (` > ...`) rather
than leading, since the nearest heading anchors the left
edge; everything else as settled below. The status-bar logo
became reverse video in the same release, and the `GLOW_`
environment fallback from the v2.0.0 rename was dropped, as
scheduled.

A one-line bar frozen at the top of the pager showing the
breadcrumb of headers governing the visible text: the chain of
headings (H1, then its H2, then its H3, …) under which the first
visible line sits. Scrolling updates the bar — entering a new
section replaces that level in the chain and drops the levels
below it — so the reader always sees where in the document's
hierarchy they are, even deep inside a long section whose heading
has scrolled away.

Working description: the bar shows the heading texts in hierarchy
order with a separator between levels; text before the document's
first heading shows an empty bar (or none); a path too long for
the bar truncates from the left, keeping the deepest levels — the
current section is the most informative end, the same principle as
the status bar's link destination (design F2).

Design specified by Paulo, Dec 12, 2026 (with a mockup, from an
Augustine of Hippo guide): the **nearest heading first, in full**,
then its ancestors in ascending order separated by ` > ` —
`Biographical Identity & Nomenclature > Overview & Foun...onal
Identity > Complete & Unab...f Philosophy)`. Each ancestor is
**dimmed and clickable**, and may be **abbreviated by cutting its
middle** (start and end kept, `...` between) so the whole chain
fits to the edge of the screen. The nearest heading is never
abbreviated to make room for ancestors; ancestors absorb all the
compression. This supersedes the hierarchy-order, drop-highest-
first truncation in the working description above.

Settled (Paulo, Dec 12, 2026, accepting Ada's recommendations
plus his own mockup design above):

- The bar **takes a row from the viewport**, full terminal
  width; the TOC panel's height shrinks accordingly. No overlay.
- Present **whenever the document has headings** — blank before
  the first heading, so layout never jumps while scrolling.
  Absent for headingless documents (code files included) and in
  source view; the row is returned in both cases.
- **Nearest heading first, in full, white bold**; ancestors
  after it in ascending order, **dimmed and clickable**,
  separated by ` > `, no numbers or level markers, authored
  heading text (not the stylesheet's uppercased render).
- Ancestors absorb all compression: **middle-cut abbreviation**
  (`Overview & Foun...onal Identity`) sharing the remaining
  width by **water-filling** (each takes the lesser of its
  natural length and an equal share; leftovers redistributed to
  those still cut) so the chain fits to the edge of the screen.
- Too many levels: highest ancestors drop entirely behind a
  leading `... > `; nearest and parent are last to go. Only if
  the nearest alone exceeds the screen is it middle-cut too,
  with ancestors dropped.
- Segments are **clickable**, jumping to their heading as a
  normal anchor history stop. The keyboard walk is unchanged —
  segments do not join it; clicking the bar navigates, it does
  not open the TOC panel.
- On by default; `breadcrumb: false` in `zogg.yml` disables.
  No toggle key.
- The bar **never shifts** with horizontal panning (B9
  settlement).

Adjustments (Paulo, Dec 12, 2026, from his screenshot of the
backlog in zogg; done in v2.2.0, superseding the authored-text
point above for the nearest segment):

- **Nearest breadcrumb retains the styled CAPS** — it shows
  the heading as rendered (stylesheet uppercase), while
  ancestors stay as authored in the source.
- **Nearest breadcrumb and heading never visible together:**
  the bar takes up a heading only the moment it scrolls
  wholly out of sight; while the governing heading itself is
  on screen, the nearest segment is its parent (or blank at
  the top level). Breadcrumb only; the navbar's
  current-section mark is unchanged.
- **Nearest breadcrumb carries the heading's indentation**,
  matching where the heading sits in the rendered text
  relative to the text column.
- **Ancestors underlined** to hint clickability; **hover
  white bold** (underline retained), as navbar entries.

Amended v2.4.1 (Paulo, Dec 12, 2026): the underline covers
the hyperlinked ancestor text only — the ` > ` separator and
its spaces are dimmed but not underlined, hover included.

### B14 — Render Mermaid diagrams via an external mermaid-to-text renderer

Status: done (v1.5.0, Dec 8, 2026).

Markdown documents carry Mermaid diagrams as fenced code blocks
tagged `mermaid`; today they render as source text. glowex should
instead hand the diagram source to an existing external
mermaid-to-text command-line renderer and show its ASCII/Unicode
output in place of the block (settled by Paulo, Dec 8, 2026: a
text renderer — not the image route of the official `mmdc`
CLI, which would need a terminal graphics protocol the pager
does not have).

Working description: when a document containing a `mermaid` block
is rendered, each block's source goes to the configured external
command; its text output replaces the block in the pager and
flows like any other preformatted block. A renderer that is
missing or fails leaves the source block as-is (today's
behaviour), with at most a status note. Results are cached by
diagram content hash.

As built (v1.5.0): the renderer is figurehead 0.5.0 (Paulo's
choice), invoked as `convert --color never` with the source on
stdin; the command is the `mermaid_renderer` config value
(default `figurehead` on PATH, an absolute path may be given,
empty disables). The substitution is a pre-render step in glowex
(`ui/mermaid.go`), the fork untouched. The cache is keyed by
renderer path + diagram source under the user cache directory;
a missing/failing renderer leaves the source block as-is. The
CLI print path still prints the source. Remaining open: diagram
width against the text column (over-wide output is B9's
question).

Amendment ruled by Paulo, Dec 11, 2026 — implemented in
v1.10.0 the same day (same ruling as B3's):
`mermaid_renderer` can be specified with a full command line
or a script, e.g. `figurehead convert --color never`,
instead of a bare program path with glowex appending
figurehead's arguments. As built: a bare program (one word)
keeps the legacy appended `convert --color never`, so
existing bare-path configs keep working; a command line with
arguments runs verbatim. The diagram cache key is the full
command string + source. The same round carries the
configurable renderer timeout and the status-bar loading
spinner recorded under B3.

### B16 — Save As: save the page as source Markdown or rendered text

Status: done (v2.2.0, Dec 12, 2026; proposed by Paulo
Dec 9, 2026, design settled Dec 12, 2026).

A Save As dialog writes the current document to a file the user
names, in one of two forms: the source Markdown, or the rendered
text — the document as the reader sees it, colour/style escapes
stripped, every textual element preserved as rendered (table
frames, box-drawing lines, section indentation, uppercase
headings, diagram art).

Working description: a key opens the dialog; it asks for the
destination path and the form (source or rendered), with a
sensible default name for each (the document's own file name for
source; the same name with a `.txt` extension for rendered). A
successful write is confirmed in the status bar. Source form
writes the Markdown the pager rendered — for a local file, its
content as read; for piped input, the piped text. Rendered form
writes the whole rendered document (not only the visible page)
as plain text at the render width in effect: no escape
sequences, no styling. If B3 lands, a remote document's source
form is its fetched (and, for HTML, converted) Markdown.

Settled (Paulo, Dec 12, 2026, accepting Ada's recommendations;
the styling point sharpened by Paulo — strip colour/style
escapes only, everything textual remains as rendered, lines
and caps included; no ANSI-preserving third form):

- Key `s` (less's save key; Ctrl+S is eaten by terminal flow
  control).
- Bottom input line, one step, B15's idiom: target path
  pre-filled, **Tab toggles source/rendered** (pre-filled name
  changes extension with it), Enter writes, Esc cancels.
- Defaults: the document's own directory (working directory
  for piped input and remote documents); source keeps the
  document's file name, rendered takes the same stem with
  `.txt`; a remote document's default name comes from the
  URL's last path segment.
- Overwrite confirms in the dialog (`overwrite? y/N`); no
  numbered backups, no silent clobber.
- Rendered form: whole document at the render width in
  effect, colour/style escapes stripped, all textual elements
  preserved, trailing padding trimmed per line, centring
  margin removed, full unclipped lines — never the panned
  window, never breadcrumb/navbar/status chrome.
- Source form is B19's definition: local file as read fresh,
  piped input as piped, remote document's fetched/converted
  Markdown.
- Available in document view and source view (in source view
  it defaults to source form); not in the file browser.
- Status-bar confirmation naming the written path; a failed
  write closes the dialog with the error shown.

As built (v2.2.0): `s` opens a modal bottom input line
(textinput component, virtual cursor) replacing the status
bar, naming the armed form — amended v2.3.3 (Paulo: "the
save and quit dialogs should be proper modal dialogs in the
middle of the screen"): the dialog is a centred bordered box
over the page, title naming the armed form, path input and
keys hint inside, the overwrite prompt in the same modal,
the status bar left underneath; semantics unchanged. Search
(B15) stays a bottom bar. As built originally: Tab toggles source/rendered with
the extension following; Enter writes, Esc cancels; an
existing target prompts `overwrite? y/N` in the dialog (`n`
or Enter returns to editing). Document view arms rendered,
source view arms source. Defaults as settled; piped input
defaults to `zogg.md`/`zogg.txt` in the working directory, a
remote root URL to `index`. A typed `~/` expands. Rendered
form derives from the clean content: escapes stripped via
the plain map, centring margin removed per line, trailing
padding trimmed, one final newline. Success and failure both
close the dialog and report in the status bar. Mouse input
is claimed while the dialog is open.

### B19 — View source

Status: done (v1.10.0, Dec 11, 2026; proposed by Paulo the
same day, with the B3/B14 external-renderer round).

A key toggles the pager between the rendered document and its
Markdown text in original form — the browser's view-source.
Basic for now (Paulo, Dec 11, 2026): the full document source,
scrolling with PgUp/PgDn, and not a stop in history. Working
description: the toggle is a view mode of the current history
stop, not a stop itself; toggling back restores the rendered
position exactly (scroll, selection, pan). The source is the
Markdown the pager rendered — the local file as read, piped
input as piped, a remote document's fetched or converted
Markdown (the same definition as B16's source form; the
original HTML is not kept, so it cannot be shown — settled:
Markdown source, not HTML). Mermaid blocks show as authored,
before substitution; implicit and reference-definition links
show as authored text. View only — editing stays with the
editor key.

As built (v1.10.0): the key is `v`; plain verbatim lines, no
line numbers, landing at the top; PgUp/PgDn and the other
plain scroll keys move, long lines pan under B9; the link
walk and the TOC panel are off while the source shows and the
status bar note reads `[source] <note>`; Esc returns to the
rendered view (dismiss-first), a second Esc is history
Previous; a code-file document makes `v` a no-op. A local
file's source is read fresh on entry, so frontmatter shows
and edits since opening are included; piped input arrives
whole from the CLI layer for the same reason. Interaction
with B15 search remains for when it lands.

### B20 — Print location on exit

Status: done (v1.10.0, Dec 11, 2026; proposed by Paulo the
same day, with the B3/B14 external-renderer round).

When glowex quits, it prints to stdout the full path or
address of what it was showing — the current stop's absolute
file path, or a remote document's final URL. Purpose (Paulo,
Dec 11, 2026): the print happens after exiting, so the
path/address sits in the terminal ready to be copied and
pasted. Working description: one bare line, printed after the
TUI tears down, so it lands in the terminal scrollback — easy
to copy by hand, and machine-readable for shell use
(`cd "$(dirname "$(glowex)")"` and the like, in the manner of
ranger's `--choosedir`). Absolute path as opened, symlinks not
resolved.

As built (v1.10.0): behind `print_location_on_exit`,
default on; quitting from the file listing prints the
browsed directory's absolute path; an anchor stop appends
its `#fragment` (the slug rides the history entry and the
saved session); piped input prints nothing; every exit route
prints, Ctrl+C included. The non-TTY print path is
unchanged.

### B18 — Rename glowex to zogg

Status: done (v2.0.0, Dec 12, 2026; proposed by Paulo
Dec 9, 2026, name chosen Dec 12, 2026 after the collision
sweep; the full 27-candidate survey with verdicts is in
`docs/renaming-glowex.md`).

Candidates, grouped by where the meaning comes from.

The hypertext ancestors — the tool's intellectual lineage:

- **memex** — Vannevar Bush's 1945 machine: a personal
  document store navigated by associative trails. glowex's
  link walking plus its back/forward history stack is almost
  literally trails; the deepest meaning available. Collision:
  WorldBrain's Memex, a browser extension in the neighbouring
  personal-knowledge space.
- **xanadu** — Ted Nelson's hypertext project, the other
  founding dream. Longer to type, and it carries a notorious
  flop film with it.

Jargon File / text-adventure lore:

- **xyzzy** — the magic word in Colossal Cave Adventure that
  teleports you between two places; following a link is
  exactly that. Pronounced "zizzy"; the interactive-fiction
  XYZZY Awards share the name.
- **plugh** — the cave's other teleport word, spoken at the
  Y2 rock. A deeper cut, and less pronounceable.
- **grue** — what eats you when the light goes out in Zork; a
  reader is the lamp against it. Charming, but it names the
  tool after the monster.

The book before print — reading culture older than hackers,
same spirit:

- **gloss** — two meanings, both the tool's: a shine (the
  glow, kept) and a gloss, the commentary written around a
  text — which is what the table-of-contents panel, the
  section structure and the link layer are. Short, typeable;
  no famous tool by that name known.
- **folio** — a leaf of a codex; a pager turns leaves, and
  this one would be named for them.
- **verso** — the left-hand page, the one you turn to; paging
  made literal.
- **rubric** — the red-ink headings in medieval manuscripts;
  a reader that lives by its headings, named for them. Its
  modern sense (grading criteria) works against it.

The CRT lineage — keeping faith with "glow":

- **phosphor** — what actually glowed in the old terminals:
  green P1, amber P3. The Phosphor icon library exists, in a
  different space.
- **afterglow** — the phosphor's lingering light after the
  beam has passed; keeps "glow" outright.

Ada's ranking, recorded with the survey: **gloss** first —
the only candidate whose two meanings are precisely the
tool's two halves (rendering light, textual structure);
**memex** second, on meaning alone; **xyzzy** third, for the
lore worn openly.

Collision check (Dec 12, 2026, at Paulo's request — he raised
verso, then gloss against Charm's lipgloss; Ada checked the
rest). Most of the list is taken:

- **gloss** — shadowed by lipgloss, Charm's styling library
  in the same family as glow and glamour (Paulo's point): a
  `gloss` in this ecosystem reads as a Charm project or a
  lipgloss companion. No `gloss` binary from Charm, but the
  name would never be cleanly ours. Demoted from first.
- **verso** — crowded: a Markdown notes app with a `verso`
  terminal command (versomd.com), the verso|recto literate-
  programming CLI on crates.io (active since 2020), a .NET
  notebook CLI (`verso serve/run/repl`), and the archived
  Servo-based Verso browser holding the name recognition.
- **memex** — WorldBrain's Memex bookmarking second brain
  (memex.garden, active), and an agent-memex CLI shipping a
  `memex` binary (crates.io, Homebrew) that indexes Markdown
  intent layers. Binary collision in a neighbouring domain.
- **folio** — several terminal tools own the binary: a Go
  TUI stock tracker, a Rust CLI/TUI career tracker, a
  self-hosted Markdown-notes server with a `folio tui`
  terminal client, and a Markdown-to-PDF compiler.
- **phosphor** — multiple terminal tools run as `phosphor`:
  a TUI DAW (crates.io), a Go agentic runtime, a zellij
  session deck; the Phosphor icon library besides.
- **rubric** — `rubric` is the installed command of the npm
  rubric-cli MCP linter; an API load-tester uses it too.
- **xanadu** — encumbered by association: Ted Nelson's
  Project Xanadu and XanaduAI, the quantum-computing company
  with its own cloud CLI.
- **grue** — a small Go CLI for building/publishing Docker
  images owns `grue build` / `grue apply`.
- **afterglow** — shared with a Windows GPU-tuning app
  (`afterglow-cli`) and a Gleam-to-WASM compiler; the bare
  `afterglow` binary is not clearly taken in terminal-tool
  space.
- **xyzzy** — no binary collision found; an XYZZY
  multiplayer AI-agent workspace, the Pretend You're Xyzzy
  game, and the XYZZY Awards pollute search but hold no
  command name.
- **plugh** — nothing found: no tool, binary, or product by
  that name. The only clean candidate.

Revised ranking after the check: **plugh** first — the only
name with no collisions, pure cave lore; **xyzzy** second —
recognisable lore, search noise but no command taken;
**afterglow** third — keeps "glow", name shared outside our
space. The rest are effectively eliminated.

Further candidates (Dec 12, 2026, after the collision
check): xandu (the Purchas spelling of Shangdu/Xanadu —
Ada's first choice), tlink, hymd, xamd, xmd, mdx, mdex, mdit,
mid, hmark, markh, marc, mark, mdot, plow, marklow — the
md/mark abbreviation seam proved fully mined out, every
transparent Markdown pun already taken. Last came **zogg**, a
tribute to ZOG, Carnegie Mellon's 1972 frame-based hypertext
system (McCracken and Akscyn; frames with selections leading
to other frames; later KMS): no holder named zogg, though
Oudwins/zog, an active Go validation library, shadows it in
speech and package search. Ada's final ranking: xandu > zogg
> plugh > xyzzy > afterglow > hmark > tlink. Paulo chose
**zogg** (Dec 12, 2026).

Cost: a rename is a breaking change under the project's
semver rule — binary name, GitHub repo, `~/.config/glow`, the
session state file — so it lands as v2.0.0 and does not ride
along with another release.

First-release scope, settled Dec 12, 2026 (Paulo accepted
Ada's recommendations in full):

- **Rename plus migration only.** No feature rides along
  (not B15, not B16); features resume at v2.1.0, so any
  regression in 2.0.0 is attributable to the rename alone.
- **Config/state migration:** new home `~/.config/zogg/`. On
  first run, if it is absent and `~/.config/glow/` exists,
  copy `glow.yml` to `zogg.yml` and `glowex-state.json` to
  `zogg-state.json`, leaving the old directory untouched as
  the rollback; deleting it is Paulo's later manual act.
  Resume history and converter settings survive.
- **Caches copied** in the same migration:
  `~/.cache/glow/web-cache` and `glowex-mermaid` move to
  `~/.cache/zogg/`.
- **Environment variables** become `ZOGG_`-prefixed
  (`ZOGG_TEXT_SIZING`, viper overrides), with the `GLOW_`
  prefix honoured as fallback in 2.0.0 and dropped in 2.1.0.
- **Repository/module:** `paulolc/glowex` renamed to
  `paulolc/zogg` on GitHub (old URLs redirect); Go module
  path follows. The glamour fork keeps its name.
- **No compatibility shim:** no `glowex` alias binary or
  symlink; the major bump is the clean break.
- **Identity strings swept:** version output
  `zogg version 2.0.0`, User-Agent `zogg/<version>`, help
  text, default-config comments. Historical documents
  (design record, renaming survey, backlog history) keep
  saying glowex where they describe the past.

Nothing changes until Paulo orders implementation — now, or
after v1.10.0 acceptance, is his call.

As built (v2.0.0): rename plus migration only, per the
settled scope above. Binary `zogg`; module
`github.com/paulolc/zogg`; repository renamed to
`paulolc/zogg` (old URLs redirect); config home
`~/.config/zogg/` holding `zogg.yml` and `zogg-state.json`;
caches under `~/.cache/zogg/` (`web-cache`, `zogg-mermaid`);
log `zogg.log`; version report `zogg version 2.0.0`;
User-Agent `zogg/<version>`. First run copies the glow-era
config, state and caches into place when the zogg directory
is absent and the glow one exists — copy-only, one-shot, old
directories untouched. `ZOGG_`-prefixed environment variables
replace `GLOW_`-prefixed ones, the old spelling honoured as a
fallback in 2.0.0 and dropped in 2.1.0. No compatibility
shim. The glamour fork keeps its name and module path.
Historical documents keep saying glowex where they describe
the past.

### B10 — Source copy for a selection

Status: done (v2.3.0, Dec 12, 2026; proposed Dec 8, 2026,
parked, revived and design settled Dec 12, 2026).

Copy the Markdown source corresponding to a rendered selection,
instead of the rendered text the v1.3.x selection copies. Raised
and set aside during the v1.3.1 discussion: the natural gesture,
Shift+drag, is intercepted by mainstream terminals for their own
native selection and never reaches the app, so the gesture would
have to be Ctrl+drag (forwarded by xterm and Windows Terminal, the
modifier visible in the mouse event). The substantive problem is
the mapping: rendering wraps lines, inserts section indentation,
draws table borders, hides link destinations, and uppercases H1
text, so a rendered range has no exact source counterpart; plain
paragraphs admit a heuristic match, tables, code blocks, and
headings degrade or fail. Needs its own design — gesture
confirmation per terminal, mapping rules, failure behaviour —
before any implementation.

Settled (Paulo, Dec 12, 2026). B19 changed the landscape:
source-view selection already copies Markdown verbatim, so B10
is only about selecting in the rendered view and receiving
source. Paulo's rulings: **gesture and visuals of selection
stay exactly the same**; granularity may be coarse; a
selection covering part of a fenced block copies the **entire
block**; tables may be **partially copied by rows, rows only**;
**all source, nothing rendered** in the copy. Copy form is
chosen at release: **releasing the mouse button with Shift
held copies the Markdown source**; releasing without Shift
copies rendered text, as today. `Y` with a selection active
also copies source (terminal-independent fallback, mirroring
`y`); status bar confirms `copied N source lines`.

Mapping is structural, whole-source-line granularity: a
rendered selection expands to the union of source blocks/lines
it touches. Fenced blocks (code and mermaid art alike) expand
to the whole fence. Table body rows map one-to-one to source
rows — selected rows verbatim, no header prepended; frame
borders and the header separator are generated and attach to
the table. Generated blank lines attach to the adjacent
block. Images map to their `![alt](url)` source line;
headings to their `#` line in original case; links to their
whole source line, destination included. Frontmatter is not
rendered or selectable. With block expansion nothing
selectable is unmappable, so there is no failure path and
rendered text is never silently substituted. Remote/piped
documents map against the fetched/converted Markdown. In
source view, selection and `Y` behave as today.

Open risk to verify in implementation: whether Paulo's
terminal forwards a Shift-modified release when the press and
drag were unshifted (some terminals seize Shift+mouse for
native selection mid-drag). If it does not, `Y` is the
gesture and Shift-release is best-effort where supported.

As built (v2.3.0): Shift held at mouse release copies source;
`Y` with a selection active does the same; status bar confirms
`copied N source lines`. The map is built at render time:
segment ranges from the segmented renderer, monotonic word
alignment within prose segments, code segments mapping to
their whole fence, mermaid art mapping through the
substitution to the original mermaid fence. Selection expands
to the union of touched source ranges, fences whole, table
rows verbatim only. Whether Paulo's terminal forwards a
Shift-modified release remains his test; `Y` is the fallback.

### B15 — In-page search (`/`)

Status: done (v2.3.0, Dec 12, 2026; proposed Dec 9, 2026,
design settled Dec 9 and Dec 12, 2026).

Pressing `/` opens a dialog to input a search string; confirming
it searches the open document, highlights every occurrence in
the rendered page, and next/previous keys step through the
occurrences, scrolling each into view — the vim/less pattern.

Working description: `/` opens the input (a bottom input line,
in the status area); typing edits the string, Enter confirms and
searches, Esc cancels and restores the previous state. The
search runs over the document's rendered text — what is on the
page is what is searched, code blocks included, hidden link
destinations excluded. Occurrences are painted through the same
fragment-styling machinery as links and the text selection, in a
style distinct from both; the current occurrence is
distinguished from the rest (as the selected link is
distinguished from unselected ones). Next/previous move the
current occurrence and scroll it into view; the status bar
shows the position (`3/17`) and the search string. A search with
no occurrences reports so in the status bar and changes nothing.

Settled (Paulo, Dec 9, 2026): the dialog is the bottom input
line. Search is incremental — occurrences highlight as the
string is typed; Enter confirms and moves to the nearest
occurrence at or after the current view, and Esc from the input
cancels and restores the pre-search state. Next/previous are
`n`/`N`, live for as long as a search is active; Esc with an
active search clears the search first, before it can mean
history Previous (the standing dismiss-first pattern). Case is
smart-case: insensitive unless the string contains an uppercase
letter. Movement wraps around at the first/last occurrence,
with a status notice when it wraps. Highlights are
per-document; the search string is remembered for the session
and pre-fills the next `/`. Search jumps are not history stops.

Settled further (Paulo, Dec 12, 2026, accepting Ada's
recommendations):

- Leaving the document clears the active search (highlights
  and `n`/`N`); only the string is remembered, pre-filling the
  next `/`. Returning via history starts clean.
- Starting a search clears any text selection (standing rule);
  while the input is open, keys edit the input, not the walk.
- Esc precedence: load-cancel, then search-input cancel, then
  active-search clear, then source-view exit, then history
  Previous — one layer per Esc.
- Search works in source view over the source text as shown;
  toggling back to rendered clears it.
- Occurrence styling is distinct from links and selection,
  current occurrence distinguished; a text selection over
  highlights wins visually, search persists underneath.
- Breadcrumb/navbar unchanged; occurrence jumps update the
  current section as scrolling does; navbar walk entry during
  an active search is allowed and search persists.
- An off-window occurrence auto-pans minimally, as an
  off-window link selection does.

As built (v2.3.0): as settled above. Occurrences paint on a
yellow ground, the current one green bold; the input line
shows the live count; wrap reports `Search wrapped` in the
status bar. Esc layers: load-cancel, input-cancel,
active-search clear, source-view exit, history Previous (a
showing status message still dismisses before the search
clears).

### B17 — zogg as an SSH login shell

Status: done (v2.3.0, Dec 12, 2026; proposed Dec 9, 2026,
route settled Dec 12, 2026; `-c` refusal fixed in v2.3.1).
The `zogg` account on lifthrasir was created after delivery,
as settled.

Settled (Paulo, Dec 12, 2026): zogg runs as a shell when a
user logs in over SSH — not a full-fledged built-in server.
The system sshd does transport, authentication and PTY
allocation. Quitting zogg is effectively logoff, so quit
asks for confirmation. Web fetching (B3) in shell mode is
optional and configurable, default off; Paulo directed that
it be added enabled in the configuration set up for this,
and that a user `zogg` be created with zogg as its default
shell. Sequencing settled Dec 12, 2026: order holds (B16, B10,
B17, B15); create the `zogg` account at the end, once shell
mode exists — Paulo: "you can create the zogg user in the
end".

Design as built (v2.3.0): invocation via the
login-shell field in `/etc/passwd` (listed in `/etc/shells`),
sshd `ForceCommand`, or `command=` in `authorized_keys`, all
landing in the same shell mode (`--shell` flag or `-zogg`
argv0); `zogg -c <command>` (exec/scp requests) refused with
a browse-only message; root configured in the user's
`zogg.yml` (`shell_root`, default home), navigation confined
to it with symlinks resolved and checked, hidden files not
shown, links outside the root not resolving; editor key,
Save As (B16) and OS-opener hand-offs disabled, external
renderers following config but defaulting off; print location
on exit suppressed; resume/history persistence as local, in
the user's own `~/.config/zogg`; start at the file browser
over the root, or a configured `shell_start` document.

Considered and set aside Dec 12, 2026: a built-in SSH server
(Charm's wish library) with optional no-auth public browsing.
That was the original Dec 9 framing — `zogg serve --root
<dir> --addr :<port>`, anonymous sessions leaving no on-disk
state, session/idle/rate bounds — and it remains the only
route to public no-auth access, which the login-shell route
does not offer.

As built (v2.3.0): `--shell` flag or login-shell argv0;
`-c` refused in main with a browse-only line and exit 1 —
amended v2.3.1: refused regardless of argv0, since sshd
execs commands with argv0 set to the shell path, not
`-zogg` (found live Dec 12, 2026);
`shell_root`/`shell_start`/`shell_web`/`shell_renderers`
config keys documented in the default config; confinement
checks resolved paths and hidden components at listing,
follow and history-restore; editor, Save As and OS-opener
inert; quit (and Ctrl+C) confirm `Log off? y/N`;
print-on-exit suppressed; README documents the three sshd
setups. Account creation is Ada's step after delivery.
Amended v2.3.2 (B21): history ephemeral by default in shell
mode, since concurrent ssh users share the account. Amended
v2.3.3: the logoff confirmation is a centred modal dialog
(`Log off?`, y/N hint) over pager or listing, claiming
keyboard and mouse; key semantics unchanged.


### B21 — Ephemeral session history

Status: done (v2.3.2, Dec 12, 2026). Raised by Paulo Dec 12,
2026 alongside an empty-listing bug: multiple people sshing
into the shared `zogg` account (B17) would share one state
file and clobber each other's browsing history.

Settled (Paulo, Dec 12, 2026): an option to keep histories
ephemeral, in memory only, discarded at the end of every
session. As built: `session_persistence: disk | memory`,
default disk; `memory` reads and writes no state file and
does not resume — the stack lives in RAM. In shell mode the
default flips to memory; an explicit `disk` in the account
config overrides, and explicit `memory` works outside shell
mode. Invalid values fall back to the mode default. Amended
v2.13.2: the memory default applies only to the anonymous
shared shell (`shell_anonymous: true`); a personalized shell
account persists history across sessions like a direct start
— before, every shell defaulted to memory and a personalized
account silently lost its history. Web and
mermaid caches are unchanged (content-addressed, no per-user
state). The default config documents the key commented out,
so a generated config does not silently pin disk and defeat
the shell default.

Same release, the empty-listing bug Paulo reported with it:
the file search only ran when zogg started in the listing,
so a session resuming into a document (or opening a file
directly) returned via Esc to an empty listing. The search
now runs at startup unconditionally; a file argument roots
the listing at the file's directory, a URL or piped start at
the working directory, shell mode at the root as before.

Not built: a directory browser (one level at a time instead
of the flat recursive listing) — Paulo deferred it Dec 12,
2026 ("file browser not yet").

### B22 — Open dialog: path or URL, with history and completion

Status: done (v2.4.0, Dec 12, 2026). Paulo: "add an input
dialog with history and auto complete to provide a file path
url with the url sanitized: same max length as a browser and
allowing only url characters and format", then "add an entry
to the backlog with it and implement it".

As built: `o` in the pager or the file listing opens a
centred modal (the v2.3.3 machinery) owning keyboard and
mouse; Esc cancels, Ctrl+C quits (or confirms logoff) as
with Save As. Input kind inferred: `#anchor` jumps in the
current document (pager only), an http(s) URL loads through
the B3 pipeline, anything else is a filesystem path —
absolute, `~/…`, or relative to the current document's
directory resp. the listing root — opened as a history stop.
A directory (no directory browser yet — deferred, B21), a
missing or non-Markdown file, a bad anchor and an invalid
URL keep the dialog open with the reason; nothing is fetched
on a rejected input.

URL sanitising, Paulo's requirement: at most 2048
characters, RFC 3986 characters only with well-formed
percent-escapes, http/https scheme, host present; spaces,
controls and non-URL characters are rejected, never silently
encoded. Dialog input only — link following is unchanged.

Tab completes filesystem paths (longest common prefix filled
in, directory completions get a trailing `/`, ambiguous sets
listed in the modal) and URL input from history entries.
Completion respects shell confinement — a directory outside
the root is not even listed — and hidden names complete only
when the typed prefix starts with a dot or `all` is set.
Amended v2.4.2 (Paulo, Dec 12, 2026): autocomplete is a
dropdown inside the modal, updated as you type — up to 6
best completions, history matches first (prefix, then
basename for a bare fragment; URL input from history by
prefix, recency order), then filesystem matches
alphabetical. Tab completes to the first suggestion (or the
selected one) and only Tab, a click, or Enter on a
selection completes — never automatically. Down enters and
moves the dropdown selection, Up moves up and clears it;
with no selection Up recalls older history and, while
recalling, Down walks newer, so history recall stays
reachable. The dropdown area is fixed at 6 rows to avoid
stale rows from the renderer's scroll-region optimisation.
This supersedes the v2.4.0 Tab common-prefix completion.
Successful opens are recorded most-recent-first,
deduplicated, capped at 100, Up/Down recall in the dialog;
the history persists in the session state file and is
RAM-only under `session_persistence: memory` (B21), so ssh
users share nothing. Failed opens are not recorded; a failed
URL load from the listing reopens the dialog with the reason.
Anchor jumps are not recorded (a bare `#slug` recalled in
another document would name the wrong heading). In shell
mode paths stay inside the root and URLs need `shell_web`.

### Fixes and small adjustments — v2.4.5

Delivered Dec 13, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).

**Default terminal colour for chrome and headers.** With an
empty stylesheet the "Table of Contents" title, navbar
mouseover highlight, navbar open/close arrow (`<`/`>`), the
first (nearest) breadcrumb and uppercase headers forced
white (colour 255); they now render in the default terminal
foreground, bold, with no foreground colour SGR. The navbar
current-section underline and the walk entry's inverse
video stay; ancestor breadcrumbs stay dim+underline (their
hover is bold default colour, underline retained); the logo
stays RGB black on white. Uppercase headers: only the
forced-white default is removed — a heading whose effective
style does not specify bold defaults to bold, no colour is
injected, and stylesheet-specified heading colours (Paulo's
amber) or an explicit `bold: false` win untouched.

**Dialog design** (reference image Dec 13, 2026; wireframes
and chosen design in `dialog-wireframes.md`). All dialogs:
framed rounded borders, centred, opaque, terminal default
colours; title centred in CAPS in the top border; body
left-aligned; buttons centred, equal width splitting the
dialog width, rounded boxes, default/focused button reverse
video; shortcut letters underlined in the labels; no help
text in any dialog; Esc closes. The exit dialog is the same
in both modes: title `EXIT`, body `Exit Zogg?`, buttons
`EXIT` (E) / `STAY` (S), STAY default — no quit/logoff
wording anywhere (help text reads "exit" too). It appears on
`q`, Ctrl+C, and Esc from the file listing (a filter clears
first while filtering — applied filters likewise; pager Esc
stays history Previous). Arrows/Tab move, Enter activates,
E/S shortcuts, mouse click. Save As: `SAVE RENDERED` /
`SAVE SOURCE`, path input in the frame, `SAVE`/`CANCEL`;
overwrite state `OVERWRITE`/`CANCEL` with CANCEL default
(Enter on it returns to editing; Esc closes). Open: `OPEN`,
input and autocomplete dropdown in the frame,
`OPEN`/`CANCEL`. Input focus is the default; Tab keeps its
roles while the input is focused (Save form toggle, Open
completion) and cycles the buttons while they are focused;
Enter is the action, Esc cancels, buttons are clickable;
Down from the input focuses the buttons (Left/Right, Enter
and shortcut letters while focused, Up back to the input).
Down in Open is resolved as one walk down the stack: it
enters and moves the dropdown selection, past the last
suggestion it reaches the buttons, while recalling history
it walks newer, and with neither it goes straight to the
buttons — dropdown, recall and buttons all stay reachable.
The search bar is unchanged.

### Fixes and small adjustments — v2.4.6

Delivered Dec 13, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).

**index.md history root.** Startup precedence: resumed
history document if available; else `index.md` in the start
directory (bare invocation, directory argument, shell root)
loaded as the history root, the first stop; the file
browser only when no file is loaded. Exact name `index.md`;
file/URL argument and piped input unchanged; shell
confinement applies. Esc from the root reaches the listing.

**Paste.** Shift+Insert (bracketed paste) now pastes into
the Open and Save As dialog inputs and the search input, as
it already did in the file browser find input. Diagnosis:
the modal inputs were routed only `KeyPressMsg`; the
`PasteMsg` fell through to the children, which is why the
find input worked. Multi-line paste is flattened: newlines
and control characters are dropped. Paste is ignored while
dialog buttons are focused, as typing is.

**Navbar title.** `TABLE OF CONTENTS` in uppercase, with an
empty line below it before the entries; panel geometry,
scroll and click/hover mapping adjusted (one fewer entry
row).

**Corner frame.** A corner bracket at the text body's
top-left: horizontal arm in the blank row between the
breadcrumb bar and the text, vertical arm in the separation
column between the fully-open navbar and the text's left
edge, rounded corner joining them. Each arm about half the
screen dimension, fading into the background near its far
end (solid default colour, then dim solid, dim dashed, dim
dotted). No forced colour. Without the breadcrumb's blank
row there is no gap for the horizontal arm, so only the
vertical arm draws; skipped in navbar overlay mode and on
very small terminals; never overlaps text.

**Dialog button reverse video inside only.** The focused
button's reverse video covers its interior only, not its
frame.

### Fixes and small adjustments — v2.4.7

Delivered Dec 14, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).

**Text selection and copy in view source.** Drag selection,
copy-on-release, `y`/`Y` re-copy, auto-scroll at the edges
and pan translation work in source view as in the rendered
view, copying the source text as shown; Shift-release copies
the same (both forms are the source). A click follows
nothing. Each view keeps its own selection: the rendered
selection is held while the source shows and restored on
toggle back. Any key other than the copy keys, and the
wheel, dismiss a source selection as in the rendered view.

**Corner frame in view source.** Neither arm draws in
source view; the frame belongs to the rendered text body
only and returns on toggle back.

**No code-block style on externally rendered diagrams.**
A mermaid diagram rendered by the external renderer renders
without the stylesheet's `code_block` style and without the
document colour, in the terminal's default colours; the
document margin stays so it aligns with the prose. Ordinary
code blocks keep stylesheet styling; a missing or failing
renderer leaves the source fence styled as code, unchanged.

**Wide tables use full terminal width.** A top-level table
whose headers had to be shortened to fit the text column
renders wider than the column, up to the full terminal
width, or only as wide as its headers need if that fits
before the terminal edge. Trigger is header shortening, not
body overflow (body cells wrap as before). The table centres
on the text column, clamped to the terminal edges, breaking
into the margins; wider than the terminal it clips and pans
as before. Tables fitting the column are unchanged; tables
nested in a blockquote or list keep their block's width.
The navbar panel still paints over the margin area, so a
wide table's left part sits under an open panel until it
collapses.

### Fixes and small adjustments — v2.4.8

Delivered Dec 14, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).

**Wide table alignment.** A wide table's left edge stays
where an unextended table starts — text body left, section
indent and document margin included — extending right only,
capped at the terminal's right edge. Supersedes the v2.4.7
centring on the text column.

**Wrap text in source view.** Source lines wrap to the text
width (word wrap, hard-breaking longer words; the segments
partition each original line exactly, a wrap break keeping
its space). Selection/copy over wrapped lines yields the
original source lines exactly, partial selections across a
wrap boundary included; search finds matches crossing a
wrap boundary whole and paints every display line touched;
a resize re-wraps keeping the top source line (selection
cleared).

**Source view scroll position.** Entering view source lands
at roughly the rendered position — the rendered top line's
source line through the source map, frontmatter lines
accounted; proportional position when no source map.
Leaving restores the rendered position exactly, no reverse
mapping.

### B27 — Page info dialog (`i`)

Delivered in v2.7.4, Dec 16, 2026, as a patch release on
Paulo's explicit notice after the design grill (all
recommendations accepted). `i` opens a PAGE INFO modal:
title, source (clickable URL for web pages; root-relative
path for files, full path never shown), lines, chars,
words, reading time, headings, links internal/external,
modified/fetched time, conversion route for web pages.
Clicking the source row or Enter copies it, confirmation
in the dialog; single CLOSE button; Esc/`i` closes. In
the file listing, `i` shows root info: directory
(relative), file count, total size.

### Fixes and small adjustments — v2.8.3

Delivered Dec 17, 2026 on Paulo's explicit notice.
**Image overlay frame:** in-flow thumbnail painting
worked poorly in Windows Terminal, so clicking/Enter
on an image placeholder now loads the image in a
centred bordered frame overlaying the text, scrolling
blocked while visible; Enter/Esc/click closes and
restores the text exactly (sixel cleared); `z` zooms
full-screen centred, `z`/Esc returns to the frame,
Enter closes from zoom. `show_images: true` preloads
images at render so the frame opens at once; it does
not auto-open an overlay (reading stated at build).

### Fixes and small adjustments — v2.8.2

Delivered Dec 17, 2026 on Paulo's explicit notice.
**Sixel render artifacts:** after v2.8.1 the thumbnail
persisted but bled behind other documents/screens and
repeated in stacked copies. Root causes: several direct
paint paths plus the deferred repaint double-painted;
nothing cleared the previous position on scroll,
navigation or dialog; partially visible thumbnails
painted past their rows; images were sized to an
assumed 10x20 cell. Fix: the root model is the sole
sixel painter and tracks painted rectangles — a moved
or vanished set is cleared (erase-in-line per row,
then a full frame repaint) before the new set paints
exactly once at its reserved position; partially
visible thumbnails are not painted; overlays and
navigation clear; unchanged image rows are not
re-emitted. Cell size is probed (CSI 16t,
`ZOGG_CELL_SIZE` override), falling back to 10x20.

### Fixes and small adjustments — v2.8.1

Delivered Dec 17, 2026 on Paulo's explicit notice.
**Sixel thumbnail disappears:** Windows Terminal renders
sixel over ssh (img2sixel verified), but a loaded
thumbnail flashed and vanished — the cell renderer's
repaint writes text over the reserved rows and the
terminal clears sixel under written cells. Fix: while
an image shows (thumbnail or full-screen), the sixel
sequences are re-emitted deferred past every frame
paint (30 ms tick, generation-debounced), so they
survive scroll, selection moves and resize.

### Fixes and small adjustments — v2.7.7

Delivered Dec 16, 2026 on Paulo's explicit notice.
**Code-span link text raw:** on MDN, [`input`](url) and
[`options` Optional](url) rendered as literal Markdown.
Root cause: a `zogg-anchor` marker comment glued to the
start of the line made goldmark open a raw HTML block.
Markers are stripped from prose segments at render time
(the anchor table is already scanned from source); the
link renders with its code styling, walkable, destination
in the status bar. Code blocks keep marker text verbatim.

### Fixes and small adjustments — v2.7.6

Delivered Dec 16, 2026 on Paulo's explicit notice.
**Anchor links gone (external converter):** Paulo's
configured converter (mdream minimal) strips
fragment-only links and their targets, so IEP's table of
contents arrived as a plain numbered list — v2.7.5's
preservation only covered native conversion. External
output is now repaired from the fetched HTML: fragment
links surviving as whole list items are re-wrapped, and
headings carrying anchor targets get `zogg-anchor`
markers. The web cache layout gained a `v2` segment so
pre-fix entries are not served. **URL+anchor jump:** a
URL argument with a fragment (`.../justwar/#H4`) arms
the pending anchor and loads the bare URL; the pending
anchor applies on the first render.

### Fixes and small adjustments — v2.7.5

Delivered Dec 16, 2026 on Paulo's explicit notice.
**Preserve original H1 node:** native conversion lifts
the page's actual `<h1>` (markup/links preserved; the
readability title arbitrates against a preceding
site-title `<h1>`), title synthesis only as fallback.
**Same-document hash links jump:** conversion preserves
fragment targets (`<a name>`, heading ids, referenced
`id`s) as `zogg-anchor` marker comments; the pager
resolves them beside heading slugs, and a hash link
spelled as the page's own absolute URL jumps in place
(IEP `#H4`, Wikipedia cite notes).

### Fixes and small adjustments — v2.7.4

Delivered Dec 16, 2026 with B27. **Page H1 in native
conversion:** the converted document opens with the page
H1 as a `#` heading, reinserted from the title metadata
(or the page's first `<h1>`) when readability extraction
drops it (Wikipedia firstHeading); no duplicate when
extraction kept it.

### Fixes and small adjustments — v2.7.3

Delivered Dec 16, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.10 vendored.

**Code block padding.** 1-char padding all around code
blocks, background-coloured where a background is set; the
segment trimmer no longer drops the background-filled
padding lines.

**Collapsed indicator always visible.** A collapsed
section/paragraph shows its `+` indicator at rest (Paulo:
"should have the - always visible"; glyph semantics kept —
`+` folded, `-` unfolded hidden at rest).

**Remote cite-anchor URL.** Native conversion resolved
fragment-only links against scheme+host, dropping the
article path. The base is now the full final page URL.

**Open dialog horizontal line artifacts.** The modal
splice replayed the escape state from before the box after
it; a link underline closed inside the box painted dotted
lines across the rest of the row. It now replays the state
at the splice end.

**Open dialog protocol-less host.** No scheme required:
when no file by that name exists, a host-shaped input
loads as a web page with `http://` added; shell
confinement and `shell_web` gating respected.

**HTML infobox table.** The table plugin abandoned tables
whose cells contain block content (infobox image +
caption) to run-together fallback text. Newline-preserving
table conversion with minimal cell padding renders them as
Markdown tables; alt-less images gain a readable alt
(title or filename) instead of bare URL text.

### Fixes and small adjustments — v2.7.2

Delivered Dec 16, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.9 vendored.

**Code background still incomplete, lost on pan.** In the
SSH shell rendering the showcase diagram block background
was patchy (black bands) and horizontal scrolling removed
it. Cause: a plain fence is one chroma token, so the
highlighter emits its SGR once for the whole block; lines
painted independently after the first had no ground, and a
pan cut replayed no background. The fork's background fill
now re-asserts the ground and the SGR state active at each
line's end at the next line's start.

### Fixes and small adjustments — v2.7.1

Delivered Dec 16, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.8 vendored.

**Code frame removed, background complete.** The v2.7.0
rounded frame is gone; a stylesheet background fills every
cell of every code line to the block width (widest line,
extended to the text body width), re-applied after resets,
so the ground is unbroken and survives horizontal panning.

**Internal-anchor refdef links in code blocks.** Anchor-only
destinations got no OSC 8 hyperlink inside code, so diagram
names pointing at `#section` were neither rendered as links
nor walkable, while external ones worked. The fork now
emits OSC 8 for anchor destinations in code blocks; the
pager counts map-reported anchors so the candidate pass
adds no duplicate, mislocated stop.

### Fixes and small adjustments — v2.6.2

Delivered Dec 16, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.6 vendored.

**Code block background_color.** Neither
`code_block.background_color` nor
`chroma.background.background_color` reached the render:
chroma's terminal formatters clear the Background
pseudo-token, and the block primitive styles only the
prefix/suffix. The fork now propagates the effective
background into every token entry without its own; the
pager renders chroma in truecolor (`terminal16m`), so
stylesheet hex colours appear as authored. Mermaid
exemption unchanged.

### Fixes and small adjustments — v2.6.1

Delivered Dec 16, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.5 vendored.

**Fold stops inside tables/lists.** Root cause was the
source map: rendered table lines interleaving cells dragged
the monotonic word-alignment pointer to an identical phrase
later in the document (a details answer repeating the
table's wording in bp-24-open-topics.md), so the details
fold stop landed mid-table and could not fully uncollapse.
Table lines now align structurally to their source row;
details/paragraph mapping is monotonic. Collapse/expand is
fully reversible.

**Walked link highlight.** Fragment byte offsets were
canonical-content offsets painted onto display content;
they are now recomputed in display coordinates, so a
selected link in a table cell shows reverse video.

**Paragraph collapse scope.** Only the current paragraph
collapses, to its first line (supersedes v2.5.1
collapse-to-section-end); a one-line paragraph gets no
fold stop.

**Code block style + wrap.** `code_block` style observed
when no external renderer handles the fence (mermaid
exempt, as before). New style option `wrap`: `body` wraps
at the text body width, `wide` at the terminal edge,
`none` default no wrapping; continuation lines carry a
`↳ ` marker; newlines always respected; left edge aligned
with the text body. Fork v2.2.5 (`WithCodeBlockWrapWidths`).

### Fixes and small adjustments — v2.6.0

Delivered Dec 16, 2026 on Paulo's explicit notice, with
B23 wikilinks, as a minor release.

**F5 / Ctrl+R reload.** Same as `r`; in the listing they
refresh it.

**README.md directory default.** Loads as history root
when no `index.md`; index has priority.

**Open dialog input pill box.** Rounded pill box around
the input at fixed dialog width; long input scrolls
horizontally, the dialog does not expand.

**Collapse/expand keys C/Z/E/X.** C collapses all document
folds (old Z), E expands all (old X); Z/X collapse/expand
all sections at the selected header level within the
parent section only, children untouched.

**Link underline style respected.** Stylesheet
`"link": {"underline": false}` removes the resting
underline; walk mark remains reverse video.

### Fixes and small adjustments — v2.5.1

Delivered Dec 14, 2026 on Paulo's explicit notice, from the
next-patch-release queue (fixes/adjustments, no B numbers).
Glamour fork v2.2.4 vendored.

**Inline details regions.** A one-line
`<details><summary>Answer</summary>…</details>` inside a
list item folds like a block region: summary as the fold
line inside the item, body hidden until unfolded, list
numbering intact. The fork gained
`WithListItemParagraphSeparation` (v2.2.4) so the summary
and body paragraphs render on their own lines instead of
merging flush into the question.

**Source view entry position.** The source-map word
alignment dragged its pointer to far identical boilerplate
(the same table in section after section, wrapped cell
continuations), so view source landed near the end from
anywhere. The match window is now capped, widening only on
a sustained unmatched streak to resync after large source
skips, with a distance penalty on candidate matches.

**Fold icons `-`/`+`.** Tree convention: `-` unfolded,
`+` folded, replacing `▾`/`▸`.

**Collapse groups children, states kept.** Collapsing a
header groups all child sections under it, each keeping
its own fold state; `z` collapses the folds below;
re-expanding restores children as they were.

**Paragraphs foldable.** Top-level paragraphs are walk
stops; collapsing one hides everything after it until the
end of its section, the paragraph remaining as the visible
head, with the same Enter/x/z/X/Z and icon semantics.

**Separator line, no box.** Collapsed regions have only a
separator line below them; the v2.5.0 box is gone.

### B2 — Collapsible sections and subsections

Status: done (v2.5.0, Dec 14, 2026, on Paulo's explicit
notice; designed the same day in a chat grill).

Scope (Q1, clarified Dec 14, 2026): both in this feature —
every heading foldable (reader-side, no markup), and
explicit `<details>`/`<summary>` regions foldable the same
way. A section is everything up to the next heading of same
or higher level; a details region folds to its summary line,
`<details open>` starts unfolded, plain `<details>` starts
folded.

Interaction (Q2, Paulo's design, replacing the vim-keys
proposal):

- The fold indicator is **hidden at rest** and **selectable
  in the navigation walk**: walking onto it makes it visible
  in reverse video.
- **Enter** on the selected fold indicator toggles the
  section fold; folds inside keep their state.
- **x** expands all folds inside (the selected section's
  subtree); **z** collapses all folds below.
- Anywhere: **X** expands all folded folds in the document;
  **Z** collapses all folds.
- Mouse (Q3): click the fold indicator toggles; clicking
  heading text does nothing.

Indicator (Q4): `-` unfolded / `+` folded at the heading's
left (v2.5.1, replacing `▾`/`▸`), hidden-line count on
folded headings — with Q2, the indicator itself shows on
walk selection; the folded count remains the at-rest
signal. **A collapsed region has only a separator line
below it** (v2.5.1, replacing the v2.5.0 box). Paragraphs
are foldable too (v2.5.1): collapsing one hides everything
after it until the end of its section. Inline
`<details>` regions fold like block ones (v2.5.1).

Default (Q5): all unfolded on open.

Persistence (Q6): fold state per document in session/history;
**configurable** — a configuration option persists folded
state across sessions. Default session-only.

Navigation (Q7): anchor jump, search hit, or navbar entry
click into folded content auto-unfolds the chain to the
target. Navigation always reveals.

Table of contents (Dec 14, 2026): the navbar reflects the
folding state — a folded section's entry carries a `-`
(minus) character on the left of its title line, **minus
only, only when folded**; unfolded entries carry no mark.

Hidden content (Q8): not link-walkable (the fold indicator
is the walk stop); search reveals per Q7; breadcrumb
unaffected; scroll/selection never point inside. **Copy
copies the full contents of selected collapsed sections**
— selecting across a folded heading copies its hidden
content too, rendered and source forms alike.


### B23 — Wikilinks (`[[double brackets]]`)

Status: done (v2.6.0, Dec 16, 2026, on Paulo's explicit
notice; readings settled at build time and recorded here).

`[[target]]`, `[[target|display]]`, `[[target#heading]]`,
`[[#heading]]` and `![[file]]` embeds are rewritten to
standard Markdown links/images before rendering,
line-preserving; display defaults to the target (`›
heading` appended with an anchor), alias wins. Resolution:
relative to the document's directory, `.md` appended when
extensionless; failing that, recursive directory-tree
search for `<basename>.md`, exact then case-insensitive,
shallowest winning, shell confinement respected; remote
documents resolve as a relative URL path. Broken targets
stay links; following reports "Cannot open …". Code spans
and fences untouched. A wikilink is an explicit link: its
text is excluded from implicit and reference-definition
matching.


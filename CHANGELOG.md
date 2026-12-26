# Changelog

All notable changes to zogg (formerly glowex, a fork of Charm's
glow). Versions follow semantic versioning. **Rule: this file is
updated at every release, in the release commit** — features,
fixes and adjustments alike, with backlog item numbers where they
exist. Entries before v2.7.0 were reconstructed retroactively
(Dec 16, 2026) from `docs/backlog.md`, `docs/glowex-design.md`
and the git history.

## v2.17.3 — 2026-12-26

- Prerender pages have one scrollbar, the page's. The
  document column sat in an `overflow-x:auto` container;
  overflow-y computes to auto with it, nesting a second
  scrollbar inside the page's and capturing the mouse
  wheel, which then scrolled nothing. The inner container
  is gone: the body scrolls both axes, wide lines extend
  the page and pan, the layout centres when it fits with
  its left edge always reachable, and the TOC sticks to
  the top and left so it survives the pan.

## v2.17.2 — 2026-12-26

- Prerender untinted default foreground is #d0d0d0, not
  xterm.js's #ffffff. Body text carries no stylesheet
  colour, so it inherited pure white — identical to
  headings' explicit brightest white, killing the
  normal/brightest hierarchy. #d0d0d0 is the stylesheet's
  own normal-text grey, as a real terminal's softer
  default foreground behaves. Background, palette,
  selection, hover and tinted modes unchanged; reverse
  video of the default is now #000000 on #d0d0d0.

## v2.17.1 — 2026-12-26

- Prerender `--tint` replaces `--theme`: `--tint amber`
  (green, white, pink, purple) keeps the phosphor page
  exactly as v2.17.0, selected with `data-tint`. With no
  `--tint` — now the standalone default — the prerender is
  untinted full colour, as in a regular terminal:
  truecolour and 256-colour pass through exact, default
  foreground/background, the ANSI palette, hover and
  selection are xterm.js's defaults, and bold is
  font-weight bold (brightening basic foregrounds). The
  tty shell passes `--tint` explicitly.
- Prerender triangles: ⏵/⏷ substitute to ▶/▼ in the HTML
  only. Neither embedded font carries the medium
  triangles, so browsers rendered them double-width from
  an emoji fallback and broke block-char alignment; the
  black triangles are in both fonts at one cell. Terminal
  rendering unchanged.
- Prerender font stack: JetBrains Mono joins as symbol
  fallback after Berkeley Mono (both advance 0.6em, so
  per-glyph fallback keeps the cell grid; Berkeley lacks
  box-drawing corners and geometric shapes JetBrains
  covers). `--font-url-jetbrains` sets its `@font-face`
  source, default `fonts/jetbrains-mono-variable.woff2`.

## v2.17.0 — 2026-12-26

- B49 HTML prerender: `zogg --prerender -o DIR document.md`
  renders the document and, recursively, every internal
  Markdown document it links to, to static HTML with no
  JavaScript — the full page exactly as zogg shows it in
  the terminal, not the visible viewport. The source is
  the pager's rendered document with resting link styling;
  wide code and table lines keep their full extent and
  scroll horizontally. Colour truth is the tty phosphor
  terminal: ANSI colours map to the theme normal/bold,
  truecolour and 256-colour reduce to luminance on the
  theme ramp (amberscale), bold is brighter, not heavier;
  luminance quantizes into CSS-variable classes per theme
  (amber default, green, white, pink, purple via
  `--theme`/`data-theme`), so a picker recolours the page
  and amber needs no JavaScript. Internal links rewrite to
  prerendered `.html` siblings with fragments kept,
  heading `id`s come from the anchor map, a sticky TOC
  sidebar carries anchor links (hidden on narrow screens),
  and title/meta/Open Graph come from frontmatter or the
  H1. The text column renders at the configured
  `--width`/`--style`, CSS-centred, font scaling with the
  viewport on narrow screens instead of reflowing;
  `--font-url` sets the `@font-face` source (default
  `fonts/berkeley-mono-variable.woff2` under the output
  directory). Headings are unscaled and images are link
  text, matching the guest terminal; sidenotes render as
  endnotes and folds are all unfolded, so nothing hides in
  the fallback. Output is deterministic; no terminal is
  probed.

## v2.16.8 — 2026-12-25

- Consistency I: walking up via the `..` line now
  expands the re-rooted FILES tree down to the opened
  file, with the file selected and scrolled into view;
  repeated `..` keeps revealing it. When the opened
  document is not under the new root, selection lands
  on the previous directory as before; a hidden or
  unsupported link in the chain lands on the deepest
  visible ancestor directory.
- Consistency I: single-cell medium triangles `⏵`/`⏷`
  (U+23F5/U+23F7) replace `▶`/`▼` on every UI expander
  (EXPLORE sections, directories and collections,
  ANNOTATIONS layers, DOCNOTE title, root path line),
  budgeted one cell wide. Tooltip paging arrows stay
  `◀`/`▶`.

## v2.16.7 — 2026-12-25

- Consistency I: directories in the FILES explorer rest
  faint, files plain; hover, walk and remembered marks
  unchanged.
- Consistency I: Page Info shows a local file's full
  path (home as `~`) as its copyable Source row,
  middle-truncated when long; the anonymous shell stays
  root-relative. Displayed filesystem paths generally
  show home as `~`.
- Consistency I: medium triangles `▶`/`▼` replace
  `▸`/`▾` on every UI expander (EXPLORE sections,
  directories and collections, ANNOTATIONS layers,
  DOCNOTE title), budgeted two cells wide for Windows
  Terminal.
- Consistency I: the main Files root shows its path as
  its row (`▼ ~/dev/docs/`), middle-truncated with `…`
  so both edges stay visible and the opened directory
  wins when space is short. A `..` line above it
  re-roots the tree at the parent directory on
  Enter/click, landing on the previous directory; the
  line is empty at the filesystem/shell root. Named
  roots keep their names.

## v2.16.6 — 2026-12-25

- Consistency I: BACK/FORWARD no longer carry a remembered
  position, in mark or Tab landing (Tab lands on BACK when
  available, otherwise FORWARD). Both buttons always carry a
  grey background across their full width: unavailable
  darkest, dimmed, no shortcut underline; actionable one
  level lighter with its `B`/`F` shortcut letter underlined.
  Hover bolds on the lighter background; walk focus stays
  bold inverse.
- Consistency I: a walk-selected dialog button now paints
  bold inverse across its full interior, edge to edge inside
  the frame, instead of stopping at the end of the label.
  Frame cells stay normal; all dialogs share the fix.

## v2.16.5 — 2026-12-25

- Robustness III item 2: the docnote never pushes the main
  text under the navbar; excess panel width overlaps the
  text instead of reflowing it.
- Robustness III item 4: the help window is fixed size and
  position across pages; `i` on help opens an About dialog
  and returns to the same page and scroll.
- Robustness III item 3: one element grammar everywhere —
  disabled dimmed and inert, resting plain, mouse-over
  bold, walk/keyboard focus bold inverse (exactly one),
  selected/current/remembered underlined; shortcut letters
  keep their single underline, dropped when disabled.
  BACK/FORWARD always visible at fixed positions in the
  rendered view (dimmed, unclickable, walk-skipped with no
  stop), absent in source view. Fields rest on a
  differentiated input background with an inverse cursor
  cell and no whole-field inverse; the docnote editor keeps
  the panel background with the focus mark on its title.
  Report-style rows (broken references, unsupported or
  disabled-layer EXPLORE rows, shell external links, POST
  site search) stay walkable/clickable, strikethrough and
  faint; info rows are truly inert. Hover-bold tracking
  added for body links, tabs, handles, section headers,
  docnote title, tooltip layer list and dialog
  buttons/options/suggestions; no stale hover behind
  modals.

## v2.16.4 — 2026-12-23

- Robustness III patch (approved Dec 23, 2026): a panel
  covering part of the main text area — navbar, docnote,
  or both — now closes as soon as the breadcrumbs or the
  main text gains focus, by any route (Tab/Shift+Tab, Esc,
  toggle keys, spatial keys, click), and when a resize
  creates the overlap while either holds focus. Overlap is
  judged geometrically against the text area as rendered,
  dragged panel widths included, and means close outright,
  superseding the v2.16.2 docnote shrink where the panel
  overlaps; the v2.16.2 minimum-width fitting still
  applies to a squeeze with no overlap. A panel beside
  the text, in the margin or with the text reflowed clear
  of it, stays open. The Tab cycle is unchanged: closed
  panels remain Tab stops and reopen at their remembered
  width and position; remembered open state is not
  overwritten and docnote edits flush before closing.

## v2.16.3 — 2026-12-22

- Robustness II patch (approved Dec 22, 2026): cancelling
  a dialog no longer asks to save changes. Esc and CANCEL
  close every dialog immediately — the DISCARD/KEEP
  EDITING confirmation is gone — and the contents are
  cached for the session and restored on reopen. Open,
  Save As and site-search keep one cache each; bookmark
  and annotation drafts are keyed by document identity,
  annotations also by selection, so a draft never leaks
  into another document or selection. A successful submit
  clears its cache entry. Dialog text fields recall
  earlier values with Up/Down under the Open dialog's
  history pattern. Cache and history are session-only,
  nothing on disk.
- A page that cannot be loaded — fetch failure, HTTP
  error status, or a detected bot-challenge shell (the
  proven instance: reddit.com answering 200 with a
  JavaScript challenge and no content) — now presents a
  modal ERROR dialog naming what happened, host and URL
  included ("reddit.com served a bot challenge"), with
  OK to acknowledge (Enter, Esc or click). Focus and
  history are untouched. Detection is general and
  requires challenge markers in a near-empty document;
  legitimately small pages are not flagged.

## v2.16.2 — 2026-12-22

- Robustness II correction (approved Dec 22, 2026): the
  Tab cycle is one fixed order independent of which
  navbar tab is selected and of the navbar being open —
  BACK/FORWARD, BOOKMARKS, FILES, NOTES, ANNOTATIONS,
  HISTORY, TOC, BREADCRUMBS, MAIN, DOCNOTE title —
  entering a group opens it, selects its navbar tab and
  focuses it at its last position. BREADCRUMBS is a stop
  whenever its bar is present, with a walkable segment
  even at the top of the document. Only absent or
  disabled areas are skipped. (v2.16.1 wrongly made TOC
  replace the EXPLORE sections while that tab showed,
  and dropped BREADCRUMBS at the document top.)
- MAIN-focus geometry: when the central text takes focus
  and the terminal cannot fit navbar + MAIN + docnote,
  MAIN wins its minimum width — the navbar closes first,
  the docnote panel adjusts to the space left, and below
  its minimum width the docnote closes. Remembered panel
  widths are not overwritten; reopening restores them.

## v2.16.1 — 2026-12-22

- Robustness II patch (approved Dec 22, 2026), under the
  consistency rule: classify a surface by its interaction
  kind and inherit its bindings; Tab moves across
  focusable groups, cursor keys within a group.
- Status hints are state-conditional, one composition
  everywhere: owner, Esc next action, most important
  context keys, fixed `q quit · o open · i info` where
  true (omitted in text contexts, where they type). A
  text selection in the body replaces the standing hints
  with `Ctrl+C/y copy source · Y copy rendered ·
  a annotate · Ctrl+r reference`; editor and dialog-field
  selections show `Ctrl+C copy · Ctrl+X cut`. Esc clears
  a body selection as the innermost document layer before
  panels. Help now lists Ctrl+C copy truthfully.
- Help is a paging panel: Left/Right and PgUp/PgDn change
  pages, Up/Down scroll within the page; Tab/Shift+Tab
  are inert there (nothing is focusable).
- Tab cycles focusable groups — BACK/FORWARD, BOOKMARKS,
  FILES, NOTES, ANNOTATIONS, HISTORY (TOC in their place
  while that tab shows), BREADCRUMBS, MAIN, DOCNOTE title
  only — opening each group at its last position; cursor
  keys walk within the group and stop at section
  boundaries. Tab never enters the docnote editor and is
  never grabbed; Down from the title steps into the text.
  Breadcrumb segments walk with Left/Right, Enter jumps.

## v2.16.0 — 2026-12-21

- UX robustness (grilled and approved Dec 21, 2026;
  requirements R1–R29 in the grill ledger): one explicit
  input-owner stack and one binding table drive routing,
  contextual help and status hints. Exactly one context
  owns input; modals claim keyboard/mouse/wheel/paste;
  unhandled input is inert; the Bubbles viewport keymap is
  disabled, so no binding exists merely because a library
  supplied it. `q`/`o`/`i` are delegated, never preempting:
  `i` is contextual (image info over the image overlay,
  hyperlink info over an annotation tooltip, page info in
  document contexts). Delete is local only, so bookmark
  Delete in EXPLORE works. TOC claims heading movement and
  delegates reading keys; EXPLORE is a strong context
  delegating only q/o/i, `?`, panel keys, Ctrl+B and
  Shift+←/→ history. Panel keys open and focus (`t`
  included); same key while focused collapses. Tab moves
  focus between regions, `[`/`]` switch navbar tab in the
  navbar only. One active highlight: inverse only for the
  owner, remembered selections dimmed/underlined.
- Esc peels one layer: dialog, overlay, prompt, editor,
  source, clear search, docnote, navbar, loading, status,
  Exit. Dirty modal text confirms DISCARD/KEEP EDITING
  (KEEP default); cancellation restores. One dialog
  grammar: Tab fields-then-buttons, Enter primary, Space
  activates, Alt+letter shortcuts, every control real,
  inline ⚠ errors, validation before close. Browser-style
  autocomplete in Open/Save As and picker fields: ghost
  completion, suggestion preview, Enter opens, directory
  fills. Image Info and tooltip hyperlink info dialogs;
  site-search dialog is a real dialog with paste and
  history. Contextual hints live in the status bar only,
  which names the owner and what Esc does next; help is a
  boxed overlay per context, Tab cycling all seven,
  keys only.
- Control keys mean text meaning in text contexts
  (Ctrl+C/X/V/A/Z/Y with selection and undo in every
  field, EXPLORE find, search, site panel, editor
  prompts) and terminal meaning elsewhere (Ctrl+C Exit
  dialog, Ctrl+Z suspend, only in non-text contexts).
  Copy-on-select dropped: selecting never copies; copy is
  explicit Ctrl+C/`y` (source) / `Y` (rendered), so
  annotating a selection no longer clobbers the clipboard.
  Paste is consistent everywhere text is edited, flattened
  to one line in single-line fields; Ctrl+V pastes zogg's
  last copy/cut. Safe defaults everywhere: bookmark
  REMOVE and Ctrl+Alt+D confirm, Joplin conflict defaults
  KEEP BOTH and Esc defers with the outbox preserved.
  Mouse is spatial, keyboard focal: click focuses and
  acts, blank panel click focuses (never collapses), drag
  selection is owned and clipped by the press region
  (body and docnote editor never select into each other),
  double-click word / triple-click line, right-click
  inert, navbar separator drags live with double-click
  reset. Small terminals: dialogs/help cap with pinned
  title/buttons and scrolling body, panels overlay, below
  40×10 one plain too-small message. Annotation tooltip
  shows no layer selector or indicator for one annotation
  from one layer. Dead surfaces removed: the old stash
  listing and its search machinery, navTabHistory/
  navFocusHistory, moveTocSelection. README reconciled
  against the binding table.

## v2.15.1 — 2026-12-21

- B29 annotation surface patch (approved Dec 21, 2026):
  dialog rebuilt in the shared dialog grammar — modalBox
  frame, CAPS title, snippet, Explanation pill editor
  (cursor/selection/undo), optional Hyperlink field,
  Layer single-select dropdown with `create new…`
  (Default always exists), visible scope radio,
  SAVE/CANCEL/REMOVE buttons, Ctrl+S, dirty-Esc
  DISCARD/KEEP EDITING, inline ⚠ errors. Single layer
  per annotation for now (supersedes multiple
  membership; legacy multi-tag annotations read as
  their first layer). Hyperlink stored as the
  namespaced hypothes.is extra field `zogg_hyperlink`.
  Tooltip per Paulo's mockups: chrome only when needed,
  paged long text (`… ◀ ▶`, Alt+←/→, one-line
  overlap), ↗ hyperlink tab, layer selector with
  Alt+↑/↓ cycling, 45×9 maximum flipping at edges,
  segment reverse+underlined on walk/hover. ↗/◀/▶ and
  the selector are walkable/clickable; `a` on a walked
  annotation edits the one shown. ANNOTATIONS panel:
  Default first, `[✓]`/`[ ]`, counts only when
  collapsed, snippets in document order with ↗.
  `A` toggles annotation-link visibility globally,
  remembered across sessions; hidden links stay
  walkable/hoverable. Also fixes the annotation dialog
  missing from the top-level modal key/paste guards.
- Quirks (approved Dec 21, 2026): bookmark ★ moves to
  the left of the breadcrumb bar; single click opens
  in EXPLORE everywhere (keyboard walk unchanged);
  two-cell text gutter so fold indicators clear the
  corner frame; Left from the committed body always
  enters TOC (uncommitted arrival from EXPLORE returns
  there); docnote editor Left never exits, wrapping to
  the previous line's end (reverts v2.13.4); copy is
  Markdown source by default (drag-release, `y`, `c`),
  rendered copy on Shift+drag-release and `Y`;
  source view shows logical lines unwrapped —
  converted Markdown normalized (no alignment padding
  or injected breaks), authored Markdown verbatim —
  with exact copy/search on logical lines.

## v2.15.0 — 2026-12-20

- B46 References rework (designed and approved Dec 20,
  2026): passage references are hypothes.is annotations.
  Identity is the annotation URL, meaning is the link's
  descriptive text (author if known, title, opening
  words; canonical locator never inferred). Creation is
  explicit only — automatic reference creation, the
  pending reference and Alt+R are removed; existing B41
  references are left exactly as they are and keep
  rendering and following. `Ctrl+r` writes: create from
  the body selection, insert quote + citation after the
  end of the note cursor's line, focus to the note.
  `Ctrl+R` collects: insert, focus stays/returns to the
  text, a closed panel stays closed. Visibility follows
  the document (public web public; file/Joplin private;
  `hypothesis_force_private` overrides). Deduplication
  by document + quote + context. Offline: a reserve of
  50 pre-created IDs spent by PATCH, queue with pending
  count in the status; empty reserve creates nothing.
  Following a hyp.is link resolves quote, then context,
  then position, highlighting mid-screen; orphaned is
  stated; a vanished document opens the citation+quote
  card. Token from `hypothesis_token_file`; anonymous
  shell creation disabled. Body reload is `r`/F5 only.
- B29 Annotations (designed and approved Dec 20, 2026):
  a brief explanation attached to a snippet, shown
  where the snippet occurs. A layer is just a set of
  annotations active at a given time (tags
  `zogg-annotation`, `zogg-layer:<name>`, `zogg-global`;
  multiple layers per annotation, no local database).
  Global annotations show on every exact whole-snippet
  occurrence in the document; specific ones on their
  anchored occurrence. `a` annotates the selection
  (defaults: last-used layer, single-word global);
  brief is the body's first paragraph, detail follows.
  Global rendering option `annotations_style:
  hyperlinked|invisible`; enabled layers always
  activate on walk/hover with stacked briefs in layer
  order; Enter/click expands to full body and edit.
  ANNOTATIONS section in the EXPLORE accordion: layers
  with toggles (Space) and counts, selecting a layer
  lists its annotations in document order, Enter jumps.
  Active layers remembered per document. Always
  private; same offline reserve; anonymous shell none.

## v2.14.0 — 2026-12-20

- B37 Bookmarks + accordion navigation (design approved
  Dec 20, 2026): the navbar is EXPLORE | TOC; EXPLORE is
  an accordion of BOOKMARKS, FILES, NOTES (Joplin
  collections) and HISTORY sections in that order, one
  expanded at a time, section titles boxed between rules
  with no top line over BOOKMARKS, headers pinned while
  the expanded section scrolls between the rules, root
  elements in the leftmost column, single-width glyphs
  (`▸`/`▾` sections and folders, `·` leaf, `●` current,
  `★` bookmarked, `↗` web, `✎` has-docnote, `…` cut
  row). `B` opens EXPLORE at BOOKMARKS, `h` at HISTORY,
  `e` at the last-used section, `t` TOC, Tab cycles the
  two tabs; `j`/`k` walk crosses headers.
- Bookmarks are document identity + user title: final
  URL incl. query, absolute file path, or
  `joplin://note/<id>`, heading-anchor fragment kept
  (default title `Document › Heading`), no snapshot or
  passage reference. `Ctrl+B` in the body opens the
  add/edit dialog (title prefilled, folder picker
  defaulting to the last-used folder, new folder inline,
  Remove when editing); `★` in the status bar when the
  current document is bookmarked; `Ctrl+B` on a selected
  HISTORY/FILES/NOTES entry bookmarks it; in text
  contexts `Ctrl+B` stays cursor-left and the navbar
  page-up alias is dropped (PgUp remains). The same
  document may live in several folders, never twice in
  one (re-adding edits); page-title changes never
  auto-rename. Folders nest (empty kept, root bookmarks
  allowed, sibling names unique case-insensitively);
  `n` new folder, `F2` rename and edit destination,
  `Del` delete with confirmation (non-empty folder
  states its count), `Ctrl+X`/`Ctrl+V` cut/paste move,
  `Alt+↑`/`Alt+↓` reorder, `s` cycles
  manual/title/recently-added (remembered), folders
  above bookmarks. Broken bookmarks stay visible with a
  `⚠` badge; no auto-reattach.
- Storage is one Markdown file,
  `~/.local/share/zogg/bookmarks.md` (`bookmarks_file`
  config): folders as nested headings, bookmarks
  `- [Title](destination)`, external edits picked up on
  open/`r`, unrecognised lines preserved verbatim on
  rewrite; no Joplin backend, no browser import — the
  file is the export. The anonymous shell hides
  BOOKMARKS and NOTES, with no `Ctrl+B` and no star;
  HISTORY and confined FILES remain.
- `/` is find and `?` is help everywhere (the old
  EXPLORE filter/`?`-search split is retired; `S` site
  search remains): `/` searches the expanded section —
  BOOKMARKS across all folders over title, URL/path and
  folder path with breadcrumb results, FILES recursively
  under the current directory (current-directory matches
  first, relative paths), NOTES by Joplin query, HISTORY
  over titles/URLs — live results, Enter loads, Esc
  clears and restores tree and selection.
- All panels (EXPLORE, TOC, docnote sidepanel) scroll
  vertically and horizontally with no scrollbars and no
  edge indicators beyond `…`: vertical by walk and wheel
  over the panel, horizontal by Shift+wheel, horizontal
  wheel, and `Alt+←`/`Alt+→` with panel focus; pan is
  per panel and resets on section change; long rows
  truncate and pan, never wrap.
- Backlog registrations riding this release: B44 PDF
  support and B45 EPUB support (registered Dec 20, 2026,
  undesigned).

## v2.13.4 — 2026-12-19

- Eight quirks (patch queue, Paulo's readings): the
  `All Markdown` virtual collection is removed from the
  Explorer Files root (reversing a B33 design point; the
  tree and `?` recursive filename search remain).
  Scroll position is remembered per document — saved as
  the reader scrolls and when leaving, keyed by document
  identity (URL/path/Joplin note), persisted across
  sessions, restored on reopening by any route
  (history, Explorer, Open dialog, command line,
  relaunch); an explicit anchor/fragment target or a
  passage-reference follow overrides it, a history stop
  keeps its own position, and the anonymous shell
  remembers session-only. In the docnote editor, Left
  at the leftmost edge (Vim insert Left, Vim normal `h`)
  leaves the editor for the main text exactly as it was
  when focus entered — scroll, selection, walk
  position — instead of wrapping to the previous line's
  end; this supersedes Left reselecting a reference
  atom above and Left selecting the Info unit from the
  buffer start (Up still selects it). The docnote panel
  frame title truncates with `…` to the panel width —
  one line, corners intact at any width including
  drag-resize, `▸/▾ DOCNOTE:` prefix preserved, title
  absorbing the cut, control characters collapsed, and
  `▸/▾/…` budgeted at the two cells Windows Terminal
  gives them. An empty note shows `...` instead of
  `Notes…` (display only, never stored). HTML
  conversion: anchors attached to `<table>` tags (the
  Gutenberg footnote tables) survive, so `#anchor`
  links jump to the table; a table whose header cells
  are all empty renders with no header row and no
  header separator, first data row first; HTML tables
  render borderless unless explicitly bordered — no
  border attribute, `border="0"` and no CSS border
  styling all count as borderless, only a positive
  border attribute, visible inline border styling or a
  wikitable/infobox class earns the frame, and native
  Markdown tables keep theirs. The web cache moves to
  a `v3` segment so pages converted before these fixes
  are refetched rather than served stale.

## v2.13.3 — 2026-12-19

- Docnote quirks (patch queue, Paulo's readings): the Info
  fields collapse from the frame title — `╭─ ▸ DOCNOTE:
  <title>` collapsed (note text immediately, no
  separator), `▾` expanded (fields, separator, note) —
  the inner `DOCNOTE Info:` title line removed; clicking
  the arrow/title toggles, as do Enter/Space with the
  frame title selected (Up from the first note line,
  Down returns). Cursor Down exits a selected passage
  reference to the next line even when its label wraps
  (column preserved, highlight cleared; last line stays),
  Vim `j`/`k` likewise. While the docnote editor has
  focus the status bar shows `Esc - Leave editor to
  text` (`Esc - Normal mode` in Vim insert/visual,
  `Esc - Cancel` in a prompt) instead of `b - Back  f -
  Forward`, and `? Help` hides; both return on body
  focus. An unselected reference formats exactly as a
  non-selected body hyperlink (stylesheet `link_text`
  colour/attributes plus resting underline where
  allowed); broken references keep their marking.
  Enter/click highlights exactly the passage — one word,
  a few letters, even one character/symbol, repeated
  occurrences disambiguated by context — never the whole
  line (whole-line only as fallback when the passage
  cannot be located in the rendering). Exiting any
  sidepanel (Esc/`m` docnote, Esc/`h`/`e`/`t` navbar;
  `h` now toggles HISTORY closed like `e`/`t`) focuses
  the main text, never the other panel.

## v2.13.2 — 2026-12-19

- Docnote panel corrections (patch queue, Paulo's readings):
  the Info unit is titled `DOCNOTE Info: (<document URL or
  filepath>)` with a separator line below it, collapsed or
  expanded. Panel expansion: until dragged, the open panel
  expands up to the configured text width when that fits
  right of the text column, else only to the text's right
  edge, never narrower than half the text width even
  overlapping, recomputed on terminal resize; a dragged
  width is respected always across sessions, and
  double-clicking the separator resets to the default rule
  (a pre-existing persisted width other than the old fixed
  42 is read as dragged). Passage references render with
  hyperlink formatting; walking the editor cursor into one
  selects it and does nothing else — only Enter or click
  scrolls the passage to the body middle and highlights it,
  the highlight clearing when the cursor leaves the
  reference; a same-document follow adds no history entry
  (a different document or snapshot view adds exactly one).
- History across sessions fixed: a personalized shell
  account no longer defaults to ephemeral history (only the
  anonymous shared shell does, design B21); EXIT/RESTART now
  save the session as it stands (scroll, history index,
  panel geometry); consecutive duplicate stops left by
  same-document reference clicks collapse on load; URL
  percent-encoding variants (`Apology_(Plato)` /
  `Apology_%28Plato%29`) are one document, no duplicate stop
  on reopen.

## v2.13.1 — 2026-12-19

- Docnote editor redesign (patch queue, Paulo's seven
  readings): passage references are atomic in the editor —
  always rendered `¶ opening words — breadcrumb` as a
  hyperlink, focused or not, never edited as text; the
  cursor reaching one from any side selects it whole,
  scrolls the passage to the vertical middle of the body
  and highlights it; motions step over it, selections take
  it whole or not at all, typing beside it never enters or
  deletes it, only Backspace/Delete remove it as one undo
  step; Enter/click follows; broken references equally
  atomic, reason shown on select, no scroll. Insertion
  lands on a new line immediately above the cursor line,
  on the first typed character or via `Alt+R` in the editor
  (both binding sets; Ctrl+R unchanged), working
  mid-writing with the panel already open and when clicking
  straight into the editor after selecting. Esc ladder:
  editor to body, docnote panel closed, navbar closed,
  Exit dialog (Vim insert-mode and dialog/search/source
  precedences preserved). Panel frame titled
  `DOCNOTE: <title>`; a generated, non-editable, collapsible
  Info unit at the top of the docnote (associated document,
  document hash, created, updated, copyable note location;
  not stored in the note text); bottom bar shows the
  docnote path without title or "NOTE" (Joplin: notebook
  plus note ID).

## v2.13.0 — 2026-12-19

- **B41 — Docnotes and passage references:** the B38
  sidepanel note is the document's docnote, one per
  document identity (final URL exactly, absolute path,
  Joplin note ID), in both notes backends. Selecting a
  passage and opening the panel (`m` or strip click)
  leaves a pending reference, shown in the panel status;
  on first inserted text or paste (Vim: first inserted
  text, `o`/`O`/`p`/`P` included; motions and operators
  never trigger) an own-line
  `<snapshot-hash>#:~:text=[prefix-,]textStart[,textEnd][,-suffix]`
  line inserts as its own paragraph and its own undo
  step, replacing citation-blockquote capture. The
  snapshot of the pinned version is ensured at insertion
  into the docnote's content-addressed snapshot set
  (full SHA-256 of the stored snapshot Markdown,
  converter version in metadata; Joplin resources under
  the Joplin backend). References render compactly as
  `¶ opening words — breadcrumb`, resolve against the
  snapshot by hash only through a rebuildable
  hash-to-snapshot index across both backends (orphans
  and copied references link; broken references render
  dimmed with their reason), are walkable, and follow by
  Enter or click: the live document only when its hash
  still matches, otherwise the marked snapshot view with
  the changed-source flag and a route to live;
  same-document follows scroll and highlight without
  reloading, the highlight persists until navigation,
  and back restores the docnote cursor and panel state.
  Matching is exact and case-sensitive over a plain-text
  extraction of the snapshot with a span map into the
  rendering; fragment generation percent-encodes
  delimiters, caps snippets at whole words, and adds
  prefix/suffix only until unique.
- **Storage naming:** the default filesystem store is
  `~/.local/share/zogg/docnotes/`; snapshot files are
  `SNAPSHOT-<16 uppercase hex>`, no extension, created
  read-only (0444). No migration: the old `notes/` store
  and lowercase snapshot form are not looked at. Joplin
  backend, config key names and the panel label are
  unchanged.

## v2.12.2 — 2026-12-18

- **Tab corner, again:** a closed tab's right wall at the
  junction row was `┤`, leaving a vertical stub below the
  junction (Paulo's TOC screenshot; the same defect class
  as the EXPLORE corner). It is now `┴` while the panel
  top border runs right from it, for every tab, selected
  or not, at wide/exact/narrower-than-tabs panel widths.
- **No `..` in EXPLORE:** the previous-directory entry is
  removed; there is no going up beyond the provided
  Files/named root — the root is the top of its tree.
- **Walkable context:** leaving the body to the left
  lands on each navbar tab's context — EXPLORE on the
  current document (tree expanded to reveal it, selected
  and scrolled into view, filesystem and Joplin alike),
  TOC on the current section, HISTORY on the current
  stop. Switching tabs keeps each tab's selection.
- **BACK/FORWARD on the breadcrumb line**, aligned to
  the screen's left edge; no dedicated row while the bar
  shows (headingless documents keep the row). The
  breadcrumb chain shifts right past the buttons when
  the margin is too narrow for both.
- **Joplin/live defects:** typing `o` (or `q`/`i`/Delete)
  in the EXPLORE filter/search input types instead of
  firing the global shortcut — the input owns the
  keyboard, paste included. The snapshot resource is
  attached recognisably via a hidden `:/<id>` reference
  in the note body, so it lists among the note's
  resources; the editor still shows only user text.
  Zogg-note lookup/cache rebuild scans the `Zogg/Notes`
  folder and the tag endpoint instead of depending on
  `tag:zogg-note` search indexing. A Files root of
  `/tmp` no longer sticks loading: extensionless FIFOs
  are never opened for sniffing, and directories are
  not probed with ReadDir during listing.
- **Joplin periodic sync:** `joplin server start` does
  not sync (no server sync option in the CLI), so a
  systemd timer (`scripts/zogg-joplin-sync.*`) stops
  the API service every 15 minutes, syncs the dedicated
  profile, and restarts the service — always, even on
  sync failure. API downtime is the sync duration;
  notes drafts wait in the outbox meanwhile.

## v2.12.1 — 2026-12-18

- **One navbar semantics (B33 correction):** HISTORY,
  EXPLORE and TOC now behave alike wrt document loading
  in the body. The cursor walks entries without loading
  anything — selecting a directory (or any entry) never
  changes the text body area; Enter on a document loads
  it as a history stop and focuses the body; Enter on a
  directory/notebook/collection expands or collapses
  it in place; Right leaves the navbar for the body,
  Left walks toward BACK/FORWARD; Esc returns focus to
  the body. The B33 preview-on-selection-move model is
  removed. `l`/`h` keep the EXPLORE tree walk; single
  click selects only, double-click loads, glyph click
  toggles expansion.
- **Tab order and shortcut:** tabs are HISTORY |
  EXPLORE | TOC (EXPLORE middle, TOC rightmost; Tab
  cycling, mouse mapping and junction geometry follow).
  Lowercase `e` opens EXPLORE with the e underlined,
  like `h`/`t`; no shortcut opens an external editor
  (the `e` editor handoff is gone; uppercase `E` stays
  expand-all-folds). The tab junction's bottom-right
  corner now closes into the panel border in one
  aligned corner for every showing tab and panel width.
- **Old file listing disabled:** glow's flat listing is
  no longer accessed or opened in any way. Startup with
  no document opens EXPLORE over an empty body (a start
  directory's `index.md`/`README.md` still opens);
  Back at the oldest stop, Delete, and a cancelled
  startup load land in EXPLORE; no listing search runs
  at startup. `All Markdown` remains a collection
  inside EXPLORE. Shell confinement and the anonymous
  shell (confined Files, no Joplin) are unchanged.

## v2.12.0 — 2026-12-18

- **B33 — Navbar file explorer tab:** a third `EXPLORE`
  box tab beside `HISTORY` and `TOC` (Tab cycles the
  three), one virtual-explorer engine over providers.
  Moving the selection previews the document in the body
  after a short debounce without a history stop; Enter
  commits it to history and focuses the body; Esc
  abandons the preview and restores the previous
  document. The filesystem provider starts at the
  current document's directory (shell mode confined to
  `shell_root` by canonical path), is a real directory
  tree with the old flat listing kept as an
  `All Markdown` collection, and shows directories plus
  previewable files only by default (Markdown,
  HTML/XHTML, text/code/config/data, images;
  extensionless text sniffed), unsupported files hidden
  behind a dimmed count and the `u` toggle. `/` filters
  the current collection, `?` searches filenames
  recursively, `s` cycles name/updated/size sorting
  (remembered per provider), `.` toggles hidden entries
  (gitignored dimmed when shown), `r` refreshes.
  Symlinked directories are followed with cycle
  detection; broken symlinks and unreadable directories
  stay visible with an error badge. The navbar width is
  drag-resizable and remembered across tabs. Extra
  named roots via `explorer_roots`. Phase 1 is
  navigation/read-only.
- **B34 — Joplin TUI client:** when a Joplin Data API
  token is configured (`joplin_api_url`, localhost by
  default; `joplin_token_file` or `ZOGG_JOPLIN_TOKEN` —
  never the token in the config file), EXPLORE gains a
  `Joplin` root: `Notebooks` and `Tags` trees plus
  `Recent`, `Todos`, `Search`, `Conflicts`, and
  `Trash` collections, notes newest-updated first with
  a title/created/updated sort toggle, todo/conflict/
  trash/encryption/attachment badges, and notebook
  context in virtual collections. `?` runs Joplin
  query search; results carry notebook and snippet.
  Note identity is `joplin://note/<id>` (collection is
  context, kept in history/session); internal `:/<id>`
  links open in zogg, embedded images render through
  the sixel path, other attachments sit in an
  expandable `Attachments` collection and in page info
  (Enter downloads). Browsing is read-only; Joplin is
  disabled in the anonymous shell account. Zogg talks
  only to the Data API of a dedicated Joplin profile
  running `joplin server start` as an external service
  — no sync-folder writes, no profile database access.
- **B34 — Joplin-backed zogg notes:** `notes_backend:
  auto|filesystem|joplin` (default `auto`: configured
  Joplin wins). New sidepanel notes are created in
  Joplin's `Zogg/Notes` notebook (auto-created, tagged
  `zogg-note`, `source_url` for web sources, hidden
  metadata block with source identity/hash history/
  snapshot reference; the editor shows only the user's
  text). Lookup checks Joplin first, then an existing
  filesystem note, which still opens locally; migration
  is never automatic. Source snapshots are Markdown
  resources on the note. Autosave is a debounced API
  update with a local outbox when Joplin is unreachable
  and a reload/overwrite/keep-both choice when the
  note changed elsewhere — never a silent overwrite.
  `M` opens EXPLORE at `Joplin/Notebooks/Zogg/Notes`
  under the Joplin backend; explicit deletion
  (Ctrl+Alt+D in the panel) moves the note to Joplin's
  trash. Reading an ordinary Joplin note, the panel
  creates a separate `Zogg/Notes` study note; on a zogg
  note itself it edits that note directly, provenance
  preserved.

## v2.11.0 — 2026-12-18

- **B40 — Notes editor keybindings:** the notes editor
  gains a shared selection + undo/redo core (typing
  coalesces into word-sized undo steps) under two
  binding sets, selected by `notes_editor_keys`:
  `msedit` (default — Shift-selection, Ctrl+A/X/C/V,
  Ctrl+Z/Y, Ctrl+F/H find/replace in the note, Ctrl+G
  go to line, Esc to body focus) and `vim` (normal /
  insert / visual subset: `hjkl w b e 0 $ gg G`,
  `d`/`c`/`y` operators with motions incl. `dd`/`yy`,
  `x`, `p`, `u`/`Ctrl+R`, `i a A o O`, `/` search with
  `n`/`N`; Esc layers insert → normal → body focus;
  opening starts in normal mode over existing content,
  insert on an empty note). Ctrl+C/X act on the
  selection only. The panel header becomes a status
  line at the bottom of the editor box: NOTES, note
  filename, saved/saving, source-changed flag, Vim mode.
- **Notes panel collapsed when no note exists:** an
  unnoted document never presents an empty editor,
  whatever open state was remembered; creating a note
  requires explicitly uncollapsing (`m`, edge tab, or
  citation capture). A noted document applies the
  remembered state.
- **Note storage as directory:** the mirrored path for
  a noted document is now a directory and the note
  file inside it is named by page title — e.g.
  `web/https/www.gutenberg.org/cache/epub/1497/pg1497-images.html/The Republic.md`
  — with snapshots beside it in the same directory.
  Title sanitised, filename stable after creation. No
  migration from the v2.10.0 layout; old-layout files
  are ignored, never deleted.

## v2.10.0 — 2026-12-18

- **B38 — Notepad sidebar:** `m` opens a right-hand notes
  panel with a real multi-line editor (type where the box
  is, shortcuts mute while typing, paste, click to place
  cursor, wrap); `Esc` returns focus to the body, `m` again
  or the collapsed `<` edge tab collapses it; width and
  collapsed state remembered, drag border resizes; the
  panel takes the right margin first, then the text column
  shrinks/reflows, overlay only below a minimum width.
  One continuous note per document/URL, autosaved
  (saved/saving mark and note filename in the header, file
  created on first character typed), stored centrally under
  `~/.local/share/zogg/notes/` (`notes_dir` override) in a
  mirrored layout — `web/<scheme>/<host>/<path>.md`,
  `file/<absolute path>.md` — with reversible
  percent-encoding (no collisions), query suffix as in the
  web cache, frontmatter provenance (title, canonical
  source — final URL exactly, query kept, fragment
  stripped — created/updated, source hash, first/last
  seen, hash history) and a snapshot of the source
  Markdown as displayed, taken on note creation, citation
  capture and changed source. Changed source flags panel
  and index, no fork; moved file / redirected URL offers
  reattach by content hash; deleted source keeps its note.
  `m` with a body selection captures it as a blockquote
  citation under the current heading breadcrumb. `M` opens
  the generated `index.md`, newest-updated first,
  source-missing marked. Pinned sidenotes fall back to
  tooltips while the panel is open. Generic right-sidebar
  container for a future B29 tab; only NOTES, no tab chrome.
- **`shell_anonymous` config (default false):** anonymous
  shell access is optional and off by default; set true
  only in a shared account's config (with sshd none-auth)
  to declare it anonymous — notes are then disabled. A
  shell account without it is personalized: own home, own
  notes, notes enabled.
- **BACK/FORWARD placement correction:** the buttons stand
  on their own row at the top-left edge, above the navbar,
  not on the breadcrumb bar; pair left-aligned, one blank
  cell between, only the FORWARD text right-aligned inside
  its button; the buttons themselves never move right.

## v2.9.10 — 2026-12-18

- **BACK/FORWARD alignment correction:** the pair is
  left-aligned on the breadcrumb line; only the text
  inside the FORWARD button is right-aligned within the
  button. v2.9.9 anchored the pair right — wrong reading.
- **Site-search panel typing inline:** typing with the
  panel box selected focuses it and types into the box;
  shortcuts mute, `S` included — it no longer opens the
  dialog instead of typing. `S` opens the dialog when
  the box is not selected.
- **Stale near-empty web cache:** a cached conversion
  that is near-empty (HN at 28 bytes, title only, from
  before the v2.9.8 fallback) refetches and reconverts
  instead of serving as-is; on fetch failure the cache
  still serves.
- **Search input reverse bleed:** selection reverse
  video covers only the panel field's text area, never
  its pill frame.
- **`--no-cache` CLI option:** run with no cache — web
  pages, search-form sidecars, mermaid diagrams and
  images are neither read nor written.
- **Layout tables borderless:** tables with no visible
  borders in the source HTML (border="0", presentation
  role, layout attributes, e.g. Hacker News) render
  without borders, same spacing, spaces instead of box
  characters. Data tables keep their frame.

## v2.9.9 — 2026-12-18

- **BACK/FORWARD spacing:** the pair stands at the right
  end of the breadcrumb line, one blank cell between the
  buttons, `FORWARD >` right-aligned to the text
  column's right edge; equal size, dimmed reverse
  unselected, hidden with no stop behind them, slots
  stable when one hides. Click and walk geometry follow;
  the breadcrumb chain compresses left of the buttons.
- **Site-search panel typing:** Enter or click focuses
  the in-page search box — shortcuts mute, letters type
  into the box, Enter submits, Esc leaves focus
  (discarding the draft). `S` still opens the dialog
  from anywhere; the panel stays chrome, excluded from
  search, copy and source.
- **Code-block background straight edge:** tabs in code
  expand to 8-cell stops before wrap/padding/background
  fill. They were counted as zero cells by every width
  computation while the terminal expanded them to the
  next 8-column stop, so tabbed lines (Rosetta Code)
  painted wider than measured and the background's
  right edge came out ragged, worse when panned.
- **Horizontal pan chrome:** no corner frame while
  panned (`hoff > 0`); left edge markers paint at the
  visible left edge of the text area — right of the
  navbar, where they used to hide — on lines actually
  clipped there, mirroring the right markers.
- **PgUp/PgDn in the navbar:** while walking the navbar
  they page its entries by one panel-full, not the body;
  in the body they page the body as before.

## v2.9.8 — 2026-12-18

- **History across sessions:** an explicit file/URL start
  (or a directory index/README root) loads the saved
  history stack and appends the loaded document after the
  saved index, truncating forward stops; reopening the
  saved current document adds no duplicate, a fragment
  appends an anchor stop, a failed load leaves the saved
  stack untouched, and piped input neither adds a stop
  nor clobbers. Independent of the resume switch;
  memory persistence still reads/writes nothing.
- **In-page site-search panel:** a non-collapsible panel
  at the top of the page, inside the text body, scrolling
  with the page — display-only pill search box (host or
  last query, walkable/clickable into the `S` dialog) and
  the `S` message, replacing the breadcrumb message.
  Chrome only: excluded from source, copy, search, folds,
  TOC and page-info. GET forms only.
- **Readability empty fallback:** extraction or any
  conversion rendering only a sliver of a substantial
  page drops to the full-page render (Hacker News came
  up empty; its stories now render).
- **BACK/FORWARD buttons:** `< BACK` and `FORWARD >`,
  equal size, first letters underlined, dimmed reverse
  video unselected, hidden with no stop behind them;
  `b`/`f` shortcuts. `(ESC)` removed: Esc opens the exit
  dialog and closes it there.

## v2.9.7 — 2026-12-18

- **TOC selection focus:** selecting a TOC section
  (Enter or click) moves the focus to the document body
  in that section, cursor on its first visible stop.
- **Selection performance:** text selection paints as a
  View overlay over the visible rows instead of
  restyling the whole document per drag motion —
  ~182 ms to ~2.2 ms a motion on Gutenberg pg1497
  (24,259 lines). Copy-on-release likewise builds plain
  text per needed line.
- **PREVIOUS/(ESC) styling:** one reverse-video cell
  right of PREVIOUS; the key hint is `(ESC)`, dimmed.

## v2.9.6 — 2026-12-18

- **Navbar tab styling:** the unselected HISTORY/TOC tab
  is dim; each tab's first letter — the focus key, H or
  T — is underlined.
- **Collapsed navbar:** no vertical box; only a vertical
  line with the `>` handle beside it.

## v2.9.5 — 2026-12-18

- **Code block background corner:** the bottom-left cell
  of a code block no longer drops off the background —
  chroma's `\x1b[0m` reset is now followed by the ground
  re-application, like `\x1b[m` already was.
- **Selected navbar tab title full white** (explicit
  `#ffffff`, bold).
- **Navbar entry tab:** entering the navbar from the body
  lands on the last-used tab, not always TOC; `t` opens
  the navbar on TOC, `h` on HISTORY.
- **Search-form detection generalised:** search words in
  form/input name, id, class, placeholder, aria-label or
  title, query-ish parameter names, search-ish action
  paths and Search/Go submit buttons all count;
  login/subscribe/password/email forms are rejected;
  hidden fields are carried into the search URL. A page
  cached before site search existed (no sidecar) is
  refetched once for detection — gutenberg.org's Quick
  search was undetected from such a cache entry.

## v2.9.4 — 2026-12-18

- **Source view always Markdown:** view source shows the
  Markdown source, never the document source — a local
  HTML/XHTML file shows its converted Markdown (reconverted
  fresh, edits included), as a web page always did.
- **Site search dialog input:** pill frame, horizontally
  scrollable like the Open dialog; the input text area is
  reverse video in both dialogs.
- **Navbar entry section:** entering the navbar from the
  body lands the walk on the section where the cursor was
  (a header's fold icon lands on that header's TOC entry),
  not the viewport top's section.

## v2.9.3 — 2026-12-18

- **Open local HTML/XHTML files:** `.html`/`.htm`/`.xhtml`
  open through the same conversion route as web pages
  (native converter by default, external converter wins,
  empty `html_converter` refuses) in the file listing and
  the Open dialog, and likewise as a followed link, start
  document or print argument. Relative destinations stay
  relative; view source shows the original HTML.
- **SSH deep-linking:** a `-c` command request is accepted
  only as a single http(s) URL (still subject to
  `shell_web`) or an existing path inside the served
  root, shell mode forced, deep link winning over
  `shell_start`; everything else keeps the browse-only
  refusal. Paths outside the served root and `file://`
  URLs are refused in shell mode everywhere — deep links,
  followed links and the Open dialog alike.
- **RESTART in Exit dialog:** shell mode's dialog is
  EXIT/RESTART/STAY; RESTART exits 75, EXIT 0, and
  `scripts/zogg-shell.sh` is the documented login-shell
  wrapper loop that restarts on 75 (new binary, same ssh
  connection) and disconnects on any other code.
  Deploying it as the account shell is an operator step.
- **Navbar box tabs:** HISTORY/TOC are left-aligned
  square-corner box tabs attached to the panel, no longer
  walkable; `h` opens the history panel, Tab toggles
  panels (`[`/`]` kept as an alias), BACK renamed
  PREVIOUS and CONTENTS renamed TOC. Walk order is
  PREVIOUS <-> panel entries <-> document body.

## v2.9.2 — 2026-12-17

- **Image hole persists:** sixel clear and full frame
  repaint are one atomic raw write on both exits
  (zoom→dialog and dialog→text), forcing the text back
  instead of leaving a blank hole until scroll.
- **Zoom frame:** zoom view has the frame around the
  maximised image, image inside the frame; exiting zoom
  returns to the image dialog overlaying the text.
- **BACK button refinement:** reverse video normally,
  un-reversed when selected, hidden when no previous
  page; `( ESC )` is plain text outside the button,
  not part of walk/selection.
- **Site search message:** after load, the unpopulated
  breadcrumb line shows "Site search is available.
  Press 'S' to enter search term(s)."; it disappears
  once breadcrumbs populate and returns only on reload.

## v2.9.1 — 2026-12-17

- **Image zoom fills screen:** `z` zoom resizes to fill
  the screen keeping aspect ratio, upscaling small
  images.
- **Hole after image dialog closes:** the sixel erase
  and full repaint are sequenced (erase, then heal
  repaint on the next sync) instead of racing in one
  batch, so closing no longer leaves blank text until
  scroll.
- **BACK button styling:** reverse video, not
  underlined, labelled `< BACK ( ESC )`.
- **Underline crosses image dialog:** the modal splice
  resets underline before the inserted box.

## v2.9.0 — 2026-12-17

- **B30 navbar history tab + BACK button:** HISTORY |
  CONTENTS tabs across the navbar top, walkable links,
  click or `[`/`]` switches, `h` opens history (it no
  longer unloads to the listing; Delete still does).
  Entries newest first, current stop marked, forward
  stops dimmed, title labels with `title › heading` for
  anchor stops; Enter/click jumps restoring
  scroll/selection/folds. BACK button top-left on the
  breadcrumb line, walkable; walk order BACK <->
  HISTORY (up/down history) <-> CONTENTS (up/down TOC)
  <-> document body. Shell/ephemeral shows session
  history.
- **B32 site search:** search forms detected in fetched
  HTML (GET, text/search input, `role=search`
  preferred); `S` opens a dialog submitting to the
  site's own search as a history stop, query remembered
  per site and prefilled, status-bar hint when
  available; POST-only forms reported unsupported.
  Open-dialog templates `w: term` (Wikipedia) and
  `r: term` (Rosetta Code), configurable via
  `search_templates`.
- **Readability list-heavy pages:** extraction keeping
  under a fifth of a link-rich page's text and links
  (Rosetta Code category: intro only) falls back to the
  full page minus chrome, keeping subcategory/page
  lists.
- **Large-document performance:** selection moves no
  longer restyle/re-wrap the whole document (refresh
  cache; selection paints as a View overlay —
  `viewport.SetContent` alone was ~85 ms on the
  22k-line Gutenberg pg45304); anchor resolution
  indexed instead of O(anchors × lines); one plain map
  per fold derivation instead of per foldable; pan
  fast path; binary-search current section. Measured
  on pg45304: selection+view ~118 ms → ~3 ms.
- **Esc in the file listing** returns to the last open
  document, restoring its stop; with none it stays in
  the listing (no longer opens the exit dialog; `q`
  still does).

## v2.8.3 — 2026-12-17

- **Image overlay frame:** clicking/Enter on an image
  placeholder loads the image in a centred bordered
  frame overlaying the text, scrolling blocked while
  visible; Enter/Esc/click closes (sixel cleared, text
  restored); `z` zooms full-screen centred, `z`/Esc
  returns to the frame. Replaces in-flow thumbnail
  painting. `show_images: true` preloads images so the
  frame opens at once.

## v2.8.2 — 2026-12-17

- **Sixel render artifacts fixed:** the root model is
  the sole sixel painter and tracks painted rectangles;
  stale copies are cleared on scroll, navigation,
  dialog and off-screen before repainting exactly once
  at the reserved position. Partially visible
  thumbnails are not painted, unchanged image rows are
  not re-emitted, and image sizing uses the real
  terminal cell size (CSI 16t probe, `ZOGG_CELL_SIZE`
  override, 10x20 fallback).

## v2.8.1 — 2026-12-17

- **Sixel thumbnail persistence:** loaded thumbnails
  (and full-screen images) are re-painted deferred past
  every frame, so the renderer's repaint no longer
  clears them in Windows Terminal over ssh.

## v2.8.0 — 2026-12-17

- **B28 inline images (sixel):** capability probe (DA1
  attribute 4, `ZOGG_SIXEL` override). Images hide
  behind a clickable placeholder by default
  (`show_images: false`); click/Enter loads a thumbnail
  into the document flow (scaled to the text width,
  height capped, alt line below), click/Enter again
  opens full-screen, Esc returns. `show_images: true`
  displays thumbnails immediately. Local and remote
  (fetched/cached) PNG/JPEG/GIF/WebP; shell confinement,
  remote only with `shell_web`; SVG stays alt text.
  Without sixel, alt-text rendering is unchanged.
- **B8 sidenotes:** `[^label]` definitions plus
  `[&label]`/`[&>right]`/`[&<left]` aliases. Notes hide
  behind a walkable marker; walk/mouseover shows a
  tooltip overlay with a pin — pinned notes attach to
  the margin for the session, stacking without overlap.
  Config `sidenotes: tooltip | pinned | endnotes`
  (default tooltip); notes hide with collapsed sections.

## v2.7.7 — 2026-12-16

- **Code-span links render as links:** on MDN,
  [`input`](url) and [`options` Optional](url) rendered
  as literal Markdown. A `zogg-anchor` marker comment
  glued to the line start opened a raw HTML block in
  the parser; markers are now stripped from prose at
  render time (anchor targets still resolve). The code
  span keeps its styling and the whole span is walkable.

## v2.7.6 — 2026-12-16

- **Fragment links restored after external conversion:**
  mdream's minimal preset strips fragment-only links and
  their targets (IEP's table of contents arrived as a
  plain numbered list). External-converter output is now
  repaired from the fetched HTML — whole-item TOC
  entries re-wrapped as links, anchor markers planted
  on target headings. Web cache layout gained a `v2`
  segment so pre-fix entries are not served.
- **URL+anchor opens at the anchor:** a URL argument
  with a fragment (`.../justwar/#H4`) arms the pending
  anchor, loads the bare URL, and lands on the anchor
  as an anchor history stop.

## v2.7.5 — 2026-12-16

- **Original H1 preserved:** native conversion lifts the
  page's actual `<h1>` node, markup and links intact,
  instead of synthesising a heading from title metadata
  (v2.7.4); the title arbitrates against a preceding
  site-title `<h1>`, and synthesis is only the fallback
  when the page has no `<h1>`.
- **Same-document hash links jump:** fragment targets
  (`<a name>`, heading ids, referenced `id`s — IEP `#H4`,
  Wikipedia cite notes) survive conversion as anchor
  markers and resolve in the pager beside heading slugs;
  a hash link spelled as the page's own absolute URL
  jumps in place as an anchor history stop.

## v2.7.4 — 2026-12-16

- **B27 page info dialog:** `i` opens PAGE INFO — title,
  source (clickable URL for web pages, root-relative path
  for files, full path never shown), lines, chars, words,
  reading time, headings, links internal/external,
  modified/fetched time, conversion route for web pages.
  Source row click or Enter copies it with confirmation;
  single CLOSE button; Esc/`i` closes. In the listing,
  `i` shows root info (directory, file count, total size).
- **Page H1 in native conversion:** converted documents
  open with the page H1 as a `#` heading, reinserted from
  title metadata when readability drops it (Wikipedia
  firstHeading); never duplicated.

## v2.7.3 — 2026-12-16

- **Code block padding:** 1-char padding all around code
  blocks — blank line above and below, one space either
  side — background-coloured where a background is set
  (glamour fork v2.2.10).
- **Collapsed indicator always visible:** a collapsed
  section/paragraph shows its `+` indicator at rest, not
  only under the walk; unfolded regions keep the hidden
  indicator.
- **Remote cite-anchor URLs:** fragment-only links on a
  remote page resolve against the full final article URL,
  not the host alone (`https://en.wikipedia.org#cite_note-…`
  kept the article path now).
- **Open dialog artifacts:** dotted horizontal lines no
  longer extend right from the dialog — the modal splice
  replayed a link underline closed inside the box across
  the rest of the row.
- **Open dialog protocol-less host:** `en.wikipedia.org`
  needs no scheme; when no file by that name exists it
  loads as a web page with `http://` added. Shell
  confinement and `shell_web` gating respected.
- **HTML infobox tables:** native conversion turns a
  Wikipedia infobox into a Markdown table instead of
  run-together label/value lines, and alt-less images get
  a readable alt (title or filename) instead of bare URL
  text.

## v2.7.2 — 2026-12-16

- **Code background on every line:** a plain fence is one
  chroma token, so its SGR was emitted once for the whole
  block and lines after the first rendered on the default
  ground in the SSH shell rendering, losing the background
  entirely under horizontal panning. The fill now
  re-asserts the ground and carried SGR state at every
  line start (glamour fork v2.2.9).

## v2.7.1 — 2026-12-16

- **Code block frame removed, background complete:** the
  v2.7.0 rounded frame is gone; a stylesheet background
  fills every cell of every code line to the block width,
  unbroken across resets and under horizontal panning
  (glamour fork v2.2.8).
- **Internal-anchor links in code blocks walkable:**
  reference-definition labels in a code block pointing at
  `#section` now render as links and join the walk, like
  external destinations already did.

## v2.7.0 — 2026-12-16

- **B24 native HTML conversion:** HTML pages convert in-process
  (Mozilla Readability extraction via readeck/go-readability,
  then html-to-markdown) when `html_converter` is unset or
  `"native"`; an external converter command still wins when
  configured, `""` disables HTML loading. Readability falls
  back to full-page conversion when extraction yields too
  little; frontmatter carries title/byline/source. Available in
  shell mode whenever `shell_web` is on. No Node/mdream needed.
- **B25 compile-time lexer subset:** `-tags zogg_minimal_lexers`
  builds with a curated chroma lexer subset (yaml, json, toml,
  ini, xml, go, python, bash, markdown, diff, sql, rust, c, cpp,
  java, javascript, typescript, html, css, dockerfile,
  makefile) instead of the full registry, for small/embedded
  systems; default build unchanged. Glamour fork v2.2.7.
- **Code block framed panel:** a code block with a stylesheet
  background renders as a rounded-corner framed box filled with
  that background to the frame, extending to the text body
  width (fork v2.2.7).
- **Reference definitions after a code block** render invisible
  again and their labels are linkable, internal `#anchor`
  destinations included. Root cause: a footnote-style line
  elsewhere in the document poisoned the definitions block
  appended to each render segment; only valid definitions are
  collected now, and anchor-destination extra links are located
  in the rendered text.
- **Source tree cleanup:** all Go source moved under `src/`
  (`src/` main package, `src/ui`, `src/utils`); build with
  `go build -o zogg ./src`.
- **CHANGELOG.md** added, retroactive to v1.2.0, with the
  standing rule to update it at every release.

## v2.6.2 — 2026-12-16

- Code block `background_color` (outer and
  `chroma.background`) now reaches the render: chroma's
  terminal formatters clear the Background token, so the fork
  (v2.2.6) propagates the effective background into every token
  entry. Stylesheet hex colours render truecolor
  (`terminal16m`) instead of quantised to 256 colours.

## v2.6.1 — 2026-12-16

- Fold stops no longer land mid-table/mid-list and cannot get
  stuck uncollapsible: table lines align structurally to their
  source row in the source map (a details answer repeating a
  table's wording previously stole the alignment pointer).
- Walked links in table cells show the reverse-video highlight
  (fragment offsets recomputed in display coordinates).
- Paragraph collapse affects only the current paragraph,
  superseding the v2.5.1 collapse-to-section-end semantics.
- `code_block` style observed when no external renderer handles
  the fence (mermaid exempt); new style option
  `"wrap": "body" | "wide" | "none"` (default `none`),
  continuations marked `↳ `, newlines respected, left edge
  aligned with the text body (fork v2.2.5).

## v2.6.0 — 2026-12-16

- **B23 wikilinks:** `[[target]]`, `[[target|display]]`,
  `[[target#heading]]`, `[[#heading]]`, `![[file]]` embeds as
  walkable links; resolution relative to the document, then
  directory-tree search by basename; broken targets report on
  follow.
- F5 and Ctrl+R reload, same as `r`.
- `README.md` loads by default as history root, `index.md`
  taking priority.
- Open dialog input in a pill box, fixed width, horizontal
  scrolling instead of expanding with the string.
- Fold keys: C/E collapse/expand all document folds; Z/X
  collapse/expand at the selected header level within the
  parent section only, children untouched.
- Stylesheet `"link": {"underline": false}` removes the resting
  link underline.

## v2.5.1 — 2026-12-14

- Inline `<details>` inside list items fold; summary as fold
  line, numbering intact (fork v2.2.4 list-item paragraph
  separation).
- View-source entry lands at the rendered position (source-map
  alignment window capped; repeated boilerplate no longer drags
  the pointer to the document end).
- Fold icons `-` unfolded / `+` folded.
- Collapsing a header groups child sections while each child
  keeps its own fold state (`z` excepted).
- Paragraphs are foldable.
- Collapsed regions carry only a separator line below; the
  v2.5.0 box removed.

## v2.5.0 — 2026-12-14

- **B2 collapsible sections:** every heading and
  `<details>`/`<summary>` region folds; hidden fold indicator
  as a walk stop (reverse video when selected), Enter/click
  toggles, `x`/`z` expand/collapse inside/below, `X`/`Z`
  document-wide (later remapped, v2.6.0), hidden-line count,
  navbar `-` on folded sections, navigation into folded content
  reveals it, copy takes full collapsed contents,
  `persist_folds` config for cross-session fold state.

## v2.4.8 — 2026-12-14

- Wide tables left-aligned with the text body, extending right
  only.
- Source view wraps long lines to the text width with exact
  selection/copy across wrap boundaries; search wrap-aware.
- View-source entry scrolls to roughly the rendered position.

## v2.4.7 — 2026-12-14

- Text selection/copy in source view; each view keeps its own
  selection.
- Corner frame no longer drawn in source view.
- Externally rendered diagrams ignore the `code_block` style.
- Wide tables (header would shorten) render wider than the text
  column, up to the terminal width.

## v2.4.6 — 2026-12-13

- `index.md` in the start directory loads as history root;
  startup precedence: resumed history → `index.md` → file
  browser.
- Paste (Shift+Insert/bracketed) works in dialog and search
  inputs.
- Navbar title `TABLE OF CONTENTS` in bold caps with an empty
  line below.
- Corner frame at the text body's top-left, fading arms.
- Dialog button reverse video covers the interior only, not the
  frame.

## v2.4.5 — 2026-12-13

- Default terminal colour, bold: TABLE OF CONTENTS title,
  navbar mouseover, open/close arrow, nearest breadcrumb and
  uppercase headers no longer force white; stylesheet colours
  still win.
- Dialog redesign: rounded frame, title centred in CAPS in the
  top border, equal-width centred buttons, underlined shortcut
  letters, no help text, Esc closes, terminal default colours.
  One EXIT/STAY exit dialog in both modes; Esc in the file
  listing opens it.

## v2.4.4 — 2026-12-13

- Logo in explicit RGB `#000000` on `#ffffff` (palette black
  rendered amber in some terminal themes; v2.4.3 not accepted).

## v2.4.3 — 2026-12-13

- Logo black on brightest white (palette colours; superseded by
  v2.4.4).

## v2.4.2 — 2026-12-12

- Partial revert of v2.4.1 (not accepted): search autocomplete
  dropdown and `< QUIT >` buttons removed; breadcrumb
  underline-only-hyperlinked-text kept.
- Open dialog gains the autocomplete dropdown: up to 6
  completions (history first, then filesystem), Tab completes,
  never automatic.

## v2.4.1 — 2026-12-12

- Dialog buttons, in-page search dropdown, breadcrumb separator
  not underlined. Not accepted; see v2.4.2.

## v2.4.0 — 2026-12-12

- **B22 Open dialog:** `o` opens a modal taking a file path,
  URL or `#anchor`, with history recall; URLs sanitised
  (≤2048 chars, RFC 3986, http/https, host required), rejected
  with a reason, never fetched.

## v2.3.3 — 2026-12-12

- Save As and exit confirmation become centred modal dialogs.

## v2.3.2 — 2026-12-12

- **B21 ephemeral session history:** `session_persistence:
  memory` keeps history in RAM only; the shell-mode default.
- File listing populated on every start (empty after resuming
  into a document, fixed).

## v2.3.1 — 2026-12-12

- Any invocation carrying `-c` refused browse-only regardless
  of argv0 (sshd command form).

## v2.3.0 — 2026-12-12

- **B10 source copy:** Shift-release or `Y` copies a selection's
  Markdown source, structurally mapped (fenced blocks whole,
  table rows verbatim).
- **B17 SSH login shell:** browse-only login shell under sshd,
  confined `shell_root`, editor/Save As disabled, `shell_web`
  and `shell_renderers` opt-ins, exit confirmation, no
  print-on-exit.
- **B15 in-page search:** `/` incremental smart-case search,
  `n`/`N`, status `3/17`, source-view search, paste support
  (v2.4.6).

## v2.2.0 — 2026-12-12

- **B16 Save As:** `s` writes the document as source Markdown
  or rendered text (colour escapes stripped only, every textual
  element preserved), overwrite confirmation.
- Breadcrumb adjustments: CAPS nearest heading, heading and
  breadcrumb never together, nearest carries heading
  indentation, ancestors underlined with hover.

## v2.1.1 — 2026-12-12

- Breadcrumb left-aligned to the text body, navbar title
  centred, hover marks, underline on hyperlinked text only,
  empty line under the breadcrumb.

## v2.1.0 — 2026-12-12

- **B12 breadcrumb bar:** frozen top row with the heading chain
  governing the visible text, nearest first, ancestors dimmed,
  underlined, clickable, middle-cut to fit.
- Navbar title and marks; reverse-video logo (later RGB).
- `GLOW_` environment fallback dropped.

## v2.0.0 — 2026-12-12

- **B18 rename glowex → zogg** (tribute to CMU's 1972 ZOG frame
  hypertext system): binary, repo, module, config and caches
  renamed, first-run migration from the glow-era directories,
  old directories untouched as rollback. No shim.

## v1.10.0 — 2026-12-12 (as glowex)

- External renderers (HTML converter, mermaid) accept full
  command lines; configurable timeouts
  (`html_converter_timeout`, `mermaid_renderer_timeout`).
- Loading spinner in the status bar with Esc-to-cancel for web
  fetch/conversion, reload, startup URL, session restore and
  rendering.
- **B19 view source:** `v` toggles rendered ↔ Markdown as
  authored.
- **B20 print location on exit:** quitting prints the current
  path/URL (with `#fragment`) to stdout;
  `print_location_on_exit` config.

## v1.9.3 — 2026-12-09

- Navbar details: Left pans before entering the panel,
  `<`/`>` handles not underlined, handle inside the box.

## v1.9.2 — 2026-12-09

- Navbar fixes: stylesheet `heading.upper` honoured at every
  level (anchors/TOC for H2–H6 restored), separation column,
  resize behaviour, hover marks, all-motion mouse reporting
  (1003) for hover.

## v1.9.1 — 2026-12-09

- Navbar refinements; title-first anchor landing; heading
  location preference fixes.

## v1.9.0 — 2026-12-09

- **B1 TOC side panel:** headings tree in the left margin or as
  a collapsible overlay strip, clickable entries, walkable,
  current section marked, space rule via `toc_min_margin`,
  `t` toggles.
- URL as sole CLI argument opens the pager on it.

## v1.8.0 — 2026-12-09

- **B3 web pages in the pager:** http(s) links load in the
  pager; HTML converted by the external `html_converter`
  command; disk/memory cache in wget-style layout; redirects,
  content-type classification, relative destinations resolved
  against the final URL.

## v1.7.0 — 2026-12-09

- **B9 horizontal panning:** `less -S` model, one offset for
  the whole text area, `pan_step` config, edge indicators,
  Shift+wheel.

## v1.6.1 — 2026-12-09

- Empty-alt linked images leave the walk whole, URL shown as
  text; citation anchors unescape Markdown escapes; wrapped
  blockquote words stay inside the bar (fork v2.2.3).

## v1.6.0 — 2026-12-08

- **B5 reference-definition links:** `[label]: destination`
  makes the label linkable wherever it occurs in its section
  (or in the fenced block/figure the definitions follow);
  case-sensitive, word-bounded, longest wins; precedence
  explicit > definition > implicit.

## v1.5.0 — 2026-12-08

- **B14 Mermaid diagrams** rendered to text by an external
  renderer (`mermaid_renderer`, figurehead by default), cached
  by content hash; failure leaves the source fence.

## v1.4.1 — 2026-12-08

- **B11 session resume:** bare invocation resumes the previous
  session's full history stack from `zogg-state.json`;
  `resume: false` starts in the browser.

## v1.4.0 — 2026-12-08

- **B6 anchor history:** anchor/navbar jumps are history stops
  landing title-first; Esc is Previous; `history_size` config
  (default 100).

## v1.3.1 — 2026-12-08

- Copy on mouse release; selection confined to each line's text
  extent, common margin stripped.

## v1.3.0 — 2026-12-08

- Mouse text selection in the pager, reverse-video, edge
  auto-scroll, `y` copies (OSC 52 + system clipboard);
  click-to-follow on release.

## v1.2.2 — 2026-12-08

- Four renderer fixes: width-0 initial render stale-drop,
  blockquote bars multiplying, list-item `block_suffix` after
  the bullet, wrapped-link selection as one fragment
  (fork v2.2.2).

## v1.2.1 — 2026-12-07

- Hanging section indentation; framed tables aligned with the
  text column (fork v2.2.1).

## v1.2.0 — 2026-12-06

- Rendering policy moves into the glamour fork (v2.2.0,
  vendored under `third_party/glamour`): hidden link
  destinations (no visible addresses), heavy-box table frames,
  indented header sections (B4), list base indent, H1
  uppercase, extra links (implicit and reference-definition),
  links in code blocks, link map for the walk. Every fork
  change opt-in; defaults byte-identical to upstream.
- Implicit links (F0) and link walking/following with
  destination in the status bar, centred column with
  `--max-indent`, from the initial glowex rounds.

## Before v1.2.0

Upstream Charm glow/glamour history; see the git log. The fork
point is glow with the glamour v2.1.0 baseline.

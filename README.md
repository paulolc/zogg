# zogg

Read Markdown in the terminal, following links.

zogg is a terminal Markdown browser: it renders documents as a centred
column, makes every link walkable with the cursor keys or the mouse, and
keeps a browser-style back/forward history that survives restarts. It is
named for ZOG, Carnegie Mellon's 1972 frame-based hypertext system —
screen-sized frames with selections leading to other frames.

zogg began as glowex, a fork of Charm's
[glow](https://github.com/charmbracelet/glow), and was renamed at v2.0.0
(the survey behind the name is in
[docs/renaming-glowex.md](docs/renaming-glowex.md)). Rendering is done by a
fork of [glamour](https://github.com/charmbracelet/glamour), vendored in
`third_party/glamour/`.

## What it does

- Opens a file, a directory (EXPLORE over an empty body, or its
  `index.md`/`README.md`), a URL, or piped Markdown.
  With no argument it resumes the previous session, history included;
  an explicit file/URL argument (or a start directory's `index.md`,
  else `README.md`) appends to the saved history instead of
  replacing it. `r`, F5 or Ctrl+R reloads the document. Local
  `.html`/`.htm`/`.xhtml` files — in EXPLORE, the Open dialog, a
  followed link, or as the argument — open through the same HTML
  conversion route as web pages; view source always shows the
  Markdown source, never the document source.
- Links are first-class: inline, reference, autolink, implicit
  (filesystem-derived), reference-definition and wikilinks
  (`[[target]]`, `[[target|display]]`, `[[target#heading]]`,
  `[[#heading]]`, `![[file]]` embeds — resolved relative to the
  document, then by searching its directory tree) are all walkable;
  `#anchor` links jump within the document, relative links open the
  target document, and http(s) links load in the pager — HTML converted
  to Markdown natively (readability extraction, no external tools),
  or by an external converter command you configure. Anchors
  attached to `<table>` tags survive native conversion, so
  footnote links jump to their table; an all-empty table
  header renders no header row or separator; HTML tables
  render borderless unless explicitly bordered (positive
  `border`, visible inline border styling, wikitable/infobox
  class), while native Markdown tables keep their frame.
  Scroll position is remembered per document across
  sessions and restored on reopening by any route; an
  explicit `#anchor` target overrides it.
- A table-of-contents side panel tracks the visible section and is
  itself walkable; it carries EXPLORE and TOC box tabs attached
  to its top edge (`e` opens EXPLORE at its last-used section,
  `B` at BOOKMARKS, `h` at HISTORY, `t` opens and focuses TOC;
  the same panel key while focused there collapses the panel,
  `[`/`]` switch EXPLORE/TOC while the navbar has focus, and
  Tab/Shift+Tab move focus between focusable groups in
  one fixed cycle independent of the selected navbar tab
  (BACK/FORWARD, BOOKMARKS, FILES, NOTES, ANNOTATIONS,
  HISTORY, TOC, breadcrumbs, body, docnote title — never
  into the editor), opening each at its last position and
  selecting its navbar tab; cursor keys walk within a
  group. A panel covering part of the main text area
  closes as soon as the breadcrumbs or the body gains
  focus (any route), or a resize creates the overlap
  while either holds focus; a panel beside the text stays
  open, and Tabbing back reopens a closed panel at its
  remembered width and position. Short of overlap, when
  the body takes focus in a terminal too narrow for
  navbar + body + docnote, the navbar closes, the docnote
  adjusts to the space left, and below its minimum width
  it closes —
  the tabs themselves are not walk stops, the unselected tab is
  dim, and each tab's shortcut letter (e/t) is underlined;
  collapsed, the panel is a vertical line with a `>` handle).
  EXPLORE is an accordion of BOOKMARKS, FILES, NOTES (Joplin),
  HISTORY and ANNOTATIONS sections, one expanded at a time, titles boxed
  between rules with no top line over BOOKMARKS, headers pinned
  while the expanded section scrolls; root elements sit in the
  leftmost column, glyphs are text (`⏵`/`⏷`, `·`,
  `●` current, `★` bookmarked, `↗` web). All panels (EXPLORE,
  TOC, docnote) scroll vertically and horizontally with no
  scrollbars: wheel over the region under the pointer,
  Shift+wheel / horizontal wheel pan it; wheel never steals
  keyboard focus. `/` is find in EXPLORE and search in the
  body. `?` opens contextual help for the current context
  (Left/Right and PgUp/PgDn inside change help pages in
  one fixed-size window, Up/Down scroll within the page,
  `i` opens an About dialog); the status bar names
  the input owner, what Esc does next, the most important
  keys for the current state (a selection shows its copy
  keys), and the global q/o/i where they are true —
  contextual hints live in the status bar only. Walkable
  `< BACK` / `FORWARD >` buttons on their own row at the
  top-left edge, above the navbar (not on the breadcrumb bar),
  one blank cell between them, FORWARD's text right-aligned
  inside its button (equal size, always visible in the rendered view,
  always on a grey background — darkest and dimmed, unselectable,
  with no stop behind them, one level lighter with the shortcut
  letter underlined when actionable; no remembered position,
  Tab into the pair lands on BACK when available, otherwise
  FORWARD; bold inverse only when focused, `b`/`f` keys) — walk order BACK <->
  FORWARD <-> panel entries <-> document body, PgUp/PgDn page the
  navbar entries while walking it; Esc peels one layer —
  dialog cancel, overlay close, prompt cancel, editor to
  body, source to rendered, clear search, docnote panel
  closed, navbar closed, then the exit dialog (Esc there
  stays);
  selecting
  a TOC section focuses the body in that section. A breadcrumb bar at the top shows the heading
  chain governing the visible text, nearest heading first
  (`breadcrumb: false` disables it). All navbar tabs share one
  semantics: the cursor walks entries without loading anything
  into the body, Enter selects and loads (focus to the body),
  Right leaves the navbar for the body, Left walks toward
  BACK/FORWARD.
- Notes sidepanel: `m` opens a right-hand panel with a real
  multi-line editor (type where the box is, shortcuts mute while
  typing, paste, click to place cursor, wrap); `Esc` returns
  focus to the body, `m` again while unfocused (it types
  while the editor has focus) or the collapsed `<` edge tab
  collapses it (collapsed state remembered; the panel expands
  by default up to the configured text width when that fits
  right of the text column, else to the text's right edge,
  never narrower than half the text width, excess width
  overlapping the text rather than pushing it under the
  navbar — drag the border
  to set a width of your own, respected always, and
  double-click the border to return to the default rule). One continuous note per document/URL,
  autosaved, stored centrally under `~/.local/share/zogg/docnotes/`
  (`notes_dir` overrides) in a mirrored layout —
  `web/<scheme>/<host>/<path>.md`, `file/<absolute path>.md` —
  with reversible percent-encoding, frontmatter provenance
  (title, canonical source, hash history) and a snapshot of the
  source Markdown as displayed. A changed source flags
  "source changed" in panel and index; a moved file or
  redirected URL offers reattach by content hash. Passage
  references are hypothes.is annotations (B46): select text,
  `Ctrl+r` writes a quote + descriptive citation hyperlink
  into the note after the cursor line and focuses the note,
  `Ctrl+R` collects it and stays in the text; selecting or
  typing alone creates nothing. Existing pre-B46
  snapshot-pinned references are left as they are. In the
  editor such a reference is
  atomic — always rendered `¶ opening words — breadcrumb`
  with hyperlink formatting, never edited as text; the cursor
  reaching it selects it whole and does nothing else; only
  Backspace/Delete remove it, as one undo step; Enter or
  click scrolls the passage to the middle of the body and
  highlights exactly it — one word, a few letters, even one
  character (same document: no history entry; the
  highlight clears when the cursor leaves the reference) —
  the live document only when its hash still matches,
  otherwise the marked snapshot view. The
  panel frame is titled `─ ⏵ DOCNOTE: <title>`; the arrow
  on the frame title collapses/expands the generated Info
  fields (associated document, its hash, created and
  updated dates and the note's own location; not stored,
  separator line below when expanded) — click the title,
  or Up from the first note line and Enter/Space; the bottom
  bar shows the docnote's directory path (Joplin: notebook
  and note ID); a long title truncates with `…` inside the
  frame, the `⏵/⏷ DOCNOTE:` prefix preserved. An empty
  note shows `...`. Left inside the editor never exits,
  wrapping to the previous line's end; Esc is the way out. Snapshot
  files are read-only `SNAPSHOT-<16HEX>`, no extension. `M` opens the generated
  `index.md` (newest-updated first, source-missing marked).
  Pinned sidenotes fall back to tooltips while the panel is
  open.
- Bookmarks (B37): `Ctrl+B` bookmarks the current document
  (final URL incl. query, absolute path, or `joplin://note/<id>`;
  heading fragment kept, default title `Document › Heading`)
  through an add/edit dialog with a folder picker (last-used
  folder default, new folder inline, Remove when editing,
  with confirmation); `★` stands left of the breadcrumb bar
  for a bookmarked document and in
  HISTORY/FILES/NOTES rows, and `Ctrl+B` on a selected row
  bookmarks it. Stored as one Markdown file,
  `~/.local/share/zogg/bookmarks.md` (`bookmarks_file` config):
  folders are nested headings, bookmarks `- [Title](destination)`,
  unrecognised lines preserved verbatim, external edits picked
  up on open/`r`. The same document may live in several folders,
  never twice in one. In BOOKMARKS: `n` new folder, `F2` rename
  (also edits a bookmark's destination), `Del` delete with
  confirmation, `Ctrl+X`/`Ctrl+V` cut/paste, `Alt+↑`/`Alt+↓`
  reorder, `s` cycles manual/title/recently-added. Broken
  bookmarks stay visible with a `⚠` badge. Hidden, with no
  `Ctrl+B` or star, in the anonymous shell.
- EXPLORE tab: a virtual explorer over the filesystem (directory
  tree from the current document's directory, previewable
  files only by default with unsupported
  hidden behind a count/`u` toggle, `/` recursive find under the
  current directory, `s` sort, `.` hidden) and, when a Joplin Data
  API token is configured (`joplin_api_url` + `joplin_token_file`
  or `ZOGG_JOPLIN_TOKEN`, dedicated Joplin profile service,
  disabled in the anonymous shell), over Joplin in the NOTES
  section: Notebooks/Tags trees, Recent/Todos/Search/Conflicts/
  Trash collections, `/` Joplin query find, internal `:/<id>`
  links, attachments. HISTORY is newest first, current marked,
  forward dimmed; `/` finds over titles/URLs there and over
  title/URL/folder path (breadcrumb results) in BOOKMARKS.
  Walking entries loads nothing; Enter on a document loads it
  and focuses the body, Enter on a directory/notebook/collection
  expands or collapses it in place (`l`/`h` walk the tree),
  single click opens (Enter's semantics); keyboard j/k only
  select, Enter commits. The main Files root shows its path
  as its row (`⏷ ~/dev/docs/`, home as `~`, middle-truncated
  with `…` when the panel is narrow, the opened directory
  kept), with a `..` line above it: Enter/click re-roots
  the tree at the parent directory, expanding the chain
  down to the opened file with the file selected and
  visible (landing on the previous directory when the
  opened document is not under the new root); at the
  filesystem root (or the shell root) the
  line is empty. Named roots keep their names and stay tops
  of their trees. Directories in FILES rest faint, files
  plain. Leaving the
  body to the left lands on each tab's context (current
  document revealed in the tree, current section, current
  stop); switching tabs keeps each tab's selection.
  No shortcut opens an external editor. Startup with no
  document lands in EXPLORE. Delete is local only: delete
  after cursor in text, delete the selected bookmark/folder
  in BOOKMARKS (with confirmation), inert elsewhere. With Joplin configured, new notes-sidepanel notes go
  to Joplin's `Zogg/Notes` notebook (`notes_backend:
  auto|filesystem|joplin`; existing filesystem notes still open
  locally, snapshots as note resources, offline outbox,
  conflict choice, `M` opens the Joplin notes collection).
  `joplin server start` does not sync by itself, so the
  dedicated profile syncs via a systemd timer
  (`scripts/zogg-joplin-sync.{sh,service,timer}`): every
  15 minutes it stops the API service, syncs, and restarts
  it — the service always restarts, even on sync failure;
  the API downtime window is the sync duration.
- Site search: when a page has a GET search form, a panel at the
  top of the page (scrolling with it) shows a search box — typing
  with it selected, Enter or click focuses it inline (Enter submits,
  Esc leaves) — and `S` in the body/TOC opens a dialog that
  submits to the site's own search (query remembered per site);
  the Open dialog accepts search templates (`w: term`
  Wikipedia, `r: term` Rosetta Code, configurable via
  `search_templates`).
- Horizontal panning (`less -S` style) for wide tables, code and
  diagrams, with edge markers on clipped lines and no corner
  frame while panned; code tabs expand to 8-cell stops so the
  code background's edge stays straight; Mermaid blocks render as text art through an external
  renderer (figurehead by default). The stylesheet's `code_block`
  style applies whenever no external renderer handles the fence,
  including its `wrap` option: `"body"` wraps code lines at the
  text body width, `"wide"` at the terminal edge, `"none"` (the
  default) never; wrapped continuations carry a `↳` marker and
  the block stays left-aligned with the text body.
- Text selection never copies by itself: drag (clipped to the
  region where the press began — body and docnote editor
  never select into each other), double-click word,
  triple-click line, then copy explicitly with Ctrl+C or `y`
  (Markdown source) / `Y` (rendered; Shift+drag marks a
  rendered selection). The same select/copy/paste keys work
  in the editor and dialog fields (Ctrl+C/X/V/A/Z/Y).
  Right-click does nothing. Blank panel clicks focus the
  panel, never collapse it. View-source on `v`; the current
  path or URL prints on exit for copy-paste.
- Dialogs share one grammar: Tab/Shift+Tab through fields
  then buttons, Enter primary, Space activates, Alt+letter
  shortcuts, underlined shortcut letters; cancelling a
  dialog caches its contents for the session and reopening
  restores them (no save prompt); destructive actions
  confirm with the safe button default. A page that cannot
  load, or a bot-challenge shell, presents an ERROR dialog
  with OK. Open/Save As
  and picker fields autocomplete like a browser URL bar:
  ghost completion (Right/End accepts), suggestion list
  (Down/Up preview, Enter opens, directory fills).
- Small terminals: dialogs and help cap to the terminal with
  scrolling bodies and pinned title/buttons; panels overlay
  instead of crushing the body; below 40×10 one plain
  too-small message shows current/minimum size and recovers
  on resize.
- Collapsible sections: every heading, every `<details>` region
  (inline too) and every multi-line paragraph folds (a paragraph
  folds to its first line, hiding only itself). The fold indicator
  (`-`/`+`) is a hidden stop in the cursor-key walk (reverse video
  when selected); Enter toggles it, `x`/`z` expand/collapse inside
  the selected section, `X`/`Z` expand/collapse all sections at
  the selected level within its parent, `E`/`C` expand/collapse
  the whole document. Collapsed regions carry a hidden-line count and a
  separator line below, and folded sections are marked `-` in the
  table of contents; navigation into folded content reveals it,
  and copying a selection over a collapsed section copies its
  full contents. `persist_folds: true` keeps fold state across
  sessions.
- Sidenotes: `[^label]` definitions (or `[&label]`, `[&>right]`,
  `[&<left]`) hide behind a marker; walking onto it or hovering
  shows a tooltip, `p`/Enter pins it to the margin for the
  session. `sidenotes: tooltip | pinned | endnotes` (default
  tooltip).
- Inline images on sixel terminals (Windows Terminal 1.22+):
  hidden behind a clickable placeholder by default — click/Enter
  opens the image in a centred frame overlaying the text
  (scrolling blocked), Enter/Esc/click closes, `z` zooms
  full-screen centred. `show_images: true` preloads images so
  the frame opens at once. Without sixel, images render as
  alt text.
- Page info on `i`: title, source (URL, or the file's full
  path with `~` for home; root-relative in the anonymous
  shell), counts, reading time and times in a dialog; the source row
  copies on click or Enter. With no document loaded, `i` shows root info.
- Loading spinner with Esc-to-cancel for web fetches and conversions.
- `o` opens a dialog for a file path or URL, with browser-style
  autocomplete and history recall; URLs are sanitised to browser limits
  (2048 characters, URL characters only) before anything is fetched.

The design record is [docs/glowex-design.md](docs/glowex-design.md)
(historical sections keep the old name); planned work is in
[docs/backlog.md](docs/backlog.md).

## HTML prerender

`zogg --prerender -o DIR document.md` renders the document — and,
recursively, every internal Markdown document it links to — to
static HTML under `DIR`, mirroring the source tree, with no
JavaScript in the output. Each page is the full document exactly
as zogg shows it in the terminal (the pager's rendered column with
resting link styling, wide lines at full extent scrolling
horizontally), not a viewport snapshot: cell runs carry explicit
widths, internal links rewrite to the prerendered `.html`
siblings, headings carry their anchor `id`s, and a sticky
table-of-contents sidebar links to them (hidden on narrow
screens). Colours come in two modes. With `--tint amber` (or green,
white, pink, purple) the page matches the tty phosphor
terminal: ANSI colours map to the tint normal/bold,
truecolour and 256-colour reduce to luminance on the tint
ramp, bold is brighter, not heavier, quantized into
CSS-variable classes per tint, so setting `data-tint`
recolours the page. With no `--tint` the page is untinted
full colour, as in a regular terminal: truecolour and
256-colour pass through exact, the background and ANSI
palette are xterm.js's defaults, the default foreground
is #d0d0d0 (so uncoloured body text stays distinct from
explicit brightest white), and bold is font-weight bold. The font stack is
Berkeley Mono with JetBrains Mono as symbol fallback (both
advance 0.6em, so the cell grid holds; `--font-url` and
`--font-url-jetbrains` set the `@font-face` sources,
defaulting to `fonts/berkeley-mono-variable.woff2` and
`fonts/jetbrains-mono-variable.woff2` under the output
directory — the font files are the site's to supply).
`--width`/`--style` select the column and stylesheet
exactly as in the terminal. The medium triangles ⏵/⏷,
which neither font carries, are substituted with ▶/▼ in
the HTML only. Headings are unscaled and images are link text, matching the
guest terminal; sidenotes render as endnotes and folds are all
unfolded, so nothing hides in the fallback. Output is
deterministic and no terminal is probed, which makes the mode
suitable as a site build step: a terminal-first site serves the
prerender as its no-JavaScript/crawler fallback, a static-first
site serves it as the page and summons the terminal on demand.

## Installation

Build from source (Go 1.26.7 or later):

```bash
go build -trimpath -ldflags="-s -w" -o zogg ./src
```

For small or embedded systems, build with a curated subset of
syntax-highlighting lexers instead of the full registry (unknown
languages fall back to plain text):

```bash
go build -tags zogg_minimal_lexers -trimpath -ldflags="-s -w" -o zogg ./src
```

Source lives under `src/`; the glamour fork is vendored in
`third_party/glamour/`. Release history is in
[CHANGELOG.md](CHANGELOG.md), updated at every release.

## Configuration

Configuration lives in `~/.config/zogg/zogg.yml`; run `zogg config` to
edit it (created with defaults on first use). Session state is kept
beside it in `zogg-state.json`; caches live under `~/.cache/zogg/`.
Docnotes live under `~/.local/share/zogg/docnotes/` unless `notes_dir`
points elsewhere. `session_persistence: memory` keeps the history stack in RAM only —
no state file read or written, no resume, discarded at exit; unset
means `disk` normally and in a personalized login-shell account,
`memory` only in the anonymous shared shell (below), and an
explicit value overrides either default.

Upgrading from glowex (pre-2.0.0): on first run, if `~/.config/zogg/`
does not exist and `~/.config/glow/` does, zogg copies `glow.yml` to
`zogg.yml` and `glowex-state.json` to `zogg-state.json`, and copies the
web and Mermaid caches from `~/.cache/glow/` to `~/.cache/zogg/`. The
old directories are left untouched. `GLOW_`-prefixed environment
variables are honoured as a fallback for their `ZOGG_` spellings in
2.0.0 only.

## Login-shell mode

zogg can be a user's login shell under the system sshd: logging in
lands directly in the browser over a confined root — browse and read,
nothing else — and exiting asks `Exit Zogg?` (EXIT/STAY as in normal
mode, plus RESTART; see below). There is no built-in
SSH server and no anonymous access; sshd does transport and
authentication.

Three equivalent setups:

```bash
# 1. As the login shell, via the restart wrapper (add its path
#    to /etc/shells first):
sudo install -m 0755 scripts/zogg-shell.sh /usr/local/bin/zogg-shell
echo /usr/local/bin/zogg-shell | sudo tee -a /etc/shells
sudo useradd -m -s /usr/local/bin/zogg-shell reader

# 2. sshd ForceCommand, in /etc/ssh/sshd_config:
#    Match User reader
#        ForceCommand /usr/local/bin/zogg --shell

# 3. Per-key, in the user's ~/.ssh/authorized_keys:
#    command="/usr/local/bin/zogg --shell" ssh-ed25519 AAAA...
```

In shell mode navigation cannot leave the root (`shell_root` in the
user's `zogg.yml`, default their home; symlinks are resolved and
checked, hidden files are not shown), Save As is
disabled, OS-opener hand-offs are inert, external renderers are off
unless `shell_renderers: true`, and web fetching is off unless
`shell_web: true`. `shell_start` names a document to open on login
instead of EXPLORE over the root. Paths outside the served root and
`file://` URLs are refused everywhere — deep links, followed links
and the Open dialog alike.

A command request is a deep link or nothing: `ssh reader@host
https://example.com/page` or `ssh reader@host docs/page.md` (a
single http(s) URL — still subject to `shell_web` — or a path
inside the served root, relative to it or absolute) opens zogg
there, shell mode forced; anything else (`ssh reader@host ls`,
scp, rsync) is refused: the account is browse-only.

The Exit dialog's RESTART button (shell mode only) leaves with
exit code 75; the wrapper script (`scripts/zogg-shell.sh`, setup 1
above) loops on that code and disconnects on any other, so a newly
installed binary is picked up without dropping the ssh connection.
EXIT disconnects with code 0. Without the wrapper, RESTART simply
exits 75. History is
ephemeral by default in the anonymous shell
(`session_persistence` above): concurrent ssh users share the one
account, so each session's stack lives in RAM and is discarded at
exit unless the account config explicitly selects `disk`. A
personalized shell account persists its history across sessions.

Anonymous access is optional and off by default: nothing above
makes an account anonymous. A shared account is declared with
`shell_anonymous: true` in its `zogg.yml` (together with sshd
none-auth, if wanted); notes are then disabled, since every
visitor would share them. A shell account without it is
personalized — its own home, its own notes, notes enabled.

## Licence

MIT, as upstream glow. See [LICENSE](LICENSE).

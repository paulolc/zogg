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

- Opens a file, a directory (file listing), a URL, or piped Markdown.
  With no argument it resumes the previous session, history included.
- Links are first-class: inline, reference, autolink, implicit
  (filesystem-derived) and reference-definition links are all walkable;
  `#anchor` links jump within the document, relative links open the
  target document, and http(s) links load in the pager — HTML converted
  to Markdown by an external converter you configure.
- A table-of-contents side panel tracks the visible section and is
  itself walkable; a breadcrumb bar at the top shows the heading
  chain governing the visible text, nearest heading first
  (`breadcrumb: false` disables it).
- Horizontal panning (`less -S` style) for wide tables, code and
  diagrams; Mermaid blocks render as text art through an external
  renderer (figurehead by default).
- Text selection with copy on mouse-up, view-source on `v`, and the
  current path or URL printed on exit for copy-paste.
- Loading spinner with Esc-to-cancel for web fetches and conversions.

The design record is [docs/glowex-design.md](docs/glowex-design.md)
(historical sections keep the old name); planned work is in
[docs/backlog.md](docs/backlog.md).

## Installation

Build from source (Go 1.26.7 or later):

```bash
go build -o zogg .
```

## Configuration

Configuration lives in `~/.config/zogg/zogg.yml`; run `zogg config` to
edit it (created with defaults on first use). Session state is kept
beside it in `zogg-state.json`; caches live under `~/.cache/zogg/`.

Upgrading from glowex (pre-2.0.0): on first run, if `~/.config/zogg/`
does not exist and `~/.config/glow/` does, zogg copies `glow.yml` to
`zogg.yml` and `glowex-state.json` to `zogg-state.json`, and copies the
web and Mermaid caches from `~/.cache/glow/` to `~/.cache/zogg/`. The
old directories are left untouched. `GLOW_`-prefixed environment
variables are honoured as a fallback for their `ZOGG_` spellings in
2.0.0 only.

## Licence

MIT, as upstream glow. See [LICENSE](LICENSE).

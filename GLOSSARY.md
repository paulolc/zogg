# Glossary — zogg

The shared language of the zogg project. Definitions only; behaviour lives
in `docs/glowex-design.md`.

- **Listing** — glow's file-browser view: the list of markdown files the user
  picks a document from. Upstream calls it the stash.
- **Pager** — the document view: one markdown document, rendered and scrolled.
- **Document** — a single markdown file shown in the pager.
- **Link** — a hyperlink in a document. An *explicit* link is authored in
  markdown: inline, reference-style, or autolink. An *implicit* link is
  derived (see below). Images are not links. An explicit link never occurs
  inside code; an implicit link can.
- **Implicit link** — a link zogg derives from the filesystem, not from
  link syntax: a string in a section becomes a link because a markdown
  file of that name exists in the directory the section path names —
  including strings inside code blocks.
- **Link root** — for a document `<name>.md`, the sibling directory
  `<name>/`: the root of the directory tree that mirrors the document's
  heading tree and supplies its implicit links.
- **Section path** — the chain of heading texts above a position in a
  document, outermost first, locating that position's directory under
  the link root. Built by **path compression**: only headings that
  actually exist contribute a component — a skipped or missing level
  contributes none, so level position is not preserved.
- **Destination** — where a link points, *as authored in the source*
  (`bible-books/genesis.md`, `#anchor`, `https://…`). Distinct from the
  resolved target on disk.
- **Span** — the region of the *rendered* output occupied by a link's text.
  A span has one fragment per rendered line the text touches; a wrapped link
  has several fragments but is still one link.
- **Selected link** — the link currently under the reader's cursor. At most
  one per document; none is selected when a document opens.
- **Visible link** — a link with at least one span fragment inside the
  currently displayed page.
- **Page** — the slice of the rendered document currently on screen (the
  viewport's visible lines). Not a file, not a document.
- **Link walking** — moving the selection between links with the cursor keys,
  page-locally and positionally: each key moves to the nearest visible link
  in that direction (→/← stay on the current line), and the selection never
  jumps to a link outside the current page.
- **History** — the browser-style back/forward chain of visited documents
  (and anchor positions) within one session.
- **Column** — the centred text column in the pager: the configured width
  (default 80) within which prose is wrapped, centred when the terminal is
  wider — the left indent is capped at the configured `max-indent`
  (default 50).

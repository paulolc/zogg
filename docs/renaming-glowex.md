# Renaming glowex

Backlog item B18. Paulo does not like the name glowex and asked (Dec 9, 2026)
for alternatives with old-days hacker-culture vibes and real meaning. A rename
is breaking — binary, repository, `~/.config/glow`, state file — and would
land as v2.0.0. The name chosen is zogg (Dec 12, 2026); nothing is renamed yet. This document records
every candidate considered and the verdict on each, so the discussion does not
have to be re-derived. Collision checks were done Dec 12, 2026.

## Decision

**The chosen name is zogg** (Paulo, Dec 12, 2026). The rename lands as the
breaking v2.0.0 release; its scope is under discussion.

## Ranking as assessed

**xandu > zogg > plugh > xyzzy > afterglow > hmark > tlink**

Ada ranked xandu first on its spelling defence and literary depth, zogg second
on engineering lineage, and noted that weighting shipped-systems honesty over
poetry makes zogg arguably first. Paulo chose zogg.

Everything else below is eliminated or below the line. The pattern the checks
keep teaching: any name that is a transparent play on "Markdown" or an
abbreviation of it has already been taken by someone building a Markdown tool,
because the play is transparent to everyone. The survivors are names that come
from somewhere else — a city in Purchas, a magic word in Adventure — words
that existed before they were candidates.

## The survivors

### xandu — first choice

Paulo's suggestion (Dec 12, 2026), and the older spelling, not a typo.
Purchas's *Pilgrimes* (1614, expanded 1625), drawing on Marco Polo, writes
"In Xandu did Cublai Can build a stately Pallace" — the passage Coleridge read
before writing *Kubla Khan*, expanding Xandu to Xanadu. The word is Shangdu,
Kublai Khan's summer capital; the x spells a sh sound. Ted Nelson named
Project Xanadu after Coleridge's version, so xandu reaches one step further
back, to the source both of them drew on — the city of linked, domed
pleasure-gardens that became hypertext's founding myth, in the spelling that
predates the myth.

Collision check clean: no tool, binary, or package named xandu. Neighbours
(shandu, xandai, Xandeum) do not hold the name. Two risks, both stated plainly:
confusion with **Xudanu**, the independent Rust reimplementation of Udanax
Gold concepts live since April 2026 — a transposition in the same hypertext
space, though a different kind of tool (server vs reader); and adjacency to
"Project Xanadu™", which is trademarked. The practical risk is negligible, and
the Purchas spelling is a genuine defence: the name honours the city, in the
form older than Coleridge and Nelson both.

The first candidate since gloss with real meaning that passes the collision
check.

### zogg — second in Ada's ranking, and the chosen name

Proposed Dec 12, 2026, after the first version of this document. A tribute to
**ZOG**, the early hypertext system begun at Carnegie Mellon in 1972 under
Allen Newell and built by Donald McCracken and Robert Akscyn. ZOG consisted of
frames — title, description, a command line, and selections leading to other
frames — pioneering the frame/card model HyperCard later popularised; it ran
in production aboard USS *Carl Vinson*, and its commercial descendant was KMS.
The fit is arguably closer than Xanadu's: Xanadu dreamed of transclusion and
micropayments and never shipped complete, while ZOG actually shipped
screen-sized text frames with selectable links, navigated at speed, on
terminals — a description of glowex. The name ZOG itself stood for nothing; it
was chosen because it was easy to say. The meaning is in the system, not the
word.

Collision check: no holder named zogg. The pitch's claim of "zero package/repo
friction" overstates it — Oudwins/zog is an active, trending Go validation
library with its own site (zog.dev), and zogg is zog with a stutter: spoken
aloud they are identical, and in Go package search they will shadow each other
permanently. That is the xandu/Xudanu adjacency problem, except the neighbour
is in our own language ecosystem. Tolerable, not zero.

The double g is the weak joint. xandu's spelling has a historical warrant
(Purchas, 1614); zogg's extra letter has only a collision-dodging warrant, and
everyone who hears the name will ask how to spell it. Against that: four
letters, fast to type, pronounceable, and named for a hypertext system that
actually worked the way this tool works.

Paulo chose zogg on Dec 12, 2026.

### plugh — third

The other magic word from Adventure (Colossal Cave), alongside xyzzy: spoken
in the Y2 room, it teleports you. Pure old-days hacker culture, pronounceable,
and the collision check came back completely clean — nothing found holding the
name. Its only weakness against xandu is meaning: plugh signifies by
association with a game, not by anything about documents or links. If the
rename wants lore over literature, this is the pick.

### xyzzy — fourth

The original Adventure magic word, the most famous of the set. No binary
collision: the XYZZY multiplayer AI-agent workspace, the Pretend You're Xyzzy
game, and the XYZZY Awards pollute search results but hold no command name.
Ranked below plugh only because its fame cuts both ways — it is the most
recognisable and the most encumbered by other people's uses, and it is
unpronounceable without the lore ("zizzy", by convention).

### afterglow — fifth

CRT lineage: the phosphor persistence after the beam passes — fitting for a
terminal reader, and a quiet nod to glow, the parent project. Shared rather
than taken: a Windows GPU-tuning app (`afterglow-cli`) and a Gleam-to-WASM
compiler use the name, but the bare binary is not clearly held in
terminal-tool space. The longest of the survivors and the most descriptive;
it survives, but it explains itself, where the top three resonate.

### hmark — sixth

Paulo's suggestion (Dec 12, 2026). No holder found; neighbours handmark,
highmark, and mark do not hold the bare name. It pronounces, and it has one
genuine hook: the hash mark, `#`, is Markdown's heading sign, so hmark can
honestly claim to be named for the mark that structures every document it
reads. More story than the other descriptive coinages, but still a label, not
a word with a past. Best of the descriptive set; sixth overall.

### tlink — seventh

Paulo's suggestion (Dec 12, 2026). Available but weak. TLINK is Borland's
Turbo Linker — TLINK.EXE shipped with Turbo Pascal, Turbo C, and TASM for
decades and still rides in retro assembler packages — so that era reads
`tlink` as "the linker". It sits one hyphen from TP-Link, which owns the
search space. No modern tool holds the binary (neighbours tslink, tlalink,
torlink). The meaning, terminal link, is descriptive and names the tool after
one feature — it is a reader that walks links, but also a TOC, a history, a
pan, a diagram renderer, a web loader — and descriptive names age badly if
B17 (SSH serving) or B7 (form widgets) ever land. It also sounds like an
OSC 8 utility. Pronounceable, available, uninspiring.

## Eliminated: the original survey (Dec 9, 2026), collision-checked Dec 12

Ada's original eleven candidates, grouped by meaning source — hypertext
ancestors (memex, xanadu), Jargon File / text-adventure lore (xyzzy, plugh,
grue), the book before print (gloss, folio, verso, rubric), CRT lineage
(phosphor, afterglow) — with an original ranking of gloss > memex > xyzzy.
The Dec 12 collision sweep eliminated most of them.

- **gloss** — demoted from first (Paulo's catch, Dec 12). The two meanings
  were perfect: shine, and marginal commentary — the tool's two halves. But
  Lip Gloss is Charm's styling library, same house as glow, glamour, and
  bubbletea. No `gloss` binary from Charm, but the implied-affiliation and
  search-shadow problem is real: the name would forever read as a Charm
  product. Eliminated.
- **memex** — taken. WorldBrain's Memex is a bookmarking "second brain"
  (memex.garden), and agent-memex ships a `memex` binary via crates.io and
  Homebrew, indexing Markdown intent layers. Vannevar Bush's name is occupied.
- **xanadu** — encumbered. Nelson, alive at 89 and still advocating in 2026,
  holds "Project Xanadu™" as a trademark; XanaduAI is a quantum company with
  a cloud CLI. The deliverables stop at XanaduSpace 1.0 (2007) and the
  OpenXanadu browser demo (2014); the full design — two-way links,
  transclusion, micropayments — never shipped complete. Both backends were
  open-sourced Aug 23, 1999 under an X11-style licence (Udanax Green, ~39k
  lines of K&R C; Udanax Gold, Smalltalk fileouts plus a 33 MB
  machine-translated C++ tarball, still downloadable at open.xanadu.com), but
  the original code does not run today without heroic effort. Xudanu is the
  living descendant. The trademark settles it: eliminated. (Its older
  spelling, xandu, is the first choice above.)
- **folio** — very crowded. Four `folio` binaries: a Go TUI stock tracker, a
  Rust CLI/TUI career tracker, a self-hosted Markdown-notes server with
  `folio tui`, and a Markdown-to-PDF compiler. Eliminated.
- **verso** — taken several times (Paulo asked first, Dec 12). The Verso
  Markdown notes app ships a `verso` terminal command (versomd.com);
  verso|recto is a Rust literate-programming CLI on crates.io, active since
  2020; Verso.Cli.NET is a notebook CLI (`verso serve/run/convert/repl`); the
  Servo-based Verso browser is archived. Eliminated.
- **rubric** — taken. `rubric` is the installed command of the npm rubric-cli
  MCP linter; there is also an API load-tester. Eliminated.
- **phosphor** — taken. A TUI DAW installed as `phosphor` from crates.io, a
  Go terminal agentic runtime also named phosphor, and the Phosphor icon
  library. Eliminated.
- **grue** — taken by a small Go Docker/GKE CLI (`grue build`, `grue apply`).
  The Zork monster is occupied. Eliminated.

## Eliminated: the abbreviation seam (Paulo, Dec 12, 2026)

Compressing "hypertext/Markdown" into initials. The seam is mined out.

- **hymd** — taken. HyMD (HylleraasMD) is a molecular-dynamics package on
  PyPI: `pip install hymd`, run as `python3 -m hymd`, with a Docker image.
  Computational chemistry is far from our space, but the name is occupied and
  every search result is theirs. It also fails pronounceability — "himd"?
  "high-em-dee"? A name you must spell aloud has failed at its one job — and
  it sits oddly close to mdh, Paulo's earlier Rust browser, reading like its
  anagram. Weakest of the set.
- **xmd** — taken three times in Markdown space itself: akaoio's XMD
  ("eXtended MarkDown" preprocessor, `xmd` binary), a URL-to-Markdown CLI
  whose command is `xmd`, and an npm "execute Markdown" tool, also `xmd`.
  Eliminated.
- **mdx** — eliminated outright, the worst collision of the set. MDX is the
  Markdown-plus-JSX format — "Markdown for the component era", `.mdx`
  extension, large ecosystem. Naming a Markdown reader mdx would actively
  misdescribe it: every user would expect embedded-component rendering the
  tool does not and cannot faithfully do. A name that promises a format the
  tool doesn't speak is worse than a taken name.
- **mdex** — taken in our exact space. MDEx, the Elixir Markdown library,
  ships an `mdex` CLI that "renders Markdown in the terminal" as a single
  binary, invoked `mdex README.md` — same name, same binary, same job. A
  two-pane Markdown editor named mdex also exists. Eliminated.
- **xamd** — free, but pointless. Nothing by that name surfaced (neighbours
  AMD, anymd). It reads as AMD with an x prefixed, pronounces as an
  abbreviation, and if the "xa" reaches for xandu/xanadu, it is xandu with
  the soul removed: same lineage claim, no word, no history, no Purchas
  spelling to stand on. A name derived from a better name inherits the
  comparison and loses it.
- **mdit** — no holder surfaced, but it reads as an abbreviation of
  markdown-it, the well-known JavaScript Markdown parser: the gloss/lipgloss
  implied-derivation problem again. Its neighbours are crowded too — mdid, a
  Go CLI stamping UUIDs into Markdown files, sits one letter away. Weak.
- **mid** — no specific binary holder surfaced; fails on other grounds. A
  generic English word, effectively unsearchable, and current slang has fixed
  its meaning: mediocre, unimpressive. Naming the tool "mid" is a self-own
  that stops being funny the second time you type it. Whatever expansion is
  intended, nobody will recover it.

## Eliminated: the mark family (Paulo, Dec 12, 2026)

- **mark** — taken twice, both in Markdown space: kovetskiy's mark syncs
  Markdown to Confluence (Go, Homebrew/Docker/releases, actively maintained),
  and a second mark is a Markdown CLI for prompting GPT models. Same binary,
  same file type, same shell. Eliminated.
- **markh** — free, worse than hmark in every respect. The search space
  belongs to kovetskiy's mark, which markh would forever be mistaken for — a
  typo of a neighbour. The reversal destroys hmark's one asset: "hash mark"
  parses instantly, mark-h parses as nothing, a trailing silent letter
  pronounced "mark" with an apologetic cough. If the h is for hypertext, it
  works where nobody can see it.
- **marc** — no bare binary in Markdown space, but the word is spoken for in
  document space. MARC (Machine-Readable Cataloging) is the library
  cataloguing standard developed by Henriette Avram at the Library of
  Congress in the 1960s, still predominant worldwide as MARC 21. A venerable
  piece of text infrastructure, and precisely therefore not ours to borrow: a
  document tool called marc promises MARC record handling to anyone who knows
  the field, and reads as a respelling of mark, or a man's name, to everyone
  else. Pronounces, which puts it above markh, below hmark.
- **marklow** — someone else had the joke first. marklow is on npm: a library
  and `npx` script for defining custom Markdown-like syntax and compiling it
  to JSON. Small, but the same pun — Markdown with "down" swapped for "low" —
  in the same space, already published. Eliminated.
- **mdot** — free, pronounces ("em-dot"), and that is the whole of its case.
  The dot it honours is the one in `.md`: punctuation, not an idea. A name
  should survive "why is it called that?" with better than "the extension has
  a dot in it." Below hmark.

## Eliminated: the word that was taken

- **plow** — taken, and the collision is uncomfortably shaped like ours.
  six-ddc/plow is an HTTP benchmarking tool in Go, `brew install plow`,
  invoked `plow <url>` — and since v1.9.0 glowex also takes a URL argument,
  so `plow https://…` would be ambiguous in usage as well as name. A second
  holder: field33's Plow, an ontology package manager with its own `plow`
  CLI. A pity: the first word-name floated that morning, and "plowing through
  documents" is a real metaphor. Occupied, in Go, in the terminal, taking
  URLs. Eliminated.

## Where it stands

Twenty-seven candidates considered. The top of the list — xandu, plugh, xyzzy,
afterglow — held through the whole Dec 12 morning session, every later
candidate competing for fifth place, until zogg arrived and took second in
Ada's ranking. Paulo then chose **zogg** (Dec 12, 2026). The rename lands as
v2.0.0; what else goes into that first zogg release is under discussion.

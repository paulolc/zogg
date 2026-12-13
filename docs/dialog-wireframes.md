# Dialog wireframe proposals

Wireframes for the zogg modal dialogs (Quit, Save As, Open), Dec 12, 2026.
Four styles, each shown for the quit dialog and one input dialog.
Buttons are drawn as boxes; the focused/default button is shown in
reverse video, simulated here with `█` shading around its label
(in the terminal it is literal reverse video: foreground/background swapped).

Conventions in all styles:

- Dialog centred horizontally and vertically, opaque ground.
- Default focus is the safe button (`Stay`, `Cancel` on overwrite).
- `←`/`→` and `Tab`/`Shift+Tab` move between buttons (and input, where
  present); `Enter` activates the focused button; `Esc` = cancel/stay;
  mouse click activates a button.
- Title is `Quit (Log Off)?` in shell mode, `Quit?` otherwise.

---

## Style A — Framed, title in the top border

Classic dialog(1)/ncurses look. Title embedded in the border,
buttons as small boxes on their own row, right-aligned.

Quit:

```
        ┌─ Quit (Log Off)? ──────────────────────┐
        │                                        │
        │   Leave the browser and log off?       │
        │                                        │
        │              ┌────────┐  ┌──────────┐  │
        │              │  Quit  │  │██ Stay ██│  │
        │              └────────┘  └──────────┘  │
        └────────────────────────────────────────┘
```

Save As:

```
        ┌─ Save rendered ────────────────────────┐
        │                                        │
        │   Path:                                │
        │   ┌──────────────────────────────────┐ │
        │   │ ~/notes/page.txt                 │ │
        │   └──────────────────────────────────┘ │
        │   Tab: source form                     │
        │                                        │
        │              ┌────────┐  ┌──────────┐  │
        │              │██ Save ██│  │  Cancel  │  │
        │              └────────┘  └──────────┘  │
        └────────────────────────────────────────┘
```

Open (with autocomplete dropdown):

```
        ┌─ Open ─────────────────────────────────┐
        │                                        │
        │   Path or URL:                         │
        │   ┌──────────────────────────────────┐ │
        │   │ bible-bo                         │ │
        │   └──────────────────────────────────┘ │
        │   ┌──────────────────────────────────┐ │
        │   │██ bible-books.md               ██│ │
        │   │  bible-books/                    │ │
        │   │  philosophy/augustine.md         │ │
        │   └──────────────────────────────────┘ │
        │                                        │
        │              ┌────────┐  ┌──────────┐  │
        │              │██ Open ██│  │  Cancel  │  │
        │              └────────┘  └──────────┘  │
        └────────────────────────────────────────┘
```

Notes: most "proper dialog" of the four; three rows spent on button
boxes. Input field boxed too, so focus is unambiguous: reverse video
moves between input frame and buttons.

---

## Style B — Double border, centred buttons

Heavier frame, title centred on its own row under the border,
buttons centred. Reads as a system/alert dialog.

Quit:

```
        ╔════════════════════════════════════════╗
        ║            Quit (Log Off)?             ║
        ║                                        ║
        ║      Leave the browser and log off?    ║
        ║                                        ║
        ║       ┌────────┐      ┌──────────┐     ║
        ║       │  Quit  │      │██ Stay ██│     ║
        ║       └────────┘      └──────────┘     ║
        ╚════════════════════════════════════════╝
```

Save As (overwrite state, Cancel default):

```
        ╔════════════════════════════════════════╗
        ║              Save rendered             ║
        ║                                        ║
        ║   ~/notes/page.txt exists. Overwrite?  ║
        ║                                        ║
        ║     ┌───────────┐    ┌──────────┐      ║
        ║     │ Overwrite │    │██ Cancel ██│   ║
        ║     └───────────┘    └──────────┘      ║
        ╚════════════════════════════════════════╝
```

Notes: unmistakable, slightly formal. Double border may fight the
heavy table frame and TOC panel borders elsewhere in the UI.

---

## Style C — Minimal: no outer frame, reverse-video bar

No box around the dialog; a solid reverse-video title bar, body and
buttons on the modal ground, buttons as bracketed labels with the
focused one reverse. Closest to the current v2.3.3 modal, upgraded.

Quit:

```
        ████████████████████████████████████████
        ██  Quit (Log Off)?                   ██
        ████████████████████████████████████████
           Leave the browser and log off?

                 [ Quit ]   ██ Stay ██
```

Save As:

```
        ████████████████████████████████████████
        ██  Save rendered                     ██
        ████████████████████████████████████████
           Path:
           ~/notes/page.txt▏
           ──────────────────────────────────
           Tab: source form

                 ██ Save ██   [ Cancel ]
```

Notes: lightest, fewest rows, title bar reads instantly. Buttons are
labels, not boxes — if boxed buttons are the point, this is not it.

---

## Style D — Rounded frame, pill buttons

Rounded corners, buttons as rounded pills, centred. Softer,
modern-TUI (huh/gum) flavour.

Quit:

```
        ╭────────────────────────────────────────╮
        │            Quit (Log Off)?             │
        │                                        │
        │      Leave the browser and log off?    │
        │                                        │
        │       ╭────────╮      ╭──────────╮     │
        │       │  Quit  │      │██ Stay ██│     │
        │       ╰────────╯      ╰──────────╯     │
        ╰────────────────────────────────────────╯
```

Open:

```
        ╭────────────────────────────────────────╮
        │  Open                                  │
        │                                        │
        │  Path or URL:                          │
        │  ╭──────────────────────────────────╮  │
        │  │ bible-bo                         │  │
        │  ╰──────────────────────────────────╯  │
        │  ██ bible-books.md                   ██│
        │    bible-books/                        │
        │    philosophy/augustine.md             │
        │                                        │
        │       ╭────────╮      ╭──────────╮     │
        │       │██ Open ██│      │  Cancel  │     │
        │       ╰────────╯      ╰──────────╯     │
        ╰────────────────────────────────────────╯
```

Notes: friendly; rounded corners appear nowhere else in zogg
(TOC panel and tables are square/heavy), so it would be a new
visual dialect.

---

## Open questions for Paulo

1. Style A, B, C or D — or a mix (e.g. A frame with centred buttons)?
2. Buttons right-aligned (A) or centred (B, D)?
3. Input field boxed (A, D) or underlined (C)?
4. Focus order with an input present: Tab cycles
   input → action → cancel → input? Then Save's Tab form-toggle and
   Open's Tab completion need new keys (recommendation: form toggle
   moves to `Ctrl+T`... or stays Tab only while input focused, and
   buttons are reached with `↓` from the input).
5. Quit confirmation scope: shell logoff only, Esc-from-browser,
   or every quit path (q / Ctrl+C / Esc) in both modes?
6. Shortcut letters kept? (`y`/`n` on quit, underlined hotkey
   letters in button labels, e.g. `Q`uit / `S`tay.)

---

## Chosen design (Paulo, Dec 13, 2026, with reference image)

- Framed, **rounded borders**, centred, terminal default colours.
- **Title centred in CAPS in the top border.**
- Buttons centred, **equal width** splitting the dialog width,
  rounded boxes; default/focused button reverse video.
- Shortcut letters underlined in the label; **no help text**.
- Esc closes the dialog.
- **Exit in both modes** — no quit/logoff distinction.
- Other dialogs inferred from this pattern.

```
        ╭──────────────── EXIT ────────────────╮
        │                                      │
        │   Exit Zogg?                         │
        │                                      │
        │  ╭──────────────╮  ╭──────────────╮  │
        │  │     EXIT     │  │██   STAY   ██│  │
        │  ╰──────────────╯  ╰──────────────╯  │
        ╰──────────────────────────────────────╯
```

Implemented in v2.4.5 (Paulo's explicit notice, Dec 13,
2026): Exit dialog in both modes on q/Ctrl+C/Esc-from-listing,
Save As `SAVE RENDERED`/`SAVE SOURCE` with `SAVE`/`CANCEL`
(overwrite `OVERWRITE`/`CANCEL`, CANCEL default), Open `OPEN`
with `OPEN`/`CANCEL`; input focus default, Down to the
buttons (in Open, Down walks the dropdown first and past
its last suggestion reaches the buttons).

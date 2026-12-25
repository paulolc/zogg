package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

// The binding table (v2.16.0, R25): every binding declared
// once with its context, key and description. Help and the
// status-bar hints generate from it, so help cannot advertise
// a key that does nothing in that context. Routing handlers
// remain the actions; the table is their index, and the
// root-level tests enumerate it.

type helpContext int

const (
	helpBody helpContext = iota
	helpTOC
	helpExplore
	helpEditor
	helpDialogs
	helpOverlays
	helpGlobal
	helpContextCount
)

func (c helpContext) title() string {
	return []string{"BODY", "TOC", "EXPLORE", "EDITOR",
		"DIALOGS", "OVERLAYS", "GLOBAL"}[c]
}

type binding struct {
	ctx  helpContext
	key  string // display form
	keys string // msg.String() forms, space-separated, for tests
	desc string
}

var bindingTable = []binding{
	// BODY
	{helpBody, "j/k  Space  PgUp/Dn", "j k space pgup pgdown", "scroll / page"},
	{helpBody, "Ctrl+D / Ctrl+U", "ctrl+d ctrl+u", "half page"},
	{helpBody, "g / G", "g G", "top / bottom"},
	{helpBody, "← / →", "left right", "walk links, then TOC / docnote"},
	{helpBody, "Enter", "enter", "follow link"},
	{helpBody, "b / f", "b f", "history back / forward"},
	{helpBody, "/  n / N", "/ n N", "search, next / previous"},
	{helpBody, "S", "S", "site search"},
	{helpBody, "x/z  X/Z  C/E", "x z X Z C E", "fold / unfold"},
	{helpBody, "v", "v", "source view"},
	{helpBody, "s  r", "s r", "save as / reload"},
	{helpBody, "Ctrl+C / y / Y", "ctrl+c y Y", "copy selection source / rendered"},
	{helpBody, "Esc", "esc", "clear selection, then peel one layer"},
	{helpBody, "a  A", "a A", "annotate / annotation links"},
	{helpBody, "Ctrl+r / Ctrl+R", "ctrl+r ctrl+shift+r", "reference write / collect"},
	{helpBody, "Ctrl+B", "ctrl+b", "bookmark"},
	{helpBody, "e B h t  m", "e B h t m", "panels / docnote"},
	{helpBody, "o  i  q", "o i q", "open / info / exit"},
	// TOC
	{helpTOC, "j/k", "j k", "move selection"},
	{helpTOC, "Space  PgUp/Dn", "space pgup pgdown", "page selection"},
	{helpTOC, "Ctrl+D / Ctrl+U", "ctrl+d ctrl+u", "half page"},
	{helpTOC, "g / G", "g G", "first / last heading"},
	{helpTOC, "Enter", "enter", "jump, focus body"},
	{helpTOC, "→", "right", "focus body"},
	{helpTOC, "[ / ]", "[ ]", "EXPLORE / TOC tab"},
	// EXPLORE
	{helpExplore, "j/k  Ctrl+N/P", "j k ctrl+n ctrl+p", "move selection"},
	{helpExplore, "Space  PgUp/Dn", "space pgup pgdown", "page selection"},
	{helpExplore, "Ctrl+D / Ctrl+U", "ctrl+d ctrl+u", "half page"},
	{helpExplore, "g / G", "g G", "first / last row"},
	{helpExplore, "l/h  →/←", "l h right left", "expand / collapse"},
	{helpExplore, "Enter", "enter", "open"},
	{helpExplore, "/", "/", "find in section"},
	{helpExplore, "s  r  .  u", "s r . u", "sort / refresh / hidden / unsupported"},
	{helpExplore, "n  F2  Delete", "n f2 delete", "new folder / rename / delete"},
	{helpExplore, "Ctrl+X / Ctrl+V", "ctrl+x ctrl+v", "cut / paste bookmark"},
	{helpExplore, "Alt+↑/↓", "alt+up alt+down", "move bookmark"},
	{helpExplore, "Space", "space", "toggle layer (ANNOTATIONS)"},
	{helpExplore, "[ / ]", "[ ]", "EXPLORE / TOC tab"},
	{helpExplore, "e B t", "e B t", "panels; same key collapses"},
	{helpExplore, "Ctrl+B", "ctrl+b", "bookmark current document"},
	{helpExplore, "o  i  q", "o i q", "open / info / exit"},
	// EDITOR
	{helpEditor, "Ctrl+C / Ctrl+X", "ctrl+c ctrl+x", "copy / cut selection"},
	{helpEditor, "Ctrl+F/H/G", "ctrl+f ctrl+h ctrl+g", "find / replace / go to line"},
	{helpEditor, "Ctrl+r / Ctrl+R", "ctrl+r ctrl+shift+r", "reference write / collect"},
	{helpEditor, "Esc", "esc", "leave editor to text"},
	// DIALOGS
	{helpDialogs, "Tab / Shift+Tab", "tab shift+tab", "fields, then buttons"},
	{helpDialogs, "Ctrl+C / Ctrl+X", "ctrl+c ctrl+x", "copy / cut field selection"},
	{helpDialogs, "Enter", "enter", "primary button"},
	{helpDialogs, "Alt+letter", "", "shortcut"},
	{helpDialogs, "↓/↑", "down up", "suggestions / history"},
	{helpDialogs, "→ / End", "right end", "accept suggested completion"},
	{helpDialogs, "Esc", "esc", "cancel (contents cached)"},
	// OVERLAYS
	{helpOverlays, "←/→  PgUp/Dn", "left right pgup pgdown", "change help page"},
	{helpOverlays, "↑/↓", "up down", "scroll within help page"},
	{helpOverlays, "z", "z", "zoom image"},
	{helpOverlays, "i", "i", "about (in help) / info about image"},
	{helpOverlays, "→  ◀ ▶", "right", "tooltip controls / page"},
	{helpOverlays, "q", "q", "exit dialog"},
	{helpOverlays, "Esc", "esc", "close overlay"},
	// GLOBAL
	{helpGlobal, "q", "q", "exit dialog"},
	{helpGlobal, "o", "o", "open"},
	{helpGlobal, "i", "i", "info"},
	{helpGlobal, "?", "?", "help for current context"},
	{helpGlobal, "Tab / Shift+Tab", "tab shift+tab", "move focus between groups"},
	{helpGlobal, "Esc", "esc", "peel one layer"},
}

// helpState is the help overlay (R25): a transient owner
// showing one context's bindings. Help is a paging panel
// (v2.16.1): Left/Right and PgUp/PgDn change pages,
// cursor Up/Down scroll within the page; Tab is inert.
type helpState struct {
	ctx    helpContext
	scroll int
}

// helpContextFor maps the current owner to its help page.
func (m *pagerModel) helpContextFor() helpContext {
	switch m.owner() {
	case ownerTOC, ownerBackForward:
		return helpTOC
	case ownerExplore, ownerExploreFind:
		return helpExplore
	case ownerEditor, ownerEditorPrompt:
		return helpEditor
	case ownerImage, ownerTooltip:
		return helpOverlays
	}
	if m.owner().modal() {
		return helpDialogs
	}
	return helpBody
}

// openHelp opens help on the current context (R25).
func (m *pagerModel) openHelp() {
	m.help = &helpState{ctx: m.helpContextFor()}
}

// helpRows returns the binding rows for a context.
func helpRows(ctx helpContext) []binding {
	var rows []binding
	for _, b := range bindingTable {
		if b.ctx == ctx {
			rows = append(rows, b)
		}
	}
	if ctx == helpTOC {
		rows = append(rows, binding{ctx, "", "", "Reading keys work here too (see BODY)."})
	}
	if ctx == helpEditor {
		rows = append(rows,
			binding{ctx, "", "", "MS Edit keys, or Vim keys with"},
			binding{ctx, "", "", "notes_editor_keys: vim"})
	}
	return rows
}

// helpBox renders the boxed help window with title bar
// (mockup docs/mockups/zogg-help-mockups.txt), capped to the
// terminal with the body scrolling (R27). No hint line
// inside: hints live in the status bar only. The window is
// one fixed size on every page (v2.16.5): height fits the
// tallest page, shorter pages pad blank rows, so paging
// moves nothing but the contents and the title.
func (m *pagerModel) helpBox() []string {
	w, h := m.common.width, m.common.height
	inner := min(62, max(w-6, 20))
	rows := helpRows(m.help.ctx)
	tallest := 0
	for c := helpContext(0); c < helpContextCount; c++ {
		tallest = max(tallest, len(helpRows(c)))
	}
	// Title bar + borders take 4 rows; status bar 1.
	maxBody := max(h-6, 1)
	bodyRows := min(tallest, maxBody)
	scroll := min(m.help.scroll, max(len(rows)-bodyRows, 0))
	m.help.scroll = max(scroll, 0)
	end := min(scroll+bodyRows, len(rows))
	title := fmt.Sprintf("HELP · %s (%d/%d)",
		m.help.ctx.title(), m.help.ctx+1, helpContextCount)
	lines := []string{
		"╭" + strings.Repeat("─", inner) + "╮",
		"│" + centerText(title, inner) + "│",
		"├" + strings.Repeat("─", inner) + "┤",
	}
	for _, r := range rows[scroll:end] {
		var line string
		if r.key == "" {
			line = "  " + r.desc
		} else {
			line = "  " + padRight(r.key, 22) + r.desc
		}
		lines = append(lines, "│"+padRight(truncateCells(line, inner), inner)+"│")
	}
	for len(lines) < 3+bodyRows {
		lines = append(lines, "│"+strings.Repeat(" ", inner)+"│")
	}
	lines = append(lines, "╰"+strings.Repeat("─", inner)+"╯")
	return lines
}

func centerText(s string, w int) string {
	sw := runewidth.StringWidth(s)
	if sw >= w {
		return truncateCells(s, w)
	}
	left := (w - sw) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-sw-left)
}

func padRight(s string, w int) string {
	sw := runewidth.StringWidth(s)
	if sw >= w {
		return s
	}
	return s + strings.Repeat(" ", w-sw)
}

func truncateCells(s string, w int) string {
	if runewidth.StringWidth(s) <= w {
		return s
	}
	out := ""
	width := 0
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if width+rw > w {
			break
		}
		out += string(r)
		width += rw
	}
	return out
}

// helpKey handles keys while help owns input (R4/R25):
// a paging panel (v2.16.1) — Left/Right and PgUp/PgDn
// change pages wrapping, Up/Down (j/k, Space, g/G) scroll
// within the page, ?/Esc close to the opener, q opens
// Exit. Tab/Shift+Tab are inert: nothing here is focusable.
func (m *pagerModel) helpKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "i":
		m.aboutDlg = &aboutDialog{}
		return tea.ClearScreen
	case keyEsc, "?":
		m.help = nil
	case "q":
		return func() tea.Msg { return exitDialogMsg{} }
	case "right", "pgdown", "pgdn":
		m.help.ctx = (m.help.ctx + 1) % helpContextCount
		m.help.scroll = 0
	case "left", "pgup":
		m.help.ctx = (m.help.ctx + helpContextCount - 1) % helpContextCount
		m.help.scroll = 0
	case "j", "down":
		m.help.scroll++
	case "k", "up":
		m.help.scroll = max(m.help.scroll-1, 0)
	case "space":
		m.help.scroll += 10
	case "g", "home":
		m.help.scroll = 0
	case "G", "end":
		m.help.scroll = len(helpRows(m.help.ctx))
	}
	return nil
}

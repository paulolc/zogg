package ui

import (
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

// Shared single-line field editor (v2.16.0, R18-R23): every
// single-line text context — dialog fields, body search,
// EXPLORE find, site-search panel, editor prompts — edits
// through this core, so Ctrl+C/X/V/A/Z/Y, selection,
// word movement and paste mean the same thing everywhere.
// The value and cursor stay in the caller's store (a
// textinput.Model for dialog fields, a plain string for
// prompts/find); fieldEdit carries the selection anchor,
// the undo/redo stacks, the autocomplete ghost, and the
// mouse click/drag bookkeeping for the field.
//
// Alt+letter button shortcuts (R18) are the dialog's, with
// one exception carved out here: Alt+B/F/D and
// Alt+Backspace are word editing in a text field, so a
// dialog must not claim those letters as shortcuts while a
// text field is focused. Dialogs document their choice at
// the shortcut check.

type fieldState struct {
	value  string
	cursor int
	anchor int
	sel    bool
}

type fieldEdit struct {
	anchor int
	sel    bool
	undo   []fieldState
	redo   []fieldState
	// ghost is the dimmed autocomplete suffix shown after
	// the cursor (R19); it is never part of the value.
	// The owning dialog recomputes it after each edit.
	ghost string
	// typing coalesces consecutive single-rune inserts
	// into one undo step.
	typing bool
	// startCell is the value cell the last render window
	// began at, so mouse clicks map to the rune shown.
	startCell int
	// Click counting for double/triple click (R22).
	lastClick time.Time
	clickX    int
	clickY    int
	clicks    int
	// Drag selection owned by this field (R26): armed by
	// a press in the field, clipped to its row/area by
	// the dialog's geometry on motion.
	dragging  bool
	dragField int // dialog-local field index the press began in
	dragRowY  int // screen row of the field's text area
	dragX0    int // screen column of the text area
	dragW     int // text area width in cells
}

// selRange returns the ordered selection range in runes.
func (fe *fieldEdit) selRange(cursor int) (int, int) {
	a, b := fe.anchor, cursor
	if a > b {
		a, b = b, a
	}
	return a, b
}

// selectedText is the field's selected text, "" when none.
func (fe *fieldEdit) selectedText(value string, cursor int) string {
	if !fe.sel {
		return ""
	}
	a, b := fe.selRange(cursor)
	r := []rune(value)
	a = clampOffset(a, len(r))
	b = clampOffset(b, len(r))
	return string(r[a:b])
}

func (fe *fieldEdit) clearSel(cursor int) {
	fe.sel = false
	fe.anchor = cursor
}

// selectRange selects [a, b) with the cursor at b.
func (fe *fieldEdit) selectRange(a, b int) int {
	fe.anchor = a
	fe.sel = a != b
	return b
}

func (fe *fieldEdit) pushUndo(value string, cursor int) {
	fe.undo = append(fe.undo, fieldState{value, cursor, fe.anchor, fe.sel})
	if len(fe.undo) > 200 {
		fe.undo = fe.undo[len(fe.undo)-200:]
	}
	fe.redo = nil
}

// replace substitutes text for the selection (or inserts
// at the cursor), one undo step unless coalesce continues
// a typing run. Returns the new value and cursor.
func (fe *fieldEdit) replace(value string, cursor int, text string, coalesce bool) (string, int) {
	r := []rune(value)
	cursor = clampOffset(cursor, len(r))
	a, b := cursor, cursor
	if fe.sel {
		a, b = fe.selRange(cursor)
		a = clampOffset(a, len(r))
		b = clampOffset(b, len(r))
	}
	if text == "" && a == b {
		return value, cursor
	}
	if !(coalesce && fe.typing) {
		fe.pushUndo(value, cursor)
	}
	fe.typing = coalesce
	tr := []rune(text)
	out := make([]rune, 0, len(r)-(b-a)+len(tr))
	out = append(out, r[:a]...)
	out = append(out, tr...)
	out = append(out, r[b:]...)
	nc := a + len(tr)
	fe.clearSel(nc)
	fe.ghost = ""
	return string(out), nc
}

// insertText inserts typed/pasted text replacing the
// selection.
func (fe *fieldEdit) insertText(value string, cursor int, text string) (string, int) {
	return fe.replace(value, cursor, text, false)
}

// pasteText inserts bracketed paste flattened to one line
// (R23), replacing the selection, one undo step.
func (fe *fieldEdit) pasteText(value string, cursor int, content string) (string, int) {
	return fe.replace(value, cursor, sanitizePaste(content), false)
}

func (fe *fieldEdit) undoEdit(value string, cursor int) (string, int) {
	if len(fe.undo) == 0 {
		return value, cursor
	}
	fe.redo = append(fe.redo, fieldState{value, cursor, fe.anchor, fe.sel})
	st := fe.undo[len(fe.undo)-1]
	fe.undo = fe.undo[:len(fe.undo)-1]
	fe.anchor, fe.sel = st.anchor, st.sel
	fe.typing = false
	fe.ghost = ""
	return st.value, st.cursor
}

func (fe *fieldEdit) redoEdit(value string, cursor int) (string, int) {
	if len(fe.redo) == 0 {
		return value, cursor
	}
	fe.undo = append(fe.undo, fieldState{value, cursor, fe.anchor, fe.sel})
	st := fe.redo[len(fe.redo)-1]
	fe.redo = fe.redo[:len(fe.redo)-1]
	fe.anchor, fe.sel = st.anchor, st.sel
	fe.typing = false
	fe.ghost = ""
	return st.value, st.cursor
}

// moveTo moves the cursor, extending or clearing the
// selection.
func (fe *fieldEdit) moveTo(cursor, to, n int, extend bool) int {
	to = clampOffset(to, n)
	if extend {
		if !fe.sel {
			fe.anchor = cursor
		}
		fe.sel = fe.anchor != to
	} else {
		fe.clearSel(to)
	}
	fe.typing = false
	return to
}

// wordLeft/wordRight are the Alt+B/F word boundaries.
func fieldWordLeft(r []rune, at int) int {
	i := clampOffset(at, len(r))
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(r[i-1]) {
		i--
	}
	return i
}

func fieldWordRight(r []rune, at int) int {
	i := clampOffset(at, len(r))
	for i < len(r) && !unicode.IsSpace(r[i]) {
		i++
	}
	for i < len(r) && unicode.IsSpace(r[i]) {
		i++
	}
	return i
}

// key handles one key press for a single-line field.
// handled=false means the key belongs to the surrounding
// grammar (Tab, Enter, Esc, Up/Down, dialog shortcuts);
// the caller must not also feed it to a textinput, whose
// own keymap (Ctrl+A=Home, Ctrl+V clipboard command,
// suggestion keys) is exactly what this replaces (R6/R21).
func (fe *fieldEdit) key(value string, cursor int, msg tea.KeyPressMsg) (string, int, bool) {
	r := []rune(value)
	cursor = clampOffset(cursor, len(r))
	k := msg.String()
	switch k {
	case "ctrl+c":
		if text := fe.selectedText(value, cursor); text != "" {
			copyText(text)
		}
		return value, cursor, true
	case "ctrl+x":
		if text := fe.selectedText(value, cursor); text != "" {
			copyText(text)
			v, c := fe.replace(value, cursor, "", false)
			return v, c, true
		}
		return value, cursor, true
	case "ctrl+v":
		// Ctrl+V reaching zogg pastes zogg's last
		// copy/cut register, never the OS clipboard
		// (R23). Flattened like bracketed paste.
		v, c := fe.pasteText(value, cursor, lastCopy)
		return v, c, true
	case "ctrl+a":
		fe.anchor = 0
		fe.sel = len(r) > 0
		fe.typing = false
		return value, len(r), true
	case "ctrl+z":
		v, c := fe.undoEdit(value, cursor)
		return v, c, true
	case "ctrl+y", "ctrl+shift+z":
		v, c := fe.redoEdit(value, cursor)
		return v, c, true
	case "ctrl+r", "ctrl+shift+r":
		// Reference creation is inert in dialog fields
		// and prompts (R21).
		return value, cursor, true
	case "backspace", "ctrl+h":
		if fe.sel {
			v, c := fe.replace(value, cursor, "", false)
			return v, c, true
		}
		if cursor > 0 {
			fe.pushUndo(value, cursor)
			fe.typing = false
			fe.clearSel(cursor - 1)
			return string(append(r[:cursor-1:cursor-1], r[cursor:]...)), cursor - 1, true
		}
		return value, cursor, true
	case "delete", "ctrl+d":
		if fe.sel {
			v, c := fe.replace(value, cursor, "", false)
			return v, c, true
		}
		if cursor < len(r) {
			fe.pushUndo(value, cursor)
			fe.typing = false
			return string(append(r[:cursor:cursor], r[cursor+1:]...)), cursor, true
		}
		return value, cursor, true
	case "alt+backspace", "ctrl+w":
		if fe.sel {
			v, c := fe.replace(value, cursor, "", false)
			return v, c, true
		}
		to := fieldWordLeft(r, cursor)
		if to < cursor {
			fe.pushUndo(value, cursor)
			fe.typing = false
			fe.clearSel(to)
			return string(append(r[:to:to], r[cursor:]...)), to, true
		}
		return value, cursor, true
	case "alt+d", "alt+delete":
		if fe.sel {
			v, c := fe.replace(value, cursor, "", false)
			return v, c, true
		}
		to := fieldWordRight(r, cursor)
		if to > cursor {
			fe.pushUndo(value, cursor)
			fe.typing = false
			return string(append(r[:cursor:cursor], r[to:]...)), cursor, true
		}
		return value, cursor, true
	case "ctrl+u":
		if cursor > 0 {
			fe.pushUndo(value, cursor)
			fe.typing = false
			fe.clearSel(0)
			return string(r[cursor:]), 0, true
		}
		return value, cursor, true
	case "ctrl+k":
		if cursor < len(r) {
			fe.pushUndo(value, cursor)
			fe.typing = false
			fe.clearSel(cursor)
			return string(r[:cursor]), cursor, true
		}
		return value, cursor, true
	case "left", "ctrl+b":
		to := cursor - 1
		if fe.sel {
			to, _ = fe.selRange(cursor)
		}
		return value, fe.moveTo(cursor, to, len(r), false), true
	case "right", "ctrl+f":
		// Ghost acceptance is the dialog's call before
		// this (R19): Right at the end with a ghost
		// accepts it instead of moving.
		to := cursor + 1
		if fe.sel {
			_, to = fe.selRange(cursor)
		}
		return value, fe.moveTo(cursor, to, len(r), false), true
	case "shift+left":
		return value, fe.moveTo(cursor, cursor-1, len(r), true), true
	case "shift+right":
		return value, fe.moveTo(cursor, cursor+1, len(r), true), true
	case "home", "ctrl+left", "alt+left", "alt+b":
		to := 0
		if k != "home" {
			to = fieldWordLeft(r, cursor)
		}
		return value, fe.moveTo(cursor, to, len(r), false), true
	case "end", "ctrl+right", "alt+right", "alt+f":
		to := len(r)
		if k != "end" {
			to = fieldWordRight(r, cursor)
		}
		return value, fe.moveTo(cursor, to, len(r), false), true
	case "shift+home":
		return value, fe.moveTo(cursor, 0, len(r), true), true
	case "shift+end":
		return value, fe.moveTo(cursor, len(r), len(r), true), true
	case "ctrl+shift+left", "alt+shift+left":
		return value, fe.moveTo(cursor, fieldWordLeft(r, cursor), len(r), true), true
	case "ctrl+shift+right", "alt+shift+right":
		return value, fe.moveTo(cursor, fieldWordRight(r, cursor), len(r), true), true
	}
	if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		v, c := fe.replace(value, cursor, msg.Text, len([]rune(msg.Text)) == 1)
		return v, c, true
	}
	return value, cursor, false
}

// keyInput is key() over a textinput.Model store.
func (fe *fieldEdit) keyInput(ti *textinput.Model, msg tea.KeyPressMsg) bool {
	v, c, handled := fe.key(ti.Value(), ti.Position(), msg)
	if handled {
		ti.SetValue(v)
		ti.SetCursor(c)
	}
	return handled
}

// pasteInput is pasteText over a textinput.Model store.
func (fe *fieldEdit) pasteInput(ti *textinput.Model, content string) {
	v, c := fe.pasteText(ti.Value(), ti.Position(), content)
	ti.SetValue(v)
	ti.SetCursor(c)
}

// setInputValue replaces a field's value wholesale
// (suggestion preview, history recall, completion): the
// selection clears and the change is one undo step when
// record is set.
func (fe *fieldEdit) setInputValue(ti *textinput.Model, value string, record bool) {
	if record && ti.Value() != value {
		fe.pushUndo(ti.Value(), ti.Position())
	}
	fe.typing = false
	ti.SetValue(value)
	ti.CursorEnd()
	fe.clearSel(ti.Position())
}

// view renders the field's text area at exactly width
// cells: the value windowed so the cursor shows, the
// selection marked, the cursor a hole in the field, the
// ghost dimmed after the cursor. A focused field is
// reverse video (the pill grammar); an unfocused field is
// plain with its selection reversed, so focus is visible
// at a glance (R13).
func (fe *fieldEdit) view(value string, cursor, width int, focused bool) string {
	if width < 1 {
		width = 1
	}
	r := []rune(value)
	cursor = clampOffset(cursor, len(r))
	// Cell offset of each rune boundary.
	cells := make([]int, len(r)+1)
	for i, ch := range r {
		cells[i+1] = cells[i] + max(runewidth.RuneWidth(ch), 1)
	}
	total := cells[len(r)]
	ghost := ""
	if focused && cursor == len(r) {
		ghost = fe.ghost
	}
	// Window: keep the cursor (and some ghost) visible;
	// prefer the start when everything fits.
	start := 0
	if total >= width {
		start = cells[cursor] - width + 1
		if start < 0 {
			start = 0
		}
		if total-start < width && total > width {
			// Cursor near the end: show the tail.
			if cells[cursor] >= total-1 {
				start = max(total-width+1, 0)
			}
		}
	}
	fe.startCell = start
	selA, selB := -1, -1
	if fe.sel {
		selA, selB = fe.selRange(cursor)
	}
	var b strings.Builder
	base := ""
	if focused {
		base = revVideoOn
	}
	b.WriteString(base)
	style := base
	setStyle := func(want string) {
		if want != style {
			b.WriteString("\x1b[0m" + want)
			style = want
		}
	}
	col := 0 // cells written
	emit := func(text string, w int, want string) {
		if col >= width {
			return
		}
		setStyle(want)
		b.WriteString(text)
		col += w
		if w == 2 && col < width {
			b.WriteString(" ")
			col++
		}
	}
	for i := 0; i <= len(r); i++ {
		cell := cells[i]
		if cell < start {
			continue
		}
		if col >= width {
			break
		}
		ch, w := " ", 1
		if i < len(r) {
			ch = string(r[i])
			w = max(runewidth.RuneWidth(r[i]), 1)
		}
		want := base
		switch {
		case focused && i == cursor:
			want = "\x1b[4m" // cursor: normal-video hole, underlined
		case fe.sel && i >= selA && i < selB:
			if focused {
				want = revVideoOn + "\x1b[1;4m"
			} else {
				want = revVideoOn
			}
		}
		// A wide rune straddling the window start shows
		// as a space.
		if cell < start+w && cell < start {
			ch = " "
		}
		emit(ch, w, want)
		if i == cursor && ghost != "" {
			for _, g := range ghost {
				gw := max(runewidth.RuneWidth(g), 1)
				if col+gw > width {
					break
				}
				emit(string(g), gw, revVideoOn+"\x1b[2m")
			}
		}
	}
	for col < width {
		emit(" ", 1, base)
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

// viewInput is view() over a textinput.Model store.
func (fe *fieldEdit) viewInput(ti *textinput.Model, width int, focused bool) string {
	return fe.view(ti.Value(), ti.Position(), width, focused)
}

// indexAtCell maps a cell offset within the rendered area
// (from the last view's window) to a rune index.
func (fe *fieldEdit) indexAtCell(value string, cell int) int {
	target := fe.startCell + max(cell, 0)
	col := 0
	for i, ch := range []rune(value) {
		w := max(runewidth.RuneWidth(ch), 1)
		if col+w > target {
			if target-col >= w {
				return i + 1
			}
			return i
		}
		col += w
	}
	return len([]rune(value))
}

// clickAt registers a press at screen (x, y) landing on
// rune idx of value: single click places the cursor and
// arms a drag, double click selects the word, triple
// click selects the whole line — none copies (R22).
// Returns the new cursor.
func (fe *fieldEdit) clickAt(value string, idx, x, y int) int {
	now := time.Now()
	if now.Sub(fe.lastClick) < 400*time.Millisecond &&
		abs(x-fe.clickX) <= 1 && y == fe.clickY {
		fe.clicks++
	} else {
		fe.clicks = 1
	}
	fe.lastClick, fe.clickX, fe.clickY = now, x, y
	fe.dragging = true
	fe.typing = false
	r := []rune(value)
	idx = clampOffset(idx, len(r))
	switch fe.clicks {
	case 2:
		a, b := wordRangeAt(r, idx)
		fe.anchor = a
		fe.sel = a != b
		return b
	case 3:
		fe.anchor = 0
		fe.sel = len(r) > 0
		return len(r)
	default:
		if fe.clicks > 3 {
			fe.clicks = 1
		}
		fe.clearSel(idx)
		return idx
	}
}

// clickCountAt registers a press for double/triple
// click detection without touching selection (the
// multi-line editors use it).
func (fe *fieldEdit) clickCountAt(x, y int) int {
	now := time.Now()
	if now.Sub(fe.lastClick) < 400*time.Millisecond &&
		abs(x-fe.clickX) <= 1 && y == fe.clickY {
		fe.clicks++
	} else {
		fe.clicks = 1
	}
	if fe.clicks > 3 {
		fe.clicks = 1
	}
	fe.lastClick, fe.clickX, fe.clickY = now, x, y
	return fe.clicks
}

// paragraphRangeAt is the blank-line-delimited paragraph
// around rune offset off.
func paragraphRangeAt(value string, off int) (int, int) {
	r := []rune(value)
	off = clampOffset(off, len(r))
	a := off
	for a > 0 && !(r[a-1] == '\n' && a >= 2 && r[a-2] == '\n') {
		a--
	}
	b := off
	for b < len(r) && !(r[b] == '\n' && b+1 < len(r) && r[b+1] == '\n') {
		b++
	}
	return a, b
}

// dragToCell extends a field drag to rune idx, clipped by
// the caller to the field's area (R26). Returns the new
// cursor.
func (fe *fieldEdit) dragToCell(value string, idx int) int {
	r := []rune(value)
	idx = clampOffset(idx, len(r))
	if !fe.sel && fe.clicks < 2 {
		fe.sel = fe.anchor != idx
	} else if fe.clicks >= 2 {
		// Word/line selection extends from its anchor.
		fe.sel = fe.anchor != idx
	}
	return idx
}

// wordRangeAt is the word (or whitespace run) around idx.
func wordRangeAt(r []rune, idx int) (int, int) {
	if len(r) == 0 {
		return 0, 0
	}
	i := clampOffset(idx, len(r)-1)
	class := func(c rune) int {
		switch {
		case unicode.IsSpace(c):
			return 0
		case unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_':
			return 1
		default:
			return 2
		}
	}
	cl := class(r[i])
	a := i
	for a > 0 && class(r[a-1]) == cl {
		a--
	}
	b := i + 1
	for b < len(r) && class(r[b]) == cl {
		b++
	}
	return a, b
}

// --- autocomplete (R19) ---

// suggState is a field's suggestion-list state: sel is
// the highlighted entry (-1 none, the field showing the
// typed text), typed is the text before previewing,
// dismissed records an Esc that hid list and ghost until
// the text changes.
type suggState struct {
	sel       int
	typed     string
	dismissed bool
}

func (s *suggState) reset() {
	s.sel = -1
	s.typed = ""
	s.dismissed = false
}

// ghostSuffix is the dimmed completion after value: the
// first suggestion extending it, or "".
func ghostSuffix(value string, sugg []string) string {
	if value == "" {
		return ""
	}
	for _, s := range sugg {
		if len(s) > len(value) && strings.HasPrefix(s, value) {
			return s[len(value):]
		}
	}
	return ""
}

// filterPrefix keeps the values extending prefix
// (case-insensitive for picker fields), excluding an exact
// match, capped.
func filterPrefix(values []string, prefix string, cap int) []string {
	var out []string
	lp := strings.ToLower(prefix)
	for _, v := range values {
		if v == prefix {
			continue
		}
		if strings.HasPrefix(strings.ToLower(v), lp) {
			out = append(out, v)
			if len(out) >= cap {
				break
			}
		}
	}
	return out
}

// altShortcut reports whether msg is Alt+letter for one
// of the dialog's button shortcuts, excluding the
// word-editing letters a text field claims (Alt+B/F/D,
// Alt+Backspace) when textFocused. Returns the button
// index or -1. This is the R18 choice: Alt+letter
// activates from anywhere except where the letter is a
// word-edit key in the focused text field.
func altShortcut(msg tea.KeyPressMsg, buttons []dialogButton, textFocused bool) int {
	k := msg.String()
	if !strings.HasPrefix(k, "alt+") {
		return -1
	}
	letter := strings.TrimPrefix(k, "alt+")
	if len(letter) != 1 {
		return -1
	}
	if textFocused && (letter == "b" || letter == "f" || letter == "d") {
		return -1
	}
	for i, b := range buttons {
		if letter == b.shortcut() {
			return i
		}
	}
	return -1
}

// plainShortcut reports whether msg is a bare shortcut
// letter for a button (non-text focus only, R18).
func plainShortcut(msg tea.KeyPressMsg, buttons []dialogButton) int {
	k := strings.ToLower(msg.String())
	if len(k) != 1 {
		return -1
	}
	for i, b := range buttons {
		if k == b.shortcut() {
			return i
		}
	}
	return -1
}

// discardConfirm is the R16 dirty guard shared by the
// modal text dialogs: DISCARD / KEEP EDITING, KEEP the
// default, so Enter or a second Esc keeps the text.
type discardConfirm struct {
	active bool
	button int // 0 DISCARD, 1 KEEP EDITING
}

func (c *discardConfirm) open() {
	c.active = true
	c.button = 1
}

var discardButtons = []dialogButton{{"DISCARD"}, {"KEEP EDITING"}}

// key handles a key while the confirmation shows.
// Returns "discard", "keep", or "" (still confirming).
func (c *discardConfirm) key(msg tea.KeyPressMsg) string {
	switch msg.String() {
	case keyEsc:
		c.active = false
		return "keep"
	case "left", "right", "tab", "shift+tab":
		c.button = 1 - c.button
	case keyEnter, "space":
		c.active = false
		if c.button == 0 {
			return "discard"
		}
		return "keep"
	default:
		if i := plainShortcut(msg, discardButtons); i >= 0 {
			c.active = false
			if i == 0 {
				return "discard"
			}
			return "keep"
		}
		if i := altShortcut(msg, discardButtons, false); i >= 0 {
			c.active = false
			if i == 0 {
				return "discard"
			}
			return "keep"
		}
	}
	return ""
}

// modal renders the confirmation box.
func (c *discardConfirm) modal(width int) []string {
	inner := modalInnerWidth(width, 44, "DISCARD")
	return modalBoxButtons(inner, "DISCARD",
		[]modalRow{"Discard unsaved changes?"},
		discardButtons, c.button)
}

// click handles a click on the confirmation box.
// Returns "discard", "keep", or "".
func (c *discardConfirm) click(width, height, x, y int) string {
	box := c.modal(width)
	if i := dialogButtonAtN(box, width, height, x, y, 2); i >= 0 {
		c.active = false
		if i == 0 {
			return "discard"
		}
		return "keep"
	}
	return ""
}

// fieldDragMotionImpl / fieldDragReleaseImpl: drag
// selection inside the open dialog's fields, owned and
// clipped by the press region (R26). The press is armed
// by the dialog's click handler, which records the
// field's screen geometry in its fieldEdit; motion maps
// through that geometry only, so a drag that began in a
// field never selects body text, and release copies
// nothing (R22).
func (m *pagerModel) fieldDragMotionImpl(msg tea.MouseMotionMsg) (tea.Cmd, bool) {
	if msg.Button != tea.MouseLeft {
		return nil, false
	}
	// Each dialog exposes its armed field, if any.
	type dragTarget struct {
		fe    *fieldEdit
		ti    *textinput.Model
		apply func(cursor int)
	}
	var t *dragTarget
	switch {
	case m.saveAs != nil && m.saveAs.fe.dragging:
		st := m.saveAs
		t = &dragTarget{&st.fe, &st.input, func(c int) { st.input.SetCursor(c) }}
	case m.siteSearchDlg != nil && m.siteSearchDlg.fe.dragging:
		d := m.siteSearchDlg
		t = &dragTarget{&d.fe, &d.input, func(c int) { d.input.SetCursor(c) }}
	case m.bookmarkDlg != nil && m.bookmarkDlg.dragFE() != nil:
		d := m.bookmarkDlg
		fe, ti := d.dragFE(), d.dragInput()
		t = &dragTarget{fe, ti, func(c int) { ti.SetCursor(c) }}
	case m.annDlg != nil && m.annDlg.editorDrag:
		return m.annEditorDragMotion(msg), true
	case m.annDlg != nil && m.annDlg.dragFE() != nil:
		d := m.annDlg
		fe, ti := d.dragFE(), d.dragInput()
		t = &dragTarget{fe, ti, func(c int) { ti.SetCursor(c) }}
	}
	if t == nil {
		return nil, false
	}
	fe := t.fe
	// Clip to the press field's row and area (R26).
	x := min(max(msg.X, fe.dragX0), fe.dragX0+max(fe.dragW-1, 0))
	idx := fe.indexAtCell(t.ti.Value(), x-fe.dragX0)
	t.apply(fe.dragToCell(t.ti.Value(), idx))
	return nil, true
}

func (m *pagerModel) fieldDragReleaseImpl(msg tea.MouseReleaseMsg) (tea.Cmd, bool) {
	armed := false
	switch {
	case m.saveAs != nil && m.saveAs.fe.dragging:
		m.saveAs.fe.dragging = false
		armed = true
	case m.siteSearchDlg != nil && m.siteSearchDlg.fe.dragging:
		m.siteSearchDlg.fe.dragging = false
		armed = true
	case m.bookmarkDlg != nil && m.bookmarkDlg.dragFE() != nil:
		m.bookmarkDlg.dragFE().dragging = false
		armed = true
	case m.annDlg != nil && m.annDlg.dragFE() != nil:
		m.annDlg.dragFE().dragging = false
		armed = true
	case m.annDlg != nil && m.annDlg.editorDrag:
		m.annDlg.editorDrag = false
		armed = true
	}
	// Release never copies (R22); the selection persists.
	return nil, armed
}

// armFieldDrag records a press in a dialog field: focus
// geometry for motion clipping, click counting, and the
// selection anchor. Returns the new cursor.
func armFieldDrag(fe *fieldEdit, value string, field, rowY, x0, w, x, y int) int {
	fe.dragField = field
	fe.dragRowY = rowY
	fe.dragX0 = x0
	fe.dragW = w
	idx := fe.indexAtCell(value, x-x0)
	return fe.clickAt(value, idx, x, y)
}

// openFieldDragMotion/Release: the Open dialog lives on the
// root model; its field drag clips the same way (R26).
func (m *model) openFieldDragMotion(msg tea.MouseMotionMsg) bool {
	if m.openDlg == nil || !m.openDlg.fe.dragging || msg.Button != tea.MouseLeft {
		return false
	}
	fe := &m.openDlg.fe
	x := min(max(msg.X, fe.dragX0), fe.dragX0+max(fe.dragW-1, 0))
	idx := fe.indexAtCell(m.openDlg.input.Value(), x-fe.dragX0)
	m.openDlg.input.SetCursor(fe.dragToCell(m.openDlg.input.Value(), idx))
	return true
}

func (m *model) openFieldDragRelease() bool {
	if m.openDlg == nil || !m.openDlg.fe.dragging {
		return false
	}
	m.openDlg.fe.dragging = false
	return true
}

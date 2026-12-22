package ui

import (
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// Notes editor core (design B40, v2.11.0): a shared
// selection + undo/redo core under two binding sets,
// selected by notes_editor_keys — "msedit" (default:
// Shift-selection, Ctrl+A/X/C/V, Ctrl+Z/Y, Ctrl+F/H
// find/replace, Ctrl+G go to line) and "vim" (normal /
// insert / visual subset). The bubbles textarea remains
// the value store; cursor, selection and scroll are
// authoritative here as rune offsets, because the
// textarea has no selection model and its cursor API
// cannot address a logical line under wrapping. The
// panel renders the editor itself (selection reverse
// video over wrapped lines) in notespanel.go.

type notesEditState struct {
	value  string
	cursor int
}

type vimModeKind int

const (
	vimNormal vimModeKind = iota
	vimInsert
	vimVisual
)

type notesPromptKind int

const (
	notesPromptNone notesPromptKind = iota
	notesPromptFind
	notesPromptReplaceFind
	notesPromptReplaceWith
	notesPromptGoto
	notesPromptVimSearch
)

// notesEditorKeys resolves the configured binding set;
// anything but "vim" is the msedit default.
func (c Config) notesEditorKeys() string {
	if strings.EqualFold(strings.TrimSpace(c.NotesEditorKeys), "vim") {
		return "vim"
	}
	return "msedit"
}

func (m pagerModel) notesVimKeys() bool {
	return m.common != nil && m.common.cfg.notesEditorKeys() == "vim"
}

// --- buffer primitives (rune offsets throughout) ---

func (np *notesPanel) editorRunes() []rune {
	return []rune(np.editor.Value())
}

func clampOffset(n, max int) int {
	if n < 0 {
		return 0
	}
	if n > max {
		return max
	}
	return n
}

// setEditorValue replaces the buffer and cursor, keeping
// the textarea store in sync. A trailing newline is kept
// as an empty last line in the store's terms: Value()
// drops it, so the cursor clamps to the stored length.
func (np *notesPanel) setEditorValue(value string, cursor int) {
	np.ensureEditor()
	np.editor.SetValue(value)
	stored := np.editor.Value()
	np.cursor = snapAtomCursor(stored, cursor, -1)
	np.typingGroup = false
}

// resetEditorState clears selection, undo history, mode
// and prompts — a new document's note starts fresh.
func (np *notesPanel) resetEditorState() {
	np.selActive = false
	np.selAnchor = 0
	np.undoStack = nil
	np.redoStack = nil
	np.typingGroup = false
	np.vimOp = 0
	np.vimG = false
	np.promptKind = notesPromptNone
	np.promptInput = ""
	np.promptCursor = 0
	np.promptFE = fieldEdit{}
	np.promptFind = ""
	np.editorMsg = ""
	np.scroll = 0
	np.infoExpanded = false
	np.infoSelected = false
}

// pushUndo records the pre-edit state. Typing coalesces
// into word-sized steps: a group opens on the first
// typed rune and closes on whitespace, so one undo takes
// back one word.
func (np *notesPanel) pushUndo(typing bool, lastRune rune) {
	if typing && np.typingGroup {
		if unicode.IsSpace(lastRune) {
			np.typingGroup = false
		}
		return
	}
	np.undoStack = append(np.undoStack, notesEditState{
		value: np.editor.Value(), cursor: np.cursor,
	})
	if len(np.undoStack) > 200 {
		np.undoStack = np.undoStack[len(np.undoStack)-200:]
	}
	np.redoStack = nil
	np.typingGroup = typing && !unicode.IsSpace(lastRune)
}

// mutate applies a buffer edit as one undo step (typing
// edits coalesce per pushUndo) and schedules autosave.
func (m *pagerModel) notesMutate(value string, cursor int, typing bool, lastRune rune) tea.Cmd {
	np := &m.notes
	np.pushUndo(typing, lastRune)
	np.selActive = false
	np.setEditorValue(value, cursor)
	// setEditorValue closes the typing group; reopen it
	// when this edit is mid-word typing.
	np.typingGroup = typing && !unicode.IsSpace(lastRune)
	np.ensureCursorVisible(m)
	return m.scheduleNotesSave()
}

// insertText inserts text at the cursor, replacing any
// selection. typing marks coalescible typed input.
func (m *pagerModel) notesInsertText(text string, typing bool) tea.Cmd {
	np := &m.notes
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text == "" {
		return nil
	}
	runes := np.editorRunes()
	start, end := np.cursor, np.cursor
	if np.selActive {
		start, end = np.selectionRange()
		start, end = expandAtomRange(np.editor.Value(), start, end)
	} else if np.infoSelected {
		// Typing on the Info unit writes at the note's
		// beginning; the panel itself is not editable.
		np.infoSelected = false
		start, end = 0, 0
	} else if a, ok := np.atomSelected(); ok {
		// Typing beside a selected atom never enters or
		// deletes it: text lands on the line below it.
		at := a.end
		if at < len(runes) && runes[at] == '\n' {
			start, end = at+1, at+1
		} else {
			text = "\n" + text
			start, end = at, at
		}
	}
	var b strings.Builder
	b.WriteString(string(runes[:start]))
	b.WriteString(text)
	b.WriteString(string(runes[end:]))
	last := []rune(text)
	return m.notesMutate(b.String(), start+len(last), typing, last[len(last)-1])
}

// deleteRange deletes [start,end) as one undo step,
// leaving the cursor at start.
func (m *pagerModel) notesDeleteRange(start, end int) tea.Cmd {
	np := &m.notes
	if np.infoSelected {
		return nil // the Info panel is not editable
	}
	runes := np.editorRunes()
	start, end = expandAtomRange(np.editor.Value(), start, end)
	if start >= end {
		return nil
	}
	return m.notesMutate(string(runes[:start])+string(runes[end:]), start, false, 0)
}

func (np *notesPanel) selectionRange() (int, int) {
	a, b := np.selAnchor, np.cursor
	if a > b {
		a, b = b, a
	}
	return a, b
}

func (np *notesPanel) selectedNoteText() string {
	if !np.selActive {
		return ""
	}
	start, end := np.selectionRange()
	start, end = expandAtomRange(np.editor.Value(), start, end)
	runes := np.editorRunes()
	if start >= end {
		return ""
	}
	return string(runes[start:end])
}

// moveCursorTo moves the cursor, extending or clearing
// the selection.
func (m *pagerModel) notesMoveCursor(to int, extend bool) {
	np := &m.notes
	dir := 0
	if to > np.cursor {
		dir = 1
	} else if to < np.cursor {
		dir = -1
	}
	to = snapAtomCursor(np.editor.Value(), to, dir)
	np.infoSelected = false
	if extend {
		if !np.selActive {
			np.selActive = true
			np.selAnchor = np.cursor
		}
	} else {
		np.selActive = false
	}
	np.cursor = to
	np.typingGroup = false
	np.ensureCursorVisible(m)
}

// undo/redo restore buffer+cursor; the restored state is
// itself an edit for autosave purposes.
func (m *pagerModel) notesUndo() tea.Cmd {
	np := &m.notes
	if len(np.undoStack) == 0 {
		return nil
	}
	np.redoStack = append(np.redoStack, notesEditState{
		value: np.editor.Value(), cursor: np.cursor,
	})
	last := np.undoStack[len(np.undoStack)-1]
	np.undoStack = np.undoStack[:len(np.undoStack)-1]
	np.selActive = false
	np.infoSelected = false
	np.setEditorValue(last.value, last.cursor)
	np.ensureCursorVisible(m)
	return m.scheduleNotesSave()
}

func (m *pagerModel) notesRedo() tea.Cmd {
	np := &m.notes
	if len(np.redoStack) == 0 {
		return nil
	}
	np.undoStack = append(np.undoStack, notesEditState{
		value: np.editor.Value(), cursor: np.cursor,
	})
	last := np.redoStack[len(np.redoStack)-1]
	np.redoStack = np.redoStack[:len(np.redoStack)-1]
	np.selActive = false
	np.infoSelected = false
	np.setEditorValue(last.value, last.cursor)
	np.ensureCursorVisible(m)
	return m.scheduleNotesSave()
}

// --- motions ---

func runeClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return 1
	default:
		return 2
	}
}

// wordForwardOffset is the next word start (vim w,
// Ctrl+Right).
func wordForwardOffset(runes []rune, from int) int {
	i := clampOffset(from, len(runes))
	if i < len(runes) {
		class := runeClass(runes[i])
		if class != 0 {
			for i < len(runes) && runeClass(runes[i]) == class {
				i++
			}
		}
		for i < len(runes) && runeClass(runes[i]) == 0 {
			i++
		}
	}
	return i
}

// wordEndOffset is the end of the next word (vim e),
// as an insertion offset just past its last rune.
func wordEndOffset(runes []rune, from int) int {
	i := clampOffset(from, len(runes))
	if i < len(runes) {
		i++
	}
	for i < len(runes) && runeClass(runes[i]) == 0 {
		i++
	}
	if i < len(runes) {
		class := runeClass(runes[i])
		for i < len(runes) && runeClass(runes[i]) == class {
			i++
		}
	}
	return i
}

// wordBackwardOffset is the previous word start (vim b,
// Ctrl+Left).
func wordBackwardOffset(runes []rune, from int) int {
	i := clampOffset(from, len(runes))
	for i > 0 && runeClass(runes[i-1]) == 0 {
		i--
	}
	if i > 0 {
		class := runeClass(runes[i-1])
		for i > 0 && runeClass(runes[i-1]) == class {
			i--
		}
	}
	return i
}

func lineStartOffset(runes []rune, from int) int {
	i := clampOffset(from, len(runes))
	for i > 0 && runes[i-1] != '\n' {
		i--
	}
	return i
}

func lineEndOffset(runes []rune, from int) int {
	i := clampOffset(from, len(runes))
	for i < len(runes) && runes[i] != '\n' {
		i++
	}
	return i
}

// visualRowCol maps the cursor to its display row and
// cell column (Info panel and atom labels included).
func (np *notesPanel) visualRowCol(m *pagerModel, offset int) (row, col int) {
	saved := np.cursor
	np.cursor = offset
	row, col = np.cursorRowCol(m)
	np.cursor = saved
	return row, col
}

// offsetAtVisualRowCol maps a display row + cell column
// back to a buffer offset (Info rows map to 0).
func (np *notesPanel) offsetAtVisualRowCol(m *pagerModel, row, col int) int {
	off, _ := np.offsetAtRowCol(m, row, col)
	return off
}

// ensureCursorVisible scrolls the editor view (display
// rows) so the cursor row is inside it.
func (np *notesPanel) ensureCursorVisible(m *pagerModel) {
	height := max(m.notesPanelHeight()-3, 1)
	row, _ := np.cursorRowCol(m)
	if row < np.scroll {
		np.scroll = row
	}
	if row >= np.scroll+height {
		np.scroll = row - height + 1
	}
	if np.scroll < 0 {
		np.scroll = 0
	}
}

// visualRowTarget resolves a vertical move of delta
// display rows from the cursor to a buffer offset.
// Atom labels and the Info fields are single units
// (v2.13.3): Down from a selected reference exits it to
// the next line even when its label wraps over several
// rows — before, Down landed on the label's next wrapped
// row, mapped back to the atom start, and nothing moved.
// info reports the move landing on the frame-title unit
// (Up from the first note line, or onto the Info
// fields); stay reports no move (Down on a reference on
// the last line creates no text).
func (m *pagerModel) visualRowTarget(delta int) (off int, info, stay bool) {
	np := &m.notes
	inner := max(m.notesPanelWidth()-4, 1)
	rows := m.editorRows(inner)
	row, col := np.cursorRowCol(m)
	firstBuffer := 0
	for i, r := range rows {
		if !r.info {
			firstBuffer = i
			break
		}
	}
	if np.infoSelected {
		if delta < 0 {
			return 0, true, false
		}
		off, _ = np.offsetAtRowCol(m, firstBuffer+(delta-1), col)
		return off, false, false
	}
	if delta > 0 && row < len(rows) && rows[row].atomIdx >= 0 {
		// Exit the atom whole: first row after its label,
		// remaining steps continue from there, at the
		// column the cursor carried into the atom.
		atomIdx := rows[row].atomIdx
		target := row
		for target < len(rows) && rows[target].atomIdx == atomIdx {
			target++
		}
		if target >= len(rows) {
			return np.cursor, false, true
		}
		off, _ = np.offsetAtRowCol(m, target+(delta-1), np.atomGoalCol)
		return off, false, false
	}
	if delta < 0 && row <= firstBuffer {
		// Up from the first note line selects the frame
		// title (v2.13.3), collapsed or expanded.
		return 0, true, false
	}
	target := row + delta
	off, info = np.offsetAtRowCol(m, target, col)
	if delta > 0 && target < len(rows) && rows[target].atomIdx >= 0 &&
		rows[row].atomIdx == rows[target].atomIdx {
		// A page move landing inside the same atom's
		// wrapped label still exits it.
		for target < len(rows) && rows[target].atomIdx == rows[row].atomIdx {
			target++
		}
		if target >= len(rows) {
			return np.cursor, false, true
		}
		off, _ = np.offsetAtRowCol(m, target, np.atomGoalCol)
		return off, false, false
	}
	return off, info, false
}

// moveVisualRows moves the cursor by display rows,
// keeping its cell column. The frame title and atom
// labels are single units: landing on one selects it.
func (m *pagerModel) notesMoveVisualRows(delta int, extend bool) {
	np := &m.notes
	_, col := np.cursorRowCol(m)
	off, info, stay := m.visualRowTarget(delta)
	if stay && !extend {
		return
	}
	if info && !extend {
		np.infoSelected = true
		np.selActive = false
		np.cursor = 0
		np.typingGroup = false
		np.ensureCursorVisible(m)
		return
	}
	np.infoSelected = false
	m.notesMoveCursor(off, extend)
	if _, ok := np.atomSelected(); ok {
		// Remember the column carried into the atom, so
		// Down exits at that column (v2.13.3).
		np.atomGoalCol = col
	}
}

// --- clipboard ---

func copyNoteText(text string) {
	copyText(text) // clipboard + last-copy register (R23)
}

// --- find / replace / goto prompts ---

func (m *pagerModel) notesFindNext(query string, from int) bool {
	np := &m.notes
	if query == "" {
		return false
	}
	runes := np.editorRunes()
	needle := []rune(query)
	atoms := editorAtoms(np.editor.Value())
	search := func(start int) int {
		for i := start; i+len(needle) <= len(runes); i++ {
			if _, inAtom := atomAt(atoms, i); inAtom {
				continue
			}
			match := true
			for j := range needle {
				if runes[i+j] != needle[j] {
					match = false
					break
				}
			}
			if match {
				return i
			}
		}
		return -1
	}
	at := search(clampOffset(from, len(runes)))
	if at < 0 {
		at = search(0)
	}
	if at < 0 {
		np.editorMsg = "not found: " + query
		return false
	}
	np.selActive = true
	np.selAnchor = at
	np.cursor = at + len(needle)
	np.lastFind = query
	np.editorMsg = ""
	np.ensureCursorVisible(m)
	return true
}

// notesPromptKey edits the find/replace/go-to prompt
// through the shared field core (R21): Ctrl+C/X/V/A/Z/Y
// and selection work in the prompt, Ctrl+r is inert,
// paste lands in the prompt (notesPaste), and Esc
// discards without confirming (R16).
func (m *pagerModel) notesPromptKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	switch msg.String() {
	case keyEsc:
		np.promptKind = notesPromptNone
		np.promptInput = ""
		np.promptCursor = 0
		np.promptFE = fieldEdit{}
		return nil
	case "enter":
		input := np.promptInput
		kind := np.promptKind
		np.promptInput = ""
		np.promptCursor = 0
		np.promptFE = fieldEdit{}
		switch kind {
		case notesPromptFind, notesPromptVimSearch:
			np.promptKind = notesPromptNone
			m.notesFindNext(input, np.cursor+1)
		case notesPromptReplaceFind:
			np.promptFind = input
			np.promptKind = notesPromptReplaceWith
		case notesPromptReplaceWith:
			np.promptKind = notesPromptNone
			return m.notesReplaceAll(np.promptFind, input)
		case notesPromptGoto:
			np.promptKind = notesPromptNone
			if n, err := strconv.Atoi(strings.TrimSpace(input)); err == nil && n >= 1 {
				lines := strings.Split(np.editor.Value(), "\n")
				if n > len(lines) {
					n = len(lines)
				}
				off := 0
				for i := 0; i < n-1; i++ {
					off += len([]rune(lines[i])) + 1
				}
				m.notesMoveCursor(off, false)
			}
		}
		return nil
	}
	if v, c, handled := np.promptFE.key(np.promptInput,
		np.promptCursor, msg); handled {
		np.promptInput, np.promptCursor = v, c
	}
	return nil
}

// openNotesPrompt arms a prompt with its field-editor
// state reset and the cursor at the end.
func (np *notesPanel) openNotesPrompt(kind notesPromptKind, input string) {
	np.promptKind = kind
	np.promptInput = input
	np.promptCursor = len([]rune(input))
	np.promptFE = fieldEdit{}
}

func (m *pagerModel) notesReplaceAll(find, replace string) tea.Cmd {
	np := &m.notes
	if find == "" {
		return nil
	}
	value := np.editor.Value()
	// Reference atoms are not editable text: replace
	// only outside their lines.
	lines := strings.Split(value, "\n")
	count := 0
	for i, line := range lines {
		if _, isRef := parseDocRefLine(line); isRef {
			continue
		}
		count += strings.Count(line, find)
		lines[i] = strings.ReplaceAll(line, find, replace)
	}
	if count == 0 {
		np.editorMsg = "not found: " + find
		return nil
	}
	newValue := strings.Join(lines, "\n")
	cmd := m.notesMutate(newValue, np.cursor, false, 0)
	np.editorMsg = "replaced " + strconv.Itoa(count)
	m.notesFindNext(replace, 0)
	return cmd
}

// --- key handling ---

// notesKey handles keys while the editor is focused,
// dispatching on the configured binding set.
func (m *pagerModel) notesKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	np.editorMsg = ""
	if np.promptKind != notesPromptNone {
		return m.notesPromptKey(msg)
	}
	// Ctrl+r writes / Ctrl+R collects a reference from
	// the body selection (design B46), both binding
	// sets. With no body selection Ctrl+r keeps its
	// editor meaning (Vim redo). Alt+R is gone.
	if isCollectKey(msg) {
		return m.createReference(true)
	}
	if msg.String() == "ctrl+r" && m.tsel.active {
		return m.createReference(false)
	}
	if (msg.String() == "enter" || msg.String() == "space") &&
		np.infoSelected {
		// Enter/Space on the frame title toggles the Info
		// fields (v2.13.3).
		np.infoExpanded = !np.infoExpanded
		np.ensureCursorVisible(m)
		return nil
	}
	if msg.String() == "enter" {
		if a, ok := np.atomSelected(); ok &&
			(!m.notesVimKeys() || np.vimMode == vimNormal) {
			return m.followDocRef(a.ref)
		}
		// Enter on a hypothes.is reference link in the
		// note follows it (design B46): ordinary
		// Markdown, no atomic token.
		if id, ok := hypLinkAtCursor(np.editor.Value(), np.cursor); ok &&
			(!m.notesVimKeys() || np.vimMode == vimNormal) {
			return m.followHypReference(id)
		}
	}
	// Keys other than movement/Enter/Esc act on the note
	// itself, leaving the Info unit (vim dd after gg,
	// visual, operators).
	if np.infoSelected {
		switch msg.String() {
		case "enter", "space", keyEsc, "up", "down", "left", "right",
			"ctrl+p", "ctrl+n", "ctrl+b":
		default:
			np.infoSelected = false
		}
	}
	before := np.cursor
	wasInfo := np.infoSelected
	var cmd tea.Cmd
	if m.notesVimKeys() {
		cmd = m.notesVimKey(msg)
	} else {
		cmd = m.notesMseditKey(msg)
	}
	// Cursor leaving a reference clears the body
	// highlight (v2.13.2); landing on one does nothing
	// but select it.
	if np.sidebar.focused && (np.cursor != before || wasInfo != np.infoSelected) {
		m.clearRefHighlightIfDeselected()
	}
	return cmd
}

// notesInsertModeKey is the shared typing layer: msedit
// always, vim in insert mode. handled=false means the
// caller (vim normal) should interpret the key itself.
func (m *pagerModel) notesTypingKey(msg tea.KeyPressMsg, vimInsert bool) (tea.Cmd, bool) {
	np := &m.notes
	key := msg.String()
	runes := np.editorRunes()
	switch key {
	case "ctrl+z":
		return m.notesUndo(), true
	case "ctrl+y":
		if !vimInsert {
			return m.notesRedo(), true
		}
	case "ctrl+a":
		if !vimInsert {
			np.selActive = true
			np.selAnchor = 0
			np.cursor = len(runes)
			np.ensureCursorVisible(m)
			return nil, true
		}
	case "ctrl+x":
		if !vimInsert {
			if text := np.selectedNoteText(); text != "" {
				copyNoteText(text)
				np.yank, np.yankLine = text, false
				start, end := np.selectionRange()
				return m.notesDeleteRange(start, end), true
			}
			return nil, true
		}
	case "ctrl+c":
		if !vimInsert {
			if text := np.selectedNoteText(); text != "" {
				copyNoteText(text)
				np.yank, np.yankLine = text, false
			}
			return nil, true
		}
	case "ctrl+v":
		if !vimInsert {
			// Last-copy register, never the OS
			// clipboard (R23).
			if lastCopy != "" {
				return m.notesInsertText(lastCopy, false), true
			}
			return nil, true
		}
	case "ctrl+f":
		if !vimInsert {
			np.openNotesPrompt(notesPromptFind, np.lastFind)
			return nil, true
		}
		m.notesMoveCursor(np.cursor+1, false)
		return nil, true
	case "ctrl+h":
		if !vimInsert {
			np.openNotesPrompt(notesPromptReplaceFind, np.lastFind)
			return nil, true
		}
		// Vim insert: Ctrl+H is backspace.
		if np.selActive {
			start, end := np.selectionRange()
			return m.notesDeleteRange(start, end), true
		}
		if np.cursor > 0 {
			return m.notesDeleteRange(np.cursor-1, np.cursor), true
		}
		return nil, true
	case "ctrl+g":
		if !vimInsert {
			np.openNotesPrompt(notesPromptGoto, "")
			return nil, true
		}
	case "shift+left":
		m.notesMoveCursor(np.cursor-1, true)
		return nil, true
	case "shift+right":
		m.notesMoveCursor(np.cursor+1, true)
		return nil, true
	case "shift+up":
		m.notesMoveVisualRows(-1, true)
		return nil, true
	case "shift+down":
		m.notesMoveVisualRows(1, true)
		return nil, true
	case "shift+home":
		m.notesMoveCursor(lineStartOffset(runes, np.cursor), true)
		return nil, true
	case "shift+end":
		m.notesMoveCursor(lineEndOffset(runes, np.cursor), true)
		return nil, true
	case "shift+pgup":
		m.notesMoveVisualRows(-max(m.notesPanelHeight()-3, 1), true)
		return nil, true
	case "shift+pgdown", "shift+pgdn":
		m.notesMoveVisualRows(max(m.notesPanelHeight()-3, 1), true)
		return nil, true
	case "ctrl+shift+left", "alt+shift+left":
		m.notesMoveCursor(wordBackwardOffset(runes, np.cursor), true)
		return nil, true
	case "ctrl+shift+right", "alt+shift+right":
		m.notesMoveCursor(wordForwardOffset(runes, np.cursor), true)
		return nil, true
	case "left", "ctrl+b":
		// Left never leaves the editor (v2.15.1,
		// reverting v2.13.4): it is always the
		// previous character, wrapping from a line
		// start to the previous line's end. Esc
		// leaves. Ctrl+B is the same motion.
		if np.infoSelected {
			return nil, true
		}
		if np.cursor == 0 && !np.selActive {
			np.infoSelected = true
			np.ensureCursorVisible(m)
			return nil, true
		}
		if np.selActive {
			start, _ := np.selectionRange()
			m.notesMoveCursor(start, false)
		} else {
			m.notesMoveCursor(np.cursor-1, false)
		}
		return nil, true
	case "right":
		if np.infoSelected {
			np.infoSelected = false
			np.cursor = snapAtomCursor(np.editor.Value(), 0, 1)
			np.ensureCursorVisible(m)
			return nil, true
		}
		if np.selActive && key == "right" {
			_, end := np.selectionRange()
			m.notesMoveCursor(end, false)
		} else {
			m.notesMoveCursor(np.cursor+1, false)
		}
		return nil, true
	case "up", "ctrl+p":
		m.notesMoveVisualRows(-1, false)
		return nil, true
	case "down", "ctrl+n":
		m.notesMoveVisualRows(1, false)
		return nil, true
	case "home":
		m.notesMoveCursor(lineStartOffset(runes, np.cursor), false)
		return nil, true
	case "end", "ctrl+e":
		m.notesMoveCursor(lineEndOffset(runes, np.cursor), false)
		return nil, true
	case "ctrl+home":
		np.infoSelected = true
		np.selActive = false
		np.cursor = 0
		np.ensureCursorVisible(m)
		return nil, true
	case "ctrl+end":
		m.notesMoveCursor(len(runes), false)
		return nil, true
	case "ctrl+left", "alt+left", "alt+b":
		m.notesMoveCursor(wordBackwardOffset(runes, np.cursor), false)
		return nil, true
	case "ctrl+right", "alt+right", "alt+f":
		m.notesMoveCursor(wordForwardOffset(runes, np.cursor), false)
		return nil, true
	case "pgup":
		m.notesMoveVisualRows(-max(m.notesPanelHeight()-3, 1), false)
		return nil, true
	case "pgdown", "pgdn":
		m.notesMoveVisualRows(max(m.notesPanelHeight()-3, 1), false)
		return nil, true
	case "backspace":
		if np.infoSelected {
			return nil, true
		}
		if a, ok := np.atomSelected(); ok {
			return m.deleteAtom(a), true
		}
		if np.selActive {
			start, end := np.selectionRange()
			return m.notesDeleteRange(start, end), true
		}
		// At the start of the line below an atom,
		// Backspace removes the atom whole.
		for _, a := range editorAtoms(np.editor.Value()) {
			if np.cursor == a.end+1 {
				return m.deleteAtom(a), true
			}
		}
		if np.cursor > 0 {
			return m.notesDeleteRange(np.cursor-1, np.cursor), true
		}
		if np.cursor == 0 {
			np.infoSelected = true
			np.ensureCursorVisible(m)
		}
		return nil, true
	case "delete", "ctrl+d":
		if np.infoSelected {
			return nil, true
		}
		if a, ok := np.atomSelected(); ok {
			return m.deleteAtom(a), true
		}
		if np.selActive {
			start, end := np.selectionRange()
			return m.notesDeleteRange(start, end), true
		}
		// At the end of the line above an atom, Delete
		// removes the atom whole instead of joining.
		for _, a := range editorAtoms(np.editor.Value()) {
			if np.cursor == a.start-1 && np.cursor >= 0 &&
				runes[np.cursor] == '\n' {
				return m.deleteAtom(a), true
			}
		}
		if np.cursor < len(runes) {
			return m.notesDeleteRange(np.cursor, np.cursor+1), true
		}
		return nil, true
	case "ctrl+w", "alt+backspace":
		if np.selActive {
			start, end := np.selectionRange()
			return m.notesDeleteRange(start, end), true
		}
		return m.notesDeleteRange(wordBackwardOffset(runes, np.cursor), np.cursor), true
	case "alt+d", "alt+delete":
		if np.selActive {
			start, end := np.selectionRange()
			return m.notesDeleteRange(start, end), true
		}
		return m.notesDeleteRange(np.cursor, wordForwardOffset(runes, np.cursor)), true
	case "ctrl+k":
		return m.notesDeleteRange(np.cursor, lineEndOffset(runes, np.cursor)), true
	case "ctrl+u":
		return m.notesDeleteRange(lineStartOffset(runes, np.cursor), np.cursor), true
	case "enter":
		return m.notesInsertText("\n", true), true
	case "tab":
		return m.notesInsertText("    ", true), true
	}
	if msg.Text != "" {
		return m.notesInsertText(msg.Text, true), true
	}
	return nil, false
}

func (m *pagerModel) notesMseditKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	if msg.String() == keyEsc {
		// Esc leaves the editor to the main text, panel
		// open (Esc ladder); focus is the body even if
		// the navbar walk was last in a panel (v2.13.3).
		m.flushNotes()
		np.selActive = false
		m.focusBody()
		return nil
	}
	cmd, _ := m.notesTypingKey(msg, false)
	return cmd
}

// --- vim subset ---

func (m *pagerModel) notesVimKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	key := msg.String()
	switch np.vimMode {
	case vimInsert:
		if key == keyEsc || key == "ctrl+c" {
			np.vimMode = vimNormal
			np.typingGroup = false
			if np.cursor > 0 {
				np.cursor = snapAtomCursor(np.editor.Value(), np.cursor-1, -1)
			}
			np.ensureCursorVisible(m)
			return nil
		}
		cmd, _ := m.notesTypingKey(msg, true)
		return cmd
	case vimVisual:
		return m.notesVimVisualKey(msg)
	default:
		return m.notesVimNormalKey(msg)
	}
}

// vimMotionTarget resolves a motion key to a target
// offset and linewise flag. ok=false: not a motion.
func (m *pagerModel) vimMotionTarget(key string) (target int, linewise bool, ok bool) {
	np := &m.notes
	runes := np.editorRunes()
	switch key {
	case "h", "left":
		// Vim motions stay on the line (v2.15.1):
		// h at column 0 goes nowhere, and dh/visual
		// h there act on nothing.
		return max(lineStartOffset(runes, np.cursor),
			np.cursor-1), false, true
	case "l", "right":
		return np.cursor + 1, false, true
	case "j", "down":
		off, _, _ := m.visualRowTarget(1)
		return off, false, true
	case "k", "up":
		off, _, _ := m.visualRowTarget(-1)
		return off, false, true
	case "w":
		return wordForwardOffset(runes, np.cursor), false, true
	case "b":
		return wordBackwardOffset(runes, np.cursor), false, true
	case "e":
		return wordEndOffset(runes, np.cursor), false, true
	case "0", "home":
		return lineStartOffset(runes, np.cursor), false, true
	case "$", "end":
		return lineEndOffset(runes, np.cursor), false, true
	case "G":
		return len(runes), true, true
	}
	return 0, false, false
}

// vimOperatorRange computes the [start,end) an operator
// acts on for a motion, linewise motions expanded to
// whole lines including the trailing newline.
func (m *pagerModel) vimOperatorRange(op byte, key string, target int, linewise bool) (int, int) {
	np := &m.notes
	runes := np.editorRunes()
	if linewise {
		start := lineStartOffset(runes, min(np.cursor, target))
		end := lineEndOffset(runes, max(np.cursor, target))
		if end < len(runes) {
			end++ // trailing newline
		} else if start > 0 {
			start-- // last line: take the preceding newline
		}
		return start, end
	}
	start, end := np.cursor, target
	if start > end {
		start, end = end, start
	}
	// e is inclusive; l/x-style forward char motions with
	// d/c/y delete the character under the cursor too.
	if key == "e" || key == "l" || key == "right" {
		// target already past the last char for e; for l
		// target is cursor+1. Nothing to add.
	}
	return clampOffset(start, len(runes)), clampOffset(end, len(runes))
}

// vimApplyOperator runs d/c/y over [start,end).
func (m *pagerModel) vimApplyOperator(op byte, start, end int, linewise bool) tea.Cmd {
	np := &m.notes
	runes := np.editorRunes()
	start, end = expandAtomRange(np.editor.Value(), start, end)
	if start > end {
		start, end = end, start
	}
	np.yank = string(runes[start:end])
	np.yankLine = linewise
	switch op {
	case 'y':
		np.cursor = start
		np.selActive = false
		np.ensureCursorVisible(m)
		return nil
	case 'd':
		return m.notesDeleteRange(start, end)
	case 'c':
		cmd := m.notesDeleteRange(start, end)
		np.vimMode = vimInsert
		return cmd
	}
	return nil
}

func (m *pagerModel) notesVimNormalKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	key := msg.String()
	runes := np.editorRunes()

	// Pending operator: the next key is its motion (or
	// the operator doubled for whole-line).
	if np.vimOp != 0 && np.vimG {
		np.vimG = false
		op := np.vimOp
		np.vimOp = 0
		if key == "g" {
			start, end := m.vimOperatorRange(op, "gg", 0, true)
			return m.vimApplyOperator(op, start, end, true)
		}
		return nil
	}
	if np.vimOp != 0 {
		op := np.vimOp
		np.vimOp = 0
		if key == keyEsc {
			return nil
		}
		if len(key) == 1 && key[0] == op {
			start := lineStartOffset(runes, np.cursor)
			end := lineEndOffset(runes, np.cursor)
			if end < len(runes) {
				end++
			} else if start > 0 {
				start--
			}
			return m.vimApplyOperator(op, start, end, true)
		}
		if key == "g" {
			// dgg / cgg / ygg: to the first line. The
			// second g is consumed by vimG below via a
			// re-armed operator.
			np.vimOp = op
			np.vimG = true
			return nil
		}
		if target, linewise, ok := m.vimMotionTarget(key); ok {
			if op == 'c' && key == "w" {
				// Vim cw changes to the word end, not
				// including trailing space (cw == ce).
				target = wordEndOffset(runes, np.cursor)
			}
			// dj/dk are linewise in vim.
			if key == "j" || key == "k" || key == "down" || key == "up" {
				linewise = true
			}
			start, end := m.vimOperatorRange(op, key, target, linewise)
			return m.vimApplyOperator(op, start, end, linewise)
		}
		return nil
	}
	if np.vimG {
		np.vimG = false
		if key == "g" {
			if np.vimOp != 0 {
				op := np.vimOp
				np.vimOp = 0
				start, end := m.vimOperatorRange(op, "gg", 0, true)
				return m.vimApplyOperator(op, start, end, true)
			}
			np.infoSelected = true
			np.selActive = false
			np.cursor = 0
			np.ensureCursorVisible(m)
		}
		return nil
	}

	switch key {
	case keyEsc:
		// Normal -> main text focus, panel stays open
		// (v2.13.3).
		m.flushNotes()
		np.selActive = false
		m.focusBody()
		return nil
	case "i":
		np.vimMode = vimInsert
		return nil
	case "a":
		np.vimMode = vimInsert
		if np.cursor < lineEndOffset(runes, np.cursor) {
			np.cursor++
		}
		return nil
	case "A":
		np.vimMode = vimInsert
		np.cursor = lineEndOffset(runes, np.cursor)
		np.ensureCursorVisible(m)
		return nil
	case "o":
		runes = np.editorRunes()
		end := lineEndOffset(runes, np.cursor)
		np.vimMode = vimInsert
		cmd := m.notesMutate(
			string(runes[:end])+"\n"+string(runes[end:]), end+1, false, 0)
		return cmd
	case "O":
		runes = np.editorRunes()
		start := lineStartOffset(runes, np.cursor)
		np.vimMode = vimInsert
		cmd := m.notesMutate(
			string(runes[:start])+"\n"+string(runes[start:]), start, false, 0)
		return cmd
	case "v":
		np.vimMode = vimVisual
		np.selActive = true
		np.selAnchor = np.cursor
		return nil
	case "V":
		np.vimMode = vimVisual
		np.selActive = true
		np.selAnchor = lineStartOffset(runes, np.cursor)
		np.cursor = lineEndOffset(runes, np.cursor)
		np.ensureCursorVisible(m)
		return nil
	case "d", "c", "y":
		np.vimOp = key[0]
		return nil
	case "x":
		if a, ok := np.atomSelected(); ok {
			np.yank = string(runes[a.start:a.end])
			np.yankLine = false
			return m.deleteAtom(a)
		}
		if np.cursor < len(runes) && runes[np.cursor] != '\n' {
			np.yank = string(runes[np.cursor : np.cursor+1])
			np.yankLine = false
			return m.notesDeleteRange(np.cursor, np.cursor+1)
		}
		return nil
	case "p", "P":
		cmd := m.vimPaste(key == "P")
		return cmd
	case "u":
		return m.notesUndo()
	case "ctrl+r":
		return m.notesRedo()
	case "g":
		np.vimG = true
		return nil
	case "/":
		np.openNotesPrompt(notesPromptVimSearch, "")
		return nil
	case "n":
		if np.lastFind != "" {
			from := np.cursor + 1
			if np.selActive {
				from = np.selAnchor + 1
			}
			m.notesFindNext(np.lastFind, from)
		}
		return nil
	case "N":
		if np.lastFind != "" {
			m.notesFindPrev(np.lastFind)
		}
		return nil
	case "ctrl+z":
		return m.notesUndo()
	case "j", "down":
		m.notesMoveVisualRows(1, false)
		return nil
	case "k", "up":
		m.notesMoveVisualRows(-1, false)
		return nil
	case "h", "left":
		// h/Left never leaves the editor (v2.15.1,
		// reverting v2.13.4) and stays at column 0
		// on its line; Esc leaves.
		if np.infoSelected {
			return nil
		}
		m.notesMoveCursor(max(lineStartOffset(runes, np.cursor),
			np.cursor-1), false)
		return nil
	}
	if target, _, ok := m.vimMotionTarget(key); ok {
		m.notesMoveCursor(target, false)
	}
	return nil
}

func (m *pagerModel) notesFindPrev(query string) {
	np := &m.notes
	runes := np.editorRunes()
	needle := []rune(query)
	for i := np.cursor - 1; i >= 0; i-- {
		if i+len(needle) > len(runes) {
			continue
		}
		match := true
		for j := range needle {
			if runes[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			np.selActive = true
			np.selAnchor = i
			np.cursor = i + len(needle)
			np.ensureCursorVisible(m)
			return
		}
	}
	np.editorMsg = "not found: " + query
}

func (m *pagerModel) vimPaste(before bool) tea.Cmd {
	np := &m.notes
	if np.yank == "" {
		return nil
	}
	runes := np.editorRunes()
	if np.yankLine {
		text := np.yank
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		at := lineEndOffset(runes, np.cursor)
		if at < len(runes) {
			at++ // start of next line
		} else if len(runes) > 0 {
			// Last line without newline: open one below.
			return m.notesMutate(string(runes)+"\n"+
				strings.TrimSuffix(text, "\n"),
				len(runes)+1, false, 0)
		}
		if before {
			at = lineStartOffset(runes, np.cursor)
		}
		return m.notesMutate(string(runes[:at])+text+string(runes[at:]),
			at, false, 0)
	}
	at := np.cursor
	if !before && at < lineEndOffset(runes, np.cursor) {
		at++
	}
	return m.notesMutate(string(runes[:at])+np.yank+string(runes[at:]),
		at+len([]rune(np.yank))-1, false, 0)
}

func (m *pagerModel) notesVimVisualKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	key := msg.String()
	if np.vimG {
		np.vimG = false
		if key == "g" {
			m.notesMoveCursor(0, true)
		}
		return nil
	}
	switch key {
	case keyEsc, "v", "V":
		np.vimMode = vimNormal
		np.selActive = false
		return nil
	case "d", "x", "c", "y":
		start, end := np.selectionRange()
		// Visual selection is inclusive of the cursor
		// character when the cursor is the moving end.
		if np.cursor >= np.selAnchor && end < len(np.editorRunes()) {
			end++
		}
		np.vimMode = vimNormal
		np.selActive = false
		op := key[0]
		if op == 'x' {
			op = 'd'
		}
		return m.vimApplyOperator(op, start, end, false)
	case "g":
		np.vimG = true
		return nil
	case "j", "down":
		m.notesMoveVisualRows(1, true)
		return nil
	case "k", "up":
		m.notesMoveVisualRows(-1, true)
		return nil
	}
	if target, _, ok := m.vimMotionTarget(key); ok {
		m.notesMoveCursor(target, true)
	}
	return nil
}

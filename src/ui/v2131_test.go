package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.13.1: atomic references, insertion placement, middle
// scroll, Esc ladder, DOCNOTE title, Info panel, bottom
// path bar (Paulo's seven readings, Dec 19, 2026).

func longDocBody() string {
	var b strings.Builder
	b.WriteString("# Book\n\n## Chapter One\n\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "Filler paragraph %d with ordinary words.\n\n", i)
	}
	b.WriteString("The quoted passage stands here today.\n\n")
	for i := 60; i < 120; i++ {
		fmt.Fprintf(&b, "Filler paragraph %d with ordinary words.\n\n", i)
	}
	return b.String()
}

// seedAtomDocnote creates a docnote with one reference
// via the real pending flow, then resets the buffer to a
// stale v2.13.0 stored form around it.
func seedAtomDocnote(t *testing.T) pagerModel {
	t.Helper()
	m, _ := notesPager(t, longDocBody(), 160, 40)
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "thought")
	m.flushNotes()
	var ref docRef
	for _, l := range strings.Split(m.notes.editor.Value(), "\n") {
		if r, ok := parseDocRefLine(l); ok {
			ref = r
		}
	}
	if ref.hash == "" {
		t.Fatal("no reference seeded")
	}
	m.notes.setEditorValue("above line\n"+ref.raw+"\nbelow line", 0)
	m.notes.sidebar.open = true
	m.notes.sidebar.focused = true
	m.notes.scroll = 0
	return m
}

func TestAtomEditor2131(t *testing.T) {
	m := seedAtomDocnote(t)
	// Focused rendering is the ¶ label, never the stored line.
	joined := strings.Join(m.notes.renderEditorLines(&m), "\n")
	if strings.Contains(joined, "#:~:text=") || !strings.Contains(plainOf(joined), "¶ ") {
		t.Errorf("focused render not atomic label:\n%s", plainOf(joined))
	}
	// Cursor from above selects the whole atom and does
	// nothing else (v2.13.2): no scroll, no highlight.
	yoff0 := m.viewport.YOffset()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if _, ok := m.notes.atomSelected(); !ok {
		t.Fatalf("down did not select atom, cursor=%d", m.notes.cursor)
	}
	if m.refHighlight != nil || m.viewport.YOffset() != yoff0 {
		t.Fatal("atom select scrolled/highlighted")
	}
	// Right steps over it as one character. Left from
	// the below line's left edge leaves the editor for
	// the main text (v2.13.4, superseding reselect).
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if _, ok := m.notes.atomSelected(); ok {
		t.Error("right did not step over atom")
	}
	if !strings.HasPrefix(m.notes.editor.Value()[m.notes.cursor:], "below") {
		t.Errorf("right landed at %d, want below line", m.notes.cursor)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.notesFocused() {
		t.Error("left at left edge did not leave editor")
	}
	m.notes.sidebar.focused = true
	m.notes.cursor = editorAtoms(m.notes.editor.Value())[0].start
	// Typing beside it never enters or deletes it.
	m = typeNotesKeys(m, "x")
	if !strings.Contains(m.notes.editor.Value(), "#:~:text=") ||
		!strings.Contains(m.notes.editor.Value(), "xbelow line") {
		t.Errorf("typing at atom corrupted buffer:\n%s", m.notes.editor.Value())
	}
	// Backspace at the line below removes it whole.
	m.notes.setEditorValue(strings.Replace(m.notes.editor.Value(),
		"xbelow", "below", 1), 0)
	atoms := editorAtoms(m.notes.editor.Value())
	m.notes.cursor = atoms[0].end + 1
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Errorf("backspace did not delete atom:\n%s", m.notes.editor.Value())
	}
	// Undo restores; Delete on the atom removes it.
	m, _ = m.update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	atoms = editorAtoms(m.notes.editor.Value())
	if len(atoms) != 1 {
		t.Fatal("undo did not restore atom")
	}
	m.notes.cursor = atoms[0].start
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Errorf("delete did not delete atom:\n%s", m.notes.editor.Value())
	}
}

func TestAtomBrokenAndMiddleScroll2131(t *testing.T) {
	m := seedAtomDocnote(t)
	// Middle scroll on Enter (v2.13.2): passage line sits
	// near viewport middle; walking in alone did nothing.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.refHighlight != nil {
		t.Fatal("walk-in highlighted")
	}
	m, _ = m.update(kEnter)
	if m.refHighlight == nil {
		t.Fatal("no highlight")
	}
	canon := -1
	for ln, r := range m.canonSrcMap {
		if r.hi >= m.refHighlight.srcLo && r.lo <= m.refHighlight.srcHi {
			canon = ln
			break
		}
	}
	line := m.canonToDisp[canon]
	want := line - m.viewport.Height()/2
	if diff := m.viewport.YOffset() - want; diff < -1 || diff > 1 {
		t.Errorf("YOffset=%d, want middle %d (passage line %d, height %d)",
			m.viewport.YOffset(), want, line, m.viewport.Height())
	}
	// Broken atom: selectable, nothing else happens.
	broken := docRef{hash: strings.Repeat("ef", 32),
		textStart: "nothing here at all"}
	broken.raw = formatDocRef(broken)
	m.notes.setEditorValue("above\n"+broken.raw+"\nbelow", 0)
	m.notes.sidebar.focused = true
	m.refHighlight = nil
	yoff := m.viewport.YOffset()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if _, ok := m.notes.atomSelected(); !ok {
		t.Fatal("broken atom not selected")
	}
	if m.notes.editorMsg != "" {
		t.Errorf("broken select showed %q, want silence", m.notes.editorMsg)
	}
	if m.viewport.YOffset() != yoff || m.refHighlight != nil {
		t.Error("broken atom scrolled/highlighted")
	}
}

func TestInsertionAboveCursorLine2131(t *testing.T) {
	body := "# Book\n\nThe quoted passage stands here today.\n"
	// First typed character: reference above cursor line.
	m, _ := notesPager(t, body, 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "first\nsecond")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	if m.notes.pendingRef == nil {
		t.Fatal("no pending reference")
	}
	m = typeNotesKeys(m, "x")
	lines := strings.Split(m.notes.editor.Value(), "\n")
	if len(lines) != 3 || lines[0] != "first" ||
		!strings.Contains(lines[1], "#:~:text=") || lines[2] != "secondx" {
		t.Errorf("insertion placement wrong:\n%s", m.notes.editor.Value())
	}
	// Alt+R mid-writing, panel already open, selection
	// made after opening: re-inserts above cursor line.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	selectRenderedLine(t, &m, "quoted passage")
	// Click straight into the editor (arms pending), then Alt+R.
	x0, y0, _, _ := m.notesPanelRect()
	m.notesMouseClick(x0+5, y0+5)
	m, _ = m.update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModAlt})
	if n := strings.Count(m.notes.editor.Value(), "#:~:text="); n != 2 {
		t.Errorf("Alt+R inserted %d references total, want 2:\n%s",
			n, m.notes.editor.Value())
	}
	// Vim mode Alt+R too; Ctrl+R stays redo.
	m2, _ := notesPager(t, body, 160, 40)
	m2.common.cfg.NotesEditorKeys = "vim"
	m2 = typeNotesKeys(m2, "m")
	m2 = typeNotesKeys(m2, "iseed")
	m2, _ = m2.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m2, _ = m2.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	selectRenderedLine(t, &m2, "quoted passage")
	m2 = typeNotesKeys(m2, "m")
	m2, _ = m2.update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModAlt})
	if !strings.Contains(m2.notes.editor.Value(), "#:~:text=") {
		t.Errorf("vim Alt+R did not insert:\n%s", m2.notes.editor.Value())
	}
}

func TestEscLadder2131(t *testing.T) {
	body := "# Book\n\n## Chapter\n\nText here.\n"
	// msedit: editor -> body -> panel closed -> navbar
	// closed -> Exit dialog.
	m, _ := notesPager(t, body, 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note")
	m.tocOverride = tocOvrOpen
	m, _ = m.update(kEsc)
	if m.notesFocused() || !m.notes.sidebar.open {
		t.Fatal("Esc 1: want body focus, panel open")
	}
	m, _ = m.update(kEsc)
	if m.notes.sidebar.open {
		t.Fatal("Esc 2: panel still open")
	}
	m, _ = m.update(kEsc)
	if m.tocOpen() {
		t.Fatal("Esc 3: navbar still open")
	}
	_, cmd := m.update(kEsc)
	if cmd == nil {
		t.Fatal("Esc 4: no command")
	}
	if _, ok := cmd().(exitDialogMsg); !ok {
		t.Errorf("Esc 4 produced %T, want exitDialogMsg", cmd())
	}
	// Vim: insert -> normal -> body -> panel -> navbar -> exit.
	m, _ = notesPager(t, body, 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "inote")
	m.tocOverride = tocOvrOpen
	m, _ = m.update(kEsc)
	if m.notes.vimMode != vimNormal || !m.notesFocused() {
		t.Fatal("vim Esc 1: want normal mode, focused")
	}
	m, _ = m.update(kEsc)
	if m.notesFocused() || !m.notes.sidebar.open {
		t.Fatal("vim Esc 2: want body focus, panel open")
	}
	m, _ = m.update(kEsc)
	if m.notes.sidebar.open {
		t.Fatal("vim Esc 3: panel still open")
	}
	m, _ = m.update(kEsc)
	if m.tocOpen() {
		t.Fatal("vim Esc 4: navbar still open")
	}
	_, cmd = m.update(kEsc)
	if cmd == nil {
		t.Fatal("vim Esc 5: no command")
	}
	if _, ok := cmd().(exitDialogMsg); !ok {
		t.Errorf("vim Esc 5 produced %T, want exitDialogMsg", cmd())
	}
}

func TestDocnoteTitleInfoBottom2131(t *testing.T) {
	body := "# The Republic\n\nThe quoted passage stands here today.\n"
	m, dir := notesPager(t, body, 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "a thought")
	m.flushNotes()
	view := plainOf(m.View())
	if !strings.Contains(view, "DOCNOTE: The Republic") {
		t.Errorf("top frame lacks DOCNOTE title:\n%s", view)
	}
	if strings.Contains(view, "DOCNOTE Info:") {
		t.Errorf("inner Info title line still present (v2.13.3):\n%s", view)
	}
	if !strings.Contains(view, "▸ DOCNOTE: The Republic") {
		t.Errorf("frame title lacks collapse arrow (v2.13.3):\n%s", view)
	}
	// Bottom bar: containing directory, no title, no NOTE.
	status := m.notesStatusText()
	if strings.Contains(status, "NOTE") ||
		strings.Contains(status, "The Republic.md") {
		t.Errorf("bottom bar carries title/NOTE: %q", status)
	}
	if !strings.Contains(status, dir) && !strings.Contains(status, "…") {
		t.Errorf("bottom bar lacks docnote path: %q", status)
	}
	// Expand Info: cursor to beginning, Up onto the
	// frame-title unit, Enter expands; all five fields
	// present. (Left from buffer start leaves the
	// editor since v2.13.4.)
	m.notes.cursor = 0
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyUp})
	if !m.notes.infoSelected {
		t.Fatal("up from buffer start did not select Info")
	}
	m, _ = m.update(kEnter)
	if !m.notes.infoExpanded {
		t.Fatal("Enter did not expand Info")
	}
	joined := strings.Join(m.infoLines(), "\n")
	for _, want := range []string{"Document:", "doc.md", "Hash:",
		"Created:", "Updated:", "Location:", ".md"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Info missing %q:\n%s", want, joined)
		}
	}
	// Info is not stored in the note text.
	if strings.Contains(m.notes.editor.Value(), "Location:") {
		t.Error("Info leaked into note text")
	}
	// Joplin backend fields/bottom bar.
	m.notes.backend = "joplin"
	m.notes.joplinNoteID = "abc123"
	m.notes.joplinMeta = &zoggNoteMeta{
		Source: "https://example.com/book", SourceHash: strings.Repeat("ab", 32),
		Created: "2026-12-19T01:00:00Z", Updated: "2026-12-19T02:00:00Z",
	}
	m.notes.identity = noteIdentity{kind: noteSourceWeb,
		source: "https://example.com/book"}
	info := m.docnoteInfoFields()
	if info.location != "joplin://note/abc123" ||
		info.document != "https://example.com/book" ||
		info.hash != strings.Repeat("ab", 32) {
		t.Errorf("joplin info = %+v", info)
	}
	if got := m.docnoteDirPath(); got != "Zogg/Notes/abc123" {
		t.Errorf("joplin bottom path = %q", got)
	}
}

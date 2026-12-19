package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.11.0: B40 notes editor keybindings (msedit|vim) +
// collapsed-if-no-note + note storage as directory with
// title-named note file.

func notesCtrl(m pagerModel, r rune) pagerModel {
	m, _ = m.update(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl})
	return m
}

func notesKeyMsg(m pagerModel, code rune, mod tea.KeyMod) pagerModel {
	m, _ = m.update(tea.KeyPressMsg{Code: code, Mod: mod})
	return m
}

func TestNoteStorageDirectory2110(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{NotesDir: filepath.Join(dir, "notes")}
	id := noteIdentity{noteSourceWeb,
		"https://www.gutenberg.org/cache/epub/1497/pg1497-images.html"}
	nd, err := loadNote(cfg, id, "The Republic")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "notes", "web", "https",
		"www.gutenberg.org", "cache", "epub", "1497",
		"pg1497-images.html", "The Republic.md")
	if nd.path != want {
		t.Errorf("note path = %q, want %q", nd.path, want)
	}
	if nd.exists {
		t.Error("uncreated note reports exists")
	}
	// Title sanitisation and fallback.
	if got := sanitiseNoteTitle("A/B: C?", id); got != "A-B: C?.md" {
		t.Errorf("sanitised = %q", got)
	}
	if got := sanitiseNoteTitle("", id); got != "pg1497-images.html.md" {
		t.Errorf("fallback = %q", got)
	}
	if got := sanitiseNoteTitle(strings.Repeat("x", 200), id); len([]rune(got)) > 104 {
		t.Errorf("long title not capped: %d runes", len([]rune(got)))
	}
	// Filename stable after creation: write under the old
	// title, load under a changed title, same file.
	nd.meta = noteMeta{title: "The Republic", source: id.source,
		kind: noteSourceWeb, sourceHash: "sha256:abc"}
	nd.body = "note body\n"
	if err := writeNoteFile(nd); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureSnapshot(cfg, nd, "# The Republic\n"); err != nil {
		t.Fatal(err)
	}
	again, err := loadNote(cfg, id, "Republic, The (revised)")
	if err != nil {
		t.Fatal(err)
	}
	if !again.exists || again.path != want || again.body != "note body\n" {
		t.Errorf("stable filename load = %+v", again)
	}
	// Snapshot lives in the same directory.
	entries, _ := os.ReadDir(nd.dir)
	var snaps int
	for _, e := range entries {
		if isSnapshotFile(e.Name()) {
			snaps++
		}
	}
	if snaps != 1 {
		t.Errorf("snapshots in note dir = %d, want 1", snaps)
	}
	// Index links the title-named note.
	if _, err := generateNotesIndex(cfg); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "notes", "index.md"))
	if !strings.Contains(string(idx), "The Republic.md") {
		t.Errorf("index does not link title note:\n%s", idx)
	}
}

func TestNoteOldLayoutIgnored2110(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{NotesDir: filepath.Join(dir, "notes")}
	id := noteIdentity{noteSourceWeb, "https://example.com/book"}
	old := filepath.Join(dir, "notes", "web", "https", "example.com", "book.md")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBody := "---\ntitle: \"Book\"\nsource: \"https://example.com/book\"\n" +
		"source_kind: web\nsource_hash: sha256:abc\n---\nold note\n"
	if err := os.WriteFile(old, []byte(oldBody), 0o644); err != nil {
		t.Fatal(err)
	}
	nd, err := loadNote(cfg, id, "Book")
	if err != nil {
		t.Fatal(err)
	}
	if nd.exists {
		t.Error("old-layout note treated as existing")
	}
	if got := scanNotes(cfg); len(got) != 0 {
		t.Errorf("scan includes old-layout notes: %v", got)
	}
	data, err := os.ReadFile(old)
	if err != nil || string(data) != oldBody {
		t.Error("old-layout file was modified or deleted")
	}
}

func TestNotesCollapsedIfNoNote2110(t *testing.T) {
	m, dir := notesPager(t, "# One\n\nFirst.\n", 160, 40)
	// Remembered open, but this document has no note:
	// sync must collapse it.
	m.notes.rememberedOpen = true
	m.notes.sidebar.open = true
	m.currentDocument.Body = "# One\n\nFirst, revised.\n"
	m.syncNotesForDocument()
	if m.notes.sidebar.open {
		t.Fatal("unnoted document presented an open panel")
	}
	// Explicit uncollapse stays open for this document.
	m = typeNotesKeys(m, "m")
	if !m.notes.sidebar.open || !m.notesFocused() {
		t.Fatal("m did not explicitly uncollapse")
	}
	m = typeNotesKeys(m, "a note")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	// Navigate to an unnoted document: collapsed again,
	// remembered state untouched.
	other := filepath.Join(dir, "other.md")
	if err := os.WriteFile(other, []byte("# Two\n\nSecond.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.currentDocument = markdown{localPath: other, Note: "other.md",
		Body: "# Two\n\nSecond.\n"}
	m.syncNotesForDocument()
	if m.notes.sidebar.open {
		t.Fatal("panel stayed open on unnoted document")
	}
	if !m.notes.rememberedOpen {
		t.Fatal("forced collapse overwrote remembered state")
	}
	// Back to the noted document: remembered open applies.
	m.currentDocument = markdown{
		localPath: filepath.Join(dir, "doc.md"), Note: "doc.md",
		Body: "# One\n\nFirst, revised.\n"}
	m.syncNotesForDocument()
	if !m.notes.sidebar.open {
		t.Fatal("noted document did not restore remembered open panel")
	}
	if got := m.notes.editor.Value(); !strings.Contains(got, "a note") {
		t.Errorf("note body = %q", got)
	}
}

func TestNotesMseditSelectionUndoFind2110(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\nText.\n", 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "hello world")
	// Word-coalesced undo/redo.
	m = notesCtrl(m, 'z')
	if got := m.notes.editor.Value(); got != "hello " {
		t.Fatalf("undo = %q, want %q", got, "hello ")
	}
	m = notesCtrl(m, 'y')
	if got := m.notes.editor.Value(); got != "hello world" {
		t.Fatalf("redo = %q", got)
	}
	// Shift+Left selects "world"; Ctrl+X cuts it.
	for i := 0; i < 5; i++ {
		m = notesKeyMsg(m, tea.KeyLeft, tea.ModShift)
	}
	if got := m.notes.selectedNoteText(); got != "world" {
		t.Fatalf("selection = %q, want world", got)
	}
	// Selection renders reverse video in the frame.
	if frame := m.View(); !strings.Contains(frame, revVideoOn+"w") {
		t.Error("selection not reverse-video in frame")
	}
	m = notesCtrl(m, 'x')
	if got := m.notes.editor.Value(); got != "hello " {
		t.Fatalf("cut = %q", got)
	}
	m = notesCtrl(m, 'z')
	if got := m.notes.editor.Value(); got != "hello world" {
		t.Fatalf("undo cut = %q", got)
	}
	// Ctrl+A + typing replaces all.
	m = notesCtrl(m, 'a')
	m = typeNotesKeys(m, "one two\nthree")
	if got := m.notes.editor.Value(); got != "one two\nthree" {
		t.Fatalf("select-all replace = %q", got)
	}
	// Ctrl+F find selects the match.
	m = notesCtrl(m, 'f')
	m = typeNotesKeys(m, "two")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.notes.selectedNoteText(); got != "two" {
		t.Fatalf("find selection = %q", got)
	}
	// Ctrl+H replace all (find prompt prefilled with the
	// last search, so Enter accepts it).
	m = notesCtrl(m, 'h')
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = typeNotesKeys(m, "2")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.notes.editor.Value(); got != "one 2\nthree" {
		t.Fatalf("replace = %q", got)
	}
	// Ctrl+G go to line 2.
	m = notesCtrl(m, 'g')
	m = typeNotesKeys(m, "2")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.notes.cursor != len("one 2\n") {
		t.Errorf("goto cursor = %d, want %d", m.notes.cursor, len("one 2\n"))
	}
	// Ctrl+C with no selection is a no-op (no copy-line).
	m.notes.selActive = false
	before := m.notes.editor.Value()
	m = notesCtrl(m, 'c')
	if m.notes.editor.Value() != before {
		t.Error("ctrl+c without selection changed the buffer")
	}
	m.flushNotes()
}

func TestNotesVimBindings2110(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\nText.\n", 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	m = typeNotesKeys(m, "m")
	// Empty note opens in insert mode.
	if m.notes.vimMode != vimInsert {
		t.Fatal("empty note did not open in insert mode")
	}
	m = typeNotesKeys(m, "alpha beta\ngamma delta")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.notes.vimMode != vimNormal || !m.notesFocused() {
		t.Fatal("Esc did not land in normal mode, panel focused")
	}
	// gg, w, e, b, $, 0 motions.
	m = typeNotesKeys(m, "gg")
	if m.notes.cursor != 0 {
		t.Fatalf("gg cursor = %d", m.notes.cursor)
	}
	m = typeNotesKeys(m, "w")
	if m.notes.cursor != len("alpha ") {
		t.Fatalf("w cursor = %d", m.notes.cursor)
	}
	m = typeNotesKeys(m, "e")
	if m.notes.cursor != len("alpha beta") {
		t.Fatalf("e cursor = %d", m.notes.cursor)
	}
	m = typeNotesKeys(m, "b0")
	if m.notes.cursor != 0 {
		t.Fatalf("b0 cursor = %d", m.notes.cursor)
	}
	// dw deletes a word; u undoes; Ctrl+R redoes.
	m = typeNotesKeys(m, "dw")
	if got := m.notes.editor.Value(); got != "beta\ngamma delta" {
		t.Fatalf("dw = %q", got)
	}
	m = typeNotesKeys(m, "u")
	if got := m.notes.editor.Value(); got != "alpha beta\ngamma delta" {
		t.Fatalf("u = %q", got)
	}
	m = notesCtrl(m, 'r')
	if got := m.notes.editor.Value(); got != "beta\ngamma delta" {
		t.Fatalf("ctrl+r = %q", got)
	}
	m = typeNotesKeys(m, "u")
	// yy + p duplicates the line below.
	m = typeNotesKeys(m, "ggyyp")
	if got := m.notes.editor.Value(); got != "alpha beta\nalpha beta\ngamma delta" {
		t.Fatalf("yyp = %q", got)
	}
	// dd deletes a line; G goes to the end.
	m = typeNotesKeys(m, "ddG")
	if got := m.notes.editor.Value(); got != "alpha beta\ngamma delta" {
		t.Fatalf("dd = %q", got)
	}
	// Visual selection + d.
	m = typeNotesKeys(m, "ggvlll")
	if !m.notes.selActive {
		t.Fatal("visual selection inactive")
	}
	m = typeNotesKeys(m, "d")
	if got := m.notes.editor.Value(); got != "a beta\ngamma delta" {
		t.Fatalf("visual d = %q", got)
	}
	if m.notes.vimMode != vimNormal {
		t.Fatal("visual d did not return to normal")
	}
	// cw changes a word, landing in insert.
	m = typeNotesKeys(m, "ggcw")
	if m.notes.vimMode != vimInsert {
		t.Fatal("cw did not land in insert")
	}
	m = typeNotesKeys(m, "ALPHA")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	// cw on the one-letter word changes through "beta" (vim cw==ce)
	if got := m.notes.editor.Value(); got != "ALPHA\ngamma delta" {
		t.Fatalf("cw = %q", got)
	}
	// o opens a line below in insert.
	m = typeNotesKeys(m, "o")
	m = typeNotesKeys(m, "inserted")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := m.notes.editor.Value(); !strings.Contains(got, "ALPHA\ninserted\ngamma") {
		t.Fatalf("o = %q", got)
	}
	// / search + n.
	m = typeNotesKeys(m, "gg/delta")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.notes.selectedNoteText(); got != "delta" {
		t.Fatalf("search selection = %q", got)
	}
	// Esc from normal returns focus to the body.
	m = typeNotesKeys(m, "v") // visual first: Esc -> normal
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.notes.vimMode != vimNormal || !m.notesFocused() {
		t.Fatal("visual Esc did not land in normal, focused")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.notesFocused() || !m.notes.sidebar.open {
		t.Fatal("normal Esc did not return focus to body, panel open")
	}
	m.flushNotes()
}

func TestNotesStatusLineBottom2110(t *testing.T) {
	m, _ := notesPager(t, "# The Title\n\nText.\n", 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "status check")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	frame := strings.Split(m.View(), "\n")
	editorRow, statusRow := -1, -1
	for i, line := range frame {
		plain := plainOf(line)
		if strings.Contains(plain, "status check") {
			editorRow = i
		}
		if strings.Contains(plain, "NORMAL") {
			statusRow = i
		}
	}
	if editorRow < 0 || statusRow < 0 {
		t.Fatalf("editor/status rows = %d/%d\n%s", editorRow, statusRow,
			plainOf(m.View()))
	}
	if statusRow <= editorRow {
		t.Errorf("status row %d not below editor row %d", statusRow, editorRow)
	}
	// Status line is the last row inside the box: the
	// bottom border follows it.
	if !strings.Contains(plainOf(frame[statusRow+1]), "╰") {
		t.Errorf("row after status is not the bottom border: %q",
			plainOf(frame[statusRow+1]))
	}
	// Bottom bar: path without title/NOTE (v2.13.1);
	// title moved to the top frame edge.
	if strings.Contains(plainOf(frame[statusRow]), "The Title") ||
		strings.Contains(plainOf(frame[statusRow]), "NOTE") {
		t.Errorf("bottom bar carries title/NOTE: %q",
			plainOf(frame[statusRow]))
	}
	if !strings.Contains(plainOf(m.View()), "DOCNOTE: The Title") {
		t.Errorf("top frame lacks DOCNOTE title:\n%s", plainOf(m.View()))
	}
}

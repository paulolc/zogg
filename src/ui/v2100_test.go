package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.10.0: B38 notes right sidepanel + BACK/FORWARD on
// their own row at the top-left edge above the navbar.

func notesPager(t *testing.T, body string, w, h int) (pagerModel, string) {
	t.Helper()
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
			ImplicitLinks:   true,
			Breadcrumb:      true,
			NotesDir:        filepath.Join(dir, "notes"),
			StateFile:       filepath.Join(dir, "state.json"),
		},
		styles:         newStyles(true),
		width:          w,
		height:         h,
		cwd:            dir,
		notesWidth:     notesDefaultWidth,
		notesCollapsed: true,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: doc, Note: "doc.md", Body: body}
	m.setSize(w, h)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, details: b.details,
		paragraphs: b.paragraphs, notes: b.notes, images: b.images,
		width: m.bodyAreaWidth(),
	})
	return m, dir
}

func typeNotesKeys(m pagerModel, s string) pagerModel {
	for _, r := range s {
		m, _ = m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestNotesStorageMapping2100(t *testing.T) {
	cfg := Config{NotesDir: "/notes"}
	cases := []struct {
		id   noteIdentity
		want string
	}{
		{noteIdentity{noteSourceWeb, "https://www.gutenberg.org/files/1497/1497-h/1497-h.htm"},
			"web/https/www.gutenberg.org/files/1497/1497-h/1497-h.htm"},
		{noteIdentity{noteSourceWeb, "https://example.com/"},
			"web/https/example.com/index"},
		{noteIdentity{noteSourceFile, "/home/u/My Book.md"},
			"file/home/u/My%20Book.md"},
		{noteIdentity{noteSourceFile, "/home/u/My_Book.md"},
			"file/home/u/My_Book.md"},
		{noteIdentity{noteSourceFile, "/home/u/foo"},
			"file/home/u/foo"},
		{noteIdentity{noteSourceFile, "/home/u/foo.md"},
			"file/home/u/foo.md"},
	}
	seen := map[string]bool{}
	for _, c := range cases {
		rel, err := noteDirRelPath(c.id)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.ToSlash(rel) != c.want {
			t.Errorf("noteDirRelPath(%q) = %q, want %q", c.id.source, rel, c.want)
		}
		if seen[rel] {
			t.Errorf("collision at %q", rel)
		}
		seen[rel] = true
	}
	// http and https spellings keep separate notes.
	a, _ := noteDirRelPath(noteIdentity{noteSourceWeb, "http://example.com/a"})
	b, _ := noteDirRelPath(noteIdentity{noteSourceWeb, "https://example.com/a"})
	if a == b {
		t.Error("http/https notes collide")
	}
	// Query keeps the cache-style hashed suffix; distinct
	// queries are distinct notes.
	q1, _ := noteDirRelPath(noteIdentity{noteSourceWeb, "https://example.com/s?q=one"})
	q2, _ := noteDirRelPath(noteIdentity{noteSourceWeb, "https://example.com/s?q=two"})
	if q1 == q2 || !strings.Contains(q1, "@q_one-") {
		t.Errorf("query mapping q1=%q q2=%q", q1, q2)
	}
	// Traversal segments are encoded, never literal.
	tr, _ := noteDirRelPath(noteIdentity{noteSourceFile, "/home/u/../etc/passwd"})
	if strings.Contains(filepath.ToSlash(tr), "/../") {
		t.Errorf("traversal segment survived: %q", tr)
	}
	_ = cfg
}

func TestNotesFrontmatterRoundtrip2100(t *testing.T) {
	meta := noteMeta{
		title: `A "quoted" title`, source: "https://example.com/a?b=c",
		kind: noteSourceWeb, sourceHash: "sha256:abc",
		extra: []string{"custom: keepme"},
		history: []hashEntry{
			{hash: "sha256:abc", snapshot: "web/https/example.com/a/snapshot-abc.md"},
		},
	}
	data := renderNoteFile(meta, "body text\n")
	got, body := parseNoteFile(data)
	if got.title != meta.title || got.source != meta.source ||
		got.sourceHash != "sha256:abc" || body != "body text\n" {
		t.Errorf("roundtrip meta=%+v body=%q", got, body)
	}
	if len(got.history) != 1 || got.history[0].snapshot == "" {
		t.Errorf("history lost: %+v", got.history)
	}
	if len(got.extra) != 1 || got.extra[0] != "custom: keepme" {
		t.Errorf("unknown frontmatter not preserved: %v", got.extra)
	}
}

func TestNotesToggleTypeAutosave2100(t *testing.T) {
	m, dir := notesPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	if m.notes.sidebar.open {
		t.Fatal("panel starts open")
	}
	// Collapsed strip at the right edge.
	frame := plainOf(m.View())
	if !strings.Contains(frame, "<│") {
		t.Error("collapsed strip `<` tab not painted")
	}
	m = typeNotesKeys(m, "m")
	if !m.notes.sidebar.open || !m.notesFocused() {
		t.Fatal("m did not open+focus the panel")
	}
	// Shortcuts mute while typing: q/o/m type as letters.
	m = typeNotesKeys(m, "qom note")
	if got := m.notes.editor.Value(); got != "qom note" {
		t.Fatalf("editor = %q, want typed text", got)
	}
	noteFile := m.notes.doc.path
	if _, err := os.Stat(noteFile); !os.IsNotExist(err) {
		t.Error("note file created before autosave flush")
	}
	// Esc leaves focus, panel stays open, note flushed.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.notesFocused() || !m.notes.sidebar.open {
		t.Fatal("Esc did not leave focus with panel open")
	}
	data, err := os.ReadFile(noteFile)
	if err != nil {
		t.Fatal("note not saved on Esc:", err)
	}
	if !strings.Contains(string(data), "qom note") ||
		!strings.Contains(string(data), "source_hash: sha256:") {
		t.Errorf("note file:\n%s", data)
	}
	// Snapshot of the source version exists.
	var snaps []string
	_ = filepath.Walk(filepath.Join(dir, "notes"),
		func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && isSnapshotFile(info.Name()) {
				snaps = append(snaps, p)
			}
			return nil
		})
	if len(snaps) != 1 {
		t.Fatalf("snapshots = %v, want 1", snaps)
	}
	snap, _ := os.ReadFile(snaps[0])
	if !strings.Contains(string(snap), "## Alpha") {
		t.Errorf("snapshot is not the source markdown: %q", snap)
	}
	// Index generated, linking note and source.
	idx, err := os.ReadFile(filepath.Join(dir, "notes", "index.md"))
	if err != nil || !strings.Contains(string(idx), "[source](") {
		t.Errorf("index = %q, %v", idx, err)
	}
	// Header shows filename + saved.
	if head := m.notesHeaderText(); !strings.Contains(head, "saved") {
		t.Errorf("header = %q, want saved mark", head)
	}
	// m collapses; m reopens with content intact.
	m = typeNotesKeys(m, "m")
	if m.notes.sidebar.open {
		t.Fatal("m did not collapse the unfocused panel")
	}
	m = typeNotesKeys(m, "m")
	if got := m.notes.editor.Value(); got != "qom note\n" && got != "qom note" {
		t.Errorf("reopened editor = %q", got)
	}
	// Paste keeps newlines.
	m, _ = m.update(tea.PasteMsg{Content: "line1\nline2"})
	if !strings.Contains(m.notes.editor.Value(), "line1\nline2") {
		t.Errorf("paste lost newlines: %q", m.notes.editor.Value())
	}
	m.flushNotes()
}

// B41 replaced citation capture: m with a selection
// leaves a pending passage reference, inserted on first
// write. Full coverage in v2130_test.go.
func TestNotesCitationCapture2100(t *testing.T) {
	body := "# Book\n\n## Chapter One\n\nThe quoted passage stands here.\n"
	m, _ := notesPager(t, body, 160, 40)
	line := -1
	for i, l := range strings.Split(plainOf(m.cleanContent), "\n") {
		if strings.Contains(l, "quoted passage") {
			line = i
		}
	}
	if line < 0 {
		t.Fatal("passage line not rendered")
	}
	m.tsel = textSel{
		active: true,
		anchor: textPoint{line: line, col: m.margin},
		end:    textPoint{line: line, col: m.margin + 60},
	}
	m = typeNotesKeys(m, "m")
	if !m.notes.sidebar.open || !m.notesFocused() {
		t.Fatal("m with selection did not open+focus")
	}
	if m.notes.pendingRef == nil {
		t.Fatal("selection did not leave a pending reference")
	}
	if got := m.notes.editor.Value(); strings.Contains(got, "> ") {
		t.Errorf("citation blockquote still captured:\n%s", got)
	}
	m = typeNotesKeys(m, "my thought")
	got := m.notes.editor.Value()
	if !strings.Contains(got, "#:~:text=") ||
		!strings.Contains(got, "my thought") {
		t.Errorf("reference not inserted on first write:\n%s", got)
	}
	m.flushNotes()
	data, err := os.ReadFile(m.notes.doc.path)
	if err != nil || !strings.Contains(string(data), "#:~:text=") {
		t.Errorf("reference not saved: %v\n%s", err, data)
	}
}

func TestNotesChangedSource2100(t *testing.T) {
	m, dir := notesPager(t, "# Title\n\nVersion one.\n", 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "my note")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	// The source changes; reopening flags it, snapshots
	// the new version, and keeps the one note.
	m.currentDocument.Body = "# Title\n\nVersion two, revised.\n"
	m.syncNotesForDocument()
	if !m.notes.changed {
		t.Fatal("changed source not flagged")
	}
	if head := m.notesHeaderText(); !strings.Contains(head, "source changed") {
		t.Errorf("header = %q, want source changed", head)
	}
	if got := m.notes.editor.Value(); !strings.Contains(got, "my note") {
		t.Errorf("note lost on change: %q", got)
	}
	if len(m.notes.doc.meta.history) != 2 {
		t.Errorf("hash history = %+v, want 2 versions", m.notes.doc.meta.history)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "notes", "index.md"))
	if !strings.Contains(string(idx), "source changed") {
		t.Errorf("index does not flag change:\n%s", idx)
	}
}

func TestNotesReattach2100(t *testing.T) {
	body := "# Moved Book\n\nSame content.\n"
	m, dir := notesPager(t, body, 160, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note on the book")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	oldNote := m.notes.doc.path
	// The document moves: same content, new path, old gone.
	newDoc := filepath.Join(dir, "elsewhere.md")
	if err := os.WriteFile(newDoc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(m.currentDocument.localPath); err != nil {
		t.Fatal(err)
	}
	m.currentDocument.localPath = newDoc
	m.currentDocument.Note = "elsewhere.md"
	m.syncNotesForDocument()
	if m.notes.reattach == nil {
		t.Fatal("reattach not offered for moved document")
	}
	// Decline: note stays put, offer not repeated.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.notes.reattach != nil {
		t.Fatal("Esc did not decline")
	}
	if _, err := os.Stat(oldNote); err != nil {
		t.Error("declined reattach moved the note")
	}
	// Index marks the orphan source missing.
	if _, err := generateNotesIndex(m.common.cfg); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "notes", "index.md"))
	if !strings.Contains(string(idx), "source missing") {
		t.Errorf("index does not mark missing source:\n%s", idx)
	}
	// Accept on a fresh pager over the same store.
	m2, _ := notesPagerAt(t, dir, newDoc, body)
	if m2.notes.reattach == nil {
		t.Fatal("reattach not offered on fresh open")
	}
	m2 = typeNotesKeys(m2, "r")
	if m2.notes.reattach != nil {
		t.Fatal("r did not resolve reattach")
	}
	if _, err := os.Stat(oldNote); !os.IsNotExist(err) {
		t.Error("old note file remains after reattach")
	}
	if got := m2.notes.editor.Value(); !strings.Contains(got, "note on the book") {
		t.Errorf("reattached note body = %q", got)
	}
	if m2.notes.doc.meta.source != newDoc {
		t.Errorf("reattached source = %q, want %q", m2.notes.doc.meta.source, newDoc)
	}
}

// notesPagerAt opens an existing document against an
// existing notes store (the reattach accept path).
func notesPagerAt(t *testing.T, dir, doc, body string) (pagerModel, string) {
	t.Helper()
	common := &commonModel{
		cfg: Config{
			GlamourEnabled: true, GlamourStyle: "dark",
			GlamourMaxWidth: 80, MaxIndent: 50,
			ImplicitLinks: true, Breadcrumb: true,
			NotesDir:  filepath.Join(dir, "notes"),
			StateFile: filepath.Join(dir, "state.json"),
		},
		styles: newStyles(true), width: 160, height: 40, cwd: dir,
		notesWidth: notesDefaultWidth, notesCollapsed: true,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: doc, Note: filepath.Base(doc), Body: body}
	m.setSize(160, 40)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, notes: b.notes, images: b.images,
		width: m.bodyAreaWidth(),
	})
	return m, dir
}

func TestNotesIndexKey2100(t *testing.T) {
	m, dir := notesPager(t, "# Title\n\nText.\n", 160, 40)
	m = typeNotesKeys(m, "M")
	idx := filepath.Join(dir, "notes", "index.md")
	if _, err := os.Stat(idx); err != nil {
		t.Fatal("M did not generate the index:", err)
	}
}

func TestNotesShellAnonymous2100(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\nText.\n", 160, 40)
	m.common.cfg.ShellAnonymous = true
	m = typeNotesKeys(m, "m")
	if m.notes.sidebar.open {
		t.Fatal("panel opened in anonymous shell account")
	}
	if !strings.Contains(m.statusMessage, "anonymous") {
		t.Errorf("status = %q, want anonymous explanation", m.statusMessage)
	}
}

func TestNotesSidenoteFallback2100(t *testing.T) {
	body := "# Title\n\nText with a note.[^a]\n\n[^a]: The sidenote body.\n"
	m, _ := notesPager(t, body, 200, 40)
	if len(m.canonNotes) == 0 {
		t.Skip("sidenote not parsed in this render")
	}
	m.pinnedNotes = map[int]bool{0: true}
	closed := plainOf(m.View())
	if !strings.Contains(closed, "sidenote body") {
		t.Fatal("pinned sidenote not painted with panel closed")
	}
	m.notes.sidebar.open = true
	open := plainOf(m.View())
	// The pinned box yields the right margin to the panel;
	// the note text appears only as a tooltip for the
	// active marker, which is not active here.
	if strings.Contains(open, "sidenote body") {
		t.Error("pinned sidenote painted over/under open notes panel")
	}
	if !strings.Contains(open, "DOCNOTE:") {
		t.Error("docnote panel not painted")
	}
}

func TestNotesGeometry2100(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\nText.\n", 200, 40)
	marginBefore := m.margin
	m.notes.sidebar.open = true
	if m.notesOverlay() {
		t.Fatal("200-wide terminal overlays the panel")
	}
	// Default expansion rule (v2.13.2): W=80, room right
	// of the text column at 200 wide is 70.
	if got := m.notesReservedWidth(); got != 70 {
		t.Errorf("reserved = %d, want 70", got)
	}
	// Render at the reserved geometry: text column keeps
	// its width, margin preserved while it fits.
	b, err := glamourRender(m, "# Title\n\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	if b.margin != marginBefore {
		t.Errorf("margin moved %d -> %d with panel in right margin",
			marginBefore, b.margin)
	}
	// Narrow terminal: overlay, no reflow reservation.
	m.common.width = 70
	m.setSize(70, 40)
	if !m.notesOverlay() || m.notesReservedWidth() != 0 {
		t.Error("narrow terminal does not overlay the panel")
	}
	// Width/collapsed persist through the state file.
	m.common.width = 200
	m.setSize(200, 40)
	m.notes.sidebar.width = 55
	m.notes.sidebar.manualWidth = true
	m.notes.sidebar.open = false
	m.hist = []histEntry{{path: m.currentDocument.localPath}}
	m.histIdx = 0
	m.saveSession()
	w, _, collapsed := loadNotesPanelState(m.common.cfg)
	if w != 55 || !collapsed {
		t.Errorf("persisted geometry = %d/%v, want 55/true", w, collapsed)
	}
}

func TestNavButtonsTopRowFrame2100(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\n## Alpha\n\nText.\n", 160, 40)
	m.hist = []histEntry{{path: "/tmp/a.md"}, {path: m.renderedPath}, {path: "/tmp/c.md"}}
	m.histIdx = 1
	m.tocOverride = tocOvrOpen
	m.applyBreadcrumbSize()
	frame := strings.Split(m.View(), "\n")
	if len(frame) < 4 {
		t.Fatalf("frame too short:\n%s", plainOf(m.View()))
	}
	row0 := plainOf(frame[0])
	if got := cellSlice(row0, 0, navButtonWidth); got != "< BACK     " {
		t.Errorf("row0 BACK = %q, want at top-left edge", got)
	}
	if got := cellSlice(row0, navButtonWidth, navButtonWidth+1); got != " " {
		t.Errorf("row0 blank cell = %q", got)
	}
	if got := cellSlice(row0, navButtonWidth+1, 2*navButtonWidth+1); got != "  FORWARD >" {
		t.Errorf("row0 FORWARD = %q, want text right-aligned in button", got)
	}
	// Buttons appear on no other row; navbar tabs sit
	// below the buttons row.
	for i, line := range frame[1:] {
		if strings.Contains(plainOf(line), "< BACK") {
			t.Errorf("BACK also on frame row %d", i+1)
		}
	}
	histRow := -1
	for i, line := range frame {
		if strings.Contains(plainOf(line), "HISTORY") {
			histRow = i
			break
		}
	}
	if histRow <= 0 {
		t.Errorf("navbar HISTORY tab row = %d, want below buttons row 0", histRow)
	}
	// Click geometry: row 0 claims the buttons.
	m2 := m
	m2, _ = m2.update(tea.MouseClickMsg{X: 2, Y: 0, Button: tea.MouseLeft})
	if !m2.crumbPress || m2.crumbPressIdx != -2 {
		t.Errorf("row0 press = %v/%d, want BACK press", m2.crumbPress, m2.crumbPressIdx)
	}
}

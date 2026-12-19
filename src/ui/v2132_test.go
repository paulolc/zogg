package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.13.2: Info title/separator, panel expansion rule,
// history persistence fixes, same-document follow without
// a history entry, hyperlink formatting, select-only
// walk-in, highlight cleared on deselect.

func TestInfoTitleSeparator2132(t *testing.T) {
	m, dir := notesPager(t, "# Book\n\nText.\n", 200, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note")
	lines := m.infoLines()
	want := "▸ DOCNOTE Info: (" + filepath.Join(dir, "doc.md") + ")"
	if len(lines) != 1 || lines[0] != want {
		t.Errorf("collapsed info = %q, want %q", lines, want)
	}
	rows := m.editorRows(60)
	sepAt := -1
	for i, r := range rows {
		if r.info && r.text == strings.Repeat("─", 60) {
			sepAt = i
		}
	}
	if sepAt < 1 || rows[sepAt+1].info {
		t.Errorf("separator row missing/misplaced: %+v", rows)
	}
	// Expanded: same title, separator below the fields.
	m.notes.infoExpanded = true
	lines = m.infoLines()
	if !strings.HasPrefix(lines[0], "▾ DOCNOTE Info: (") {
		t.Errorf("expanded info title = %q", lines[0])
	}
	rows = m.editorRows(60)
	sep := -1
	for i, r := range rows {
		if r.info && strings.HasPrefix(r.text, "─") {
			sep = i
		}
	}
	if sep < 0 || rows[sep+1].info {
		t.Errorf("expanded separator at %d, rows %+v", sep, rows)
	}
	// Web identity: URL in the parentheses; Joplin
	// identity: the note reference.
	m.notes.identity = noteIdentity{kind: noteSourceWeb,
		source: "https://example.com/book"}
	if got := m.infoLines()[0]; !strings.Contains(got,
		"(https://example.com/book)") {
		t.Errorf("web info title = %q", got)
	}
	m.notes.identity = noteIdentity{kind: noteSourceJoplin,
		source: "joplin://note/abc123"}
	if got := m.infoLines()[0]; !strings.Contains(got,
		"(joplin://note/abc123)") {
		t.Errorf("joplin info title = %q", got)
	}
}

func TestPanelExpansion2132(t *testing.T) {
	m, _ := notesPager(t, "# Book\n\nText.\n", 240, 40)
	m.notes.sidebar.open = true
	// W=80, MaxIndent=50: fits W / R-bound / W/2 floor.
	for term, want := range map[int]int{
		240: 80, // room 110 right of text: full W
		200: 70, // room 70: left edge at text right edge
		160: 40, // room 40 = W/2
		120: 40, // room 20: floor overlaps the text
		100: 40,
	} {
		m.common.width = term
		if got := m.notesPanelWidth(); got != want {
			t.Errorf("term %d panel width = %d, want %d",
				term, got, want)
		}
	}
	// Manual width respected across terminal resizes.
	m.notes.sidebar.manualWidth = true
	m.notes.sidebar.width = 73
	for _, term := range []int{240, 160, 120} {
		m.common.width = term
		if got := m.notesPanelWidth(); got != 73 {
			t.Errorf("manual term %d width = %d, want 73",
				term, got)
		}
	}
	// Dragging sets manual and persists it; double-click
	// on the separator resets to the default rule.
	m.notes.sidebar.manualWidth = false
	m.common.width = 200
	m.setSize(200, 40)
	x0, y0, _, _ := m.notesPanelRect()
	m.notesMouseClick(x0, y0+2)
	m.notesMouseMotion(200-55, y0+2)
	m.notesMouseRelease(200-55, y0+2)
	if !m.notes.sidebar.manualWidth ||
		m.notesPanelWidth() != 55 {
		t.Fatalf("drag: manual=%v width=%d, want true/55",
			m.notes.sidebar.manualWidth, m.notesPanelWidth())
	}
	if w, manual, _ := loadNotesPanelState(m.common.cfg); w != 55 || !manual {
		t.Errorf("persisted drag = %d manual=%v, want 55/true",
			w, manual)
	}
	x0, _, _, _ = m.notesPanelRect()
	m.notesMouseClick(x0, y0+2)
	m.notesMouseRelease(x0, y0+2)
	x0, _, _, _ = m.notesPanelRect()
	m.notesMouseClick(x0, y0+2)
	if m.notes.sidebar.manualWidth {
		t.Fatal("double-click did not reset manual width")
	}
	if got := m.notesPanelWidth(); got != 70 {
		t.Errorf("after reset width = %d, want default 70", got)
	}
	if _, manual, _ := loadNotesPanelState(m.common.cfg); manual {
		t.Error("reset persisted as manual")
	}
}

func TestLegacyPanelWidth2132(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state.json")
	cfg := Config{StateFile: state}
	write := func(s sessionState) {
		data, _ := json.Marshal(s)
		if err := os.WriteFile(state, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Pre-v2.13.2: a width off the old fixed default can
	// only be a drag; exactly 42 joins the default rule.
	write(sessionState{Version: 1, NotesWidth: 73})
	if w, manual, _ := loadNotesPanelState(cfg); w != 73 || !manual {
		t.Errorf("legacy 73 = %d/%v, want 73/true", w, manual)
	}
	write(sessionState{Version: 1, NotesWidth: 42})
	if _, manual, _ := loadNotesPanelState(cfg); manual {
		t.Error("legacy 42 read as manual")
	}
	write(sessionState{Version: 1, NotesWidth: 42,
		NotesWidthManual: true})
	if _, manual, _ := loadNotesPanelState(cfg); !manual {
		t.Error("flagged 42 not manual")
	}
}

func TestHistoryPersistence2132(t *testing.T) {
	// Consecutive exact duplicates collapse on load,
	// index adjusted (the reference-click pollution).
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte("# D\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dup := sessionStop{Path: "https://en.wikipedia.org/wiki/Apology_(Plato)",
		Note: "https://en.wikipedia.org/wiki/Apology_(Plato)",
		Yoff: 26, Sel: -1, Anchor: true, Title: "Apology (Plato)"}
	stops := []sessionStop{{Path: doc, Note: "doc.md", Sel: -1}}
	for i := 0; i < 9; i++ {
		stops = append(stops, dup)
	}
	stops = append(stops, sessionStop{
		Path: "https://en.wikipedia.org/wiki/Apology_%28Plato%29",
		Note: "https://en.wikipedia.org/wiki/Apology_%28Plato%29",
		Yoff: 460, Sel: 233, Anchor: true})
	sess := loadSession(writeSessionFile(t, stops, 9))
	if sess == nil || len(sess.Stops) != 3 || sess.Index != 1 {
		t.Fatalf("collapsed session = %+v, want 3 stops index 1", sess)
	}
	// Encoding variants are one document.
	if !sameDocPath("https://en.wikipedia.org/wiki/Apology_(Plato)",
		"https://en.wikipedia.org/wiki/Apology_%28Plato%29") {
		t.Error("encoding variants not same document")
	}
	if sameDocPath("https://example.com/a", "https://example.com/b") {
		t.Error("different URLs same document")
	}
	// Personalized shell resumes; anonymous does not.
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark",
		Resume: true, ShellMode: true, ShellRoot: dir,
		StateFile: writeSessionFile(t,
			[]sessionStop{{Path: doc, Note: "doc.md", Sel: -1}}, 0)}
	if md := newModel(cfg, "").(model); md.pager.currentDocument.localPath != doc {
		t.Errorf("personalized shell start doc = %q, want resume %q",
			md.pager.currentDocument.localPath, doc)
	}
	cfg.ShellAnonymous = true
	if md := newModel(cfg, "").(model); md.pager.currentDocument.localPath == doc {
		t.Error("anonymous shell resumed")
	}
	// EXIT saves scroll/index/panel as they stand.
	m, _ := notesPager(t, longDocBody(), 160, 40)
	m.viewport.SetYOffset(7)
	m.notes.sidebar.manualWidth = true
	m.notes.sidebar.width = 61
	full := model{common: m.common, pager: m}
	for i, b := range exitButtonsFor(false) {
		if b.label == "EXIT" {
			full.activateExitButton(i)
		}
	}
	data, err := os.ReadFile(m.common.cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var saved sessionState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Stops) != 1 || saved.Stops[0].Yoff != 7 ||
		!saved.NotesWidthManual || saved.NotesWidth != 61 {
		t.Errorf("exit-saved state = %+v", saved)
	}
}

func TestFollowNoHistoryAndDeselect2132(t *testing.T) {
	m := seedAtomDocnote(t)
	histLen, histIdx := len(m.hist), m.histIdx
	// Walk in: select only.
	yoff := m.viewport.YOffset()
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.refHighlight != nil || m.viewport.YOffset() != yoff {
		t.Fatal("walk-in scrolled/highlighted")
	}
	// Enter: scroll+highlight, no history entry.
	m, _ = m.update(kEnter)
	if m.refHighlight == nil {
		t.Fatal("Enter set no highlight")
	}
	if len(m.hist) != histLen || m.histIdx != histIdx {
		t.Errorf("same-document follow history %d/%d, want %d/%d",
			len(m.hist), m.histIdx, histLen, histIdx)
	}
	// Cursor back in the editor, leaving the reference
	// clears the highlight.
	atoms := editorAtoms(m.notes.editor.Value())
	m.notes.sidebar.focused = true
	m.notes.cursor = atoms[0].start
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.refHighlight != nil {
		t.Error("deselect did not clear highlight")
	}
	// Vim: j off the atom clears; k back onto it is silent.
	m.common.cfg.NotesEditorKeys = "vim"
	m.notes.vimMode = vimNormal
	m.notes.cursor = atoms[0].start
	m, _ = m.update(kEnter)
	if m.refHighlight == nil {
		t.Fatal("vim Enter set no highlight")
	}
	m.notes.sidebar.focused = true
	m.notes.cursor = atoms[0].start
	m = typeNotesKeys(m, "l")
	if m.refHighlight != nil {
		t.Error("vim deselect did not clear highlight")
	}
	m = typeNotesKeys(m, "h")
	if _, ok := m.notes.atomSelected(); !ok {
		t.Error("vim k did not reselect atom")
	}
	if m.refHighlight != nil {
		t.Error("vim walk-in highlighted")
	}
	// Cross-document (snapshot) follow: exactly one entry.
	m2 := seedAtomDocnote(t)
	// Live document changed since the pin: snapshot view.
	if err := os.WriteFile(m2.currentDocument.localPath,
		[]byte("# Book\n\nChanged entirely.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m2.notes.docHash = "sha256:" + strings.Repeat("00", 32)
	before := len(m2.hist)
	atoms = editorAtoms(m2.notes.editor.Value())
	m2.notes.cursor = atoms[0].start
	cmd := m2.followDocRef(atoms[0].ref)
	if cmd == nil {
		t.Fatal("snapshot follow returned no command")
	}
	open, ok := cmd().(docRefOpenMsg)
	if !ok {
		t.Fatalf("follow msg = %T, want docRefOpenMsg", cmd())
	}
	m2, _ = m2.update(open)
	// Land the snapshot render as the render command would.
	b, err := glamourRender(m2, m2.currentDocument.Body)
	if err != nil {
		t.Fatal(err)
	}
	m2.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, notes: b.notes, images: b.images,
		width: m2.bodyAreaWidth(),
	})
	if len(m2.hist) != before+1 {
		t.Errorf("snapshot follow history = %d, want %d",
			len(m2.hist), before+1)
	}
}

func TestReferenceHyperlinkFormat2132(t *testing.T) {
	m := seedAtomDocnote(t)
	m.linkUnderline = true
	joined := strings.Join(m.notes.renderEditorLines(&m), "\n")
	if !strings.Contains(joined, "\x1b[4m¶ ") {
		t.Errorf("atom lacks link underline:\n%q", joined)
	}
	// Selected atom: reverse video over the link format.
	atoms := editorAtoms(m.notes.editor.Value())
	m.notes.cursor = atoms[0].start
	joined = strings.Join(m.notes.renderEditorLines(&m), "\n")
	if !strings.Contains(joined, revVideoOn) ||
		!strings.Contains(joined, "\x1b[4m") {
		t.Errorf("selected atom not distinct:\n%q", joined)
	}
	// Broken: struck through, no underline.
	broken := docRef{hash: strings.Repeat("ef", 32),
		textStart: "nothing here at all"}
	broken.raw = formatDocRef(broken)
	m.notes.setEditorValue("above\n"+broken.raw+"\nbelow", 0)
	m.notes.cursor = 0
	joined = strings.Join(m.notes.renderEditorLines(&m), "\n")
	if !strings.Contains(joined, "\x1b[9m") ||
		strings.Contains(joined, "\x1b[4m") {
		t.Errorf("broken atom format wrong:\n%q", joined)
	}
	// Stylesheet without link underline: plain label.
	m2 := seedAtomDocnote(t)
	m2.linkUnderline = false
	joined = strings.Join(m2.notes.renderEditorLines(&m2), "\n")
	if strings.Contains(joined, "\x1b[4m") {
		t.Errorf("underline despite stylesheet off:\n%q", joined)
	}
}

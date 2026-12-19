package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.13.0: B41 docnotes and passage references.

func TestDocRefParseFormat2130(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	ref := docRef{hash: hash, prefix: "before-", textStart: "a,b-c",
		textEnd: "x y", suffix: "after"}
	ref.raw = formatDocRef(ref)
	if !strings.Contains(ref.raw, "a%2Cb%2Dc") {
		t.Errorf("delimiters not percent-encoded: %s", ref.raw)
	}
	got, ok := parseDocRefLine(ref.raw)
	if !ok {
		t.Fatalf("parse failed: %s", ref.raw)
	}
	if got.hash != hash || got.prefix != "before-" ||
		got.textStart != "a,b-c" || got.textEnd != "x y" ||
		got.suffix != "after" {
		t.Errorf("round trip = %+v", got)
	}
	if _, ok := parseDocRefLine("see " + ref.raw); ok {
		t.Error("non-own-line reference parsed")
	}
	if _, ok := parseDocRefLine(hash + "#:~:text="); ok {
		t.Error("empty fragment parsed")
	}
}

func TestDocRefPlainExtraction2130(t *testing.T) {
	body := "# Title\n\n## Chapter\n\nA [linked phrase](https://example.com) and `code bit` here.\n\n```\nraw  code\n```\n\n| A | B |\n|---|---|\n| one | two |\n"
	plain := extractPlainText(body)
	text := string(plain.runes)
	for _, want := range []string{"Title", "Chapter",
		"linked phrase and code bit here.", "raw  code",
		"A B", "one two"} {
		if !strings.Contains(text, want) {
			t.Errorf("plain text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "example.com") {
		t.Errorf("link destination leaked:\n%s", text)
	}
	idx := strings.Index(text, "linked phrase")
	if bc := plain.breadcrumbAt(len([]rune(text[:idx]))); bc != "Title › Chapter" {
		t.Errorf("breadcrumb = %q", bc)
	}
	lo, hi := plain.srcLineRange(len([]rune(text[:idx])),
		len([]rune(text[:idx]))+5)
	if lo != 4 || hi != 4 {
		t.Errorf("src lines = %d..%d, want 4..4", lo, hi)
	}
}

func TestDocRefGenerationUnique2130(t *testing.T) {
	body := "# Doc\n\nAlpha beta gamma delta.\n\nMiddle words here.\n\nAlpha beta gamma delta.\n"
	plain := extractPlainText(body)
	text := string(plain.runes)
	second := strings.LastIndex(text, "Alpha beta")
	start := len([]rune(text[:second]))
	ref := makeDocRef(strings.Repeat("cd", 32), plain,
		start, start+len("Alpha beta gamma delta."))
	if ref.prefix == "" && ref.suffix == "" {
		t.Errorf("repeated passage got no disambiguation: %s", ref.raw)
	}
	s, e, ok := findFragment(plain, ref)
	if !ok || s != start {
		t.Errorf("match = %d..%d ok=%v, want start %d", s, e, ok, start)
	}
	// Exact, case-sensitive.
	lower := ref
	lower.textStart = strings.ToLower(lower.textStart)
	lower.prefix, lower.suffix = "", ""
	if _, _, ok := findFragment(plain, lower); ok {
		t.Error("case-insensitive match accepted")
	}
}

func TestDocRefPendingInsert2130(t *testing.T) {
	body := "# Book\n\n## Chapter One\n\nThe quoted passage stands here today.\n"
	m, dir := notesPager(t, body, 160, 40)
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	if m.notes.pendingRef == nil {
		t.Fatal("no pending reference")
	}
	if st := m.notesStatusText(); !strings.Contains(st, "¶ ref pending:") {
		t.Errorf("status = %q, want pending wording", st)
	}
	// Nothing materialised before first write.
	if _, err := os.Stat(filepath.Join(dir, "notes")); !os.IsNotExist(err) {
		t.Errorf("store materialised before write: %v", err)
	}
	m = typeNotesKeys(m, "thought")
	got := m.notes.editor.Value()
	lines := strings.Split(got, "\n")
	refLine := -1
	for i, l := range lines {
		if _, ok := parseDocRefLine(l); ok {
			refLine = i
		}
	}
	if refLine < 0 || !strings.Contains(got, "thought") {
		t.Fatalf("reference not inserted:\n%s", got)
	}
	if m.notes.pendingRef != nil {
		t.Error("pending not consumed")
	}
	// Own undo step: undo removes the typed text first,
	// then the reference.
	m, _ = m.update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	if strings.Contains(m.notes.editor.Value(), "thought") {
		t.Error("first undo did not remove typed text")
	}
	if !strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("first undo also removed the reference")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("second undo did not remove the reference")
	}
	// Redo both, flush, and check storage naming/mode.
	m, _ = m.update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	m, _ = m.update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	m.flushNotes()
	entries, err := os.ReadDir(filepath.Dir(m.notes.doc.path))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if isSnapshotFile(e.Name()) {
			found = true
			info, _ := e.Info()
			if info.Mode().Perm() != 0o444 {
				t.Errorf("snapshot mode = %v, want 0444", info.Mode().Perm())
			}
		}
	}
	if !found {
		t.Errorf("no SNAPSHOT-<16HEX> file beside docnote: %v", entries)
	}
	data, _ := os.ReadFile(m.notes.doc.path)
	if !strings.Contains(string(data), snapshotConverterVersion) {
		t.Errorf("converter version not in metadata:\n%s", data)
	}
}

func TestDocRefPendingCancelAndVim2130(t *testing.T) {
	body := "# Book\n\nThe quoted passage stands here today.\n"
	// Clearing the selection cancels.
	m, _ := notesPager(t, body, 160, 40)
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	m.clearTextSelection()
	m = typeNotesKeys(m, "plain")
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("reference inserted after selection cleared")
	}
	// Vim: motions/operators do not trigger; insert does.
	m, _ = notesPager(t, body, 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "existing")
	// ^ "existing" typed in vim normal: e/x/i... i enters
	// insert; that path is exercised below on a fresh pager.
	m, _ = notesPager(t, body, 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "iseed")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape}) // insert -> normal
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape}) // panel -> body
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	if m.notes.pendingRef == nil {
		t.Fatal("vim: no pending reference")
	}
	m = typeNotesKeys(m, "gg") // motion
	m = typeNotesKeys(m, "x")  // operator-ish deletion
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("vim motion/deletion triggered insertion")
	}
	if m.notes.pendingRef == nil {
		t.Fatal("vim motion/deletion consumed pending")
	}
	m = typeNotesKeys(m, "i") // insert mode entry alone
	if strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("vim insert-mode entry triggered insertion")
	}
	m = typeNotesKeys(m, "word")
	if !strings.Contains(m.notes.editor.Value(), "#:~:text=") {
		t.Error("vim first inserted text did not insert reference")
	}
}

func TestDocRefRenderFollowBack2130(t *testing.T) {
	body := "# Book\n\n## Chapter One\n\nThe quoted passage stands here today.\n\nMore text follows below.\n"
	m, _ := notesPager(t, body, 160, 40)
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "my thought")
	m.flushNotes()
	// Unfocused panel renders the compact label.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if disp := m.docRefDisplayText(m.notes.editor.Value()); !strings.Contains(disp, "¶ ") ||
		!strings.Contains(disp, "Book › Chapter One") {
		t.Errorf("compact label wrong:\n%s", disp)
	}
	// The docnote as a document: reference is a walkable link.
	noteBody := m.notes.editor.Value()
	b, err := glamourRender(m, noteBody)
	if err != nil {
		t.Fatal(err)
	}
	var link *docLink
	for i := range b.links {
		if b.links[i].kind == kindDocRef {
			link = &b.links[i]
		}
	}
	if link == nil {
		t.Fatal("reference not a walkable docref link")
	}
	if !strings.Contains(plainOf(b.content), "¶ ") {
		t.Errorf("rendered label missing:\n%s", plainOf(b.content))
	}
	// Follow from the panel state: same document, highlight,
	// then back restores panel cursor/focus.
	ref, ok := parseDocRefLine(strings.TrimPrefix(link.dest, "zoggref:"))
	if !ok {
		t.Fatal("link dest not a reference")
	}
	m.notes.sidebar.open = true
	m.notes.sidebar.focused = true
	cursor := m.notes.cursor
	m.followDocRef(ref)
	if m.refHighlight == nil {
		t.Fatal("same-document follow set no highlight")
	}
	if m.notes.sidebar.focused {
		t.Error("follow left panel focused")
	}
	if _, moved := m.historyMove(-1); !moved {
		t.Fatal("back did not move")
	}
	if m.refHighlight != nil {
		t.Error("back left highlight")
	}
	if !m.notes.sidebar.focused || m.notes.cursor != cursor {
		t.Errorf("back did not restore docnote state: focused=%v cursor=%d want %d",
			m.notes.sidebar.focused, m.notes.cursor, cursor)
	}
}

func TestDocRefBrokenAndOrphan2130(t *testing.T) {
	body := "# Book\n\nThe quoted passage stands here today.\n"
	m, _ := notesPager(t, body, 160, 40)
	selectRenderedLine(t, &m, "quoted passage")
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note")
	m.flushNotes()
	ref := docRef{}
	for _, l := range strings.Split(m.notes.editor.Value(), "\n") {
		if r, ok := parseDocRefLine(l); ok {
			ref = r
		}
	}
	if ref.hash == "" {
		t.Fatal("no reference inserted")
	}
	// Orphan: live file deleted, snapshot still resolves.
	if err := os.Remove(m.currentDocument.localPath); err != nil {
		t.Fatal(err)
	}
	m.invalidateDocRefs()
	res := m.resolveDocRef(ref)
	if res.broken != "" {
		t.Errorf("orphan reference broken: %s", res.broken)
	}
	md, hl := loadDocRefTarget(m.common.cfg, nil, res,
		refHighlightState{hash: ref.hash, srcLo: 2, srcHi: 2})
	if !hl.snapshot || !strings.Contains(md.Body, "**Snapshot**") ||
		!strings.Contains(md.Body, "live document is missing") {
		t.Errorf("orphan target not marked snapshot:\n%s", md.Body)
	}
	// Broken: unknown hash renders marked with reason.
	broken := docRef{hash: strings.Repeat("00", 32),
		textStart: "nothing here"}
	broken.raw = formatDocRef(broken)
	label := m.docRefLabel(broken)
	if !strings.Contains(label, "· broken: snapshot not found") {
		t.Errorf("broken label = %q", label)
	}
	out := m.transformDocRefs(broken.raw + "\n")
	if !strings.Contains(out, "~~") {
		t.Errorf("broken reference not struck through: %s", out)
	}
	// Copied into another note: index resolves it.
	other := "# Other\n\n" + ref.raw + "\n"
	if got := m.transformDocRefs(other); !strings.Contains(got, "zoggref:") ||
		strings.Contains(got, "broken") {
		t.Errorf("copied reference did not resolve: %s", got)
	}
}

func TestDocRefChangedSourceSnapshot2130(t *testing.T) {
	body := "# Book\n\nVersion one passage here.\n"
	m, _ := notesPager(t, body, 160, 40)
	selectRenderedLine(t, &m, "Version one")
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note")
	m.flushNotes()
	ref := docRef{}
	for _, l := range strings.Split(m.notes.editor.Value(), "\n") {
		if r, ok := parseDocRefLine(l); ok {
			ref = r
		}
	}
	// Source changes on disk: follow must not open live.
	if err := os.WriteFile(m.currentDocument.localPath,
		[]byte("# Book\n\nVersion two, revised.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.invalidateDocRefs()
	res := m.resolveDocRef(ref)
	if res.broken != "" {
		t.Fatal(res.broken)
	}
	md, hl := loadDocRefTarget(m.common.cfg, nil, res,
		refHighlightState{hash: ref.hash, srcLo: 2, srcHi: 2})
	if !hl.snapshot || !hl.changedFlag {
		t.Error("changed source did not yield flagged snapshot")
	}
	if !strings.Contains(md.Body, "source changed") ||
		!strings.Contains(md.Body, "zoggref-live:") ||
		!strings.Contains(md.Body, "Version one passage") {
		t.Errorf("snapshot view wrong:\n%s", md.Body)
	}
	if hl.srcLo <= 2 {
		t.Error("highlight not offset past banner")
	}
}

func TestDocRefJoplinBackend2130(t *testing.T) {
	f, cfg := newFakeJoplin(t)
	ctx := context.Background()
	client := newJoplinClient(cfg)
	body := "# Web Book\n\nThe quoted passage stands here today.\n"
	id := noteIdentity{noteSourceWeb, "https://example.com/book"}
	save := func(noteID string, meta *zoggNoteMeta, user, source string) *joplinNoteFound {
		t.Helper()
		saved, err := saveZoggNote(ctx, cfg, client, joplinSaveRequest{
			identity: id, title: "Web Book", userBody: user,
			sourceBody: source,
			sourceHash: sourceContentHash(source),
			noteID:     noteID, meta: meta,
		})
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	saved := save("", nil, "my note\n", body)
	if len(saved.meta.Snapshots) != 1 ||
		saved.meta.Snapshots[0].Converter != snapshotConverterVersion {
		t.Fatalf("snapshot set wrong: %+v", saved.meta.Snapshots)
	}
	// Same version again: deduplicated, no new resource.
	f.mu.Lock()
	before := len(f.resources)
	f.mu.Unlock()
	saved2 := save(saved.noteID, saved.meta, "my note, more\n", body)
	f.mu.Lock()
	after := len(f.resources)
	f.mu.Unlock()
	if after != before || len(saved2.meta.Snapshots) != 1 {
		t.Errorf("snapshot not deduplicated: resources %d->%d set %+v",
			before, after, saved2.meta.Snapshots)
	}
	// New version: second snapshot joins the set.
	body2 := "# Web Book\n\nRevised passage entirely.\n"
	saved3 := save(saved.noteID, saved2.meta, "my note, more\n", body2)
	if len(saved3.meta.Snapshots) != 2 {
		t.Fatalf("snapshot set = %+v, want 2", saved3.meta.Snapshots)
	}
	// Resolution from the Joplin index by hash.
	m, _ := notesPager(t, body, 160, 40)
	m.common.cfg.JoplinAPIURL = cfg.JoplinAPIURL
	m.common.cfg.JoplinToken = cfg.JoplinToken
	m.common.cfg.JoplinStateDir = cfg.JoplinStateDir
	m.common.cfg.NotesDir = cfg.NotesDir
	hash := strings.TrimPrefix(sourceContentHash(body), "sha256:")
	plain := extractPlainText(body)
	start := strings.Index(string(plain.runes), "quoted passage")
	ref := makeDocRef(hash, plain,
		len([]rune(string(plain.runes)[:start])),
		len([]rune(string(plain.runes)[:start]))+len("quoted passage stands"))
	res := m.resolveDocRef(ref)
	if res.broken != "" {
		t.Errorf("Joplin reference broken: %s", res.broken)
	}
	if res.entry.identity != id {
		t.Errorf("owner identity = %+v, want %+v", res.entry.identity, id)
	}
}

func TestDocnotesDefaultStore2130(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	root := notesRoot(Config{})
	want := filepath.Join(home, ".local", "share", "zogg", "docnotes")
	if root != want {
		t.Errorf("default store = %q, want %q", root, want)
	}
	if isSnapshotFile("snapshot-6cd5453c81d9a7a2.md") {
		t.Error("old lowercase snapshot form still recognised")
	}
	if !isSnapshotFile("SNAPSHOT-6CD5453C81D9A7A2") {
		t.Error("new snapshot form not recognised")
	}
}

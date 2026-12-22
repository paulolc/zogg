package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.16.0 dialog slice tests (R16, R18-R24): dirty
// guards, one dialog grammar, browser autocomplete,
// control keys, paste, copy-on-select dropped, drag
// clipping, double-click word.

func ctrlKey(c rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: c, Mod: tea.ModCtrl}
}

func altKey(c rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: c, Mod: tea.ModAlt}
}

func typeInto(t *testing.T, send func(tea.KeyPressMsg), s string) {
	t.Helper()
	for _, r := range s {
		send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// Dirty guard per modal text dialog: clean closes,
// dirty confirms DISCARD/KEEP EDITING with KEEP default.
func TestV2160DirtyGuards(t *testing.T) {
	// Open (root model).
	om := exitFixture(t, false)
	om.openOpenDialog()
	om.openDialogKey(kEsc)
	if om.openDlg != nil {
		t.Fatal("clean Open did not close on Esc")
	}
	om.openOpenDialog()
	typeInto(t, func(k tea.KeyPressMsg) { om.openDialogKey(k) }, "x")
	om.openDialogKey(kEsc)
	if om.openDlg == nil || !om.openDlg.confirm.active ||
		om.openDlg.confirm.button != 1 {
		t.Fatal("dirty Open Esc did not confirm with KEEP default")
	}
	om.openDialogKey(kEnter) // KEEP EDITING
	if om.openDlg == nil || om.openDlg.confirm.active {
		t.Fatal("Enter in guard did not keep editing")
	}
	om.openDialogKey(altKey('c')) // CANCEL button, dirty
	if om.openDlg == nil || !om.openDlg.confirm.active {
		t.Fatal("Alt+C cancel did not confirm")
	}
	om.openDialogKey(key('d')) // DISCARD shortcut
	if om.openDlg != nil {
		t.Fatal("DISCARD did not close Open")
	}

	// Save As.
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.openSaveAs()
	m, _ = m.update(kEsc)
	if m.saveAs != nil {
		t.Fatal("clean Save As did not close")
	}
	m.openSaveAs()
	m.saveAs.input.SetValue(m.saveAs.input.Value() + "x")
	m, _ = m.update(kEsc)
	if m.saveAs == nil || !m.saveAs.confirm.active {
		t.Fatal("dirty Save As Esc did not confirm")
	}
	m, _ = m.update(kEsc) // second Esc keeps
	if m.saveAs == nil || m.saveAs.confirm.active {
		t.Fatal("second Esc did not keep editing Save As")
	}

	// Site search.
	m.saveAs = nil
	m.state = pagerStateBrowse
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.openSiteSearch()
	m, _ = m.update(kEsc)
	if m.siteSearchDlg != nil {
		t.Fatal("clean site search did not close")
	}
	m.openSiteSearch()
	typeInto(t, func(k tea.KeyPressMsg) { m, _ = m.update(k) }, "query")
	m, _ = m.update(kEsc)
	if m.siteSearchDlg == nil || !m.siteSearchDlg.confirm.active {
		t.Fatal("dirty site search Esc did not confirm")
	}
	m, _ = m.update(kEnter)
	if m.siteSearchDlg == nil {
		t.Fatal("KEEP EDITING closed site search")
	}

	// Bookmark add/edit.
	m.siteSearchDlg = nil
	m.common.cfg.BookmarksFile = filepath.Join(t.TempDir(), "bm.md")
	m.openBookmarkDialog("https://example.com/", "Example")
	if m.bookmarkDlg == nil {
		t.Fatal("bookmark dialog did not open")
	}
	m, _ = m.update(kEsc)
	if m.bookmarkDlg != nil {
		t.Fatal("clean bookmark dialog did not close")
	}
	m.openBookmarkDialog("https://example.com/", "Example")
	typeInto(t, func(k tea.KeyPressMsg) { m, _ = m.update(k) }, "x")
	m, _ = m.update(kEsc)
	if m.bookmarkDlg == nil || !m.bookmarkDlg.confirm.active {
		t.Fatal("dirty bookmark Esc did not confirm")
	}
	m, _ = m.update(kEnter)
	if m.bookmarkDlg == nil {
		t.Fatal("KEEP EDITING closed bookmark dialog")
	}
}

// Tab ring, Space, Alt+letter across dialogs (R18).
func TestV2160DialogGrammar(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.openSaveAs()
	// Ring: input, form, SAVE, CANCEL, input.
	wantFocus := []int{saveFocusForm, saveFocusButtons,
		saveFocusButtons, saveFocusInput}
	wantButton := []int{0, 0, 1, 0}
	for i := range wantFocus {
		m, _ = m.update(keyTabMsg)
		if m.saveAs.focus != wantFocus[i] ||
			(wantFocus[i] == saveFocusButtons &&
				m.saveAs.button != wantButton[i]) {
			t.Fatalf("tab %d focus=%d button=%d", i,
				m.saveAs.focus, m.saveAs.button)
		}
	}
	// Space types in the field.
	before := m.saveAs.input.Value()
	m, _ = m.update(key(' '))
	if m.saveAs.input.Value() == before {
		t.Error("Space did not type in Save As field")
	}
	// Alt+C cancels from the field (dirty guard first).
	m, _ = m.update(altKey('c'))
	if m.saveAs == nil || !m.saveAs.confirm.active {
		t.Fatal("Alt+C did not reach CANCEL")
	}
	m, _ = m.update(key('d'))
	if m.saveAs != nil {
		t.Fatal("DISCARD did not close Save As")
	}

	// Site search: Tab to SEARCH, Space searches (empty
	// query errors inline and stays), Alt+C cancels.
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.openSiteSearch()
	m, _ = m.update(keyTabMsg)
	if m.siteSearchDlg.focus != 1 || m.siteSearchDlg.button != 0 {
		t.Fatal("Tab did not focus SEARCH")
	}
	m, _ = m.update(key(' '))
	if m.siteSearchDlg == nil || m.siteSearchDlg.err == "" ||
		m.siteSearchDlg.focus != 0 {
		t.Fatal("empty search did not error inline, focus field")
	}
	if box := plainOf(strings.Join(m.siteSearchModal(), "\n")); !strings.Contains(box, "⚠") {
		t.Errorf("site search error not inline ⚠:\n%s", box)
	}
	m, _ = m.update(altKey('c'))
	if m.siteSearchDlg != nil {
		t.Fatal("Alt+C did not cancel clean site search")
	}

	// POST stays open with the error.
	m.siteSearch.Post = true
	m.openSiteSearch()
	typeInto(t, func(k tea.KeyPressMsg) { m, _ = m.update(k) }, "q")
	m, _ = m.update(kEnter)
	if m.siteSearchDlg == nil || m.siteSearchDlg.err == "" {
		t.Fatal("POST search did not stay open with error")
	}
}

// Ghost accept, Enter highlighted, directory fill (R19).
func TestV2160Autocomplete(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	typeInto(t, func(k tea.KeyPressMsg) { m.openDialogKey(k) }, "sub")
	if m.openDlg.fe.ghost != "/" {
		t.Fatalf("ghost = %q, want /", m.openDlg.fe.ghost)
	}
	// Down previews sub/, Enter on the directory fills
	// and keeps suggesting inside it.
	m.openDialogKey(keyDownMsg)
	if m.openDlg.input.Value() != "sub/" {
		t.Fatalf("preview = %q, want sub/", m.openDlg.input.Value())
	}
	m.openDialogKey(kEnter)
	if m.openDlg == nil || m.openDlg.input.Value() != "sub/" {
		t.Fatal("Enter on directory did not fill and stay")
	}
	m.openDialogKey(keyDownMsg)
	preview := m.openDlg.input.Value()
	m.openDialogKey(kEnter)
	if m.openDlg != nil {
		t.Errorf("Enter on highlighted %q did not open", preview)
	}

	// Save As filename suggestions preview and fill.
	p := renderCrumbPager(t, saveBody, 120, 36)
	p.openSaveAs()
	p.saveAs.input.SetValue(filepath.Join(
		filepath.Dir(p.currentDocument.localPath), "do"))
	p.saveAs.input.CursorEnd()
	p.saveRefreshGhost()
	if p.saveAs.fe.ghost != "c.md" {
		t.Errorf("save ghost = %q, want c.md", p.saveAs.fe.ghost)
	}
	p, _ = p.update(keyDownMsg)
	if !strings.HasSuffix(p.saveAs.input.Value(), "doc.md") {
		t.Errorf("save preview = %q", p.saveAs.input.Value())
	}
	p, _ = p.update(kEsc) // dismiss restores typed
	if !strings.HasSuffix(p.saveAs.input.Value(), "do") {
		t.Errorf("esc restore = %q", p.saveAs.input.Value())
	}
}

// Ctrl keys in a single-line field (R21) and paste
// flattening (R23).
func TestV2160FieldControlKeys(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.openSiteSearch()
	send := func(k tea.KeyPressMsg) { m, _ = m.update(k) }
	typeInto(t, send, "hello world")
	send(ctrlKey('a')) // select all
	if got := m.siteSearchDlg.fe.selectedText(
		m.siteSearchDlg.input.Value(),
		m.siteSearchDlg.input.Position()); got != "hello world" {
		t.Fatalf("ctrl+a selection = %q", got)
	}
	send(ctrlKey('c'))
	if lastCopy != "hello world" {
		t.Fatalf("ctrl+c register = %q", lastCopy)
	}
	send(ctrlKey('x')) // cut
	if m.siteSearchDlg.input.Value() != "" {
		t.Fatalf("ctrl+x left %q", m.siteSearchDlg.input.Value())
	}
	send(ctrlKey('v')) // paste register
	if m.siteSearchDlg.input.Value() != "hello world" {
		t.Fatalf("ctrl+v = %q", m.siteSearchDlg.input.Value())
	}
	send(ctrlKey('z')) // undo paste
	if m.siteSearchDlg.input.Value() != "" {
		t.Fatalf("ctrl+z = %q", m.siteSearchDlg.input.Value())
	}
	send(ctrlKey('y')) // redo
	if m.siteSearchDlg.input.Value() != "hello world" {
		t.Fatalf("ctrl+y = %q", m.siteSearchDlg.input.Value())
	}
	// Ctrl+r inert in a dialog field.
	send(ctrlKey('r'))
	if m.siteSearchDlg.input.Value() != "hello world" {
		t.Fatal("ctrl+r mutated the field")
	}
	// Bracketed paste flattens newlines to spaces, trims.
	m, _ = m.update(tea.PasteMsg{Content: "  one\ntwo\r\nthree  "})
	if got := m.siteSearchDlg.input.Value(); got != "hello worldone two three" {
		t.Errorf("paste flatten = %q", got)
	}
	// Paste with buttons focused routes to the field.
	m, _ = m.update(keyTabMsg)
	m, _ = m.update(tea.PasteMsg{Content: "!"})
	if !strings.HasSuffix(m.siteSearchDlg.input.Value(), "!") {
		t.Error("buttons-focused paste did not reach the field")
	}
	// Ctrl+C with buttons focused is inert (no Exit).
	m, _ = m.update(ctrlKey('c'))
	if m.siteSearchDlg == nil {
		t.Fatal("ctrl+c on buttons closed the dialog")
	}
}

// Site-search history Up/Down (R20).
func TestV2160SiteSearchHistory(t *testing.T) {
	siteQueryHistory = map[string][]string{}
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	recordSiteQuery("example.com", "older")
	recordSiteQuery("example.com", "newer")
	m.openSiteSearch()
	m, _ = m.update(keyUpMsg)
	if m.siteSearchDlg.input.Value() != "newer" {
		t.Fatalf("up = %q, want newer", m.siteSearchDlg.input.Value())
	}
	m, _ = m.update(keyUpMsg)
	if m.siteSearchDlg.input.Value() != "older" {
		t.Fatalf("up up = %q, want older", m.siteSearchDlg.input.Value())
	}
	m, _ = m.update(keyDownMsg)
	m, _ = m.update(keyDownMsg)
	if m.siteSearchDlg.input.Value() != "" {
		t.Fatalf("down past newest = %q, want typed", m.siteSearchDlg.input.Value())
	}
	// Click SEARCH with a query submits (followWebLink
	// command), click CANCEL cancels.
	m.siteSearchDlg.input.SetValue("cats")
	box := m.siteSearchModal()
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	inner := len([]rune(buildPlainMap(box[0]).plain)) - 4
	bw := dialogButtonsWidth(inner, 2)
	m, _ = m.update(tea.MouseClickMsg{
		X: boxX + 2 + bw/2, Y: boxY + len(box) - 3,
		Button: tea.MouseLeft})
	if m.siteSearchDlg != nil {
		t.Fatal("click SEARCH did not submit")
	}
	if siteQueryHistory["example.com"][0] != "cats" {
		t.Error("submitted query not recorded in history")
	}
}

// Save validation stays open; overwrite Esc returns to
// editing with the filename intact (R17/R18).
func TestV2160SaveValidation(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	dir := filepath.Dir(m.currentDocument.localPath)
	m.openSaveAs()
	m.saveAs.input.SetValue("")
	m, _ = m.update(kEnter)
	if m.saveAs == nil || m.saveAs.err == "" ||
		m.saveAs.focus != saveFocusInput {
		t.Fatal("empty save did not error inline and stay")
	}
	m.saveAs.input.SetValue(filepath.Join(dir, "nope", "x.txt"))
	m, _ = m.update(kEnter)
	if m.saveAs == nil || m.saveAs.err == "" {
		t.Fatal("unwritable save did not error inline and stay")
	}
	// Existing target: overwrite state, Esc back intact.
	target := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.saveAs.input.SetValue(target)
	m, _ = m.update(kEnter)
	if m.saveAs == nil || !m.saveAs.overwrite || m.saveAs.button != 1 {
		t.Fatal("overwrite state not CANCEL-default")
	}
	if box := plainOf(strings.Join(m.saveAsModal(), "\n")); !strings.Contains(box, "discards") {
		t.Errorf("overwrite body does not state discard:\n%s", box)
	}
	m, _ = m.update(kEsc)
	if m.saveAs == nil || m.saveAs.overwrite ||
		m.saveAs.input.Value() != target {
		t.Fatal("overwrite Esc did not return to editing intact")
	}
	data, _ := os.ReadFile(target)
	if string(data) != "old" {
		t.Error("overwrite Esc wrote the file")
	}
}

// Bookmark REMOVE confirms naming the bookmark; rename
// validation does not mutate before rejecting (R18/R24).
func TestV2160BookmarkRemoveAndRename(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.common.cfg.BookmarksFile = filepath.Join(t.TempDir(), "bm.md")
	st := m.ensureBookmarks()
	it := st.addOrEdit(st.root, "Example", "https://example.com/")
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
	m.openBookmarkDialog("https://example.com/", "Example")
	if m.bookmarkDlg == nil || m.bookmarkDlg.existing == nil {
		t.Fatal("edit dialog did not find existing bookmark")
	}
	// Tab to REMOVE (title, folder, SAVE, REMOVE).
	for i := 0; i < 3; i++ {
		m, _ = m.update(keyTabMsg)
	}
	m, _ = m.update(kEnter)
	if m.bookmarkDlg == nil || !m.bookmarkDlg.confirmRemove ||
		m.bookmarkDlg.removeButton != 1 {
		t.Fatal("REMOVE did not confirm with CANCEL default")
	}
	if box := plainOf(strings.Join(m.bookmarkModal(), "\n")); !strings.Contains(box, `Remove bookmark "Example"?`) {
		t.Errorf("remove confirm does not name bookmark:\n%s", box)
	}
	m, _ = m.update(kEnter) // CANCEL default
	if m.bookmarkDlg == nil || m.bookmarkDlg.confirmRemove {
		t.Fatal("CANCEL default did not return to editing")
	}
	if st.findBookmark("https://example.com/", nil) == nil {
		t.Fatal("bookmark removed despite CANCEL")
	}
	// Rename with empty destination rejects without
	// mutating the name.
	m.bookmarkDlg = nil
	m.explore.rows = nil
	d := &bookmarkDialog{mode: bmDlgRename, target: it,
		title: bmInput("Renamed"), second: bmInput("")}
	d.snapshot()
	d.focusField(0)
	m.bookmarkDlg = d
	m, _ = m.update(kEnter)
	if m.bookmarkDlg == nil || m.bookmarkDlg.err == "" {
		t.Fatal("empty destination rename did not error inline")
	}
	if it.name != "Example" {
		t.Errorf("rename mutated before validation: %q", it.name)
	}
	if m.bookmarkDlg.focus != 1 {
		t.Error("rename error did not focus destination field")
	}
}

// Page Info focus stops (R20).
func TestV2160PageInfoFocus(t *testing.T) {
	m := exitFixture(t, false)
	m.infoDlg = &pageInfoState{
		rows:      []pageInfoRow{{"Title", "Doc"}, {"Source", "doc.md"}},
		copyRow:   1,
		copyValue: "doc.md",
	}
	m.pageInfoKey(kEnter) // source row copies
	if !m.infoDlg.copied || lastCopy != "doc.md" {
		t.Fatal("Enter on source row did not copy")
	}
	m.pageInfoKey(keyTabMsg)
	if m.infoDlg.focus != 1 {
		t.Fatal("Tab did not focus CLOSE")
	}
	m.pageInfoKey(key(' ')) // Space closes on CLOSE
	if m.infoDlg != nil {
		t.Fatal("Space on CLOSE did not close")
	}
	m.infoDlg = &pageInfoState{rows: []pageInfoRow{{"Source", "x"}},
		copyRow: 0, copyValue: "x"}
	m.pageInfoKey(key('i'))
	if m.infoDlg != nil {
		t.Fatal("i did not close Page Info")
	}
}

// Drag clipping: editor drag never anchors body
// selection; body drag never alters editor selection;
// double-click selects a word without copying (R22/R26).
func TestV2160DragClippingAndDoubleClick(t *testing.T) {
	m, _ := notesPager(t, "# Title\n\nalpha beta gamma\n\ndelta epsilon\n", 120, 36)
	m.openNotesPanel()
	m.notes.editor.SetValue("note alpha beta")
	m.notes.cursor = 0
	x0, y0, w, _ := m.notesPanelRect()
	// Press in the editor, drag far left into the body.
	m, _ = m.update(tea.MouseClickMsg{X: x0 + 2, Y: y0 + 1, Button: tea.MouseLeft})
	if !m.notes.dragSel {
		t.Fatal("editor press did not arm editor drag")
	}
	m, _ = m.update(tea.MouseMotionMsg{X: 2, Y: y0 + 1, Button: tea.MouseLeft})
	if m.tsel.active || m.tsel.pressSet {
		t.Fatal("editor drag anchored a body selection")
	}
	m, _ = m.update(tea.MouseReleaseMsg{X: 2, Y: y0 + 1, Button: tea.MouseLeft})
	if m.notes.dragSel {
		t.Fatal("release did not end editor drag")
	}
	// Editor selection set; body drag leaves it alone.
	m.notes.selActive = true
	m.notes.selAnchor = 0
	m.notes.cursor = 4
	m, _ = m.update(tea.MouseClickMsg{X: 4, Y: 4, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseMotionMsg{X: 12, Y: 4, Button: tea.MouseLeft})
	m, _ = m.update(tea.MouseReleaseMsg{X: 12, Y: 4, Button: tea.MouseLeft})
	if !m.notes.selActive || m.notes.cursor != 4 {
		t.Fatal("body drag altered the editor selection")
	}
	_ = w

	// Double-click word in the body, no copy.
	b := selectionPager(t)
	lastCopy = "earlier"
	for i := 0; i < 2; i++ {
		b, _ = b.update(tea.MouseClickMsg{X: 8, Y: 2, Button: tea.MouseLeft})
		b, _ = b.update(tea.MouseReleaseMsg{X: 8, Y: 2, Button: tea.MouseLeft})
	}
	if !b.tsel.active {
		t.Fatal("double-click selected nothing")
	}
	start, end := b.tsel.ordered()
	if start.col != 8 || end.col != 11 { // "beta" at cols 8-11
		t.Errorf("double-click range = %v..%v, want beta cols", start, end)
	}
	if lastCopy != "earlier" {
		t.Error("double-click copied")
	}
	// Triple-click paragraph.
	b, _ = b.update(tea.MouseClickMsg{X: 8, Y: 2, Button: tea.MouseLeft})
	b, _ = b.update(tea.MouseReleaseMsg{X: 8, Y: 2, Button: tea.MouseLeft})
	start, end = b.tsel.ordered()
	if start.line != 2 || end.line != 3 {
		t.Errorf("triple-click range = %v..%v, want paragraph lines 2-3",
			start, end)
	}
}

// Field drag selection in a dialog, clipped to the
// field, release copies nothing (R22/R26).
func TestV2160DialogFieldDrag(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.openSiteSearch()
	m.siteSearchDlg.input.SetValue("hello world")
	m.siteSearchDlg.input.CursorEnd()
	box := m.siteSearchModal()
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	// Pill text row: body row 2 (host, pill top, text).
	y := boxY + 2 + 2
	lastCopy = "earlier"
	m, _ = m.update(tea.MouseClickMsg{X: boxX + 4, Y: y, Button: tea.MouseLeft})
	if !m.siteSearchDlg.fe.dragging {
		t.Fatal("field press did not arm drag")
	}
	m, _ = m.update(tea.MouseMotionMsg{X: boxX + 9, Y: y + 5, Button: tea.MouseLeft})
	if got := m.siteSearchDlg.fe.selectedText(
		m.siteSearchDlg.input.Value(),
		m.siteSearchDlg.input.Position()); got != "hello" {
		t.Errorf("drag selection = %q, want hello", got)
	}
	if m.tsel.active {
		t.Error("dialog drag created body selection")
	}
	m, _ = m.update(tea.MouseReleaseMsg{X: boxX + 9, Y: y, Button: tea.MouseLeft})
	if lastCopy != "earlier" {
		t.Error("field drag release copied")
	}
	// Double-click word in the field.
	m.siteSearchDlg.fe.clicks = 0
	for i := 0; i < 2; i++ {
		m, _ = m.update(tea.MouseClickMsg{X: boxX + 5, Y: y, Button: tea.MouseLeft})
		m, _ = m.update(tea.MouseReleaseMsg{X: boxX + 5, Y: y, Button: tea.MouseLeft})
	}
	if got := m.siteSearchDlg.fe.selectedText(
		m.siteSearchDlg.input.Value(),
		m.siteSearchDlg.input.Position()); got != "hello" {
		t.Errorf("double-click field selection = %q, want hello", got)
	}
}

// Layer removal: confirm with annotations kept, retag
// locally; empty layer immediate; Default refused (R24).
func TestV2160LayerRemoval(t *testing.T) {
	m := annTestPager(t, "# T\n\nNarada sings.\n",
		[]hypAnnotation{
			mkAnn("1", "Narada", "sage", hypTagAnnotation, hypTagLayerPfx+"Glossary"),
			mkAnn("2", "sings", "verb", hypTagAnnotation),
		}, map[string]bool{"Glossary": true})
	m.requestRemoveAnnLayer("Glossary")
	if m.bookmarkDlg == nil || m.bookmarkDlg.mode != bmDlgRemoveLayer ||
		m.bookmarkDlg.button != 1 {
		t.Fatal("layer removal did not confirm CANCEL-default")
	}
	if box := plainOf(strings.Join(m.bookmarkModal(), "\n")); !strings.Contains(box, "are kept") {
		t.Errorf("layer confirm does not state kept:\n%s", box)
	}
	m, _ = m.update(kEnter) // CANCEL
	if m.bookmarkDlg != nil || m.annLayerCount("Glossary") != 1 {
		t.Fatal("CANCEL removed the layer")
	}
	m.requestRemoveAnnLayer("Glossary")
	m.bookmarkDlg.button = 0
	cmd := m.bookmarkDialogActivate(0)
	_ = cmd // PATCH cmd; not run (no server)
	if m.annLayerCount("Glossary") != 0 {
		t.Fatal("layer membership not removed locally")
	}
	if len(m.ann.list) != 2 {
		t.Fatal("annotations not kept")
	}
	// Empty layer: no confirmation.
	m.requestRemoveAnnLayer("Nope")
	if m.bookmarkDlg != nil {
		t.Fatal("empty layer asked for confirmation")
	}
	// Default refused.
	m.requestRemoveAnnLayer(annDefaultLayer)
	if m.bookmarkDlg != nil {
		t.Fatal("Default layer removal opened a dialog")
	}
}

// Editor prompt paste and ctrl keys land in the prompt,
// not the buffer (R21/R23).
func TestV2160EditorPrompt(t *testing.T) {
	m, _ := notesPager(t, "# T\n\nbody\n", 120, 36)
	m.openNotesPanel()
	m.notes.editor.SetValue("buffer text")
	m.notes.openNotesPrompt(notesPromptFind, "find")
	m.notesPaste(tea.PasteMsg{Content: "more\nlines"})
	if m.notes.promptInput != "findmore lines" {
		t.Errorf("prompt paste = %q", m.notes.promptInput)
	}
	if m.notes.editor.Value() != "buffer text" {
		t.Error("prompt paste edited the buffer")
	}
	m.notesPromptKey(ctrlKey('a'))
	m.notesPromptKey(ctrlKey('c'))
	if lastCopy != "findmore lines" {
		t.Errorf("prompt ctrl+c = %q", lastCopy)
	}
	m.notesPromptKey(ctrlKey('r')) // inert
	if m.notes.promptInput != "findmore lines" {
		t.Error("ctrl+r mutated the prompt")
	}
}

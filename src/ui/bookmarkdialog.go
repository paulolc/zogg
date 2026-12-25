package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// Bookmark dialog and BOOKMARKS management (design B37):
// Ctrl+B add/edit with folder picker, n new folder, F2
// rename/edit destination, Del delete with confirmation,
// Ctrl+X/Ctrl+V cut/paste, Alt+↑/↓ reorder.

type bookmarkDialogMode int

const (
	bmDlgAdd bookmarkDialogMode = iota
	bmDlgRename
	bmDlgNewFolder
	bmDlgDelete
	// bmDlgRemoveLayer is the R24 layer-removal
	// confirmation, riding this modal machinery so it
	// claims input like every other dialog.
	bmDlgRemoveLayer
)

type bookmarkDialog struct {
	mode     bookmarkDialogMode
	title    textinput.Model
	second   textinput.Model // folder path, or destination
	feTitle  fieldEdit
	feSecond fieldEdit
	focus    int // 0 title, 1 second, 2 buttons
	button   int
	dest     string  // add/edit destination
	existing *bmItem // add/edit: existing bookmark, if any
	target   *bmItem // rename/delete target
	parent   *bmItem // new folder's parent
	err      string
	// sugg is the folder-picker suggestion state (R19);
	// confirmRemove is the R24 REMOVE confirmation
	// (CANCEL default). cacheKey scopes the session
	// contents cache (v2.16.3) to this document/target.
	sugg          suggState
	confirmRemove bool
	removeButton  int
	cacheKey      string
	// Per-field history walk state (v2.16.3).
	histTitle, histSecond   int
	savedTitle, savedSecond string
	// Layer removal (bmDlgRemoveLayer).
	layerName  string
	layerCount int
}

// snapshot prepares a freshly opened dialog: suggestion
// state reset, history walks at the typed text, and any
// cached contents for this cache key restored over the
// opener's defaults (v2.16.3).
func (m *pagerModel) snapshot(d *bookmarkDialog) {
	d.sugg.sel = -1
	d.histTitle, d.histSecond = -1, -1
	if d.cacheKey != "" {
		if draft, ok := m.common.dialogCache().bookmark[d.cacheKey]; ok {
			d.title.SetValue(draft.title)
			d.title.CursorEnd()
			d.second.SetValue(draft.second)
			d.second.CursorEnd()
		}
	}
}

// secondHistoryField names the second field's history:
// folder paths and destinations are different kinds.
func (d *bookmarkDialog) secondHistoryField() string {
	if d.mode == bmDlgRename {
		return "bookmark-dest"
	}
	return "bookmark-folder"
}

// cacheBookmarkDraft stores the contents under the
// dialog's key and records field history (v2.16.3).
func (m *pagerModel) cacheBookmarkDraft(d *bookmarkDialog) {
	if d.cacheKey == "" || d.fieldCount() == 0 {
		return
	}
	d.restoreFolderTyped()
	m.common.dialogCache().bookmark[d.cacheKey] = bookmarkDraft{
		title: d.title.Value(), second: d.second.Value()}
	m.common.recordFieldHistory("bookmark-title", d.title.Value())
	if d.fieldCount() == 2 {
		m.common.recordFieldHistory(d.secondHistoryField(),
			d.second.Value())
	}
}

// clearBookmarkDraft drops the cache entry on a
// successful submit and records field history.
func (m *pagerModel) clearBookmarkDraft(d *bookmarkDialog) {
	if d.cacheKey != "" {
		delete(m.common.dialogCache().bookmark, d.cacheKey)
	}
	m.common.recordFieldHistory("bookmark-title", d.title.Value())
	if d.fieldCount() == 2 {
		m.common.recordFieldHistory(d.secondHistoryField(),
			d.second.Value())
	}
}

// fieldCount is the number of text fields in the mode.
func (d *bookmarkDialog) fieldCount() int {
	switch d.mode {
	case bmDlgDelete, bmDlgRemoveLayer:
		return 0
	case bmDlgNewFolder:
		return 1
	case bmDlgRename:
		if d.target != nil && d.target.kind == bmBookmark {
			return 2
		}
		return 1
	}
	return 2
}

// dragFE/dragInput expose the field a drag press armed.
func (d *bookmarkDialog) dragFE() *fieldEdit {
	if d.feTitle.dragging {
		return &d.feTitle
	}
	if d.feSecond.dragging {
		return &d.feSecond
	}
	return nil
}

func (d *bookmarkDialog) dragInput() *textinput.Model {
	if d.feTitle.dragging {
		return &d.title
	}
	return &d.second
}

func bmInput(value string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	ti.SetValue(value)
	ti.CursorEnd()
	return ti
}

func (d *bookmarkDialog) buttons() []dialogButton {
	if d.confirmRemove {
		return []dialogButton{{label: "REMOVE"}, {label: "CANCEL"}}
	}
	switch d.mode {
	case bmDlgDelete:
		return []dialogButton{{label: "DELETE"}, {label: "CANCEL"}}
	case bmDlgRemoveLayer:
		return []dialogButton{{label: "REMOVE"}, {label: "CANCEL"}}
	case bmDlgAdd:
		if d.existing != nil {
			return []dialogButton{{label: "SAVE"}, {label: "REMOVE"}, {label: "CANCEL"}}
		}
	}
	return []dialogButton{{label: "SAVE"}, {label: "CANCEL"}}
}

func (d *bookmarkDialog) focusField(i int) {
	d.focus = i
	d.title.Blur()
	d.second.Blur()
	switch i {
	case 0:
		d.title.Focus()
	case 1:
		d.second.Focus()
	}
}

// openBookmarkDialog arms Ctrl+B for dest/title: editing
// the existing bookmark when there is one.
func (m *pagerModel) openBookmarkDialog(dest, title string) tea.Cmd {
	if !bookmarksEnabled(m.common.cfg) {
		return m.showStatusMessage(pagerStatusMessage{
			"Bookmarks are disabled in the anonymous shell account", true})
	}
	st := m.ensureBookmarks()
	st.reload()
	existing := st.findBookmark(dest, nil)
	folderPath := m.explore.lastBookmarkFolder
	if existing != nil {
		title = existing.name
		folderPath = existing.parentFolderPath()
	}
	d := &bookmarkDialog{
		mode: bmDlgAdd, dest: dest, existing: existing,
		title: bmInput(title), second: bmInput(folderPath),
		cacheKey: "add\x00" + dest,
	}
	m.snapshot(d)
	d.focusField(0)
	m.bookmarkDlg = d
	return nil
}

// bookmarkCurrent is Ctrl+B in the body.
func (m *pagerModel) bookmarkCurrent() tea.Cmd {
	dest, title := m.currentBookmarkDest()
	if dest == "" {
		return m.showStatusMessage(pagerStatusMessage{
			"Nothing to bookmark", true})
	}
	return m.openBookmarkDialog(dest, title)
}

// bookmarkSelectedEntry is Ctrl+B on a selected
// HISTORY/FILES/NOTES/BOOKMARKS entry.
func (m *pagerModel) bookmarkSelectedEntry() tea.Cmd {
	n := m.exploreSelected()
	if n == nil || n.kind == exploreSection || n.kind == exploreInfo {
		return m.bookmarkCurrent()
	}
	switch n.kind {
	case exploreBookmark:
		return m.openBookmarkDialog(n.dest, n.label)
	case exploreHistory:
		return m.openBookmarkDialog(n.dest, n.label)
	case exploreFile:
		dest := n.path
		if abs, err := filepath.Abs(dest); err == nil {
			dest = abs
		}
		return m.openBookmarkDialog(dest, n.label)
	case exploreNote:
		return m.openBookmarkDialog(joplinNoteURI(n.joplinID), n.label)
	case exploreAttachment:
		return m.openBookmarkDialog("joplin://resource/"+n.joplinID, n.label)
	}
	return m.showStatusMessage(pagerStatusMessage{
		"Select a document to bookmark", true})
}

func (m *pagerModel) selectedBMItem() *bmItem {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	return n.bm
}

// selectedBMFolder is the folder new/pasted items land in:
// the selected folder, a selected bookmark's folder, else
// root.
func (m *pagerModel) selectedBMFolder() *bmItem {
	st := m.ensureBookmarks()
	n := m.exploreSelected()
	if n == nil {
		return st.root
	}
	if n.kind == exploreBookmarkFolder && n.bm != nil {
		return n.bm
	}
	if n.bm != nil && n.bm.parent != nil {
		return n.bm.parent
	}
	return st.root
}

func (m *pagerModel) newBookmarkFolder() tea.Cmd {
	parent := m.selectedBMFolder()
	d := &bookmarkDialog{
		mode: bmDlgNewFolder, parent: parent,
		title: bmInput(""), second: bmInput(""),
		cacheKey: "newfolder\x00" + parent.folderPath(),
	}
	m.snapshot(d)
	d.focusField(0)
	m.bookmarkDlg = d
	return nil
}

func (m *pagerModel) renameSelectedBookmark() tea.Cmd {
	it := m.selectedBMItem()
	if it == nil {
		return nil
	}
	key := it.dest
	if key == "" {
		key = it.folderPath()
	}
	d := &bookmarkDialog{
		mode: bmDlgRename, target: it,
		title: bmInput(it.name), second: bmInput(it.dest),
		cacheKey: "rename\x00" + key,
	}
	m.snapshot(d)
	d.focusField(0)
	m.bookmarkDlg = d
	return nil
}

func (m *pagerModel) deleteSelectedBookmark() tea.Cmd {
	it := m.selectedBMItem()
	if it == nil {
		return nil
	}
	d := &bookmarkDialog{
		mode: bmDlgDelete, target: it,
		title: bmInput(""), second: bmInput(""),
		button: 1, // CANCEL is the default
	}
	m.snapshot(d)
	d.focusField(2)
	m.bookmarkDlg = d
	return nil
}

func (m *pagerModel) cutSelectedBookmark() tea.Cmd {
	it := m.selectedBMItem()
	if it == nil {
		return nil
	}
	m.explore.cutBM = it
	m.explore.status = "Cut: " + it.name + " — Ctrl+V pastes"
	m.rebuildExploreRows()
	return nil
}

func (m *pagerModel) pasteBookmark() tea.Cmd {
	it := m.explore.cutBM
	if it == nil {
		return nil
	}
	st := m.ensureBookmarks()
	folder := m.selectedBMFolder()
	if err := st.moveBMItem(it, folder); err != nil {
		return m.showStatusMessage(pagerStatusMessage{err.Error(), true})
	}
	m.explore.cutBM = nil
	if err := st.save(); err != nil {
		return m.showStatusMessage(pagerStatusMessage{err.Error(), true})
	}
	m.explore.status = "Moved: " + it.name
	m.rebuildExploreRows()
	m.selectBMItem(it)
	return nil
}

func (m *pagerModel) reorderSelectedBookmark(dir int) tea.Cmd {
	it := m.selectedBMItem()
	if it == nil {
		return nil
	}
	if m.explore.sortBookmarks != "manual" {
		m.explore.status = "Reorder needs manual sort (s)"
		return nil
	}
	if !reorderBMItem(it, dir) {
		return nil
	}
	if err := m.ensureBookmarks().save(); err != nil {
		return m.showStatusMessage(pagerStatusMessage{err.Error(), true})
	}
	m.rebuildExploreRows()
	m.selectBMItem(it)
	return nil
}

// selectBMItem lands the walk on a store item's row.
func (m *pagerModel) selectBMItem(it *bmItem) {
	for i, row := range m.explore.rows {
		if row.bm == it {
			m.tocSel = i
			m.clampExploreOffset()
			return
		}
	}
}

// folderSuggestions are the existing folder paths
// extending the typed prefix (R19 picker: type to
// filter, new values still allowed).
func (m *pagerModel) folderSuggestions() []string {
	d := m.bookmarkDlg
	if d.mode != bmDlgAdd || d.sugg.dismissed {
		return nil
	}
	typed := d.second.Value()
	if d.sugg.sel >= 0 {
		typed = d.sugg.typed
	}
	return filterPrefix(m.ensureBookmarks().folderPaths(), typed, 4)
}

func (m *pagerModel) bookmarkRefreshGhost() {
	d := m.bookmarkDlg
	d.feSecond.ghost = ""
	if d.focus != 1 || d.sugg.sel >= 0 || d.sugg.dismissed {
		return
	}
	if d.second.Position() != len([]rune(d.second.Value())) {
		return
	}
	d.feSecond.ghost = ghostSuffix(d.second.Value(),
		m.folderSuggestions())
}

func (d *bookmarkDialog) restoreFolderTyped() {
	if d.sugg.sel >= 0 {
		d.feSecond.setInputValue(&d.second, d.sugg.typed, false)
	}
	d.sugg.sel = -1
}

// bookmarkCancel is Esc/CANCEL (v2.16.3): closes
// immediately, caching the contents under the
// document's key for the next open.
func (m *pagerModel) bookmarkCancel() tea.Cmd {
	d := m.bookmarkDlg
	m.cacheBookmarkDraft(d)
	m.bookmarkDlg = nil
	return nil
}

// bookmarkDialogKey handles the modal dialog under the
// one grammar (R18/R19): Tab/Shift+Tab ring fields then
// each button; Up/Down move fields, the folder field
// claiming them for its suggestion list (previewing,
// Enter on a highlighted folder fills it and stays);
// Enter saves from a field or activates the focused
// button; Space types in fields and activates buttons;
// Alt+letter activates from anywhere except the
// word-edit letters in a text field (Alt+D deletes a
// word there, so DELETE's shortcut is plain D with
// buttons focused or Alt+D in the fieldless delete
// dialog); Esc dismisses the folder list, leaves the
// REMOVE confirmation, else cancels and caches (v2.16.3).
// Ctrl+S saves beside the visible SAVE.
func (m *pagerModel) bookmarkDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	if d.confirmRemove {
		switch msg.String() {
		case keyEsc:
			d.confirmRemove = false
		case "left", "right", "tab", "shift+tab":
			d.removeButton = 1 - d.removeButton
		case keyEnter, "space":
			return m.bookmarkRemoveActivate(d.removeButton)
		default:
			if i := plainShortcut(msg, d.buttons()); i >= 0 {
				return m.bookmarkRemoveActivate(i)
			}
			if i := altShortcut(msg, d.buttons(), false); i >= 0 {
				return m.bookmarkRemoveActivate(i)
			}
		}
		return nil
	}
	fields := d.fieldCount()
	if i := altShortcut(msg, d.buttons(), d.focus < 2); i >= 0 {
		return m.bookmarkDialogActivate(i)
	}
	if msg.String() == "ctrl+s" && d.mode != bmDlgDelete &&
		d.mode != bmDlgRemoveLayer {
		d.restoreFolderTyped()
		return m.bookmarkDialogActivate(0)
	}
	if msg.String() == keyEsc {
		if d.focus == 1 && d.mode == bmDlgAdd &&
			(d.sugg.sel >= 0 || d.feSecond.ghost != "") {
			d.restoreFolderTyped()
			d.sugg.dismissed = true
			d.feSecond.ghost = ""
			return nil
		}
		return m.bookmarkCancel()
	}
	// Tab ring: fields, then each button.
	if msg.String() == "tab" || msg.String() == "shift+tab" {
		dir := 1
		if msg.String() == "shift+tab" {
			dir = -1
		}
		n := fields + len(d.buttons())
		pos := d.focus
		if d.focus == 2 {
			pos = fields + d.button
		}
		pos = ((pos+dir)%n + n) % n
		if pos < fields {
			d.restoreFolderTyped()
			d.focusField(pos)
		} else {
			d.restoreFolderTyped()
			d.button = pos - fields
			d.focusField(2)
		}
		m.bookmarkRefreshGhost()
		return nil
	}
	switch msg.String() {
	case keyEnter:
		if d.focus == 2 {
			return m.bookmarkDialogActivate(d.button)
		}
		if d.focus == 1 && d.mode == bmDlgAdd && d.sugg.sel >= 0 {
			sugg := m.folderSuggestions()
			if d.sugg.sel < len(sugg) {
				entry := sugg[d.sugg.sel]
				d.sugg.sel = -1
				d.feSecond.setInputValue(&d.second, entry, false)
				m.bookmarkRefreshGhost()
				return nil
			}
		}
		d.restoreFolderTyped()
		return m.bookmarkDialogActivate(0)
	case "down", "up":
		return m.bookmarkUpDown(msg.String() == "down")
	case "left", "right":
		if d.focus == 2 {
			n := len(d.buttons())
			if msg.String() == "left" {
				d.button = (d.button - 1 + n) % n
			} else {
				d.button = (d.button + 1) % n
			}
			return nil
		}
		if d.focus == 1 && msg.String() == "right" &&
			d.feSecond.ghost != "" &&
			d.second.Position() == len([]rune(d.second.Value())) {
			d.feSecond.setInputValue(&d.second,
				d.second.Value()+d.feSecond.ghost, true)
			m.bookmarkRefreshGhost()
			return nil
		}
	case "end":
		if d.focus == 1 && d.feSecond.ghost != "" &&
			d.second.Position() == len([]rune(d.second.Value())) {
			d.feSecond.setInputValue(&d.second,
				d.second.Value()+d.feSecond.ghost, true)
			m.bookmarkRefreshGhost()
			return nil
		}
	case "space":
		if d.focus == 2 {
			return m.bookmarkDialogActivate(d.button)
		}
	}
	if d.focus == 2 {
		if i := plainShortcut(msg, d.buttons()); i >= 0 {
			return m.bookmarkDialogActivate(i)
		}
		return nil // Ctrl+C inert, no text field focused
	}
	// Text field editing through the shared core (R21).
	if d.focus == 0 {
		before := d.title.Value()
		d.feTitle.keyInput(&d.title, msg)
		if d.title.Value() != before {
			d.histTitle = -1
			d.err = ""
		}
	} else {
		before := d.second.Value()
		d.feSecond.keyInput(&d.second, msg)
		if d.second.Value() != before {
			d.histSecond = -1
			d.sugg.reset()
			d.err = ""
		}
		m.bookmarkRefreshGhost()
	}
	return nil
}

// bookmarkUpDown moves between fields (R18), the folder
// picker claiming Up/Down for its list (R19).
func (m *pagerModel) bookmarkUpDown(down bool) tea.Cmd {
	d := m.bookmarkDlg
	fields := d.fieldCount()
	// Field history (v2.16.3): Up recalls older values
	// where the field's own list does not claim it;
	// Down walks newer while recalling, else moves on.
	if d.focus == 0 {
		if !down && fieldHistoryWalk(&d.title, &d.feTitle,
			m.common.fieldHistory("bookmark-title"),
			&d.histTitle, &d.savedTitle, true) {
			d.err = ""
			return nil
		}
		if down && d.histTitle >= 0 {
			fieldHistoryWalk(&d.title, &d.feTitle,
				m.common.fieldHistory("bookmark-title"),
				&d.histTitle, &d.savedTitle, false)
			d.err = ""
			return nil
		}
	}
	if d.focus == 1 && d.sugg.sel < 0 &&
		(d.mode != bmDlgAdd || len(m.folderSuggestions()) == 0) {
		if !down && fieldHistoryWalk(&d.second, &d.feSecond,
			m.common.fieldHistory(d.secondHistoryField()),
			&d.histSecond, &d.savedSecond, true) {
			d.sugg.reset()
			d.err = ""
			m.bookmarkRefreshGhost()
			return nil
		}
		if down && d.histSecond >= 0 {
			fieldHistoryWalk(&d.second, &d.feSecond,
				m.common.fieldHistory(d.secondHistoryField()),
				&d.histSecond, &d.savedSecond, false)
			d.sugg.reset()
			d.err = ""
			m.bookmarkRefreshGhost()
			return nil
		}
	}
	if d.focus == 1 && d.mode == bmDlgAdd {
		sugg := m.folderSuggestions()
		preview := func(idx int) {
			if d.sugg.sel < 0 {
				d.sugg.typed = d.second.Value()
			}
			d.sugg.sel = idx
			d.feSecond.ghost = ""
			d.feSecond.setInputValue(&d.second, sugg[idx], false)
		}
		if down {
			switch {
			case d.sugg.sel >= 0 && d.sugg.sel < len(sugg)-1:
				preview(d.sugg.sel + 1)
			case d.sugg.sel >= 0:
				d.restoreFolderTyped()
				d.button = 0
				d.focusField(2)
			case len(sugg) > 0:
				preview(0)
			default:
				d.button = 0
				d.focusField(2)
			}
			return nil
		}
		switch {
		case d.sugg.sel > 0:
			preview(d.sugg.sel - 1)
		case d.sugg.sel == 0:
			d.restoreFolderTyped()
			m.bookmarkRefreshGhost()
		default:
			d.focusField(0)
		}
		return nil
	}
	// Ring positions as in Tab, Down forward, Up back.
	n := fields + len(d.buttons())
	pos := d.focus
	if d.focus == 2 {
		pos = fields + d.button
	}
	if down {
		pos = (pos + 1) % n
	} else {
		pos = ((pos-1)%n + n) % n
	}
	if pos < fields {
		d.focusField(pos)
	} else {
		d.button = pos - fields
		d.focusField(2)
	}
	m.bookmarkRefreshGhost()
	return nil
}

// bookmarkRemoveActivate resolves the REMOVE
// confirmation (R24): CANCEL (the default) returns to
// editing; REMOVE deletes the bookmark.
func (m *pagerModel) bookmarkRemoveActivate(i int) tea.Cmd {
	d := m.bookmarkDlg
	d.confirmRemove = false
	if i == 1 || d.existing == nil {
		return nil
	}
	st := m.ensureBookmarks()
	removeBMItem(d.existing)
	if err := st.save(); err != nil {
		st.reload()
		d.err = err.Error()
		m.rebuildExploreRows()
		return nil
	}
	m.explore.status = "Bookmark removed"
	m.clearBookmarkDraft(d)
	m.bookmarkDlg = nil
	m.rebuildExploreRows()
	return nil
}

// bookmarkDialogActivate presses button i. Validation
// runs before any mutation and errors stay inline with
// focus on the offending field (R18); REMOVE confirms
// first (R24); CANCEL cancels and caches.
func (m *pagerModel) bookmarkDialogActivate(i int) tea.Cmd {
	d := m.bookmarkDlg
	buttons := d.buttons()
	if i < 0 || i >= len(buttons) {
		return nil
	}
	label := buttons[i].label
	if label == "CANCEL" {
		return m.bookmarkCancel()
	}
	if d.mode == bmDlgRemoveLayer {
		layer := d.layerName
		m.bookmarkDlg = nil
		return m.removeAnnLayer(layer)
	}
	st := m.ensureBookmarks()
	fail := func(field int, err error) tea.Cmd {
		d.err = err.Error()
		if field >= 0 {
			d.focusField(field)
		}
		return nil
	}
	saveFail := func(err error) tea.Cmd {
		// Roll the in-memory store back to disk so a
		// failed save mutates nothing (R18).
		st.reload()
		m.rebuildExploreRows()
		return fail(-1, err)
	}
	switch d.mode {
	case bmDlgAdd:
		if label == "REMOVE" {
			// Confirm first, CANCEL default, naming
			// the bookmark (R24).
			d.confirmRemove = true
			d.removeButton = 1
			return nil
		}
		title := strings.TrimSpace(d.title.Value())
		if title == "" {
			return fail(0, fmt.Errorf("title is empty"))
		}
		folderPath := strings.TrimSpace(d.second.Value())
		// Validate depth and duplicates before
		// ensureFolderPath creates anything.
		parts := 0
		for _, part := range strings.Split(folderPath, " › ") {
			if strings.TrimSpace(part) != "" {
				parts++
			}
		}
		if parts > 6 {
			return fail(1, fmt.Errorf(
				"folders nest at most 6 deep (Markdown headings)"))
		}
		if existing := st.folderByPath(folderPath); existing != nil &&
			d.existing != nil && d.existing.parent != existing {
			if dup := st.findBookmark(d.dest, existing); dup != nil {
				return fail(1, fmt.Errorf("already in that folder"))
			}
		}
		folder, err := st.ensureFolderPath(folderPath)
		if err != nil {
			return fail(1, err)
		}
		var it *bmItem
		if d.existing != nil && d.existing.parent != folder {
			removeBMItem(d.existing)
			d.existing.parent = folder
			folder.children = append(folder.children, d.existing)
			it = d.existing
			it.name = title
		} else {
			it = st.addOrEdit(folder, title, d.dest)
		}
		if err := st.save(); err != nil {
			return saveFail(err)
		}
		m.explore.lastBookmarkFolder = folder.folderPath()
		m.explore.status = "Bookmarked: " + title
		m.clearBookmarkDraft(d)
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		m.selectBMItem(it)
		m.saveSession()
		return nil
	case bmDlgRename:
		// Every validation before any mutation: a
		// rejected rename leaves the item untouched.
		name := strings.TrimSpace(d.title.Value())
		if name == "" {
			return fail(0, fmt.Errorf("name is empty"))
		}
		if d.target.kind == bmFolder &&
			siblingFolderExists(d.target.parent, name, d.target) {
			return fail(0, fmt.Errorf(
				"a folder %q already exists there", name))
		}
		dest := d.target.dest
		if d.target.kind == bmBookmark {
			dest = strings.TrimSpace(d.second.Value())
			if dest == "" {
				return fail(1, fmt.Errorf("destination is empty"))
			}
			if dup := st.findBookmark(dest, d.target.parent); dup != nil && dup != d.target {
				return fail(1, fmt.Errorf("already in that folder"))
			}
		}
		d.target.name = name
		d.target.dest = dest
		if err := st.save(); err != nil {
			return saveFail(err)
		}
		m.clearBookmarkDraft(d)
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		m.selectBMItem(d.target)
		return nil
	case bmDlgNewFolder:
		name := strings.TrimSpace(d.title.Value())
		if name == "" {
			return fail(0, fmt.Errorf("name is empty"))
		}
		if siblingFolderExists(d.parent, name, nil) {
			return fail(0, fmt.Errorf(
				"a folder %q already exists there", name))
		}
		if d.parent.depth()+1 > 6 {
			return fail(0, fmt.Errorf(
				"folders nest at most 6 deep (Markdown headings)"))
		}
		folder := &bmItem{kind: bmFolder, name: name, parent: d.parent}
		d.parent.children = append(d.parent.children, folder)
		if err := st.save(); err != nil {
			return saveFail(err)
		}
		m.clearBookmarkDraft(d)
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		m.selectBMItem(folder)
		return nil
	case bmDlgDelete:
		removeBMItem(d.target)
		if m.explore.cutBM == d.target {
			m.explore.cutBM = nil
		}
		if err := st.save(); err != nil {
			return saveFail(err)
		}
		m.explore.status = "Deleted: " + d.target.name
		m.clearBookmarkDraft(d)
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		return nil
	}
	return nil
}

// bookmarkDialogPaste inserts bracketed paste flattened
// (R23) into the focused field, or the first field when
// the buttons are focused; inert during confirmations.
func (m *pagerModel) bookmarkDialogPaste(msg tea.PasteMsg) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil || d.confirmRemove ||
		d.fieldCount() == 0 {
		return nil
	}
	if d.focus == 1 {
		d.restoreFolderTyped()
		d.feSecond.pasteInput(&d.second, msg.Content)
		d.histSecond = -1
		d.sugg.reset()
		m.bookmarkRefreshGhost()
	} else {
		d.feTitle.pasteInput(&d.title, msg.Content)
		d.histTitle = -1
	}
	d.err = ""
	return nil
}

// bookmarkDialogClick: buttons activate, fields focus
// placing the cursor and arming a drag, folder
// suggestions fill the picker (R18/R19/R22). Body rows:
// label, title pill (3), label, second pill (3),
// suggestions, dest, error — mirroring bookmarkModal.
func (m *pagerModel) bookmarkDialogClick(x, y int) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	box := m.bookmarkModal()
	if i := dialogButtonAtN(box, m.common.width, m.common.height,
		x, y, len(d.buttons())); i >= 0 {
		if d.confirmRemove {
			return m.bookmarkRemoveActivate(i)
		}
		d.button = i
		return m.bookmarkDialogActivate(i)
	}
	if d.confirmRemove || d.fieldCount() == 0 {
		return nil
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	boxW := len([]rune(buildPlainMap(box[0]).plain))
	inner := boxW - 4
	if x < boxX+2 || x >= boxX+boxW-2 {
		return nil
	}
	row := y - boxY - 2 // body row
	switch {
	case row >= 1 && row <= 3:
		d.focusField(0)
		cur := armFieldDrag(&d.feTitle, d.title.Value(), 0, y,
			boxX+4, max(inner-4, 1), x, y)
		d.title.SetCursor(cur)
	case row >= 5 && row <= 7 && d.fieldCount() == 2:
		d.focusField(1)
		d.restoreFolderTyped()
		cur := armFieldDrag(&d.feSecond, d.second.Value(), 1, y,
			boxX+4, max(inner-4, 1), x, y)
		d.second.SetCursor(cur)
		m.bookmarkRefreshGhost()
	default:
		if d.mode != bmDlgAdd || d.focus != 1 {
			return nil
		}
		sugg := m.folderSuggestions()
		idx := row - 8
		if idx < 0 || idx >= len(sugg) {
			return nil
		}
		d.focusField(1)
		d.sugg.sel = -1
		d.feSecond.setInputValue(&d.second, sugg[idx], true)
		m.bookmarkRefreshGhost()
	}
	return nil
}

// bookmarkModal renders the dialog: fields as pills
// (focused reverse, unfocused plain, R13), folder
// suggestions under the picker, inline ⚠ error, and
// buttons with the reverse on the focused button or
// the clear default (SAVE from a field, CANCEL in the
// delete/remove confirmations).
func (m pagerModel) bookmarkModal() []string {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	if d.confirmRemove {
		inner := modalInnerWidth(m.common.width, 52, "REMOVE")
		name := ""
		if d.existing != nil {
			name = d.existing.name
		}
		return modalBoxButtonsState(inner, "REMOVE",
			[]modalRow{modalRow(fmt.Sprintf(
				"Remove bookmark %q?", name))},
			d.buttons(), m.buttonState(d.removeButton, -1))
	}
	title := "BOOKMARK"
	switch d.mode {
	case bmDlgRename:
		title = "RENAME"
	case bmDlgNewFolder:
		title = "NEW FOLDER"
	case bmDlgDelete:
		title = "DELETE"
	case bmDlgRemoveLayer:
		title = "REMOVE LAYER"
	}
	inner := modalInnerWidth(m.common.width, 56, title)
	var body []modalRow
	switch d.mode {
	case bmDlgRemoveLayer:
		body = append(body, modalRow(fmt.Sprintf(
			"Remove layer %q?", d.layerName)))
		body = append(body, modalRow(fmt.Sprintf(
			"Its %d annotation(s) are kept; only layer membership is removed.",
			d.layerCount)))
	case bmDlgDelete:
		if d.target.kind == bmFolder {
			n := d.target.countBookmarks()
			body = append(body, modalRow(fmt.Sprintf(
				"Delete folder %q and its %d bookmark(s)?",
				d.target.name, n)))
		} else {
			body = append(body, modalRow(fmt.Sprintf(
				"Delete bookmark %q?", d.target.name)))
		}
	case bmDlgNewFolder:
		body = append(body, m.fieldLabel("Folder name", d.focus == 0, "field:0"))
		body = append(body, m.pillRows(&d.title, &d.feTitle,
			inner, d.focus == 0, "field:0")...)
	case bmDlgRename:
		body = append(body, m.fieldLabel("Name", d.focus == 0, "field:0"))
		body = append(body, m.pillRows(&d.title, &d.feTitle,
			inner, d.focus == 0, "field:0")...)
		if d.target.kind == bmBookmark {
			body = append(body, m.fieldLabel("Destination", d.focus == 1, "field:1"))
			body = append(body, m.pillRows(&d.second, &d.feSecond,
				inner, d.focus == 1, "field:1")...)
		}
	default:
		body = append(body, m.fieldLabel("Title", d.focus == 0, "field:0"))
		body = append(body, m.pillRows(&d.title, &d.feTitle,
			inner, d.focus == 0, "field:0")...)
		body = append(body, m.fieldLabel("Folder", d.focus == 1, "field:1"))
		body = append(body, m.pillRows(&d.second, &d.feSecond,
			inner, d.focus == 1, "field:1")...)
		if sugg := m.folderSuggestions(); len(sugg) > 0 &&
			d.focus == 1 {
			for i, entry := range sugg {
				text := fitModalText(entry, max(inner-2, 1))
				if entry == "" {
					text = "(root)"
				}
				mark := "  "
				if i == d.sugg.sel {
					mark = "› "
				}
				body = append(body, modalRow(gramWrap(mark+text, gramState{
					walk:  i == d.sugg.sel,
					hover: m.dlgOptHover == suggHoverKey(i),
				})))
			}
		}
		body = append(body, modalRow(fitModalText(d.dest, inner)))
	}
	if d.err != "" {
		body = append(body, modalRow("⚠ "+fitModalText(d.err, max(inner-2, 1))))
	}
	walk, def := d.button, -1
	if d.focus != 2 {
		walk, def = -1, 0 // SAVE is the Enter default
	}
	return modalBoxButtonsState(inner, title, body, d.buttons(),
		m.buttonState(walk, def))
}

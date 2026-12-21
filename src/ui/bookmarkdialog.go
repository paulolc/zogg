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
)

type bookmarkDialog struct {
	mode     bookmarkDialogMode
	title    textinput.Model
	second   textinput.Model // folder path, or destination
	focus    int             // 0 title, 1 second, 2 buttons
	button   int
	dest     string  // add/edit destination
	existing *bmItem // add/edit: existing bookmark, if any
	target   *bmItem // rename/delete target
	parent   *bmItem // new folder's parent
	err      string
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
	switch d.mode {
	case bmDlgDelete:
		return []dialogButton{{"DELETE"}, {"CANCEL"}}
	case bmDlgAdd:
		if d.existing != nil {
			return []dialogButton{{"SAVE"}, {"REMOVE"}, {"CANCEL"}}
		}
	}
	return []dialogButton{{"SAVE"}, {"CANCEL"}}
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
	}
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
	d := &bookmarkDialog{
		mode: bmDlgNewFolder, parent: m.selectedBMFolder(),
		title: bmInput(""), second: bmInput(""),
	}
	d.focusField(0)
	m.bookmarkDlg = d
	return nil
}

func (m *pagerModel) renameSelectedBookmark() tea.Cmd {
	it := m.selectedBMItem()
	if it == nil {
		return nil
	}
	d := &bookmarkDialog{
		mode: bmDlgRename, target: it,
		title: bmInput(it.name), second: bmInput(it.dest),
	}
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

// bookmarkDialogKey handles the modal dialog.
func (m *pagerModel) bookmarkDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	if msg.String() == keyEsc {
		m.bookmarkDlg = nil
		return nil
	}
	fields := 2
	if d.mode == bmDlgNewFolder || d.mode == bmDlgDelete {
		fields = 1
		if d.mode == bmDlgDelete {
			fields = 0
		}
	}
	switch msg.String() {
	case "tab", "down":
		// Down in the folder field cycles the picker.
		if msg.String() == "down" && d.mode == bmDlgAdd && d.focus == 1 {
			m.cycleBookmarkFolder(1)
			return nil
		}
		next := d.focus + 1
		if next > 2 {
			next = 0
		}
		if next == 1 && fields < 2 {
			next = 2
		}
		d.focusField(next)
		return nil
	case "shift+tab", "up":
		if msg.String() == "up" && d.mode == bmDlgAdd && d.focus == 1 {
			m.cycleBookmarkFolder(-1)
			return nil
		}
		prev := d.focus - 1
		if prev < 0 {
			prev = 2
		}
		if prev == 1 && fields < 2 {
			prev = 0
		}
		if fields == 0 {
			prev = 2
		}
		d.focusField(prev)
		return nil
	case keyEnter:
		if d.focus == 2 {
			return m.bookmarkDialogActivate(d.button)
		}
		return m.bookmarkDialogActivate(0)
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
	}
	if d.focus == 2 {
		for i, b := range d.buttons() {
			if strings.ToLower(msg.String()) == b.shortcut() {
				return m.bookmarkDialogActivate(i)
			}
		}
		return nil
	}
	var cmd tea.Cmd
	if d.focus == 0 {
		d.title, cmd = d.title.Update(msg)
	} else {
		d.second, cmd = d.second.Update(msg)
	}
	return cmd
}

// cycleBookmarkFolder is the folder picker: Up/Down in
// the folder field walk the existing folder paths.
func (m *pagerModel) cycleBookmarkFolder(dir int) {
	d := m.bookmarkDlg
	paths := m.ensureBookmarks().folderPaths()
	cur := strings.TrimSpace(d.second.Value())
	idx := -1
	for i, p := range paths {
		if p == cur {
			idx = i
		}
	}
	if idx < 0 {
		idx = 0
	} else {
		idx = (idx + dir + len(paths)) % len(paths)
	}
	d.second.SetValue(paths[idx])
	d.second.CursorEnd()
}

func (m *pagerModel) bookmarkDialogActivate(i int) tea.Cmd {
	d := m.bookmarkDlg
	buttons := d.buttons()
	if i < 0 || i >= len(buttons) {
		return nil
	}
	label := buttons[i].label
	if label == "CANCEL" {
		m.bookmarkDlg = nil
		return nil
	}
	st := m.ensureBookmarks()
	fail := func(err error) tea.Cmd {
		d.err = err.Error()
		return nil
	}
	switch d.mode {
	case bmDlgAdd:
		if label == "REMOVE" {
			if d.existing != nil {
				removeBMItem(d.existing)
				if err := st.save(); err != nil {
					return fail(err)
				}
				m.explore.status = "Bookmark removed"
			}
			m.bookmarkDlg = nil
			m.rebuildExploreRows()
			return nil
		}
		title := strings.TrimSpace(d.title.Value())
		if title == "" {
			return fail(fmt.Errorf("title is empty"))
		}
		folder, err := st.ensureFolderPath(
			strings.TrimSpace(d.second.Value()))
		if err != nil {
			return fail(err)
		}
		var it *bmItem
		if d.existing != nil && d.existing.parent != folder {
			// Moving while editing: no same-folder duplicate.
			if dup := st.findBookmark(d.dest, folder); dup != nil {
				return fail(fmt.Errorf("already in that folder"))
			}
			removeBMItem(d.existing)
			d.existing.parent = folder
			folder.children = append(folder.children, d.existing)
			it = d.existing
			it.name = title
		} else {
			it = st.addOrEdit(folder, title, d.dest)
		}
		if err := st.save(); err != nil {
			return fail(err)
		}
		m.explore.lastBookmarkFolder = folder.folderPath()
		m.explore.status = "Bookmarked: " + title
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		m.selectBMItem(it)
		m.saveSession()
		return nil
	case bmDlgRename:
		name := strings.TrimSpace(d.title.Value())
		if name == "" {
			return fail(fmt.Errorf("name is empty"))
		}
		if d.target.kind == bmFolder &&
			siblingFolderExists(d.target.parent, name, d.target) {
			return fail(fmt.Errorf("a folder %q already exists there", name))
		}
		d.target.name = name
		if d.target.kind == bmBookmark {
			dest := strings.TrimSpace(d.second.Value())
			if dest == "" {
				return fail(fmt.Errorf("destination is empty"))
			}
			if dup := st.findBookmark(dest, d.target.parent); dup != nil && dup != d.target {
				return fail(fmt.Errorf("already in that folder"))
			}
			d.target.dest = dest
		}
		if err := st.save(); err != nil {
			return fail(err)
		}
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		m.selectBMItem(d.target)
		return nil
	case bmDlgNewFolder:
		name := strings.TrimSpace(d.title.Value())
		if name == "" {
			return fail(fmt.Errorf("name is empty"))
		}
		if siblingFolderExists(d.parent, name, nil) {
			return fail(fmt.Errorf("a folder %q already exists there", name))
		}
		if d.parent.depth()+1 > 6 {
			return fail(fmt.Errorf("folders nest at most 6 deep (Markdown headings)"))
		}
		folder := &bmItem{kind: bmFolder, name: name, parent: d.parent}
		d.parent.children = append(d.parent.children, folder)
		if err := st.save(); err != nil {
			return fail(err)
		}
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
			return fail(err)
		}
		m.explore.status = "Deleted: " + d.target.name
		m.bookmarkDlg = nil
		m.rebuildExploreRows()
		return nil
	}
	return nil
}

func (m *pagerModel) bookmarkDialogPaste(msg tea.PasteMsg) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil || d.focus == 2 {
		return nil
	}
	paste := tea.PasteMsg{Content: sanitizePaste(msg.Content)}
	var cmd tea.Cmd
	if d.focus == 0 {
		d.title, cmd = d.title.Update(paste)
	} else {
		d.second, cmd = d.second.Update(paste)
	}
	return cmd
}

func (m *pagerModel) bookmarkDialogClick(x, y int) tea.Cmd {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	box := m.bookmarkModal()
	if i := dialogButtonAtN(box, m.common.width, m.common.height,
		x, y, len(d.buttons())); i >= 0 {
		return m.bookmarkDialogActivate(i)
	}
	// Single click in a field focuses it (v2.15.1);
	// a click in the folder field also picks the
	// next folder, as Down does there — the folder
	// picker is a cycling field, not a tree, so one
	// click is one pick. Field pills sit at fixed
	// body rows: title at box rows 3-5, the second
	// field at 7-9 where the mode has one.
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	boxW := len([]rune(buildPlainMap(box[0]).plain))
	if x < boxX+2 || x >= boxX+boxW-2 {
		return nil
	}
	switch row := y - boxY; {
	case row >= 3 && row <= 5 && d.mode != bmDlgDelete:
		d.focusField(0)
	case row >= 7 && row <= 9 &&
		(d.mode == bmDlgAdd ||
			(d.mode == bmDlgRename && d.target != nil &&
				d.target.kind == bmBookmark)):
		d.focusField(1)
		if d.mode == bmDlgAdd {
			m.cycleBookmarkFolder(1)
		}
	}
	return nil
}

// bookmarkModal renders the dialog.
func (m pagerModel) bookmarkModal() []string {
	d := m.bookmarkDlg
	if d == nil {
		return nil
	}
	title := "BOOKMARK"
	switch d.mode {
	case bmDlgRename:
		title = "RENAME"
	case bmDlgNewFolder:
		title = "NEW FOLDER"
	case bmDlgDelete:
		title = "DELETE"
	}
	inner := modalInnerWidth(m.common.width, 56, title)
	var body []modalRow
	switch d.mode {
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
		body = append(body, modalRow("Folder name"))
		body = append(body, inputPillRows(&d.title, inner)...)
	case bmDlgRename:
		body = append(body, modalRow("Name"))
		body = append(body, inputPillRows(&d.title, inner)...)
		if d.target.kind == bmBookmark {
			body = append(body, modalRow("Destination"))
			body = append(body, inputPillRows(&d.second, inner)...)
		}
	default:
		body = append(body, modalRow("Title"))
		body = append(body, inputPillRows(&d.title, inner)...)
		body = append(body, modalRow("Folder"))
		body = append(body, inputPillRows(&d.second, inner)...)
		body = append(body, modalRow(fitModalText(d.dest, inner)))
	}
	if d.err != "" {
		body = append(body, modalRow("⚠ "+fitModalText(d.err, inner-2)))
	}
	focused := d.button
	if d.focus != 2 {
		focused = 0
		if d.mode == bmDlgDelete {
			focused = 1
		}
	}
	return modalBoxButtons(inner, title, body, d.buttons(), focused)
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
	"github.com/paulolc/zogg/src/utils"
)

// Notes sidepanel (design B38, v2.10.0): a right sidebar
// holding a notepad for the current document. The sidebar
// is a generic container — B29's annotation/AI panel later
// becomes another tab in it; only NOTES exists now, with
// no visible tab chrome. Collapsed, it mirrors the navbar:
// a vertical line at the right edge with a `<` tab, always
// visible. Open, it takes the right margin first, then
// the text column shrinks and reflows; only below a
// minimum body width does it overlay the text. `m` toggles
// and focuses a real multi-line editor in the panel —
// type where the box is, shortcuts mute while typing —
// Esc returns focus to the body with the panel open, `M`
// opens the generated notes index as a document. Storage
// and provenance live in notes.go.

const (
	notesDefaultWidth = 42
	notesMinWidth     = 24
	notesMaxWidth     = 90
	// notesMinBodyWidth is the narrowest text area the
	// panel will squeeze the document into; below it the
	// panel overlays instead of reflowing.
	notesMinBodyWidth = 40
	notesStripWidth   = 3
	notesAutosaveWait = 600 * time.Millisecond
)

// rightTabKind is a right-sidebar tab. Only notes exists
// in v2.10.0; B29 adds its tab here.
type rightTabKind int

const rightTabNotes rightTabKind = iota

// rightSidebar is the generic right-sidebar container:
// geometry and focus, tab-agnostic.
type rightSidebar struct {
	open    bool
	focused bool
	width   int
	tab     rightTabKind
}

// notesSaveMsg is the autosave debounce tick; only the
// latest generation saves.
type notesSaveMsg struct{ gen int }

// notesPanel is the pager's notes state: the sidebar, the
// editor, and the current document's note.
type notesPanel struct {
	sidebar rightSidebar
	editor  textarea.Model
	ready   bool // editor initialised

	// doc is the current document's note (exists false
	// until first typed character creates the file);
	// identity/hasIdentity say what it belongs to;
	// sourceBody/docHash/title describe the document as
	// displayed, for provenance and snapshots.
	doc         *noteDoc
	identity    noteIdentity
	hasIdentity bool
	sourceBody  string
	docHash     string
	title       string
	changed     bool // source changed against the note, this open

	dirty     bool
	saveGen   int
	saveState string // "", "saving", "saved", "error"

	dragBorder bool
	pressStrip bool

	// declined remembers reattach offers refused this
	// session, keyed by orphan source + new identity.
	declined map[string]bool
	// reattach is the orphaned note awaiting the reader's
	// choice; reattachFocus is the dialog button index.
	reattach      *noteDoc
	reattachFocus int
}

// newNotesPanel builds the initial panel state from the
// remembered geometry. A zero width means the caller
// built commonModel by hand (tests): default, collapsed.
func newNotesPanel(common *commonModel) notesPanel {
	np := notesPanel{declined: map[string]bool{}}
	np.sidebar.width = notesDefaultWidth
	if common != nil && common.notesWidth > 0 {
		np.sidebar.width = clampNotesWidth(common.notesWidth)
		np.sidebar.open = !common.notesCollapsed
	}
	return np
}

func clampNotesWidth(w int) int {
	return min(max(w, notesMinWidth), notesMaxWidth)
}

// ensureEditor initialises the textarea once: no prompt,
// no line numbers, plain styles (terminal defaults, as
// the dialogs), no content limits.
func (np *notesPanel) ensureEditor() {
	if np.ready {
		return
	}
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.Placeholder = "Notes…"
	ta.MaxHeight = 100000
	ta.MaxWidth = 0
	ta.CharLimit = 0
	ta.SetStyles(textarea.Styles{})
	np.editor = ta
	np.ready = true
}

// notesPanelWidth is the open panel's width in cells,
// clamped to the terminal.
func (m pagerModel) notesPanelWidth() int {
	w := clampNotesWidth(m.notes.sidebar.width)
	if m.common != nil && m.common.width > 0 {
		w = min(w, max(m.common.width-notesStripWidth, 10))
	}
	return w
}

// notesOverlay reports whether the open panel overlays
// the text instead of reflowing it: the terminal is too
// narrow to leave a usable body beside it.
func (m pagerModel) notesOverlay() bool {
	if !m.notes.sidebar.open || m.common == nil {
		return false
	}
	return m.common.width-m.notesPanelWidth() < notesMinBodyWidth
}

// notesReservedWidth is the width the open panel takes
// from the document's render area: its full width, or
// nothing when collapsed or overlaying.
func (m pagerModel) notesReservedWidth() int {
	if !m.notes.sidebar.open || m.notesOverlay() {
		return 0
	}
	return m.notesPanelWidth()
}

// bodyAreaWidth is the width available to the document
// column and its margins.
func (m pagerModel) bodyAreaWidth() int {
	return max(m.viewport.Width()-m.notesReservedWidth(), 0)
}

// notesFocused reports whether keystrokes belong to the
// notes editor.
func (m pagerModel) notesFocused() bool {
	return m.notes.sidebar.open && m.notes.sidebar.focused &&
		m.notes.reattach == nil
}

// documentIdentity resolves the current document's notes
// identity: the final URL for a web document (fragment
// stripped, query kept exactly), the absolute path for a
// file. Piped input and documents inside the notes store
// itself (the index, a note opened as a document) have
// none.
func (m *pagerModel) documentIdentity() (noteIdentity, bool) {
	if m.remoteBase != "" {
		src, _ := splitFragment(m.remoteBase)
		return noteIdentity{kind: noteSourceWeb, source: src}, true
	}
	p := m.currentDocument.localPath
	if p == "" {
		return noteIdentity{}, false
	}
	if isRemoteURL(p) {
		src, _ := splitFragment(p)
		return noteIdentity{kind: noteSourceWeb, source: src}, true
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return noteIdentity{}, false
	}
	abs = filepath.Clean(abs)
	if root := notesRoot(m.common.cfg); root != "" {
		if rel, err := filepath.Rel(root, abs); err == nil &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return noteIdentity{}, false
		}
	}
	return noteIdentity{kind: noteSourceFile, source: abs}, true
}

// syncNotesForDocument folds a freshly rendered document
// into the notes state: flush and leave the previous
// note, load this document's, detect a changed source
// (snapshot + flag, no fork), and offer reattach when an
// orphaned note's hash matches an unnoted document. A
// same-document re-render with the same content is a
// no-op, so toggling the panel never disturbs the editor.
func (m *pagerModel) syncNotesForDocument() {
	if m.common == nil || !m.common.cfg.notesEnabled() {
		return
	}
	id, ok := m.documentIdentity()
	body := string(utils.RemoveFrontmatter([]byte(m.currentDocument.Body)))
	hash := sourceContentHash(body)
	np := &m.notes
	if ok && np.hasIdentity && np.identity == id && np.docHash == hash {
		return
	}
	m.flushNotes()
	np.doc = nil
	np.hasIdentity = ok
	np.identity = id
	np.sourceBody = body
	np.docHash = hash
	np.title = documentTitle(m.currentDocument)
	np.changed = false
	np.dirty = false
	np.saveState = ""
	np.reattach = nil
	if !ok {
		np.ensureEditor()
		np.editor.SetValue("")
		np.editor.Blur()
		np.sidebar.focused = false
		return
	}
	nd, err := loadNote(m.common.cfg, id)
	if err != nil {
		np.saveState = "error"
		return
	}
	np.doc = nd
	np.ensureEditor()
	np.editor.SetValue(nd.body)
	np.editor.MoveToEnd()
	if nd.exists {
		changed, err := recordSourceVersion(m.common.cfg, nd, body, false)
		if changed {
			// A changed source opened against an existing
			// note: snapshot the new version, flag it,
			// keep the one note.
			_, _ = ensureSnapshot(m.common.cfg, nd, body)
			np.changed = true
			nd.meta.title = np.title
			_ = writeNoteFile(nd)
			_, _ = generateNotesIndex(m.common.cfg)
		} else if err == nil && time.Since(nd.meta.lastSeen) > time.Hour {
			// last_seen provenance, throttled so opening a
			// document does not rewrite its note every time.
			_ = writeNoteFile(nd)
		}
		return
	}
	// Unnoted document: an orphaned note with this content
	// hash is a moved file or a redirected URL — offer
	// reattach, once per session per pair.
	if orphan := findReattachCandidate(m.common.cfg, id, hash); orphan != nil {
		key := orphan.meta.source + "\x00" + id.source
		if !np.declined[key] {
			np.reattach = orphan
			np.reattachFocus = 1 // DECLINE, the safe default
		}
	}
}

// flushNotes writes a dirty note now, if it has content
// or already exists (a note emptied by editing stays, as
// an empty note; a never-typed note creates no file).
func (m *pagerModel) flushNotes() {
	np := &m.notes
	if !np.dirty || np.doc == nil {
		return
	}
	np.doc.body = np.editor.Value()
	if !np.doc.exists && strings.TrimSpace(np.doc.body) == "" {
		np.dirty = false
		np.saveState = ""
		return
	}
	m.writeCurrentNote()
}

// writeCurrentNote persists the editor content with
// provenance: frontmatter title/source/times/hash, a
// snapshot ensured for the version being written against
// (first creation and citation capture reach here too),
// and the index regenerated.
func (m *pagerModel) writeCurrentNote() {
	np := &m.notes
	nd := np.doc
	if nd == nil {
		return
	}
	now := time.Now()
	nd.body = np.editor.Value()
	if nd.meta.created.IsZero() {
		nd.meta.created = now
	}
	nd.meta.updated = now
	nd.meta.title = np.title
	nd.meta.source = np.identity.source
	nd.meta.kind = np.identity.kind
	if _, err := recordSourceVersion(m.common.cfg, nd, np.sourceBody, true); err != nil {
		np.saveState = "error"
		return
	}
	if err := writeNoteFile(nd); err != nil {
		np.saveState = "error"
		return
	}
	np.dirty = false
	np.saveState = "saved"
	_, _ = generateNotesIndex(m.common.cfg)
}

// scheduleNotesSave arms the autosave debounce.
func (m *pagerModel) scheduleNotesSave() tea.Cmd {
	np := &m.notes
	np.dirty = true
	np.saveState = "saving"
	np.saveGen++
	gen := np.saveGen
	return tea.Tick(notesAutosaveWait, func(time.Time) tea.Msg {
		return notesSaveMsg{gen: gen}
	})
}

// toggleNotesPanel is `m` in the body: open and focus,
// collapse when open and unfocused, and — with a text
// selection — citation capture into the opened panel.
func (m *pagerModel) toggleNotesPanel() tea.Cmd {
	if !m.common.cfg.notesEnabled() {
		return m.showStatusMessage(pagerStatusMessage{
			"Notes are disabled in the anonymous shell account", true})
	}
	if m.sourceView {
		return m.showStatusMessage(pagerStatusMessage{
			"Notes panel is in the rendered view (v)", true})
	}
	np := &m.notes
	if np.reattach != nil {
		return nil
	}
	if !np.hasIdentity {
		return m.showStatusMessage(pagerStatusMessage{
			"No note for this document (piped input, or a note itself)", true})
	}
	if np.sidebar.open && !np.sidebar.focused && !m.tsel.active {
		return m.collapseNotesPanel()
	}
	var citation string
	if m.tsel.active {
		citation = m.selectedTextExpanded()
	}
	cmd := m.openNotesPanel()
	if citation != "" {
		m.captureCitation(citation)
		m.clearTextSelection()
		return tea.Batch(cmd, m.scheduleNotesSave())
	}
	return cmd
}

// openNotesPanel expands the sidebar and focuses the
// editor, re-rendering the document into the narrower
// area when the panel takes width from it.
func (m *pagerModel) openNotesPanel() tea.Cmd {
	np := &m.notes
	wasOpen := np.sidebar.open
	np.sidebar.open = true
	np.sidebar.focused = true
	np.ensureEditor()
	np.syncEditorSize(m)
	focus := np.editor.Focus()
	m.saveSession()
	if !wasOpen && m.notesReservedWidth() > 0 {
		return tea.Batch(focus, m.rerenderForNotes())
	}
	return focus
}

// collapseNotesPanel folds the sidebar to its edge strip,
// flushing the note and returning the width to the text.
func (m *pagerModel) collapseNotesPanel() tea.Cmd {
	np := &m.notes
	m.flushNotes()
	reserved := m.notesReservedWidth()
	np.sidebar.open = false
	np.sidebar.focused = false
	np.ensureEditor()
	np.editor.Blur()
	m.saveSession()
	if reserved > 0 {
		return m.rerenderForNotes()
	}
	return nil
}

// rerenderForNotes re-renders the current document at the
// body area the panel geometry now leaves it. Scroll and
// selection follow the same-document re-render rules.
func (m *pagerModel) rerenderForNotes() tea.Cmd {
	if m.currentDocument.Body == "" && m.renderedPath == "" {
		return nil
	}
	body := string(utils.RemoveFrontmatter([]byte(m.currentDocument.Body)))
	return m.renderCmd(body, nil, "", false)
}

// captureCitation appends a selection to the note as a
// blockquote under the heading breadcrumb governing it,
// cursor after it, snapshot ensured on the save it
// schedules.
func (m *pagerModel) captureCitation(text string) {
	np := &m.notes
	np.ensureEditor()
	var b strings.Builder
	cur := np.editor.Value()
	if strings.TrimSpace(cur) != "" {
		if !strings.HasSuffix(cur, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if crumb := m.selectionBreadcrumb(); crumb != "" {
		b.WriteString("**" + crumb + "**\n\n")
	}
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			b.WriteString(">\n")
		} else {
			b.WriteString("> " + line + "\n")
		}
	}
	b.WriteString("\n")
	np.editor.MoveToEnd()
	np.editor.InsertString(b.String())
	np.editor.MoveToEnd()
}

// selectionBreadcrumb is the heading chain governing the
// selection's first line, ancestors first, joined as a
// breadcrumb. Empty before the first heading.
func (m *pagerModel) selectionBreadcrumb() string {
	if !m.tsel.active {
		return ""
	}
	start, _ := m.tsel.ordered()
	cur := -1
	for i, e := range m.toc {
		if e.hidden {
			continue
		}
		if e.line > start.line {
			break
		}
		cur = i
	}
	if cur < 0 {
		return ""
	}
	chain := []string{m.toc[cur].text}
	level := m.toc[cur].level
	for i := cur - 1; i >= 0 && level > 1; i-- {
		if m.toc[i].level < level {
			chain = append([]string{m.toc[i].text}, chain...)
			level = m.toc[i].level
		}
	}
	return strings.Join(chain, " › ")
}

// openNotesIndex is `M`: regenerate the index and open it
// as a document (a history stop, like any follow).
func (m *pagerModel) openNotesIndex() tea.Cmd {
	if !m.common.cfg.notesEnabled() {
		return m.showStatusMessage(pagerStatusMessage{
			"Notes are disabled in the anonymous shell account", true})
	}
	m.flushNotes()
	p, err := generateNotesIndex(m.common.cfg)
	if err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			"Cannot write notes index: " + err.Error(), true})
	}
	if m.common.cfg.ShellMode && !m.common.cfg.servedPath(p) {
		// A personalized shell account's notes live in its
		// home; the index opens only when the confinement
		// root covers it.
		return m.showStatusMessage(pagerStatusMessage{
			"Notes index is outside the served root: " + p, true})
	}
	return m.openFileCmd(p, "index.md")
}

// notesKey handles keys while the editor is focused:
// shortcuts mute, letters type. Esc returns focus to the
// body (panel stays open); PgUp/PgDn page the note.
func (m *pagerModel) notesKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	switch msg.String() {
	case keyEsc:
		m.flushNotes()
		np.sidebar.focused = false
		np.editor.Blur()
		return nil
	case "pgup", "pgdown", "pgdn":
		if msg.String() == "pgup" {
			np.editor.PageUp()
		} else {
			np.editor.PageDown()
		}
		return nil
	}
	before := np.editor.Value()
	var cmd tea.Cmd
	np.editor, cmd = np.editor.Update(msg)
	if np.editor.Value() != before {
		return tea.Batch(cmd, m.scheduleNotesSave())
	}
	return cmd
}

// notesPaste inserts bracketed paste into the editor,
// newlines kept (a notepad, not a single-line input).
func (m *pagerModel) notesPaste(msg tea.PasteMsg) tea.Cmd {
	np := &m.notes
	np.ensureEditor()
	np.editor.InsertString(strings.ReplaceAll(msg.Content, "\r\n", "\n"))
	return m.scheduleNotesSave()
}

// syncEditorSize fits the editor to the panel's inner
// area.
func (np *notesPanel) syncEditorSize(m *pagerModel) {
	np.ensureEditor()
	inner := max(m.notesPanelWidth()-4, 1)
	rows := max(m.notesPanelHeight()-4, 1)
	np.editor.SetWidth(inner)
	np.editor.SetHeight(rows)
}

// notesPanelHeight is the panel's height in screen rows:
// the navbar's span, from below the breadcrumb bar to
// above the status bar. The breadcrumb chain keeps the
// full width of its row; the strip never paints over it.
func (m pagerModel) notesPanelHeight() int {
	h := m.panelHeight()
	if m.showHelp {
		h -= pagerHelpHeight + statusBarHeight
	}
	return max(h, 0)
}

// notesPanelRect is the open panel's screen rectangle.
func (m pagerModel) notesPanelRect() (x0, y0, w, h int) {
	w = m.notesPanelWidth()
	x0 = max(m.common.width-w, 0)
	y0 = m.navButtonsRowHeight() + m.breadcrumbHeight()
	h = m.notesPanelHeight()
	return x0, y0, w, h
}

// paintNotesPanel composites the sidebar — open panel or
// collapsed strip — over the frame. It runs after the
// text selection and sidenote overlays, so the panel is
// opaque over whatever it covers; pinned sidenotes yield
// to it (noteimage.go).
func (m pagerModel) paintNotesPanel(content string) string {
	if m.sourceView || m.common == nil || m.common.width <= 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	y0 := m.navButtonsRowHeight() + m.breadcrumbHeight()
	h := m.notesPanelHeight()
	if h <= 0 {
		return content
	}
	if !m.notes.sidebar.open {
		// Collapsed: vertical line at the right edge with
		// a `<` tab at middle height, mirroring the
		// navbar strip.
		x := m.common.width - notesStripWidth
		if x < 0 {
			return content
		}
		for r := 0; r < h && y0+r < len(lines); r++ {
			row := "\x1b[0m  │\x1b[0m"
			if r == h/2 {
				row = "\x1b[0m " + tocHandleStyleOn + "<" + tocStyleOff + "│\x1b[0m"
			}
			lines[y0+r] = replaceCells(lines[y0+r], x, x+notesStripWidth, row)
		}
		return strings.Join(lines, "\n")
	}
	x0, _, w, _ := m.notesPanelRect()
	np := m.notes
	np.syncEditorSize(&m)
	editorLines := strings.Split(np.editor.View(), "\n")
	for r := 0; r < h && y0+r < len(lines); r++ {
		lines[y0+r] = replaceCells(lines[y0+r], x0, x0+w,
			m.notesPanelRow(r, h, w, editorLines))
	}
	return strings.Join(lines, "\n")
}

// notesPanelRow renders one panel row: top border with
// the NOTES title, a header row (note filename, save
// state, changed flag; reverse video while focused), the
// editor rows, and the bottom border. The left border is
// the drag handle for resizing.
func (m pagerModel) notesPanelRow(r, h, w int, editorLines []string) string {
	inner := max(w-2, 0)
	switch {
	case r == 0:
		title := " NOTES "
		dashes := max(inner-runewidth.StringWidth(title), 0)
		return "\x1b[0m╭" + title + strings.Repeat("─", dashes) + "╮\x1b[0m"
	case r == h-1:
		return "\x1b[0m╰" + strings.Repeat("─", inner) + "╯\x1b[0m"
	case r == 1:
		head := m.notesHeaderText()
		head = cellSlice(head, 0, max(inner-2, 0))
		pad := max(inner-2-runewidth.StringWidth(head), 0)
		if m.notes.sidebar.focused {
			return "\x1b[0m│" + revVideoOn + " " + head +
				strings.Repeat(" ", pad) + " " + revVideoOff + "│\x1b[0m"
		}
		return "\x1b[0m│ " + head + strings.Repeat(" ", pad) + " │\x1b[0m"
	default:
		text := ""
		if idx := r - 2; idx >= 0 && idx < len(editorLines) {
			text = editorLines[idx]
		}
		pad := max(inner-2-plainWidth(text), 0)
		return "\x1b[0m│ " + text + "\x1b[0m" +
			strings.Repeat(" ", pad) + " │\x1b[0m"
	}
}

// notesHeaderText is the panel header: the note's
// filename, the save state, and the changed flag.
func (m pagerModel) notesHeaderText() string {
	np := m.notes
	if !np.hasIdentity || np.doc == nil {
		return "no note for this document"
	}
	head := filepath.Base(np.doc.path)
	switch np.saveState {
	case "saving":
		head += " · saving…"
	case "saved":
		head += " · saved"
	case "error":
		head += " · save failed"
	default:
		if !np.doc.exists {
			head += " · new"
		}
	}
	if np.changed || noteChangedFlag(np.doc.meta) {
		head += " · source changed"
	}
	return head
}

// notesMouseClick claims a left press in the sidebar:
// the collapsed strip expands, the open panel's left
// border starts a resize drag, inside focuses the editor
// and places the cursor. Reports whether claimed.
func (m *pagerModel) notesMouseClick(x, y int) (tea.Cmd, bool) {
	if m.sourceView || m.common == nil {
		return nil, false
	}
	np := &m.notes
	y0 := m.navButtonsRowHeight() + m.breadcrumbHeight()
	h := m.notesPanelHeight()
	if y < y0 || y >= y0+h {
		return nil, false
	}
	if !np.sidebar.open {
		if x >= m.common.width-notesStripWidth {
			np.pressStrip = true
			return nil, true
		}
		return nil, false
	}
	x0, _, w, _ := m.notesPanelRect()
	if x < x0 || x >= x0+w {
		// A click in the body while the editor is focused
		// returns focus there; the click itself proceeds.
		if np.sidebar.focused {
			m.flushNotes()
			np.sidebar.focused = false
			np.editor.Blur()
		}
		return nil, false
	}
	if x == x0 {
		np.dragBorder = true
		return nil, true
	}
	// Inside: focus and place the cursor.
	np.sidebar.focused = true
	np.ensureEditor()
	np.syncEditorSize(m)
	_ = np.editor.Focus()
	m.notesClickPlaceCursor(x-x0-2, y-y0-2)
	return nil, true
}

// notesMouseMotion handles the resize drag.
func (m *pagerModel) notesMouseMotion(x, y int) bool {
	np := &m.notes
	if !np.dragBorder {
		return false
	}
	np.sidebar.width = clampNotesWidth(m.common.width - x)
	np.syncEditorSize(m)
	return true
}

// notesMouseRelease completes a strip press (expand) or a
// resize drag (persist + reflow).
func (m *pagerModel) notesMouseRelease(x, y int) (tea.Cmd, bool) {
	np := &m.notes
	if np.pressStrip {
		np.pressStrip = false
		if x >= m.common.width-notesStripWidth {
			if !m.common.cfg.notesEnabled() {
				return m.showStatusMessage(pagerStatusMessage{
					"Notes are disabled in the anonymous shell account", true}), true
			}
			if !np.hasIdentity {
				return m.showStatusMessage(pagerStatusMessage{
					"No note for this document (piped input, or a note itself)", true}), true
			}
			return m.openNotesPanel(), true
		}
		return nil, true
	}
	if np.dragBorder {
		np.dragBorder = false
		m.saveSession()
		if m.notesReservedWidth() > 0 {
			return m.rerenderForNotes(), true
		}
		return nil, true
	}
	return nil, false
}

// notesClickPlaceCursor maps a click in the editor area
// (column, visual row) to a cursor position, using the
// same greedy word wrap the textarea renders with.
func (m *pagerModel) notesClickPlaceCursor(col, row int) {
	np := &m.notes
	inner := max(m.notesPanelWidth()-4, 1)
	visual := notesVisualLines(np.editor.Value(), inner)
	target := np.editor.ScrollYOffset() + max(row, 0)
	if target >= len(visual) {
		np.editor.MoveToEnd()
		return
	}
	np.editor.MoveToBegin()
	for i := 0; i < target; i++ {
		np.editor.CursorDown()
	}
	seg := visual[target]
	// Column in cells to rune offset within the segment.
	off := seg.start
	cells := 0
	for _, r := range seg.text {
		if cells >= col {
			break
		}
		cells += max(runewidth.RuneWidth(r), 1)
		off++
	}
	np.editor.SetCursorColumn(off)
}

// notesVisualLine is one wrapped display line of the note:
// its logical line, rune offset of its start, and text.
type notesVisualLine struct {
	line  int
	start int
	text  string
}

// notesVisualLines wraps the note body the way the
// textarea does (greedy word wrap, trailing space kept on
// the line it ends) for click mapping.
func notesVisualLines(body string, width int) []notesVisualLine {
	var out []notesVisualLine
	for li, logical := range strings.Split(body, "\n") {
		runes := []rune(logical)
		start := 0
		for {
			seg := notesWrapSegment(runes[start:], width)
			out = append(out, notesVisualLine{
				line: li, start: start, text: string(seg),
			})
			start += len(seg)
			if start >= len(runes) {
				break
			}
		}
	}
	return out
}

// notesWrapSegment returns the first wrapped segment of
// runes at width cells: words accumulate with their
// trailing spaces until the next word would overflow; a
// word longer than the width breaks mid-word.
func notesWrapSegment(runes []rune, width int) []rune {
	if width < 1 {
		width = 1
	}
	if runewidth.StringWidth(string(runes)) < width {
		return runes
	}
	// Find word boundaries (word + trailing spaces).
	end := 0 // rune index just past the segment
	cells := 0
	i := 0
	for i < len(runes) {
		j := i
		for j < len(runes) && !unicode.IsSpace(runes[j]) {
			j++
		}
		k := j
		for k < len(runes) && unicode.IsSpace(runes[k]) {
			k++
		}
		wordCells := runewidth.StringWidth(string(runes[i:j]))
		spaceCells := k - j
		if end > 0 && cells+wordCells+spaceCells > width {
			break
		}
		if end == 0 && wordCells > width {
			// Break the long word at the width.
			c := 0
			n := 0
			for n < len(runes) && c < width {
				c += max(runewidth.RuneWidth(runes[n]), 1)
				n++
			}
			return runes[:n]
		}
		cells += wordCells + spaceCells
		end = k
		i = k
		if cells >= width {
			break
		}
	}
	if end == 0 {
		end = min(len(runes), 1)
	}
	return runes[:end]
}

// reattachDialog renders the reattach offer modal.
func (m pagerModel) reattachModal() []string {
	orphan := m.notes.reattach
	inner := min(max(m.common.width-16, 20), 64)
	body := []modalRow{
		modalRow("A note exists for a document with identical"),
		modalRow("content, under a different source:"),
		modalRow(""),
		modalRow(fitModalText(orphan.meta.source, inner)),
		modalRow(""),
		modalRow("Reattach it to this document? The note and"),
		modalRow("its snapshots move; nothing is merged."),
	}
	return modalBox(inner, "Reattach note?", body,
		[2]dialogButton{{"REATTACH"}, {"DECLINE"}}, m.notes.reattachFocus)
}

// reattachKey handles keys while the reattach offer
// shows: explicit choice only, Esc declines.
func (m *pagerModel) reattachKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	switch msg.String() {
	case "left", "right", "tab", "shift+tab":
		np.reattachFocus = 1 - np.reattachFocus
		return nil
	case "r", "R":
		return m.resolveReattach(true)
	case "d", "D", keyEsc:
		return m.resolveReattach(false)
	case "enter":
		return m.resolveReattach(np.reattachFocus == 0)
	}
	return nil
}

// resolveReattach applies or declines the offer.
func (m *pagerModel) resolveReattach(accept bool) tea.Cmd {
	np := &m.notes
	orphan := np.reattach
	np.reattach = nil
	if orphan == nil {
		return nil
	}
	if !accept {
		if np.declined == nil {
			np.declined = map[string]bool{}
		}
		np.declined[orphan.meta.source+"\x00"+np.identity.source] = true
		return nil
	}
	nd, err := reattachNote(m.common.cfg, orphan, np.identity, np.title)
	if err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			"Reattach failed: " + err.Error(), true})
	}
	np.doc = nd
	np.ensureEditor()
	np.editor.SetValue(nd.body)
	np.editor.MoveToEnd()
	np.dirty = false
	np.saveState = "saved"
	return m.showStatusMessage(pagerStatusMessage{
		"Note reattached from " + orphan.meta.source, false})
}

// reattachClick activates a dialog button by mouse.
func (m *pagerModel) reattachClick(x, y int) tea.Cmd {
	box := m.reattachModal()
	if i := dialogButtonAtN(box, m.common.width, m.common.height, x, y, 2); i >= 0 {
		return m.resolveReattach(i == 0)
	}
	return nil
}

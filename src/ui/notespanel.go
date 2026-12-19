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

	// rememberedOpen is the reader's remembered panel
	// state, applied when a note exists; explicitOpen is
	// an explicit uncollapse for the current (unnoted)
	// document. A document with no note keeps the panel
	// collapsed regardless of rememberedOpen (v2.11.0).
	rememberedOpen bool
	explicitOpen   bool
	// geometryDirty: sync changed the open state, so the
	// document must re-render at the new body width.
	geometryDirty bool

	// Editor core state (design B40, noteseditor.go):
	// cursor/scroll/selection as rune offsets and visual
	// rows, undo/redo stacks, yank, vim mode/operator,
	// and the find/replace/goto prompt.
	cursor      int
	scroll      int
	selActive   bool
	selAnchor   int
	undoStack   []notesEditState
	redoStack   []notesEditState
	typingGroup bool
	yank        string
	yankLine    bool
	vimMode     vimModeKind
	vimOp       byte
	vimG        bool
	promptKind  notesPromptKind
	promptInput string
	promptFind  string
	lastFind    string
	editorMsg   string

	// declined remembers reattach offers refused this
	// session, keyed by orphan source + new identity.
	// Joplin backend state (B34).
	backend       string // "" filesystem, "joplin"
	joplinNoteID  string
	joplinUpdated int64
	joplinMeta    *zoggNoteMeta
	loading       bool
	conflict      *joplinConflictState
	conflictFocus int

	// pendingRef is a body selection left pending for
	// reference insertion on first write (design B41).
	pendingRef *pendingDocRef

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
		np.rememberedOpen = np.sidebar.open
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
		m.notes.reattach == nil && m.notes.conflict == nil
}

// documentIdentity resolves the current document's notes
// identity: the final URL for a web document (fragment
// stripped, query kept exactly), the absolute path for a
// file. Piped input and documents inside the notes store
// itself (the index, a note opened as a document) have
// none.
func (m *pagerModel) documentIdentity() (noteIdentity, bool) {
	if m.currentDocument.joplinID != "" &&
		!strings.HasPrefix(m.currentDocument.localPath, "joplin://resource/") {
		// Ordinary Joplin note: separate Zogg/Notes note.
		// A zogg note itself: the sidepanel edits it
		// directly (same identity, self load in sync).
		return noteIdentity{kind: noteSourceJoplin,
			source: joplinNoteURI(m.currentDocument.joplinID)}, true
	}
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
//
// Backend (B34): with Joplin configured, lookup checks
// Joplin first, then an existing filesystem note (which
// still opens locally); only newly created notes go to
// Joplin's Zogg/Notes. The Joplin lookup is async; the
// returned command carries it.
func (m *pagerModel) syncNotesForDocument() tea.Cmd {
	if m.common == nil || !m.common.cfg.notesEnabled() {
		return nil
	}
	id, ok := m.documentIdentity()
	body := string(utils.RemoveFrontmatter([]byte(m.currentDocument.Body)))
	hash := sourceContentHash(body)
	np := &m.notes
	if ok && np.hasIdentity && np.identity == id && np.docHash == hash {
		return nil
	}
	flushCmd := m.flushNotes()
	wasOpen := np.sidebar.open
	defer func() {
		if np.sidebar.open != wasOpen {
			np.geometryDirty = true
		}
	}()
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
	np.conflict = nil
	np.explicitOpen = false
	np.pendingRef = nil
	np.backend = ""
	np.joplinNoteID = ""
	np.joplinUpdated = 0
	np.joplinMeta = nil
	np.loading = false
	np.resetEditorState()
	if !ok {
		np.ensureEditor()
		np.setEditorValue("", 0)
		np.editor.Blur()
		np.sidebar.focused = false
		np.sidebar.open = false
		return flushCmd
	}

	useJoplin := notesBackendJoplin(m.common.cfg)
	if useJoplin {
		np.backend = "joplin"
		np.doc = &noteDoc{identity: id, exists: false}
		np.loading = true
		np.saveState = "loading"
		np.ensureEditor()
		np.setEditorValue("", 0)
		np.sidebar.open = false
		np.sidebar.focused = false
		np.editor.Blur()
		return tea.Batch(flushCmd, m.joplinNoteLoadCmd(id))
	}

	nd, err := loadNote(m.common.cfg, id, np.title)
	if err != nil {
		np.saveState = "error"
		return flushCmd
	}
	np.doc = nd
	np.ensureEditor()
	np.setEditorValue(nd.body, len([]rune(nd.body)))
	np.ensureCursorVisible(m)
	if nd.exists {
		np.sidebar.open = np.rememberedOpen
	} else {
		np.sidebar.open = false
		np.sidebar.focused = false
		np.editor.Blur()
	}
	if nd.exists {
		changed, err := recordSourceVersion(m.common.cfg, nd, body, false)
		if changed {
			_, _ = ensureSnapshot(m.common.cfg, nd, body)
			np.changed = true
			nd.meta.title = np.title
			_ = writeNoteFile(nd)
			_, _ = generateNotesIndex(m.common.cfg)
		} else if err == nil && time.Since(nd.meta.lastSeen) > time.Hour {
			_ = writeNoteFile(nd)
		}
		return flushCmd
	}
	if orphan := findReattachCandidate(m.common.cfg, id, hash); orphan != nil {
		key := orphan.meta.source + "\x00" + id.source
		if !np.declined[key] {
			np.reattach = orphan
			np.reattachFocus = 1
		}
	}
	return flushCmd
}

// flushNotes writes a dirty note now, if it has content
// or already exists (a note emptied by editing stays, as
// an empty note; a never-typed note creates no file).
func (m *pagerModel) flushNotes() tea.Cmd {
	np := &m.notes
	if !np.dirty || np.doc == nil {
		return nil
	}
	if np.backend == "joplin" {
		return m.flushJoplinNote()
	}
	np.doc.body = np.editor.Value()
	if !np.doc.exists && strings.TrimSpace(np.doc.body) == "" {
		np.dirty = false
		np.saveState = ""
		return nil
	}
	m.writeCurrentNote()
	return nil
}

// writeCurrentNote persists the editor content with
// provenance: frontmatter title/source/times/hash, a
// snapshot ensured for the version being written against
// (first creation reaches here too),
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
// selection — a pending passage reference (B41).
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
	if np.loading {
		np.explicitOpen = true
		return m.showStatusMessage(pagerStatusMessage{
			"Loading note from Joplin…", false})
	}
	if np.sidebar.open && !np.sidebar.focused && !m.tsel.active {
		return m.collapseNotesPanel()
	}
	cmd := m.openNotesPanel()
	if m.tsel.active {
		// B41: the selection stays pending; the reference
		// line inserts when writing first starts.
		if !m.setPendingDocRef() {
			return tea.Batch(cmd, m.showStatusMessage(pagerStatusMessage{
				"Selection could not be located in the document text", true}))
		}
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
	np.explicitOpen = true
	np.rememberedOpen = true
	if !wasOpen && m.notesVimKeys() {
		// Vim opening state: normal over existing
		// content, insert on an empty/new note.
		if strings.TrimSpace(np.editor.Value()) == "" {
			np.vimMode = vimInsert
		} else {
			np.vimMode = vimNormal
		}
	}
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
	np.pendingRef = nil
	m.flushNotes()
	reserved := m.notesReservedWidth()
	np.sidebar.open = false
	np.explicitOpen = false
	np.rememberedOpen = false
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

// pendingDocRef is a body selection awaiting reference
// insertion (design B41): the generated reference, the
// document it pins, and its opening words for the panel
// status.
type pendingDocRef struct {
	ref        docRef
	identity   noteIdentity
	sourceBody string
	opening    string
}

// setPendingDocRef maps the current body selection to a
// passage reference against the current document version.
// The selection stays painted; clearing it cancels.
func (m *pagerModel) setPendingDocRef() bool {
	np := &m.notes
	if !m.tsel.active || !np.hasIdentity {
		return false
	}
	plain := extractPlainText(np.sourceBody)
	start, end, ok := m.selectionPlainRange(plain)
	if !ok {
		return false
	}
	hash := strings.TrimPrefix(np.docHash, "sha256:")
	ref := makeDocRef(hash, plain, start, end)
	np.pendingRef = &pendingDocRef{
		ref: ref, identity: np.identity,
		sourceBody: np.sourceBody, opening: ref.openingWords(),
	}
	return true
}

// insertPendingDocRef inserts the pending reference as
// its own paragraph at the cursor, as its own undo step,
// ensuring the snapshot it pins. Called at the moment
// writing first starts; the caller's own insertion then
// proceeds after it.
func (m *pagerModel) insertPendingDocRef() tea.Cmd {
	np := &m.notes
	pending := np.pendingRef
	if pending == nil {
		return nil
	}
	np.pendingRef = nil
	// Ensure the pinned snapshot exists (B41): a file in
	// the filesystem store, a resource on the Joplin save
	// flushed below; either way the index is seeded so
	// the reference resolves at once.
	if np.backend != "joplin" && np.doc != nil {
		_, _ = ensureSnapshot(m.common.cfg, np.doc, pending.sourceBody)
	}
	m.seedDocRefSnapshot(pending.ref.hash, pending.sourceBody,
		pending.identity, np.title)
	runes := np.editorRunes()
	start, end := np.cursor, np.cursor
	if np.selActive {
		start, end = np.selectionRange()
	}
	before := string(runes[:start])
	after := string(runes[end:])
	var b strings.Builder
	if before != "" && !strings.HasSuffix(before, "\n\n") {
		if strings.HasSuffix(before, "\n") {
			b.WriteString("\n")
		} else {
			b.WriteString("\n\n")
		}
	}
	b.WriteString(pending.ref.raw)
	b.WriteString("\n")
	cursor := start + len([]rune(b.String()))
	if after != "" && !strings.HasPrefix(after, "\n") {
		b.WriteString("\n")
	}
	np.selActive = false
	cmd := m.notesMutate(before+b.String()+after, cursor, false, 0)
	m.clearTextSelection()
	if np.backend == "joplin" {
		// Flush now so the snapshot resource is ensured
		// with the reference, not at the debounce.
		if flush := m.flushNotes(); flush != nil {
			return tea.Batch(cmd, flush)
		}
	}
	return cmd
}

// openNotesIndex is `M`: regenerate the index and open it
// as a document (a history stop, like any follow).
func (m *pagerModel) openNotesIndex() tea.Cmd {
	if !m.common.cfg.notesEnabled() {
		return m.showStatusMessage(pagerStatusMessage{
			"Notes are disabled in the anonymous shell account", true})
	}
	flushCmd := m.flushNotes()
	if notesBackendJoplin(m.common.cfg) {
		return tea.Batch(flushCmd, m.openExplorerAtJoplinNotes())
	}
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
	return tea.Batch(flushCmd, m.openFileCmd(p, "index.md"))
}

// notesPaste inserts bracketed paste into the editor,
// newlines kept (a notepad, not a single-line input),
// replacing any selection as one undo step.
func (m *pagerModel) notesPaste(msg tea.PasteMsg) tea.Cmd {
	if m.notesVimKeys() && m.notes.vimMode != vimInsert {
		return nil
	}
	return m.notesInsertText(msg.Content, false)
}

// syncEditorSize fits the editor to the panel's inner
// area.
func (np *notesPanel) syncEditorSize(m *pagerModel) {
	np.ensureEditor()
	inner := max(m.notesPanelWidth()-4, 1)
	rows := max(m.notesPanelHeight()-3, 1) // borders + bottom status line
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
	editorLines := np.renderEditorLines(&m)
	for r := 0; r < h && y0+r < len(lines); r++ {
		lines[y0+r] = replaceCells(lines[y0+r], x0, x0+w,
			m.notesPanelRow(r, h, w, editorLines))
	}
	return strings.Join(lines, "\n")
}

// renderEditorLines renders the editor's visible wrapped
// rows from the core state: selection reverse video, the
// cursor as a reverse cell while focused, placeholder on
// an empty note. Rows are padded by the panel row code.
func (np *notesPanel) renderEditorLines(m *pagerModel) []string {
	inner := max(m.notesPanelWidth()-4, 1)
	height := max(m.notesPanelHeight()-3, 1)
	value := np.editor.Value()
	if value == "" {
		return []string{"Notes…"}
	}
	if !np.sidebar.focused {
		// Reading form (B41): reference lines render as
		// their compact ¶ label; focusing shows the
		// stored form for editing.
		value = m.docRefDisplayText(value)
	}
	visual := notesVisualLines(value, inner)
	lines := strings.Split(value, "\n")
	lineStarts := make([]int, len(lines))
	pos := 0
	for i, l := range lines {
		lineStarts[i] = pos
		pos += len([]rune(l)) + 1
	}
	selStart, selEnd := -1, -1
	if np.selActive {
		selStart, selEnd = np.selectionRange()
	}
	out := make([]string, 0, height)
	for vi := np.scroll; vi < len(visual) && len(out) < height; vi++ {
		seg := visual[vi]
		segStart := lineStarts[seg.line] + seg.start
		var b strings.Builder
		for i, r := range []rune(seg.text) {
			off := segStart + i
			rev := np.sidebar.focused && off == np.cursor ||
				(selStart >= 0 && off >= selStart && off < selEnd)
			if rev {
				b.WriteString(revVideoOn + string(r) + revVideoOff)
			} else {
				b.WriteRune(r)
			}
		}
		// Cursor at the end of a segment (line end or
		// buffer end) shows as a reverse blank.
		segEnd := segStart + len([]rune(seg.text))
		if np.sidebar.focused && np.cursor == segEnd {
			b.WriteString(revVideoOn + " " + revVideoOff)
		}
		out = append(out, b.String())
	}
	return out
}

// notesPanelRow renders one panel row: top border with
// the NOTES title, the editor rows, the status line at
// the BOTTOM of the editor box (v2.11.0, consistent with
// the status bar / Vim statusline), and the bottom
// border. The left border is the drag handle.
func (m pagerModel) notesPanelRow(r, h, w int, editorLines []string) string {
	inner := max(w-2, 0)
	switch {
	case r == 0:
		title := " NOTES "
		dashes := max(inner-runewidth.StringWidth(title), 0)
		return "\x1b[0m╭" + title + strings.Repeat("─", dashes) + "╮\x1b[0m"
	case r == h-1:
		return "\x1b[0m╰" + strings.Repeat("─", inner) + "╯\x1b[0m"
	case r == h-2:
		head := m.notesStatusText()
		head = cellSlice(head, 0, max(inner-2, 0))
		pad := max(inner-2-runewidth.StringWidth(head), 0)
		if m.notes.sidebar.focused {
			return "\x1b[0m│" + revVideoOn + " " + head +
				strings.Repeat(" ", pad) + " " + revVideoOff + "│\x1b[0m"
		}
		return "\x1b[0m│ " + head + strings.Repeat(" ", pad) + " │\x1b[0m"
	default:
		text := ""
		if idx := r - 1; idx >= 0 && idx < len(editorLines) {
			text = editorLines[idx]
		}
		pad := max(inner-2-plainWidth(text), 0)
		return "\x1b[0m│ " + text + "\x1b[0m" +
			strings.Repeat(" ", pad) + " │\x1b[0m"
	}
}

// notesStatusText is the bottom status line: prompt or
// editor message when active, else NOTES, the note's
// filename, save state, changed flag, and Vim mode.
func (m pagerModel) notesStatusText() string {
	np := m.notes
	switch np.promptKind {
	case notesPromptFind:
		return "Find: " + np.promptInput
	case notesPromptReplaceFind:
		return "Replace find: " + np.promptInput
	case notesPromptReplaceWith:
		return "Replace with: " + np.promptInput
	case notesPromptGoto:
		return "Go to line: " + np.promptInput
	case notesPromptVimSearch:
		return "/" + np.promptInput
	}
	if np.editorMsg != "" {
		return np.editorMsg
	}
	if !np.hasIdentity || np.doc == nil {
		return "NOTES · no note"
	}
	tail := ""
	switch np.saveState {
	case "loading":
		tail += " · loading"
	case "saving":
		tail += " · saving"
	case "saved":
		tail += " · saved"
	case "error":
		tail += " · save failed"
	default:
		if !np.doc.exists {
			tail += " · new"
		}
	}
	if np.changed || noteChangedFlag(np.doc.meta) {
		tail += " · source changed"
	}
	if np.pendingRef != nil {
		tail += " · ¶ ref pending: " + np.pendingRef.opening + "…"
	}
	if m.notesVimKeys() {
		switch np.vimMode {
		case vimInsert:
			tail += " · INSERT"
		case vimVisual:
			tail += " · VISUAL"
		default:
			tail += " · NORMAL"
		}
		if np.vimOp != 0 {
			tail += " " + string(np.vimOp)
		}
	}
	name := filepath.Base(np.doc.path)
	if np.backend == "joplin" {
		name = "Joplin/Zogg/Notes"
		if np.joplinNoteID != "" {
			name += " · " + np.title
		}
	}
	budget := max(m.notesPanelWidth()-4, 10) - runewidth.StringWidth("NOTES "+tail)
	if runewidth.StringWidth(name) > budget && budget > 4 {
		name = cellSlice(name, 0, budget-1) + "…"
	}
	return "NOTES " + name + tail
}

// notesHeaderText is the pre-v2.11.0 name for the status
// text, kept for tests that read it.
func (m pagerModel) notesHeaderText() string {
	return m.notesStatusText()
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
	// Inside, unfocused, on a rendered reference line:
	// follow it (B41). Anywhere else: focus and place
	// the cursor.
	if !np.sidebar.focused {
		if ref, ok := m.docRefAtPanelRow(y - y0 - 1); ok {
			return m.followDocRef(ref), true
		}
	}
	np.sidebar.focused = true
	np.ensureEditor()
	np.syncEditorSize(m)
	_ = np.editor.Focus()
	m.notesClickPlaceCursor(x-x0-2, y-y0-1)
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
			cmd := m.openNotesPanel()
			if m.tsel.active && !m.setPendingDocRef() {
				return tea.Batch(cmd, m.showStatusMessage(pagerStatusMessage{
					"Selection could not be located in the document text", true})), true
			}
			return cmd, true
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
// (column, visual row) to a cursor offset, using the
// same greedy word wrap the editor renders with.
func (m *pagerModel) notesClickPlaceCursor(col, row int) {
	np := &m.notes
	np.selActive = false
	np.cursor = np.offsetAtVisualRowCol(m, np.scroll+max(row, 0), max(col, 0))
	np.typingGroup = false
	np.ensureCursorVisible(m)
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
	np.resetEditorState()
	np.setEditorValue(nd.body, len([]rune(nd.body)))
	np.ensureCursorVisible(m)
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

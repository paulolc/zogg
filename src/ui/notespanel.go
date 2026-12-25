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
	// manualWidth: width was dragged by the reader and is
	// respected always (v2.13.2); without it the open
	// width follows the default expansion rule.
	manualWidth bool
	// lastBorderClick times separator presses for the
	// double-click reset to the default width.
	lastBorderClick time.Time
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
	// fitWidth caps the panel width after MAIN took
	// focus in a terminal too narrow for navbar + MAIN
	// + docnote (v2.16.2); 0 = no cap. It never
	// overwrites the remembered/dragged width, and
	// clears when the panel is explicitly opened or
	// focused, dragged, or the terminal resizes.
	fitWidth int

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
	// promptCursor/promptFE are the prompt's shared
	// field-editor state (R21).
	promptCursor int
	promptFE     fieldEdit
	promptFind   string
	// dragSel/dragAnchor: a drag selection owned by
	// the editor press, clipped to the panel (R26);
	// editorClicks counts double/triple clicks (R22).
	dragSel      bool
	dragAnchor   int
	editorClicks fieldEdit
	lastFind     string
	editorMsg    string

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
	// conflictDeferred holds a conflict Esc deferred
	// (R24): outbox and remote preserved; the dialog
	// returns on the next save attempt.
	conflictDeferred *joplinConflictState

	// Info panel (v2.13.1): generated, non-editable,
	// collapsed by default; infoSelected is the cursor
	// standing on the frame title as one unit (v2.13.3).
	infoExpanded bool
	infoSelected bool
	// titleRemembered: the walk last stood on the title
	// and focus is elsewhere (v2.16.5 remembered mark).
	titleRemembered bool
	// atomGoalCol is the cell column the cursor carried
	// into a selected reference atom, restored when Down
	// exits it to the next line (v2.13.3).
	atomGoalCol int
	declined    map[string]bool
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
		np.sidebar.manualWidth = common.notesWidthManual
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
	ta.Placeholder = "..."
	ta.MaxHeight = 100000
	ta.MaxWidth = 0
	ta.CharLimit = 0
	ta.SetStyles(textarea.Styles{})
	np.editor = ta
	np.ready = true
}

// defaultNotesWidth is the panel expansion rule
// (v2.13.2) until the reader drags a width of their own:
// up to the configured main text width W when that fits
// right of the text column without overlapping it; when
// it does not fit, only until the panel's left edge
// reaches the text's right edge (R cells of room); never
// narrower than W/2, even overlapping the text.
// width = min(W, max(R, W/2)), recomputed from the live
// terminal width, so a resize re-expands the panel.
func (m pagerModel) defaultNotesWidth() int {
	w := notesDefaultWidth
	term := 0
	if m.common != nil {
		term = m.common.width
		w = int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
		if w <= 0 {
			w = 80
		}
	}
	if term <= 0 {
		return w
	}
	textWidth := min(w, term)
	margin := 0
	if m.common != nil {
		margin = centredIndent(term, textWidth,
			int(m.common.cfg.MaxIndent)) //nolint:gosec
	}
	room := term - (margin + textGutter + textWidth)
	return min(w, max(room, w/2))
}

// notesPanelWidth is the open panel's width in cells,
// clamped to the terminal: the reader's dragged width
// when there is one, else the default expansion rule.
func (m pagerModel) notesPanelWidth() int {
	w := m.defaultNotesWidth()
	if m.notes.sidebar.manualWidth {
		w = clampNotesWidth(m.notes.sidebar.width)
	}
	if m.notes.fitWidth > 0 && w > m.notes.fitWidth {
		w = m.notes.fitWidth
	}
	if m.common != nil && m.common.width > 0 {
		w = min(w, max(m.common.width-notesStripWidth, 10))
	}
	return max(w, 10)
}

// notesReservedCap is the most width the open panel may
// take from the document's render area (v2.16.5): the
// space right of the text column once the column has
// shifted left as far as genuinely empty margin allows —
// never past the open navbar's right edge, and never
// narrower than its configured width. Panel width beyond
// the cap overlaps the text instead of pushing or
// reflowing it.
func (m pagerModel) notesReservedCap() int {
	term := m.viewport.Width()
	if term <= 0 && m.common != nil {
		term = m.common.width
	}
	if term <= 0 || m.common == nil {
		return 0
	}
	cfgW := int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
	if cfgW <= 0 {
		cfgW = 80
	}
	width := max(1, min(cfgW, term-textGutter))
	centred := centredIndent(term, min(cfgW, term),
		int(m.common.cfg.MaxIndent)) //nolint:gosec
	floor := 0
	if m.navbarOpenForGeometry(centred) {
		box := m.navbarBoxWidth(centred)
		gap := 1
		if box >= centred {
			gap = 0 // overlay: separation is text past the box
		}
		floor = min(centred, box+gap)
	}
	return max(term-(floor+textGutter+width), 0)
}

// notesOverlay reports whether the open panel overlaps
// the text: its width exceeds the reserved cap, so the
// excess paints over the text's right edge (v2.16.5).
func (m pagerModel) notesOverlay() bool {
	if !m.notes.sidebar.open || m.common == nil {
		return false
	}
	return m.notesPanelWidth() > m.notesReservedWidth()
}

// notesReservedWidth is the width the open panel takes
// from the document's render area: its width capped at
// the space beside the text column (v2.16.5), or nothing
// when collapsed.
func (m pagerModel) notesReservedWidth() int {
	if !m.notes.sidebar.open {
		return 0
	}
	return min(m.notesPanelWidth(), m.notesReservedCap())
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

// focusBody puts keyboard focus on the main text area
// (v2.13.3): exiting any sidepanel — docnote or navbar,
// by Esc, toggle key or click — lands here, body keys
// live immediately, never in the other panel. MAIN
// taking focus also fits the panels around it (v2.16.2).
func (m *pagerModel) focusBody() tea.Cmd {
	m.navFocus = navFocusBody
	if m.notes.sidebar.focused {
		m.notes.sidebar.focused = false
		m.notes.ensureEditor()
		m.notes.editor.Blur()
	}
	return m.fitPanelsForMainFocus()
}

// mainTextSpan is the main text area's [left, right) cell
// span as the render lays it out at the current terminal
// size and panel reservation (v2.16.4): the centring
// margin, the two-cell gutter and the text column. It is
// computed from the live geometry, not the last render's
// margin, so a resize judges overlap at the new size
// before the re-render lands. Source view paints no
// panels; code and unrendered documents have no margin.
func (m pagerModel) mainTextSpan() (int, int) {
	term := m.viewport.Width()
	if term <= 0 && m.common != nil {
		term = m.common.width
	}
	area := m.bodyAreaWidth()
	if m.common == nil || !m.common.cfg.GlamourEnabled ||
		m.isCodeDocument() {
		return 0, area
	}
	cfgW := int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
	if cfgW <= 0 {
		cfgW = 80
	}
	width := max(1, min(cfgW, area-textGutter))
	fullWidth := max(0, min(cfgW, term))
	margin := centredIndent(term, fullWidth,
		int(m.common.cfg.MaxIndent)) //nolint:gosec
	margin = min(margin, max(area-width-textGutter, 0))
	return margin, margin + textGutter + width
}

// navbarBoxWidth is the open navbar's box width judged
// against a computed margin (v2.16.4): a dragged width
// stands even when it reaches past the margin into the
// text, which tocOverlay alone does not report.
func (m pagerModel) navbarBoxWidth(margin int) int {
	if m.navWidth > 0 {
		return min(m.navWidth, max(10, m.viewport.Width()-10))
	}
	if margin >= m.tocMinMargin() {
		return max(0, margin-1)
	}
	return min(m.tocMinMargin(), m.viewport.Width())
}

// navbarOpenForGeometry is tocOpen judged against a
// computed margin, for the resize moment when the last
// render's margin is stale (v2.16.4). An auto panel the
// space rule is about to collapse needs no closing.
func (m pagerModel) navbarOpenForGeometry(margin int) bool {
	if !m.navAvailable() {
		return false
	}
	switch m.tocOverride {
	case tocOvrOpen:
		return true
	case tocOvrClosed:
		return false
	default:
		// Roomy at the computed margin, or still open
		// under the last render's stale margin at the
		// resize moment before the space rule collapses
		// it: either way it is covering now. A panel
		// already collapsed by the rule is left auto, so
		// widening can dock it again.
		return len(m.toc) > 0 &&
			(margin >= m.tocMinMargin() || m.tocOpen())
	}
}

// closeOverlappingPanels is the Robustness III geometry
// rule (v2.16.4): a panel covering part of the main text
// area closes outright — navbar, docnote, or both, judged
// geometrically against the text span as rendered, dragged
// widths included. A panel beside the text, in the margin
// or with the text reflowed clear of it, stays open.
// Closing is for geometry, not the reader's choice:
// remembered widths, selections and remembered open state
// stand, and docnote edits flush first, so Tabbing back
// reopens the panel where it was. Callers invoke it when
// BREADCRUMBS or MAIN gains focus (any route), when a
// resize creates the overlap under either, and when a
// render lands under either. Source view paints no
// panels, so nothing closes there.
func (m *pagerModel) closeOverlappingPanels() {
	if m.common == nil || m.common.width <= 0 || m.sourceView {
		return
	}
	left, right := m.mainTextSpan()
	navCovers := m.navbarOpenForGeometry(left) &&
		m.navbarBoxWidth(left) > left
	docCovers := m.notes.sidebar.open &&
		m.common.width-m.notesPanelWidth() < right
	if navCovers {
		m.saveNavSelection()
		m.tocOverride = tocOvrClosed
	}
	if docCovers {
		m.flushNotes()
		m.notes.sidebar.open = false
		m.notes.fitWidth = 0
		if m.notes.sidebar.focused {
			m.notes.sidebar.focused = false
			m.notes.ensureEditor()
			m.notes.editor.Blur()
		}
	}
}

// fitPanelsForMainFocus is the MAIN-focus geometry rule
// (v2.16.2, overlap rule v2.16.4): a panel covering the
// main text closes outright; short of overlap, when the
// terminal cannot fit navbar + MAIN + docnote, MAIN wins
// its minimum width — the navbar closes first, the
// docnote panel adjusts to the space left, and below its
// minimum width the docnote closes. Remembered panel
// widths are never overwritten, so reopening restores
// them.
func (m *pagerModel) fitPanelsForMainFocus() tea.Cmd {
	if m.common == nil || m.common.width <= 0 {
		return nil
	}
	m.closeOverlappingPanels()
	reservedBefore := m.notesReservedWidth()
	navFoot := m.tocOcclusion()
	docW := 0
	if m.notes.sidebar.open {
		docW = m.notesPanelWidth()
	}
	if m.common.width-navFoot-docW >= notesMinBodyWidth {
		return nil
	}
	if m.tocOpen() {
		m.saveNavSelection()
		m.tocOverride = tocOvrClosed
		navFoot = m.tocOcclusion()
	}
	if m.notes.sidebar.open {
		avail := m.common.width - navFoot - notesMinBodyWidth
		switch {
		case avail < notesMinWidth:
			// Close for geometry, not by the reader's
			// choice: rememberedOpen and the
			// remembered width stand.
			m.flushNotes()
			m.notes.sidebar.open = false
			m.notes.fitWidth = 0
		case docW > avail:
			m.notes.fitWidth = avail
			m.notes.syncEditorSize(m)
		}
	}
	if m.notesReservedWidth() != reservedBefore {
		return m.rerenderForNotes()
	}
	return nil
}

// focusNotesEditor focuses the docnote editor. Esc
// leaves it for the main text; Left never does
// (v2.15.1).
func (m *pagerModel) focusNotesEditor() tea.Cmd {
	np := &m.notes
	np.sidebar.focused = true
	np.ensureEditor()
	np.syncEditorSize(m)
	return np.editor.Focus()
}

// focusDocnoteTitle opens the docnote panel and focuses
// its title only (v2.16.1 Tab group cycle): the editor
// is not entered and Tab is not grabbed; Down from the
// title is the explicit step into the text.
func (m *pagerModel) focusDocnoteTitle() tea.Cmd {
	np := &m.notes
	wasOpen := np.sidebar.open
	np.fitWidth = 0
	np.sidebar.open = true
	np.explicitOpen = true
	np.rememberedOpen = true
	if np.sidebar.focused {
		m.flushNotes()
		np.sidebar.focused = false
		np.ensureEditor()
		np.editor.Blur()
	}
	m.navFocus = navFocusDocnoteTitle
	np.titleRemembered = false
	m.saveSession()
	if !wasOpen && m.notesReservedWidth() > 0 {
		return m.rerenderForNotes()
	}
	return nil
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
	if np.conflictDeferred != nil && np.backend == "joplin" {
		// R24: a deferred conflict returns on next save.
		np.conflict = np.conflictDeferred
		np.conflictDeferred = nil
		np.conflictFocus = 2
		return nil
	}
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
// collapse when open and unfocused. Selecting text
// creates nothing (B46): references are explicit.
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
	return m.openNotesPanel()
}

// openNotesPanel expands the sidebar and focuses the
// editor, re-rendering the document into the narrower
// area when the panel takes width from it.
func (m *pagerModel) openNotesPanel() tea.Cmd {
	np := &m.notes
	wasOpen := np.sidebar.open
	np.fitWidth = 0
	np.sidebar.open = true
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
	focus := m.focusNotesEditor()
	m.saveSession()
	if !wasOpen && m.notesReservedWidth() > 0 {
		return tea.Batch(focus, m.rerenderForNotes())
	}
	return focus
}

// collapseNotesPanel folds the sidebar to its edge strip,
// flushing the note and returning the width to the text.
// Focus lands on the main text (v2.13.3).
func (m *pagerModel) collapseNotesPanel() tea.Cmd {
	np := &m.notes
	m.flushNotes()
	reserved := m.notesReservedWidth()
	np.sidebar.open = false
	np.explicitOpen = false
	np.rememberedOpen = false
	m.focusBody()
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
	np := &m.notes
	if np.promptKind != notesPromptNone {
		// Paste into the prompt, never the buffer
		// behind it (R23).
		v, c := np.promptFE.pasteText(np.promptInput,
			np.promptCursor, msg.Content)
		np.promptInput, np.promptCursor = v, c
		return nil
	}
	if m.notesVimKeys() && np.vimMode != vimInsert {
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
				if m.notesStripHover {
					row = "\x1b[0m " + gramBoldOn + "<" + gramBoldOff + "│\x1b[0m"
				} else {
					row = "\x1b[0m <│\x1b[0m"
				}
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

// renderEditorLines renders the editor's visible display
// rows: the Info panel, then the buffer with reference
// lines as atomic ¶ labels (always, focused or not —
// v2.13.1), selection and the selected atom/info unit in
// reverse video, the cursor as a reverse cell while
// focused. Rows are padded by the panel row code.
func (np *notesPanel) renderEditorLines(m *pagerModel) []string {
	inner := max(m.notesPanelWidth()-4, 1)
	height := max(m.notesPanelHeight()-3, 1)
	rows := m.editorRows(inner)
	atoms := editorAtoms(np.editor.Value())
	selStart, selEnd := -1, -1
	if np.selActive {
		selStart, selEnd = np.selectionRange()
		selStart, selEnd = expandAtomRange(np.editor.Value(), selStart, selEnd)
	}
	selectedAtom, hasAtom := np.atomSelected()
	out := make([]string, 0, height)
	for vi := np.scroll; vi < len(rows) && len(out) < height; vi++ {
		r := rows[vi]
		if r.info {
			// Info fields are plain; the selected unit
			// is the frame title itself (v2.13.3).
			out = append(out, r.text)
			continue
		}
		if r.atomIdx >= 0 {
			a := atoms[r.atomIdx]
			text := r.text
			// Hyperlink formatting (v2.13.3): exactly a
			// non-selected body link — the stylesheet's
			// link_text colour/attributes plus the
			// resting underline when the stylesheet
			// allows it. A broken reference keeps its
			// struck-through presentation instead.
			broken := m.resolveDocRef(a.ref).broken != ""
			if broken {
				// Enabled-with-report (ruling 6):
				// strikethrough+faint.
				text = gramReportOn + text + "\x1b[22;29m"
			} else {
				on, off := m.linkStyleOn, m.linkStyleOff
				if m.linkUnderline && !m.linkStyleUnderline {
					on += "\x1b[4m"
					off = "\x1b[24m" + off
				}
				text = on + text + off
			}
			// Walk-selected atom bold inverse; an atom
			// inside a text selection plain inverse
			// (content mark); hover bold.
			switch {
			case np.sidebar.focused && hasAtom &&
				selectedAtom.start == a.start &&
				!(selStart >= 0 && a.start >= selStart && a.end <= selEnd):
				text = gramWalkOn + text + gramWalkOff
			case selStart >= 0 && a.start >= selStart && a.end <= selEnd:
				text = revVideoOn + text + revVideoOff
			case m.atomHoverPlus-1 == a.start:
				text = gramBoldOn + text + gramBoldOff
			}
			out = append(out, text)
			continue
		}
		var b strings.Builder
		for i, ch := range []rune(r.text) {
			off := r.rawStart + i
			rev := np.sidebar.focused && !np.infoSelected && off == np.cursor ||
				(selStart >= 0 && off >= selStart && off < selEnd)
			if rev {
				b.WriteString(revVideoOn + string(ch) + revVideoOff)
			} else {
				b.WriteRune(ch)
			}
		}
		segEnd := r.rawStart + len([]rune(r.text))
		if np.sidebar.focused && !np.infoSelected && np.cursor == segEnd {
			// Cursor at a row end shows as a reverse blank,
			// unless the next row continues the same line.
			next := vi+1 < len(rows) && !rows[vi+1].info &&
				rows[vi+1].atomIdx < 0 && rows[vi+1].rawStart == segEnd
			if !next {
				b.WriteString(revVideoOn + " " + revVideoOff)
			}
		}
		out = append(out, b.String())
	}
	return out
}

// docnoteFrameTitle is the panel frame's top title
// segment (v2.13.3): the Info collapse arrow rides on
// it — ╭─ ▸ DOCNOTE: <title> ─...╮ collapsed, ▾
// expanded — and clicking the arrow or title toggles
// the Info fields. inner is the width between corners.
func (m pagerModel) docnoteFrameTitle(inner int) string {
	arrow := "▸"
	if m.notes.infoExpanded {
		arrow = "▾"
	}
	// The title is one line, always (v2.13.4): control
	// characters and tabs from a heading or frontmatter
	// title collapse to spaces — a tab measures zero
	// cells here but advances in the terminal, wrapping
	// the frame top and breaking the corners.
	docTitle := strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, m.notes.title)
	docTitle = strings.Join(strings.Fields(docTitle), " ")
	prefix := "─ " + arrow + " DOCNOTE: "
	title := prefix + docTitle + " "
	// ▸/▾ and … measure one cell in runewidth but two
	// in Windows Terminal; budget them wide so the
	// frame top stays one line there too. The prefix is
	// preserved, the title absorbs the truncation.
	if frameTitleWidth(title) > inner {
		budget := inner - frameTitleWidth(prefix) - 2 // "…"
		if budget < 0 {
			title = cellSlice(prefix, 0, max(inner-2, 0)) + "…"
		} else {
			cut := cellSlice(docTitle, 0, budget)
			for cut != "" && frameTitleWidth(prefix+cut+"…") > inner {
				r := []rune(cut)
				cut = string(r[:len(r)-1])
			}
			title = prefix + cut + "…"
		}
	}
	return title
}

// frameTitleWidth measures a frame-title segment with
// ▸/▾/… counted two cells wide (v2.13.4, Windows
// Terminal renders them wide; runewidth counts one).
func frameTitleWidth(s string) int {
	w := runewidth.StringWidth(s)
	for _, r := range s {
		if r == '▸' || r == '▾' || r == '…' {
			w++
		}
	}
	return w
}

// notesPanelRow renders one panel row: top border with
// the DOCNOTE title, the editor rows, the status line
// at the BOTTOM of the editor box (v2.11.0, consistent
// with the status bar / Vim statusline), and the bottom
// border. The left border is the drag handle.
func (m pagerModel) notesPanelRow(r, h, w int, editorLines []string) string {
	inner := max(w-2, 0)
	border := "│"
	if m.notesStripHover && r > 0 && r < h-1 {
		border = gramBoldOn + "│" + gramBoldOff
	}
	switch {
	case r == 0:
		title := m.docnoteFrameTitle(inner)
		dashes := max(inner-frameTitleWidth(title), 0)
		// Title grammar (v2.16.5 ruling 2): walk bold
		// inverse; editor focused shows the
		// differentiated background on the title only
		// (the editor area itself stays panel
		// background); hover bold; remembered
		// underlined.
		walk := (m.notes.infoSelected && m.notes.sidebar.focused) ||
			m.navFocus == navFocusDocnoteTitle
		switch {
		case walk:
			title = gramWalkOn + title + gramWalkOff
		case m.notes.sidebar.focused:
			on := m.inputBgOn()
			if m.docnoteTitleHover {
				on += gramBoldOn
			}
			title = on + title + inputBgOff
		default:
			title = gramWrap(title, gramState{
				hover: m.docnoteTitleHover,
				current: m.notes.titleRemembered ||
					m.notes.infoSelected,
			})
		}
		return "\x1b[0m╭" + title + strings.Repeat("─", dashes) + "╮\x1b[0m"
	case r == h-1:
		return "\x1b[0m╰" + strings.Repeat("─", inner) + "╯\x1b[0m"
	case r == h-2:
		head := m.notesStatusText()
		head = cellSlice(head, 0, max(inner-2, 0))
		pad := max(inner-2-plainWidth(head), 0)
		// No inverse focus indicator here: the title
		// carries it (ruling 2).
		return "\x1b[0m" + border + " " + head + "\x1b[0m" +
			strings.Repeat(" ", pad) + " │\x1b[0m"
	default:
		text := ""
		if idx := r - 1; idx >= 0 && idx < len(editorLines) {
			text = editorLines[idx]
		}
		if m.notesPan > 0 {
			// Horizontal pan (B37): window the styled
			// line at the pan offset, … marking the cut.
			plain := buildPlainMap(text).plain
			window := panelPanSlice(plain, m.notesPan, max(inner-2, 0))
			return "\x1b[0m" + border + " " + window + " │\x1b[0m"
		}
		pad := max(inner-2-plainWidth(text), 0)
		return "\x1b[0m" + border + " " + text + "\x1b[0m" +
			strings.Repeat(" ", pad) + " │\x1b[0m"
	}
}

// notesStatusText is the bottom status line: prompt or
// editor message when active, else NOTES, the note's
// filename, save state, changed flag, and Vim mode.
func (m pagerModel) notesStatusText() string {
	np := m.notes
	if np.promptKind != notesPromptNone {
		label := map[notesPromptKind]string{
			notesPromptFind:        "Find: ",
			notesPromptReplaceFind: "Replace find: ",
			notesPromptReplaceWith: "Replace with: ",
			notesPromptGoto:        "Go to line: ",
			notesPromptVimSearch:   "/",
		}[np.promptKind]
		return gramBoldOn + label + gramBoldOff +
			m.promptField(&np.promptFE, np.promptInput, np.promptCursor)
	}
	if np.editorMsg != "" {
		return np.editorMsg
	}
	if !np.hasIdentity || np.doc == nil {
		return "no docnote"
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
	// Bottom bar (v2.13.1): the docnote's path without
	// the title and without "NOTE"; status to the right.
	path := m.docnoteDirPath()
	budget := max(m.notesPanelWidth()-4, 10) - runewidth.StringWidth(tail)
	if runewidth.StringWidth(path) > budget && budget > 4 {
		// Keep the tail of the path: the mirrored leaf
		// directories identify the document.
		path = "…" + cellSlice(path, runewidth.StringWidth(path)-budget+1, budget-1)
	}
	return path + tail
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
		// returns focus to the main text (v2.13.3); the
		// click itself proceeds.
		if np.sidebar.focused {
			m.flushNotes()
			m.focusBody()
		}
		return nil, false
	}
	if y == y0 {
		// The frame's top title (v2.13.3): clicking the
		// arrow or title toggles the Info fields and
		// selects the title unit; the rest of the top
		// border is inert.
		titleW := runewidth.StringWidth(m.docnoteFrameTitle(max(w-2, 0)))
		if x > x0 && x < x0+1+titleW {
			_ = m.focusNotesEditor()
			np.infoSelected = true
			np.selActive = false
			np.infoExpanded = !np.infoExpanded
			np.ensureCursorVisible(m)
		}
		return nil, true
	}
	if x == x0 {
		// Double-clicking the separator resets a dragged
		// width back to the default expansion rule
		// (v2.13.2), immediately.
		now := time.Now()
		if !np.sidebar.lastBorderClick.IsZero() &&
			now.Sub(np.sidebar.lastBorderClick) < 400*time.Millisecond {
			np.sidebar.lastBorderClick = time.Time{}
			np.dragBorder = false
			if np.sidebar.manualWidth {
				np.sidebar.manualWidth = false
				m.saveSession()
				if m.notesReservedWidth() > 0 {
					return m.rerenderForNotes(), true
				}
			}
			return nil, true
		}
		np.sidebar.lastBorderClick = now
		np.dragBorder = true
		return nil, true
	}
	// Inside: a click on a reference atom follows it when
	// unfocused or already selected; otherwise it focuses
	// and selects the atom. A click on the Info fields
	// focuses and selects the frame title unit without
	// toggling — the toggle is the title itself
	// (v2.13.3). Anywhere else focuses and places the
	// cursor, arming a pending reference from a body
	// selection made after the panel opened (v2.13.1).
	row := m.notes.scroll + (y - y0 - 1)
	inner := max(m.notesPanelWidth()-4, 1)
	rows := m.editorRows(inner)
	if row >= 0 && row < len(rows) && rows[row].info {
		_ = m.focusNotesEditor()
		np.infoSelected = true
		np.selActive = false
		np.ensureCursorVisible(m)
		return nil, true
	}
	if row >= 0 && row < len(rows) && rows[row].atomIdx >= 0 {
		atoms := editorAtoms(np.editor.Value())
		a := atoms[rows[row].atomIdx]
		wasSelected := np.sidebar.focused && np.cursor == a.start && !np.selActive
		if !np.sidebar.focused || wasSelected {
			return m.followDocRef(a.ref), true
		}
		_ = m.focusNotesEditor()
		np.infoSelected = false
		np.selActive = false
		np.cursor = a.start
		np.atomGoalCol = max(x-x0-2, 0)
		np.ensureCursorVisible(m)
		// Selecting only (v2.13.2): no scroll, no
		// highlight until Enter or a follow click.
		return nil, true
	}
	_ = m.focusNotesEditor()
	m.notesClickPlaceCursor(x-x0-2, y-y0-1)
	// Double-click word, triple-click paragraph,
	// neither copying (R22); the press arms a drag
	// selection owned by the editor (R26).
	switch np.editorClicks.clickCountAt(x, y) {
	case 2:
		a, b := wordRangeAt(np.editorRunes(), np.cursor)
		np.selAnchor, np.cursor = a, b
		np.selActive = a != b
	case 3:
		a, b := paragraphRangeAt(np.editor.Value(), np.cursor)
		np.selAnchor, np.cursor = a, b
		np.selActive = a != b
	}
	np.dragSel = true
	np.dragAnchor = np.selAnchor
	if !np.selActive {
		np.dragAnchor = np.cursor
	}
	m.clearRefHighlightIfDeselected()
	return nil, true
}

// notesDragMotion extends an editor-owned drag,
// clipped to the panel rect (R26): the selection can
// never spill into the body, and a body drag never
// touches it.
func (m *pagerModel) notesDragMotion(x, y int) {
	np := &m.notes
	x0, y0, w, h := m.notesPanelRect()
	x = min(max(x, x0+2), x0+max(w-3, 2))
	y = min(max(y, y0+1), y0+max(h-2, 1))
	off, info := np.offsetAtRowCol(m,
		np.scroll+max(y-y0-1, 0), max(x-x0-2, 0))
	if info {
		return
	}
	np.infoSelected = false
	np.selAnchor = np.dragAnchor
	np.cursor = snapAtomCursor(np.editor.Value(), off, -1)
	np.selActive = np.dragAnchor != np.cursor
	np.ensureCursorVisible(m)
}

// notesMouseMotion handles the resize drag.
func (m *pagerModel) notesMouseMotion(x, y int) bool {
	np := &m.notes
	if !np.dragBorder {
		return false
	}
	np.sidebar.width = clampNotesWidth(m.common.width - x)
	np.sidebar.manualWidth = true
	np.fitWidth = 0
	// A drag is not half of a double-click.
	np.sidebar.lastBorderClick = time.Time{}
	np.syncEditorSize(m)
	return true
}

// notesMouseRelease completes a strip press (expand) or a
// resize drag (persist + reflow).
func (m *pagerModel) notesMouseRelease(x, y int) (tea.Cmd, bool) {
	np := &m.notes
	if np.dragSel {
		// Release ends the drag and copies nothing
		// (R22); the selection persists.
		np.dragSel = false
		return nil, true
	}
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
// (column, visual row) to a cursor offset over the
// display rows (Info panel and atom labels included).
func (m *pagerModel) notesClickPlaceCursor(col, row int) {
	np := &m.notes
	np.selActive = false
	off, info := np.offsetAtRowCol(m, np.scroll+max(row, 0), max(col, 0))
	np.infoSelected = info
	np.cursor = snapAtomCursor(np.editor.Value(), off, -1)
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
	return modalBoxButtonsState(inner, "Reattach note?", body,
		[]dialogButton{{label: "REATTACH"}, {label: "DECLINE"}},
		m.buttonState(m.notes.reattachFocus, -1))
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

// notesHoverAt records docnote hover (v2.16.5 ruling 7):
// title, collapsed strip, open panel's border handle,
// and reference atoms. Reports whether the pointer is
// over the panel/strip at all.
func (m *pagerModel) notesHoverAt(x, y int) bool {
	m.docnoteTitleHover = false
	m.notesStripHover = false
	m.atomHoverPlus = 0
	if m.sourceView || m.common == nil {
		return false
	}
	y0 := m.navButtonsRowHeight() + m.breadcrumbHeight()
	h := m.notesPanelHeight()
	if y < y0 || y >= y0+h {
		return false
	}
	if !m.notes.sidebar.open {
		if x >= m.common.width-notesStripWidth {
			if y-y0 == h/2 {
				m.notesStripHover = true
			}
			return true
		}
		return false
	}
	x0, _, w, _ := m.notesPanelRect()
	if x < x0 || x >= x0+w {
		return false
	}
	switch {
	case y == y0:
		m.docnoteTitleHover = true
	case x == x0:
		m.notesStripHover = true // border drag handle
	default:
		inner := max(m.notesPanelWidth()-4, 1)
		rows := m.editorRows(inner)
		vi := m.notes.scroll + (y - y0 - 1)
		if vi >= 0 && vi < len(rows) && rows[vi].atomIdx >= 0 {
			atoms := editorAtoms(m.notes.editor.Value())
			if rows[vi].atomIdx < len(atoms) {
				m.atomHoverPlus = atoms[rows[vi].atomIdx].start + 1
			}
		}
	}
	return true
}

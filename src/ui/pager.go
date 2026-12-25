package ui

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	glamansi "charm.land/glamour/v2/ansi"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/log"
	"github.com/fsnotify/fsnotify"
	runewidth "github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
	"github.com/muesli/termenv"
	"github.com/paulolc/zogg/src/utils"
)

const (
	statusBarHeight = 1
	lineNumberWidth = 4
)

type (
	contentRenderedMsg struct {
		content string
		links   []docLink
		anchors map[string]int
		// loadID ties the render to the loading state that
		// tracked it (v1.10.0): a cancelled render's result is
		// dropped, a landed one ends the spinner.
		loadID int
		// headings and margin feed the table-of-contents panel
		// (design B1): the document's headings in rendered
		// coordinates and the margin it was rendered with.
		headings []tocEntry
		margin   int
		// srcMap/srcLines feed source copy (design B10).
		srcMap   []srcRange
		srcLines []string
		// details are the <details> regions (design B2);
		// paragraphs the top-level paragraphs (v2.5.1).
		details    []foldable
		paragraphs []foldable
		notes      []sideNote
		images     []docImage
		// width is the viewport width the content was rendered for.
		// A result whose width no longer matches the pager's viewport
		// is stale — a newer render for the current width is already
		// in flight — and is dropped rather than installed.
		width int
	}
	reloadMsg struct{}
)

// openExploreMsg asks the top-level model to open the
// EXPLORE tab (v2.12.1: the old file listing is gone;
// history exhausted / load cancelled lands in EXPLORE).
type openExploreMsg struct{}

// exitDialogMsg asks the top-level model to open the exit
// dialog (v2.9.8: Esc in the pager, after the load-cancel,
// search and source-view precedences).
type exitDialogMsg struct{}

// openDialogMsg / pageInfoMsg ask the root to open its
// dialogs: q/o/i are delegated upward (R3), never preempting.
type openDialogMsg struct{}
type pageInfoMsg struct {
	imageIdx int // -1 page, else image
	rows     []pageInfoRow
	copyVal  string
}

// openDocMsg carries a document the pager opened by following a link.
type openDocMsg struct {
	md markdown
	// preview marks an explorer preview document: no
	// history stop, no session save, no notes sync until
	// Enter commits it (B33).
	preview bool
	// loadID ties a remote document to the web load that
	// fetched it (v1.10.0); 0 for a local file, which no
	// loading state tracks.
	loadID int
}

// histEntry is one stop in the pager's back/forward history.
type histEntry struct {
	path string
	note string
	// title is the document title for the history tab
	// (design B30), captured at render.
	title string
	yoff  int
	sel   int
	// hoff is the stop's horizontal pan offset (design B9): the
	// offset is per document and always remembered.
	hoff int
	// anchor marks a stop created by an anchor jump (design B6):
	// arriving at one with no stored selection selects the first
	// link at or after the stop's position.
	anchor bool
	// anchorSlug is the fragment an anchor stop was created
	// for, so quitting on it prints path#fragment (design B20).
	anchorSlug string
	// folds is the explicit fold state at this stop
	// (design B2), restored with it.
	folds map[string]bool
	// context is the explorer collection a Joplin/file
	// stop was opened from (B34), restored with it.
	context string
}

type pagerState int

const (
	pagerStateBrowse pagerState = iota
	pagerStateStatusMessage
)

// textGutter is the two-cell gutter the text column
// stands right of the centring margin (v2.15.1): the
// +/- fold indicator occupies the two cells left of
// the text, so it never sits under the navbar panel's
// border or the top-left frame, first paragraphs and
// headings included. m.margin stays the centring /
// panel / corner anchor; the text column itself
// starts at margin+textGutter (plus the style's own
// document margin). Narrow terminals keep the gutter
// by shrinking the column. Source view and code
// documents are unchanged.
const textGutter = 2

// textColumnLeft is the cell the rendered column
// starts at, before the style's document margin.
func (m pagerModel) textColumnLeft() int {
	return m.margin + textGutter
}

type pagerModel struct {
	common      *commonModel
	viewport    viewport.Model
	state       pagerState
	help        *helpState
	statusOwner *ownerKind
	// statusSelection: a root dialog's field selection,
	// fed by the root model for the status hints.
	statusSelection bool
	deleteNoteDlg   *deleteNoteDialog
	errDlg          *errorDialog
	aboutDlg        *aboutDialog

	statusMessage      string
	statusMessageTimer *time.Timer

	// Current document being rendered, sans-glamour rendering. We cache
	// it here so we can re-render it on resize.
	currentDocument markdown

	// zogg link state for the rendered document.
	links         []docLink
	linkUnderline bool // stylesheet link underline (v2.6.0)
	// linkStyleOn/Off: the stylesheet link_text SGR a
	// resting body link carries (v2.13.3), for formatting
	// docnote passage references as hyperlinks.
	linkStyleOn        string
	linkStyleOff       string
	linkStyleUnderline bool
	anchors            map[string]int
	selIdx             int // selected link index, -1 for none
	cleanContent       string

	// Horizontal panning (design B9): hoff is the live pan
	// offset in cells; maxLineWidth is the widest rendered
	// line's plain width, from which the useful offset range
	// derives.
	hoff         int
	maxLineWidth int

	// Mouse text selection (v1.3.0): drag state, press tracking for
	// telling a click from a drag, and for treating motion-bit
	// presses (some terminals) as presses exactly once.
	tsel textSel

	// Browser-style history. entries[histIdx] is the current stop;
	// renderedPath is the localPath of the last rendered document.
	hist         []histEntry
	histIdx      int
	renderedPath string
	renderedNote string

	// Applied after the next render completes.
	pendingAnchor string
	// pendingAnchorPath is the document pendingAnchor belongs
	// to, so a resize render of the previous document landing
	// during the load does not consume the anchor.
	pendingAnchorPath string
	pendingRestore    *histEntry

	// A saved session to adopt on the first render after a resume
	// start (design B11). With pendingAppend (v2.9.8) the start
	// named a document explicitly: the saved stack loads and the
	// loaded document appends after the saved index instead of
	// the stack being replaced.
	pendingSession *sessionState
	pendingAppend  bool

	// Remote documents (design B3): remoteBase is the base URL
	// of the current document — its final URL after redirects —
	// or "" for a local document. Relative destinations resolve
	// against it when followed.
	remoteBase string

	// The URL a resume start must load before anything renders,
	// when the saved session's current stop is remote (design
	// B3/B11); read by the top-level model's Init.
	pendingRemoteResume string

	// restoreFromIdx is the history index a remote restore in
	// flight came from; a failed restore drops the dead stop and
	// the pager stays at that index (design B3).
	restoreFromIdx int

	// Line ranges (inclusive, in the substituted document) of the
	// mermaid diagrams the last substitution rendered (design B5:
	// no links are observed inside rendered diagrams).
	mermaidArt [][2]int

	// Table-of-contents panel (design B1; ui/toc.go): the current
	// document's headings in rendered coordinates and the margin
	// it was rendered with, plus the panel's live state. The
	// state is per document view — it is not stored in history
	// or the session.
	toc            []tocEntry
	margin         int
	tocSel         int // entry the link walk is on; -1 when it is in the text
	tocSavedSel    int // text selection remembered at panel entry (v1.9.1)
	tocOffset      int // first entry shown in the panel
	tocOverride    tocOverride
	tocManual      bool // the reader toggled the panel with `t`; a resize defers to it (v1.9.2)
	tocHover       int  // entry under the mouse; -1 when none (v1.9.2)
	tocFree        bool // the panel was scrolled by hand; auto-anchoring is suspended
	tocCur         int  // current-section entry at the last panel sync
	tocPress       tocPressKind
	tocPressRow    int
	tocBorderClick time.Time

	// Breadcrumb bar press (design B12): a press on the bar's
	// row and the segment it landed on (-1 for none), completed
	// on release like a panel press.
	crumbPress     bool
	crumbPressIdx  int
	crumbPressRow  int          // screen row the press landed on (v2.10.0)
	crumbHover     int          // breadcrumb segment under the mouse; -1 when none (v2.2.0)
	crumbSel       int          // breadcrumb segment the Tab walk stands on; -1 none (v2.16.1)
	navButtonHover navFocusKind // BACK/FORWARD button under the mouse; body = none (v2.16.5)

	// Hover tracking (v2.16.5 ruling 7: hover-bold
	// everywhere, moving neither focus nor selection).
	// Indices are +1 encoded so the zero value is none.
	linkHoverPlus     int    // body link under the mouse
	tabHoverPlus      int    // navbar tab under the mouse
	handleHover       bool   // navbar handle/strip under the mouse
	notesStripHover   bool   // docnote strip/handle under the mouse
	docnoteTitleHover bool   // docnote title under the mouse
	atomHoverPlus     int    // docnote atom (start offset+1) under the mouse
	dlgHoverPlus      int    // dialog button under the mouse
	dlgOptHover       string // dialog option/field under the mouse ("sugg:2", "scope:0", "field:0", "copy")

	// Loading state (v1.10.0; ui/loading.go): the tracker is a
	// pointer shared by every copy of the model. renderCtx is
	// the in-flight render's context, set by renderCmd and
	// carried into the render's copy of the model so Esc can
	// kill its renderer subprocesses.
	loadState *loadTracker
	renderCtx context.Context

	// View source (design B19; ui/sourceview.go): while
	// sourceView is set the viewport shows the document's
	// Markdown verbatim and the rendered view's position is
	// held in savedView, restored exactly on toggle back. The
	// pan fields (hoff, maxLineWidth) describe whichever view
	// is showing; savedView carries the rendered view's.
	sourceView    bool
	sourceContent string
	// sourceViewLines are the source's logical lines,
	// shown unwrapped (v2.15.1); sourceViewWrap is the
	// identity segment map over them, so copy and
	// search stay exact on the logical lines.
	sourceViewLines []string
	sourceViewWrap  []sourceWrapSeg
	savedView       *savedRenderedView

	// Save As dialog (design B16; ui/saveas.go), non-nil
	// while the bottom input line is open.
	saveAs *saveAsState

	// Bookmark dialog (design B37), non-nil while open.
	bookmarkDlg *bookmarkDialog

	// Annotations (design B29): current document's
	// annotations and the create/edit dialog.
	ann    annState
	annDlg *annDialog
	// tocPan/notesPan are the panels' horizontal pan
	// offsets (B37; EXPLORE's is explore.pan).
	tocPan   int
	notesPan int

	// In-page search (design B15; ui/search.go): the active
	// search, nil when none; searchQuery is the session's
	// remembered string, pre-filling the next `/`.
	search      *searchState
	searchQuery string

	// Source copy (design B10): rendered-line to source-line
	// map and the source lines, from the last render.
	srcMap   []srcRange
	srcLines []string

	// Collapsible sections (design B2; ui/fold.go): the
	// canonical full render and its link/anchor/TOC/source
	// maps; cleanContent, links, anchors, toc and srcMap
	// above are the display derivation applyFolds builds
	// from them under the current fold state.
	canonContent string
	canonLines   []string // canonContent split once at install (v2.9.7)
	canonLinks   []docLink
	canonAnchors map[string]int
	canonToc     []tocEntry
	canonSrcMap  []srcRange
	foldables    []foldable
	foldState    map[string]bool
	dispToCanon  []int
	dispKind     []dispLineKind
	canonToDisp  []int
	lineShift    map[int]int
	indicatorCol map[int]int

	// Sidenotes and images (designs B8/B28): canonical
	// tables from the render; pinnedNotes is the session
	// pin set; hoverNote is the marker under the mouse;
	// overlayImage is the image in the overlay frame
	// (v2.8.3), -1 none; overlayZoom is its full-screen
	// centred zoom; overlayPress records a mouse press
	// claimed by the overlay so its release closes it.
	canonNotes   []sideNote
	canonImages  []docImage
	pinnedNotes  map[int]bool
	hoverNote    int
	overlayImage int
	overlayZoom  bool
	overlayPress bool

	// Refresh cache (v2.9.0): the styled+panned content
	// last handed to the viewport, with the inputs that
	// produced it. viewport.SetContent re-wraps every
	// line — ~85 ms on a 22k-line book — so a refresh
	// whose inputs are unchanged (a selection move above
	// all: the selection paints as a View overlay now)
	// skips it entirely.
	refreshKey   refreshInputs
	refreshValid bool
	cleanLines   []string

	// Navbar tabs (design B30): navTab is the showing tab,
	// navFocus where the walk stands in the
	// BACK/HISTORY/CONTENTS/body order. tocSel is the
	// panel selection index within the showing tab.
	navTab   navTabKind
	navFocus navFocusKind
	navWidth int // drag-resized navbar width, 0 = margin rule
	explore  explorerState
	// Per-tab walk selections (v2.12.2): switching tabs
	// keeps each tab's selection; entering from the body
	// lands on the tab's context (current stop/section/
	// document) instead.
	navSelContents int
	navSelExplore  string // explore node ID
	navSelValid    [2]bool
	// navCmd carries an async command (EXPLORE reveal
	// loads) out of the bool-only walk entry points.
	navCmd tea.Cmd
	// pendingExploreContext is the EXPLORE collection
	// context of a document Enter just loaded; the
	// history stop it creates carries it (B34).
	pendingExploreContext string
	// exploreReturn is the EXPLORE section (and row)
	// the walk arrived in the body from, uncommitted
	// (v2.15.1): Left before any body-walk step
	// returns there; the first body-walk step clears
	// it, and thereafter Left beyond the leftmost
	// link enters the TOC. Empty = committed body.
	exploreReturnSection string
	exploreReturnSel     string
	// Tab group cycle last positions (v2.16.1): each
	// EXPLORE section's last row node ID, and the last
	// BACK/FORWARD button stood on.
	sectionSel        map[string]string
	lastBackForward   navFocusKind
	groupMainSel      int
	groupMainSelValid bool

	// Notes sidepanel (design B38; ui/notespanel.go).
	notes notesPanel

	// Passage references (design B41): the followed
	// passage's highlight, a follow awaiting its target
	// render, and the docnote state back returns to.
	refHighlight     *refHighlightState
	pendingRefFollow *pendingRefFollow
	refReturn        *refReturnState

	// Site search (design B32): the detected search form
	// of the current page, the dialog state, and the
	// per-site remembered queries.
	siteSearch    *siteSearchForm
	siteSearchDlg *siteSearchDialog
	// sitePanelEdit is non-nil while the in-page panel
	// box is focused for inline typing (v2.9.9).
	sitePanelEdit *sitePanelEditState
	siteQueries   map[string]string

	watcher *fsnotify.Watcher
}

func newPagerModel(common *commonModel) pagerModel {
	// Init viewport
	vp := viewport.New()
	// R6: no library-supplied bindings; every key is
	// explicit in zogg's table, wheel re-homed in pager.
	vp.KeyMap = viewport.KeyMap{}
	vp.MouseWheelEnabled = false

	linkOn, linkOff, linkUl := utils.LinkTextStyleANSI(common.cfg.GlamourStyle)
	m := pagerModel{
		common:             common,
		linkUnderline:      utils.LinkUnderline(common.cfg.GlamourStyle),
		linkStyleOn:        linkOn,
		linkStyleOff:       linkOff,
		linkStyleUnderline: linkUl,
		state:              pagerStateBrowse,
		viewport:           vp,
		selIdx:             -1,
		histIdx:            -1,
		tocSel:             -1,
		tocSavedSel:        -1,
		tocHover:           -1,
		tocCur:             -2,
		crumbPressIdx:      -1,
		crumbHover:         -1,
		crumbSel:           -1,
		hoverNote:          -1,
		navSelContents:     -1,
		overlayImage:       -1,
		loadState:          &loadTracker{},
		notes:              newNotesPanel(common),
		navWidth:           common.navWidth,
	}
	m.ann.hoverIdx = -1
	m.explore.sortFiles = common.sortFiles
	m.explore.sortJoplin = common.sortJoplin
	m.explore.sortBookmarks = common.sortBookmarks
	m.explore.lastBookmarkFolder = common.lastBookmarkFolder
	if bookmarksEnabled(common.cfg) {
		m.ensureBookmarks()
	}
	m.initWatcher()
	return m
}

func (m *pagerModel) setSize(w, h int) {
	m.viewport.SetWidth(w)
	// The breadcrumb bar (design B12) takes a row when it is
	// present, and a blank row under it before the text
	// (v2.1.1); both come out of the text viewport. The TOC
	// panel is painted one row taller than the viewport while
	// the bar shows, so its height is unaffected.
	m.viewport.SetHeight(h - statusBarHeight - m.topChromeHeight())

}

// applyBreadcrumbSize re-derives the viewport height after a
// change that can show or hide the breadcrumb bar — a render
// installing fresh headings, entering or leaving source view
// (design B12) — so the bar's row is taken or returned at once.
func (m *pagerModel) applyBreadcrumbSize() {
	if m.common != nil && m.common.height > 0 {
		m.setSize(m.common.width, m.common.height)
	}
}

type pagerStatusMessage struct {
	message string
	isError bool
}

// Perform stuff that needs to happen after a successful markdown stash. Note
// that the returned command should be sent back the through the pager
// update function.
func (m *pagerModel) showStatusMessage(msg pagerStatusMessage) tea.Cmd {
	// Show a success message to the user
	m.state = pagerStateStatusMessage
	m.statusMessage = msg.message
	if m.statusMessageTimer != nil {
		m.statusMessageTimer.Stop()
	}
	m.statusMessageTimer = time.NewTimer(statusMessageTimeout)

	return waitForStatusMessageTimeout(pagerContext, m.statusMessageTimer)
}

func (m *pagerModel) unload() {
	log.Debug("unload")
	m.flushNotes()
	// Persist the session before the view state is torn down, so
	// quitting from the file browser still resumes here (B11).
	m.saveSession()
	m.help = nil
	if m.statusMessageTimer != nil {
		m.statusMessageTimer.Stop()
	}
	m.state = pagerStateBrowse
	m.viewport.SetContent("")
	m.viewport.SetYOffset(0)
	m.selIdx = -1
	m.links = nil
	m.tsel = textSel{}
	m.cleanContent = ""
	m.canonContent = ""
	m.canonLines = nil
	m.canonLinks = nil
	m.canonAnchors = nil
	m.canonToc = nil
	m.canonSrcMap = nil
	m.foldables = nil
	m.foldState = nil
	m.dispToCanon = nil
	m.canonToDisp = nil
	m.hoff = 0
	m.maxLineWidth = 0
	m.toc = nil
	m.margin = 0
	m.resetTocPanel()
	m.remoteBase = ""
	m.pendingRemoteResume = ""
	m.pendingAnchor = ""
	m.pendingAnchorPath = ""
	m.pendingRestore = nil
	// Leaving the pager cancels any load still in flight, so
	// its result cannot resurrect the document over the
	// listing (v1.10.0); source view does not survive either.
	m.loads().cancelAll()
	m.sourceView = false
	m.sourceContent = ""
	m.sourceViewLines = nil
	m.sourceViewWrap = nil
	m.savedView = nil
	m.saveAs = nil
	m.siteSearchDlg = nil
	m.sitePanelEdit = nil
	m.refreshValid = false
	m.cleanLines = nil
	m.search = nil // leaving clears it; the string is kept (B15)
	m.unwatchFile()
}

// onContentRendered installs a freshly rendered document: it maintains
// the history stack, preserves the selection when the link table is
// unchanged, and applies any pending anchor jump or history restore.
func (m *pagerModel) onContentRendered(msg contentRenderedMsg) tea.Cmd {
	// Renders run concurrently and can finish out of order. A result
	// rendered for a different viewport width than the current one is
	// stale: the initial render, issued before the first size message,
	// is rendered at width 0, and a resize during a slow render has
	// the same effect. The size message that set the current width
	// already issued a fresh render, so dropping the stale result
	// loses nothing — installing it was what left direct-loaded
	// documents stuck with the width-0 rendering (unwrapped first
	// segment, continuation segments one column wide).
	if msg.width != m.bodyAreaWidth() {
		log.Debug("dropping stale render", "renderedWidth", msg.width, "viewportWidth", m.bodyAreaWidth())
		return nil
	}

	path := m.currentDocument.localPath
	note := m.currentDocument.Note
	navigated := m.histIdx >= 0 && path != m.renderedPath
	firstRender := m.renderedPath == ""

	if m.pendingSession != nil && (m.pendingRestore != nil ||
		m.pendingSession.Index >= len(m.pendingSession.Stops) ||
		(!m.pendingAppend && m.pendingSession.Stops[m.pendingSession.Index].Path != path)) {
		// A session that cannot be adopted by this render (a
		// history restore is already in flight, or it names a
		// different document) is dropped, not retried on every
		// render.
		m.pendingSession = nil
		m.pendingAppend = false
	}
	if m.pendingSession != nil {
		// Resume start (design B11): adopt the saved history stack
		// wholesale, and restore the current stop through the usual
		// restore path below. An explicit document/URL start
		// (v2.9.8) adopts the stack up to the saved index —
		// forward stops truncate, as on in-session navigation —
		// and appends the loaded document, unless it is the saved
		// current stop, which is restored without a duplicate; a
		// fragment on it appends its own anchor stop.
		sess := m.pendingSession
		appendStart := m.pendingAppend
		m.pendingSession = nil
		m.pendingAppend = false
		stops := sess.Stops
		if appendStart {
			stops = stops[:sess.Index+1]
		}
		m.hist = m.hist[:0]
		for _, stop := range stops {
			m.hist = append(m.hist, histEntry{
				path: stop.Path, note: stop.Note, yoff: stop.Yoff, sel: stop.Sel, hoff: stop.Hoff, anchor: stop.Anchor, anchorSlug: stop.AnchorSlug, folds: stop.Folds, title: stop.Title, context: stop.Context,
			})
		}
		m.histIdx = sess.Index
		switch {
		case !appendStart:
			m.trimHistory()
			cur := m.hist[m.histIdx]
			m.pendingRestore = &cur
		case sameDocPath(m.hist[m.histIdx].path, path) && m.pendingAnchor == "":
			// Reopening the saved current document: no
			// duplicate stop; its saved position restores.
			m.hist[m.histIdx].path = path
			m.hist[m.histIdx].note = note
			m.trimHistory()
			cur := m.hist[m.histIdx]
			m.pendingRestore = &cur
		default:
			m.hist = append(m.hist, histEntry{path: path, note: note, title: documentTitle(m.currentDocument)})
			m.histIdx++
			m.trimHistory()
		}
	} else if m.pendingRestore == nil && !(path == "" && m.renderedPath == "") {
		switch {
		case m.histIdx < 0:
			m.hist = []histEntry{{path: path, note: note, title: documentTitle(m.currentDocument), context: m.pendingExploreContext}}
			m.histIdx = 0
		case path != m.renderedPath:
			m.captureCurrentEntry()
			m.hist = append(m.hist[:m.histIdx+1], histEntry{path: path, note: note, title: documentTitle(m.currentDocument), context: m.pendingExploreContext})
			m.histIdx++
			m.trimHistory()
		}
	}
	m.renderedPath = path
	m.renderedNote = note
	m.siteSearch = m.currentDocument.searchForm
	if navigated || firstRender {
		m.sitePanelEdit = nil
	}

	if !linksEqual(m.canonLinks, msg.links) {
		m.selIdx = -1
		if m.savedView != nil {
			m.savedView.selIdx = -1
		}
	}
	// Collapsible sections (design B2): the render is the
	// canonical full document; the display derivation is
	// built by applyFolds below. Fold state comes from the
	// restore stop, else the persisted folds when
	// persist_folds is on, else defaults on a navigation;
	// a same-document re-render keeps the live state.
	switch {
	case m.pendingRestore != nil && m.pendingRestore.path == path:
		m.foldState = copyFolds(m.pendingRestore.folds)
	case navigated || firstRender:
		m.foldState = nil
		if m.common.cfg.PersistFolds && m.common.persistedFolds != nil {
			m.foldState = copyFolds(m.common.persistedFolds[path])
		}
	}
	m.canonContent = msg.content
	m.canonLines = strings.Split(msg.content, "\n")
	m.canonLinks = msg.links
	m.canonAnchors = msg.anchors
	m.canonToc = msg.headings
	m.canonSrcMap = msg.srcMap
	m.canonNotes = msg.notes
	m.canonImages = msg.images
	if navigated || firstRender {
		m.pinnedNotes = nil
		if m.common.cfg.Sidenotes == "pinned" {
			m.pinnedNotes = map[int]bool{}
			for i := range m.canonNotes {
				m.pinnedNotes[i] = true
			}
		}
		m.closeImageOverlay()
	}
	m.srcLines = msg.srcLines
	m.margin = msg.margin
	m.foldables = m.buildFoldables(msg.details, msg.paragraphs)
	sourceMaxWidth := m.maxLineWidth
	m.applyFolds()
	if m.sourceView && m.savedView != nil {
		// applyFolds set the rendered display width; the
		// live pan range is the source view's (B19).
		m.savedView.maxLineWidth = m.maxLineWidth
		m.maxLineWidth = sourceMaxWidth
	}
	// Leaving the document clears the active search (design
	// B15); a same-document re-render (reload, resize)
	// recomputes its occurrences against the fresh text.
	if navigated {
		m.search = nil
	} else if m.search != nil && !m.search.source {
		m.recomputeSearch()
	}
	if !m.sourceView {
		m.tsel = textSel{} // a fresh page drops any text selection
	}
	// The table-of-contents panel (design B1) takes the new
	// document's headings and margin. A navigation resets the
	// panel state to the space rule; a reload or resize of the
	// same document keeps the reader's manual choice.
	m.tocHover = -1 // the entries are a fresh render's (design B1, v1.9.2)
	m.crumbHover = -1
	// The breadcrumb bar's presence follows the headings
	// (design B12): take or return its row.
	m.applyBreadcrumbSize()
	if navigated {
		m.resetTocPanel()
	}
	if m.navTab == navTabContents && m.tocSel >= len(m.toc) {
		m.tocSel = -1
		m.navFocus = navFocusBody
	}
	if m.tocSel >= 0 && !m.tocOpen() && m.navFocus != navFocusExplore {
		// The panel closed under the walk — a resize's space
		// rule re-evaluating, not a navigation (those reset the
		// panel above): the strip never holds a selection, so
		// the walk returns to the text, restoring the selection
		// it held when it entered (design B1, v1.9.2).
		m.tocSel = -1
		m.restoreTocSelection()
	}
	if m.selIdx >= len(m.links) {
		m.selIdx = -1
	}
	// The horizontal offset (design B9): a restore applies the
	// stop's remembered offset in the block below; a newly opened
	// document starts unpanned; a reload or resize of the same
	// document keeps the live offset, clamped to the new content.
	// A resize render landing under source view updates the
	// saved rendered width, not the source's pan range (B19).
	if m.pendingRestore == nil && navigated {
		m.hoff = 0
	}
	m.clampHoff()
	m.refreshContent()

	// A resize render of the previous document can land while
	// a restore or anchor load is still in flight; the pending
	// state belongs to the target document and survives it.
	hadRestore := m.pendingRestore != nil && m.pendingRestore.path == path
	if hadRestore {
		pr := m.pendingRestore
		m.pendingRestore = nil
		m.selIdx = -1
		if pr.sel >= 0 && pr.sel < len(m.links) {
			m.selIdx = pr.sel
		}
		m.hoff = pr.hoff
		m.clampHoff()
		if pr.anchor && m.selIdx < 0 {
			// The arrival selection is a fresh selection act:
			// pan to it if it falls outside the window.
			m.selectFirstLinkAt(pr.yoff)
			m.ensureSelectionVisibleX()
		} else if m.selIdx >= 0 && !m.linkVisibleX(m.selIdx) {
			// The remembered offset wins over a stored
			// selection that no longer falls inside the
			// horizontal window — the pair is consistent
			// when captured, but a narrower terminal can
			// part them.
			m.selIdx = -1
		}
		m.refreshContent()
		m.viewport.SetYOffset(pr.yoff)
	}
	if m.pendingAnchor != "" && (navigated || firstRender || hadRestore || path == m.pendingAnchorPath) {
		slug := m.pendingAnchor
		m.pendingAnchor = ""
		m.pendingAnchorPath = ""
		if canonLine, ok := m.anchorCanonLine(slug); ok {
			// Navigation into folded content reveals it (B2).
			m.revealCanonLine(canonLine)
			line := m.canonToDisp[canonLine]
			if line < 0 {
				line = 0
			}
			switch {
			case navigated || firstRender:
				// A cross-file anchor follow (or a URL
				// argument with a fragment, v2.7.6): the stop just created
				// for the target file is the anchor stop, with the
				// anchor's position — not a plain stop at offset 0
				// with the anchor applied to the view only (B6).
				if m.histIdx >= 0 && m.histIdx < len(m.hist) {
					m.hist[m.histIdx].yoff = line
					m.hist[m.histIdx].anchor = true
					m.hist[m.histIdx].anchorSlug = slug
				}
				m.viewport.SetYOffset(line)
			case hadRestore:
				m.viewport.SetYOffset(line)
			default:
				// A follow to an anchor in the same file, named by
				// filename: its own anchor stop, exactly like an
				// in-document anchor jump (B6).
				if line != m.viewport.YOffset() {
					m.captureCurrentEntry()
					m.hist = append(m.hist[:m.histIdx+1], histEntry{
						path: path, note: note, yoff: line, sel: -1, hoff: m.hoff, anchor: true, anchorSlug: slug,
					})
					m.histIdx++
					m.trimHistory()
				}
				m.viewport.SetYOffset(line)
			}
		}
	} else if (navigated || firstRender) && !hadRestore {
		// A fresh navigation (link follow, a document
		// opened from Explorer/Open, a command-line
		// start) restores the document's remembered
		// scroll position (v2.13.4), clamped by the
		// viewport if the document changed; an explicit
		// anchor or reference follow above overrides it,
		// and a history restore keeps its stop's own
		// position. Reloads of the same document keep
		// their live offset.
		m.viewport.SetYOffset(m.savedScroll(path))
	}

	// The view is settled: anchor the table-of-contents panel to
	// it (design B1).
	m.syncTocPanel()
	m.pendingExploreContext = ""
	// Passage-reference highlight (design B41): applies
	// when the follow's target render lands; any other
	// navigation clears it — it persists until then.
	var refStatusCmd tea.Cmd
	if m.pendingRefFollow != nil && path == m.pendingRefFollow.targetPath {
		hl := m.pendingRefFollow.highlight
		m.pendingRefFollow = nil
		m.applyRefHighlight(hl)
		if hl.snapshot {
			refStatusCmd = m.showStatusMessage(pagerStatusMessage{
				"Snapshot view — source changed", false})
		}
	} else if navigated {
		m.refHighlight = nil
		m.pendingRefFollow = nil
	} else if m.refHighlight != nil {
		// Same-document re-render (resize, panel
		// geometry): the exact highlight spans recompute
		// against the fresh rendering (v2.13.3).
		m.refHighlight.spans = m.computeRefSpans(m.refHighlight)
	}

	// Fold the document into the notes state (design
	// B38/B34): load its note, flag a changed source,
	// offer reattach for a moved/redirected one.
	cmd := tea.Batch(m.syncNotesForDocument(), m.loadAnnotationsCmd())
	if hadRestore || navigated {
		m.applyRefReturn()
	}
	// A render landing under BREADCRUMBS or MAIN focus —
	// navigation syncing a remembered docnote open, a
	// resize's fresh margin — closes any panel covering
	// the main text (v2.16.4).
	if o := m.owner(); o == ownerBody || o == ownerBreadcrumbs {
		m.closeOverlappingPanels()
	}

	// The rendered state is settled: persist the session (B11).
	m.saveSession()
	if refStatusCmd != nil {
		return tea.Batch(cmd, refStatusCmd)
	}
	return cmd
}

func linksEqual(a, b []docLink) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].text != b[i].text || a[i].dest != b[i].dest {
			return false
		}
	}
	return true
}

// refreshContent pushes the current content into the viewport — links
// underlined, the selected link additionally in reverse video, and
// any text selection in reverse video — preserving the scroll
// offset. Link and selection fragments are applied in a single pass:
// both sets of offsets address the clean content.
// refreshInputs are the inputs refreshContent's output
// depends on, selection excluded (v2.9.0).
type refreshInputs struct {
	content    string
	sourceView bool
	hoff       int
	vw         int
	searchQ    string
	searchCur  int
	searchOcc  int
}

func (m *pagerModel) refreshInputs() refreshInputs {
	in := refreshInputs{
		hoff: m.hoff, vw: m.viewport.Width(),
		sourceView: m.sourceView, searchCur: -1,
	}
	if m.sourceView {
		in.content = m.sourceContent
	} else {
		in.content = m.cleanContent
	}
	if m.search != nil {
		in.searchQ = m.search.query
		in.searchCur = m.search.cur
		in.searchOcc = len(m.search.occ)
	}
	return in
}

func (m *pagerModel) refreshContent() {
	// Cache (v2.9.0): unchanged inputs skip the restyle,
	// the pan and above all viewport.SetContent, which
	// re-wraps every line of a book-size document on
	// every keypress. The link selection is not an input:
	// it paints as an overlay in View (paintSelection).
	in := m.refreshInputs()
	if m.refreshValid && in == m.refreshKey {
		return
	}
	m.refreshKey = in
	m.refreshValid = true
	if m.sourceView {
		// View source (design B19): verbatim lines wrapped
		// to the text width (v2.4.8) through the same pan
		// transform. No link styling — links describe the
		// rendering. Search highlights (design B15) apply;
		// the text selection paints as a View overlay
		// (v2.9.7), over search as before.
		s := m.sourceContent
		var styled []fragStyle
		if m.search != nil {
			styled = append(styled, m.searchFragStyles(buildPlainMap(s))...)
		}
		if len(styled) > 0 {
			s = applyFragStyles(s, styled)
		}
		y := m.viewport.YOffset()
		m.viewport.SetContent(m.applyPan(s))
		m.viewport.SetYOffset(y)
		return
	}
	s := m.cleanContent
	var styled []fragStyle
	if len(m.links) > 0 {
		// No selection in the base styling: paintSelection
		// overlays it per frame (v2.9.0).
		styled = append(styled, linkFragStyles(m.links, -1, m.linkUnderline)...)
	}
	// Search occurrences (design B15) paint under the text
	// selection overlay (v2.9.7), which wins visually
	// where they overlap.
	if m.search != nil {
		styled = append(styled, m.searchFragStyles(buildPlainMap(m.cleanContent))...)
	}
	if len(styled) > 0 {
		s = applyFragStyles(s, styled)
	}
	// The pan transform is the last step: it shifts the styled
	// content by the horizontal offset and clips it to the
	// viewport (design B9). The status bar is painted separately
	// and never shifts.
	s = m.applyPan(s)
	y := m.viewport.YOffset()
	m.viewport.SetContent(s)
	m.viewport.SetYOffset(y)
}

// linkReport reports whether a link is enabled-with-
// report (v2.16.5 ruling 6): a broken passage reference,
// or an external link shell mode cannot open. It stays
// walkable/clickable; Enter/click reports why.
func (m *pagerModel) linkReport(l docLink) bool {
	switch l.kind {
	case kindDocRef:
		ref, ok := parseDocRefLine(strings.TrimPrefix(l.dest, "zoggref:"))
		if !ok {
			return true
		}
		return m.resolveDocRef(ref).broken != ""
	case kindExternal:
		if m.common == nil || !m.common.cfg.ShellMode {
			return false
		}
		return !isRemoteURL(l.dest) || !m.common.cfg.webAllowed()
	}
	return false
}

// paintLinkState overlays one body link in its element
// state (v2.16.5 grammar) on the painted viewport lines.
// Annotation segments paint in paintAnnotations.
func (m pagerModel) paintLinkState(content string, idx int, st gramState) string {
	if m.sourceView || idx < 0 || idx >= len(m.links) {
		return content
	}
	link := m.links[idx]
	if link.kind == kindAnnotation {
		return content
	}
	st.report = link.report
	top := m.viewport.YOffset()
	rowBase := m.topChromeHeight()
	lines := strings.Split(content, "\n")
	cleanLines := m.cleanLines
	for _, f := range link.frags {
		row := rowBase + f.line - top
		if row < 0 || row >= len(lines) || f.line < 0 || f.line >= len(cleanLines) {
			continue
		}
		x0, x1 := f.cstart-m.hoff, f.cend-m.hoff
		if link.kind == kindSiteSearch {
			// Style only the field text area, never
			// the pill frame (v2.9.10 bleed fix).
			x0 += 2
			x1 -= 2
		}
		if x1 <= 0 || x0 >= m.viewport.Width() || x1 <= m.tocOcclusion() {
			continue
		}
		text := cellSlice(buildPlainMap(cleanLines[f.line]).plain,
			max(x0+m.hoff, 0), max(x1+m.hoff, 0))
		if link.kind == kindFold {
			text = link.foldGlyph
			x1 = x0 + runewidth.StringWidth(text)
		}
		if x0 < 0 {
			text = cellSlice(text, -x0, runewidth.StringWidth(text))
			x0 = 0
		}
		on, off := gramStyle(st)
		if link.kind == kindSiteSearch && !st.walk {
			// Hover/remembered on the input background
			// (ruling 5); walk is bold inverse.
			on = m.inputBgOn() + on
			off += inputBgOff
		}
		if m.linkUnderline && link.kind != kindFold &&
			link.kind != kindSiteSearch &&
			!strings.Contains(on, "\x1b[4m") &&
			!strings.Contains(on, "1;4m") {
			// The stylesheet rest underline joins walk
			// and hover; remembered/current already
			// carries the full underline.
			on += "\x1b[4m"
			off = "\x1b[24m" + off
		}
		lines[row] = replaceCells(lines[row], x0, x1, on+text+off)
	}
	return strings.Join(lines, "\n")
}

// paintSelection overlays the selected link in its state
// (v2.16.5): bold inverse while the body owns the walk,
// underlined only while remembered, bold+underline when
// hovered while remembered.
func (m pagerModel) paintSelection(content string) string {
	if m.selIdx < 0 {
		return content
	}
	st := gramState{hover: m.linkHoverPlus-1 == m.selIdx}
	if m.owner() == ownerBody {
		st.walk = true
	} else {
		st.current = true
	}
	return m.paintLinkState(content, m.selIdx, st)
}

// paintLinkHover overlays the body link under the mouse
// bold (v2.16.5 ruling 7), moving neither focus nor
// selection. The selected link's hover is paintSelection's.
func (m pagerModel) paintLinkHover(content string) string {
	idx := m.linkHoverPlus - 1
	if idx < 0 || idx == m.selIdx {
		return content
	}
	return m.paintLinkState(content, idx, gramState{hover: true})
}

// handleLinkClick follows the link at screen cell (x, y), if there is
// one, and reports whether the click was consumed.
func (m *pagerModel) handleLinkClick(x, y int) (tea.Cmd, bool) {
	if m.sourceView {
		return nil, false // no links in the source (B19)
	}
	idx := m.linkAt(x, y)
	if idx < 0 {
		return nil, false
	}
	m.selIdx = idx
	fit := m.focusBody() // click moves focus and acts (R7)
	m.tocSel = -1        // the walk is in the text now (design B1)
	if cmd, ok := m.followSelected(); ok {
		return tea.Batch(fit, cmd), true
	}
	m.refreshContent()
	return fit, true
}

// linkAt returns the index of the link whose fragment covers the
// screen cell (x, y), or -1. Screen row y maps to content line
// y + viewport.YOffset() (the viewport starts at screen row 0); x is
// a screen cell column, which the horizontal pan offset shifts
// into the rendered line's cell column, margin included.
func (m *pagerModel) linkAt(x, y int) int {
	if y < 0 || y >= m.viewport.Height() {
		return -1
	}
	x += m.hoff
	line := m.viewport.YOffset() + y
	for i, l := range m.links {
		for _, f := range l.frags {
			if f.line == line && x >= f.cstart && x < f.cend {
				return i
			}
		}
	}
	return -1
}

// pruneSelection clears the selection when the selected link has scrolled
// off the current page.
func (m *pagerModel) pruneSelection() {
	if m.selIdx < 0 || m.selIdx >= len(m.links) {
		return
	}
	top := m.viewport.YOffset()
	if !m.links[m.selIdx].visibleIn(top, top+m.viewport.Height()) {
		m.selIdx = -1
		m.refreshContent()
	}
}

// linkDir is a direction for positional link navigation.
type linkDir int

const (
	dirUp linkDir = iota
	dirDown
	dirLeft
	dirRight
)

// moveLink moves the link selection positionally (design F1): down goes
// to the nearest link below the current one, right to the next link to
// the right on the same line, and so on — page-local, only links visible
// on the current page participate. It returns false when the document
// has no links at all, letting the key fall through to ordinary
// scrolling.
//
// With no selection, down selects the first visible link and up the
// last; right pans the text area instead (design B9 — it never
// selects), and left pans while the text can still move left,
// entering the table-of-contents panel only at the pan's left
// limit (v1.9.3). Down or up with no further link in that
// direction line-scrolls instead (the reading-flow falloff);
// left or right with no link left on the selected link's line
// pans or — at the pan's left limit — enters the panel, on the
// same pattern. A move that selects a link outside the
// horizontal window pans the minimum amount that brings its
// fragment into view.
//
// The table-of-contents panel's entries are walk stops too
// (design B1): a selection in the panel moves within it, and
// left from the text enters the panel — expanding it first when
// it is collapsed — once the pan is at its left limit. Pan has
// priority (v1.9.3): under the v1.9.1 order (panel before pan)
// a rightward pan could never be undone by keyboard, since
// right pans only rightward.
func (m *pagerModel) moveLink(dir linkDir) bool {
	if m.navFocus != navFocusBody &&
		m.navFocus != navFocusBreadcrumbs &&
		m.navFocus != navFocusDocnoteTitle && m.tocOpen() {
		return m.moveNavSelection(dir)
	}
	// Any body-walk step but the Left that exits
	// commits the body (v2.15.1): Down/Up/Right here,
	// Left when it moves within the line or pans
	// below. Left beyond the leftmost link is the
	// exit enterTocPanel arbitrates.
	if dir != dirLeft {
		m.commitBodyWalk()
	}
	if len(m.links) == 0 {
		// No links to walk: left enters the panel when the
		// document has one — but only at the pan's left limit:
		// while the text can still pan left, the key pans
		// instead and falls through to the caller (v1.9.3).
		if dir == dirLeft && m.navAvailable() && m.hoff == 0 {
			m.enterTocPanel()
			return true
		}
		if dir == dirRight && m.notes.sidebar.open {
			m.focusNotesEditor()
			return true
		}
		return false
	}
	top := m.viewport.YOffset()
	bottom := top + m.viewport.Height()
	visible := func(i int) bool { return m.links[i].visibleIn(top, bottom) }

	sel := m.selIdx
	if sel < 0 || sel >= len(m.links) || !visible(sel) {
		// No live selection: down/up enter the page's links;
		// left pans, entering the panel only at the pan's
		// left limit; right pans (design B9).
		switch dir {
		case dirDown:
			for j := range m.links {
				if visible(j) {
					m.selIdx = j
					m.ensureSelectionVisibleX()
					m.refreshContent()
					return true
				}
			}
			return false
		case dirUp:
			for j := len(m.links) - 1; j >= 0; j-- {
				if visible(j) {
					m.selIdx = j
					m.ensureSelectionVisibleX()
					m.refreshContent()
					return true
				}
			}
			return false
		case dirLeft:
			// Pan has priority: the panel is entered only at
			// the pan's left limit (v1.9.3).
			if m.hoff == 0 && m.navAvailable() {
				m.enterTocPanel()
			} else {
				m.commitBodyWalk()
				m.panStep(dir)
			}
			return true
		default:
			if m.notes.sidebar.open && m.hoff >= m.maxHoff() {
				m.focusNotesEditor()
			} else {
				m.panStep(dir)
			}
			return true
		}
	}

	cur := m.links[sel]
	best := -1
	bestScore := [3]int{}
	for j, l := range m.links {
		if j == sel || !visible(j) {
			continue
		}
		var score [3]int
		switch dir {
		case dirDown:
			if l.line <= cur.line {
				continue
			}
			score = [3]int{l.line - cur.line, abs(l.col - cur.col), l.col}
		case dirUp:
			if l.line >= cur.line {
				continue
			}
			score = [3]int{cur.line - l.line, abs(l.col - cur.col), l.col}
		case dirRight:
			if l.line != cur.line || l.col <= cur.col {
				continue
			}
			score = [3]int{l.col - cur.col, 0, 0}
		case dirLeft:
			if l.line != cur.line || l.col >= cur.col {
				continue
			}
			score = [3]int{cur.col - l.col, 0, 0}
		}
		if best < 0 || scoreLess(score, bestScore) {
			best, bestScore = j, score
		}
	}
	if best >= 0 {
		m.commitBodyWalk()
		m.selIdx = best
		m.ensureSelectionVisibleX()
		m.refreshContent()
		return true
	}
	switch dir {
	case dirDown:
		m.viewport.ScrollDown(1)
		m.pruneSelection()
		m.syncTocPanel()
	case dirUp:
		m.viewport.ScrollUp(1)
		m.pruneSelection()
		m.syncTocPanel()
	case dirLeft:
		// No link further left on this line: the key pans
		// while the text can still move left, and the walk
		// enters the table-of-contents panel only at the
		// pan's left limit (design B1; v1.9.3 — a collapsed
		// panel expands to admit it); at the limit in a
		// document without a panel the pan is a no-op
		// (design B9).
		if m.hoff == 0 && m.navAvailable() {
			m.enterTocPanel()
		} else {
			m.commitBodyWalk()
			m.panStep(dir)
		}
	case dirRight:
		// Rightmost walk stop (R11): into the open docnote
		// editor; Right never opens a closed panel.
		if m.notes.sidebar.open {
			m.focusNotesEditor()
		} else {
			m.panStep(dir)
		}
	}
	return true
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func scoreLess(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// captureCurrentEntry records the live view state into the current
// history entry.
func (m *pagerModel) captureCurrentEntry() {
	if m.histIdx >= 0 && m.histIdx < len(m.hist) {
		e := histEntry{
			path:       m.renderedPath,
			title:      m.hist[m.histIdx].title,
			note:       m.renderedNote,
			context:    m.hist[m.histIdx].context,
			yoff:       m.viewport.YOffset(),
			sel:        m.selIdx,
			hoff:       m.hoff,
			anchor:     m.hist[m.histIdx].anchor,
			anchorSlug: m.hist[m.histIdx].anchorSlug,
			folds:      copyFolds(m.foldState),
		}
		if m.currentDocument.localPath == m.renderedPath {
			e.title = documentTitle(m.currentDocument)
		}
		if m.sourceView && m.savedView != nil {
			// The stop describes the rendered view, not the
			// source scrolling over it (design B19).
			e.yoff = m.savedView.yoff
			e.sel = m.savedView.selIdx
			e.hoff = m.savedView.hoff
		}
		m.hist[m.histIdx] = e
	}
	m.recordScroll()
}

// followSelected follows the selected link (design F1). The second return
// value reports whether the key was consumed.
func (m *pagerModel) followSelected() (tea.Cmd, bool) {
	if m.selIdx < 0 || m.selIdx >= len(m.links) {
		return nil, false
	}
	link := m.links[m.selIdx]
	if link.kind == kindSiteSearch {
		// Enter/click focuses the box for inline typing
		// (v2.9.9); `S` opens the dialog.
		return m.enterSitePanelEdit(), true
	}
	if link.kind == kindDocRef {
		ref, ok := parseDocRefLine(strings.TrimPrefix(link.dest, "zoggref:"))
		if !ok {
			return m.showStatusMessage(pagerStatusMessage{
				"Broken reference: malformed reference", true}), true
		}
		return m.followDocRef(ref), true
	}
	if link.kind == kindDocRefLive {
		return m.followDocRefLive(link.dest)
	}
	if link.kind == kindAnnotation {
		return m.annEnter(), true
	}
	if id, ok := parseHypID(link.dest); ok {
		// hypothes.is reference link (design B46):
		// resolve to the passage, not the web page.
		return m.followHypReference(id), true
	}
	if link.kind == kindNote {
		return m.followNote(link)
	}
	if link.kind == kindImage {
		return m.followImage(link)
	}
	if link.kind == kindFold {
		// Enter on a fold indicator toggles it (design B2).
		// Folding shrinks the content; force a full repaint
		// or the renderer's line diff leaves stale rows
		// where the hidden lines were (v2.5.1, PTY-found).
		m.toggleFold(link.foldKey)
		return tea.ClearScreen, true
	}
	if cmd, ok := m.followJoplinLink(link); ok {
		return cmd, true
	}
	if m.remoteBase != "" {
		return m.followFromRemote(link)
	}
	switch link.kind {
	case kindExternal:
		// http(s) destinations load into the pager (design B3);
		// every other scheme keeps the OS-opener behaviour.
		if isRemoteURL(link.dest) {
			return m.followWebLink(link.dest)
		}
		if m.common.cfg.ShellMode {
			// OS-opener hand-offs are inert in shell mode
			// (design B17).
			return m.showStatusMessage(pagerStatusMessage{"Cannot open " + link.dest + " in shell mode", true}), true
		}
		if err := openExternal(link.dest); err != nil {
			return m.showStatusMessage(pagerStatusMessage{"Cannot open " + link.dest, true}), true
		}
		return nil, true
	case kindAnchor:
		return m.jumpToAnchor(strings.TrimPrefix(link.dest, "#"))
	default: // kindFile
		if m.currentDocument.joplinID != "" {
			return m.showStatusMessage(pagerStatusMessage{"Cannot open " + link.dest + " from a Joplin note", true}), true
		}
		pathPart, frag := splitFragment(link.dest)
		if pathPart == "" {
			return m.jumpToAnchor(frag)
		}
		target := pathPart
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(m.currentDocument.localPath), pathPart)
		}
		target = filepath.Clean(target)
		if !m.common.cfg.servedPath(target) {
			// Outside the shell root (design B17): the link
			// does not resolve.
			return m.showStatusMessage(pagerStatusMessage{"Cannot open " + link.dest, true}), true
		}
		info, err := os.Stat(target)
		if err != nil || info.IsDir() ||
			(!utils.IsMarkdownFile(target) && !isHTMLPath(target)) {
			return m.showStatusMessage(pagerStatusMessage{"Cannot open " + link.dest, true}), true
		}
		if frag != "" {
			m.pendingAnchor = frag
			m.pendingAnchorPath = target
		}
		return m.openFileCmd(target, stripAbsolutePath(target, m.common.cwd)), true
	}
}

// remoteCache returns the session's remote-document cache,
// creating it on first use. It hangs off the common model so it
// outlives any one document.
func (m *pagerModel) remoteCache() *webCache {
	if m.common.webCache == nil {
		m.common.webCache = newWebCache()
	}
	return m.common.webCache
}

// openRemoteCmd loads a remote document (design B3): cache-first
// unless bypass is set (reload). The command returns openDocMsg
// on success, webLoadFailedMsg on failure, and webExternalMsg
// when the target is HTML and no converter is configured. The
// load is tracked for the status-bar spinner, and Esc cancels
// it through its context (v1.10.0).
func (m *pagerModel) openRemoteCmd(rawURL string, bypassCache bool) tea.Cmd {
	cfg := m.common.cfg
	cache := m.remoteCache()
	ctx, cancel := context.WithCancel(context.Background())
	l, tick := m.beginLoad(loadWeb, "Loading "+rawURL, cancel)
	id := l.id
	load := func() tea.Msg {
		res := loadRemoteDocumentCtx(ctx, cfg, cache, rawURL, bypassCache)
		switch {
		case res.external != "":
			return webExternalMsg{url: res.external, loadID: id}
		case res.err != nil:
			return webLoadFailedMsg{url: rawURL, err: res.err, loadID: id}
		default:
			return openDocMsg{md: res.md, loadID: id}
		}
	}
	return tea.Batch(tick, load)
}

// followWebLink follows an http(s) destination into the pager
// (design B3). A fragment on the destination lands through the
// pending-anchor machinery, as a cross-file follow does.
func (m *pagerModel) followWebLink(dest string) (tea.Cmd, bool) {
	if !m.common.cfg.webAllowed() {
		// Web fetching is off in shell mode unless shell_web
		// enables it (design B17).
		return m.showStatusMessage(pagerStatusMessage{"Web fetching is disabled in shell mode", true}), true
	}
	pathPart, frag := splitFragment(dest)
	if frag != "" {
		m.pendingAnchor = frag
		m.pendingAnchorPath = pathPart
	}
	return m.openRemoteCmd(pathPart, false), true
}

// followFromRemote follows a link inside a remote document
// (design B3). http(s) destinations load as usual; relative
// destinations resolve against the document's base URL at follow
// time (Q2 — the converted source is never rewritten); a
// destination that cannot resolve against the base — a file:
// URL above all — is inert, so a converted page is never a route
// into the reader's filesystem (Q10). Other schemes (mailto:)
// keep the OS-opener behaviour they have in local documents.
func (m *pagerModel) followFromRemote(link docLink) (tea.Cmd, bool) {
	dest := link.dest
	if link.kind == kindAnchor {
		return m.jumpToAnchor(strings.TrimPrefix(dest, "#"))
	}
	if schemeRe.MatchString(dest) {
		switch {
		case isRemoteURL(dest):
			// A same-document hash link, spelled as the
			// page's own absolute URL plus fragment
			// (v2.7.5: IEP's table of contents), jumps in
			// place instead of reloading the page.
			if pathPart, frag := splitFragment(dest); frag != "" &&
				(pathPart == m.remoteBase || pathPart == m.renderedPath) {
				return m.jumpToAnchor(frag)
			}
			return m.followWebLink(dest)
		case strings.HasPrefix(strings.ToLower(dest), "file:"):
			return m.showStatusMessage(pagerStatusMessage{
				"Cannot open " + dest + " from a remote document", true,
			}), true
		default:
			if m.common.cfg.ShellMode {
				return m.showStatusMessage(pagerStatusMessage{"Cannot open " + dest + " in shell mode", true}), true
			}
			if err := openExternal(dest); err != nil {
				return m.showStatusMessage(pagerStatusMessage{"Cannot open " + dest, true}), true
			}
			return nil, true
		}
	}
	pathPart, frag := splitFragment(dest)
	if pathPart == "" {
		return m.jumpToAnchor(frag)
	}
	inert := func() (tea.Cmd, bool) {
		return m.showStatusMessage(pagerStatusMessage{
			"Cannot open " + dest + " from a remote document", true,
		}), true
	}
	base, err := url.Parse(m.remoteBase)
	if err != nil {
		return inert()
	}
	ref, err := url.Parse(pathPart)
	if err != nil {
		return inert()
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return inert()
	}
	if frag != "" {
		m.pendingAnchor = frag
		m.pendingAnchorPath = resolved.String()
	}
	return m.openRemoteCmd(resolved.String(), false), true
}

// handleWebLoadFailure routes a failed remote load (design B3).
// A fresh follow simply reports the failure. A failed history
// restore drops the dead stop — the vanished-file rule applied
// to URLs — and the pager stays where it was. A failed resume
// load drops the stop from the saved session and tries the next
// candidate; with none left, the pager returns to the listing.
func (m *pagerModel) handleWebLoadFailure(msg webLoadFailedMsg) tea.Cmd {
	// The startup or session-restore load, if this was it, has
	// resolved; a later follow's Esc-cancel must not read it
	// as still pending. The resume branch below re-arms it
	// when it loads the next stop.
	m.pendingRemoteResume = ""
	if m.pendingAppend && m.renderedPath == "" {
		// An explicit start that failed to load (v2.9.8):
		// the saved stack was never adopted or written, so
		// it survives untouched on disk.
		m.pendingSession = nil
		m.pendingAppend = false
		return m.showErrorDialog(loadFailureMessage(msg))
	}
	if m.pendingSession != nil && m.renderedPath == "" {
		if cmd, ok := m.dropFailedResumeStop(msg.url); ok {
			return cmd
		}
		m.pendingSession = nil
		return func() tea.Msg { return openExploreMsg{} }
	}
	if m.pendingRestore != nil {
		failed := m.histIdx
		m.pendingRestore = nil
		if failed >= 0 && failed < len(m.hist) && m.hist[failed].path != m.renderedPath {
			m.hist = append(m.hist[:failed], m.hist[failed+1:]...)
			m.histIdx = m.restoreFromIdx
			if failed < m.restoreFromIdx {
				m.histIdx--
			}
			if m.histIdx >= len(m.hist) {
				m.histIdx = len(m.hist) - 1
			}
			if m.histIdx < 0 {
				m.histIdx = 0
			}
			m.saveSession()
		}
	}
	return m.showErrorDialog(loadFailureMessage(msg))
}

// loadFailureMessage names a load failure for the error
// dialog (v2.16.3): the URL and what happened. Challenge
// errors already name the host and the challenge.
func loadFailureMessage(msg webLoadFailedMsg) string {
	return "Cannot load " + msg.url + ": " + msg.err.Error()
}

// dropFailedResumeStop removes the stop a resume load failed for
// from the pending session and returns the command that loads
// the new current stop — the nearest survivor at or before the
// failed one, or the first survivor (the loadSession index rule,
// design B11). The second result is false when no stop remains.
func (m *pagerModel) dropFailedResumeStop(failedURL string) (tea.Cmd, bool) {
	sess := m.pendingSession
	idx := -1
	for i, stop := range sess.Stops {
		if stop.Path == failedURL {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, false
	}
	sess.Stops = append(sess.Stops[:idx], sess.Stops[idx+1:]...)
	if len(sess.Stops) == 0 {
		return nil, false
	}
	switch {
	case sess.Index > idx:
		sess.Index--
	case sess.Index == idx && idx > 0:
		sess.Index = idx - 1
	default:
		sess.Index = 0
	}
	cur := sess.Stops[sess.Index]
	if isRemoteURL(cur.Path) {
		m.pendingRemoteResume = cur.Path
		return m.openRemoteCmd(cur.Path, false), true
	}
	return m.openFileCmd(cur.Path, cur.Note), true
}

// sameDocPath reports whether two document identities name
// the same document: URLs exactly, local paths by absolute
// cleaned form, so an explicit relative start matches the
// saved stop it reopens (v2.9.8).
func sameDocPath(a, b string) bool {
	if a == b {
		return true
	}
	if isRemoteURL(a) && isRemoteURL(b) {
		// Percent-encoding variants name one document
		// (v2.13.2): Apology_(Plato) and
		// Apology_%28Plato%29 reopened as a duplicate
		// stop before. Compare decoded, scheme/host
		// case-insensitively; query stays exact-decoded.
		return normalizeDocURL(a) == normalizeDocURL(b)
	}
	if isRemoteURL(a) || isRemoteURL(b) {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && aa == bb
}

// normalizeDocURL is sameDocPath's URL comparison form.
func normalizeDocURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	path := u.Path
	if dec, err := url.PathUnescape(path); err == nil {
		path = dec
	}
	query := u.RawQuery
	if dec, err := url.QueryUnescape(query); err == nil {
		query = dec
	}
	return strings.ToLower(u.Scheme) + "://" +
		strings.ToLower(u.Host) + path + "?" + query
}

// scrollKey is a document identity's scroll-memory key
// (v2.13.4): URLs normalised as sameDocPath compares
// them, local paths absolute and cleaned, Joplin URIs
// verbatim.
func scrollKey(path string) string {
	if path == "" {
		return ""
	}
	if isRemoteURL(path) {
		return normalizeDocURL(path)
	}
	if isJoplinURI(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// recordScroll remembers the live scroll position for
// the rendered document (v2.13.4). Called as the reader
// scrolls, on navigation capture, and on session save,
// so the position survives leaving by any route. The
// top needs no entry: it is the default.
func (m *pagerModel) recordScroll() {
	if m.common == nil || m.renderedPath == "" {
		return
	}
	yoff := m.viewport.YOffset()
	if m.sourceView && m.savedView != nil {
		yoff = m.savedView.yoff
	}
	if m.common.scrollPositions == nil {
		m.common.scrollPositions = map[string]int{}
	}
	key := scrollKey(m.renderedPath)
	if yoff <= 0 {
		delete(m.common.scrollPositions, key)
		return
	}
	m.common.scrollPositions[key] = yoff
}

// savedScroll is a document's remembered scroll position,
// 0 when none (v2.13.4).
func (m *pagerModel) savedScroll(path string) int {
	if m.common == nil {
		return 0
	}
	return m.common.scrollPositions[scrollKey(path)]
}

func splitFragment(dest string) (string, string) {
	if i := strings.Index(dest, "#"); i >= 0 {
		return dest[:i], dest[i+1:]
	}
	return dest, ""
}

// anchorCanonLine looks a fragment up in the anchor table
// (heading slugs and explicit id/name targets, v2.7.5),
// percent-decoding it when the raw form misses.
func (m *pagerModel) anchorCanonLine(slug string) (int, bool) {
	if line, ok := m.canonAnchors[slug]; ok {
		return line, true
	}
	if dec, err := url.PathUnescape(slug); err == nil && dec != slug {
		line, ok := m.canonAnchors[dec]
		return line, ok
	}
	return 0, false
}

// jumpToAnchor scrolls to a heading slug in the current document and
// records the jump in history.
func (m *pagerModel) jumpToAnchor(slug string) (tea.Cmd, bool) {
	canonLine, ok := m.anchorCanonLine(slug)
	if !ok {
		return m.showStatusMessage(pagerStatusMessage{"No such anchor: #" + slug, true}), true
	}
	// Navigation into folded content reveals it (B2/Q7).
	m.revealCanonLine(canonLine)
	line := 0
	if canonLine < len(m.canonToDisp) && m.canonToDisp[canonLine] >= 0 {
		line = m.canonToDisp[canonLine]
	}
	return m.jumpToLine(line, slug)
}

// slugForLine is a heading line's anchor slug, for the exit
// line's #fragment (design B20). Duplicate headings share a
// slug family; the first slug naming the line is taken — the
// fragment lands on the heading either way.
func (m *pagerModel) slugForLine(line int) string {
	canon := line
	if line >= 0 && line < len(m.dispToCanon) && m.dispToCanon[line] >= 0 {
		canon = m.dispToCanon[line]
	}
	best := ""
	for slug, l := range m.canonAnchors {
		if l == canon && (best == "" || slug < best) {
			best = slug
		}
	}
	return best
}

// jumpToLine scrolls to a rendered line and records the jump in
// history as an anchor stop (design B6): the table-of-contents
// panel follows entries through it, by line rather than slug, so
// duplicate headings land on their own instance (design B1).
// slug names the stop's fragment for the exit line (B20).
func (m *pagerModel) jumpToLine(line int, slug string) (tea.Cmd, bool) {
	// A jump to the line already at the top of the page changes
	// nothing and creates no stop (design B6).
	if line == m.viewport.YOffset() {
		return nil, true
	}
	m.captureCurrentEntry()
	m.hist = append(m.hist[:m.histIdx+1], histEntry{
		path: m.renderedPath, note: m.renderedNote, yoff: line, sel: -1, hoff: m.hoff, anchor: true, anchorSlug: slug, folds: copyFolds(m.foldState),
	})
	m.histIdx++
	m.trimHistory()
	m.selIdx = -1
	m.refreshContent()
	m.viewport.SetYOffset(line)
	m.syncTocPanel()
	m.saveSession()
	return nil, true
}

// historyMove implements back/forward (design F1). Back at the oldest
// entry opens EXPLORE (v2.12.1).
func (m *pagerModel) historyMove(dir int) (tea.Cmd, bool) {
	m.clearTextSelection()
	if dir < 0 && m.histIdx <= 0 {
		return func() tea.Msg { return openExploreMsg{} }, true
	}
	next := m.histIdx + dir
	if next < 0 || next >= len(m.hist) {
		return nil, true
	}
	m.captureCurrentEntry()
	m.histIdx = next
	e := m.hist[next]
	if e.path == m.renderedPath {
		// The stop's fold state restores with it (B2).
		m.foldState = copyFolds(e.folds)
		m.applyFolds()
		m.selIdx = e.sel
		if m.selIdx >= len(m.links) {
			m.selIdx = -1
		}
		m.hoff = e.hoff
		m.clampHoff()
		if e.anchor && m.selIdx < 0 {
			m.selectFirstLinkAt(e.yoff)
		}
		m.refreshContent()
		m.viewport.SetYOffset(e.yoff)
		m.syncTocPanel()
		// Back from a reference follow restores the
		// docnote cursor/panel and clears the highlight
		// (design B41).
		if m.refReturn != nil {
			m.refHighlight = nil
		}
		m.applyRefReturn()
		m.saveSession()
		return nil, true
	}
	restore := e
	m.pendingRestore = &restore
	m.restoreFromIdx = next - dir
	if isRemoteURL(e.path) {
		// A remote stop restores cache-first, else by fetch
		// (design B3); a failure drops the stop (see
		// handleWebLoadFailure).
		return m.openRemoteCmd(e.path, false), true
	}
	if id, ok := parseJoplinNoteURI(e.path); ok {
		return m.openJoplinCmd(id, e.context), true
	}
	return m.openFileCmd(e.path, e.note), true
}

// historyCap is the configured maximum number of history stops
// (design B6): the history_size config value, defaulting to 100.
func (m *pagerModel) historyCap() int {
	if m.common != nil && m.common.cfg.HistorySize > 0 {
		return m.common.cfg.HistorySize
	}
	return 100
}

// trimHistory enforces the cap after a stop is appended, dropping
// the oldest stops. Forward stops are never dropped: appending a
// stop already truncated them, so only stops at or before the
// current position can exceed the cap.
func (m *pagerModel) trimHistory() {
	for len(m.hist) > m.historyCap() && m.histIdx > 0 {
		m.hist = m.hist[1:]
		m.histIdx--
	}
}

// selectFirstLinkAt selects the first link visible on the page
// starting at yoff — the arrival selection for an anchor stop with
// no stored selection (design B6). It leaves the selection empty
// when no link is visible there.
func (m *pagerModel) selectFirstLinkAt(yoff int) {
	m.selIdx = -1
	top, bottom := yoff, yoff+m.viewport.Height()
	for i := range m.links {
		if m.links[i].kind == kindFold {
			continue // arrival selects a link, not a fold stop
		}
		if m.links[i].visibleIn(top, bottom) {
			m.selIdx = i
			return
		}
	}
}

// openFileCmd loads a local document for the pager:
// Markdown as-is, HTML through the conversion route
// (v2.9.3). A load failure reports like a failed web load
// — status message, no navigation, a dead history stop
// dropped — so a conversion refusal is never silent.
func (m *pagerModel) openFileCmd(path, note string) tea.Cmd {
	if !m.common.cfg.servedPath(path) {
		// Confinement (design B17): history restores and
		// follows alike stop at the root boundary.
		return m.showStatusMessage(pagerStatusMessage{"Cannot open " + path, true})
	}
	cfg := m.common.cfg
	md := markdown{localPath: path, Note: note}
	return func() tea.Msg {
		body, err := loadLocalDocumentBody(cfg, path)
		if err != nil {
			return webLoadFailedMsg{url: path, err: err}
		}
		md.Body = body
		if info, err := os.Stat(path); err == nil {
			md.Modtime = info.ModTime()
		}
		return openDocMsg{md: md}
	}
}

// openJoplinCmd loads a Joplin note as a document (B34).
func (m *pagerModel) openJoplinCmd(id, contextLabel string) tea.Cmd {
	cfg := m.common.cfg
	return func() tea.Msg {
		md, err := loadJoplinDocument(cfg, id, contextLabel)
		if err != nil {
			return webLoadFailedMsg{url: joplinNoteURI(id), err: err}
		}
		return openDocMsg{md: *md}
	}
}

// followJoplinLink handles Joplin internal destinations:
// :/<id> and joplin://note/<id> (B34). The ID may name a
// note or a resource; notes win, resources download or
// preview as images.
func (m *pagerModel) followJoplinLink(link docLink) (tea.Cmd, bool) {
	dest := link.dest
	var id string
	switch {
	case strings.HasPrefix(dest, ":/"):
		id = strings.TrimPrefix(dest, ":/")
		id, _ = splitFragment(id)
	case strings.HasPrefix(dest, "joplin://note/"):
		id, _ = parseJoplinNoteURI(dest)
	case strings.HasPrefix(dest, "joplin://resource/"):
		id = strings.TrimPrefix(dest, "joplin://resource/")
	default:
		return nil, false
	}
	if id == "" || !joplinConfigured(m.common.cfg) {
		if id != "" && m.currentDocument.joplinID != "" {
			return m.showStatusMessage(pagerStatusMessage{
				"Joplin is not configured", true}), true
		}
		return nil, false
	}
	cfg := m.common.cfg
	ctxLabel := m.currentDocument.joplinContext
	return func() tea.Msg {
		md, err := loadJoplinDocument(cfg, id, ctxLabel)
		if err == nil {
			return openDocMsg{md: *md}
		}
		// Not a note: try a resource.
		client := newJoplinClient(cfg)
		res, rerr := client.resource(context.Background(), id)
		if rerr != nil {
			return webLoadFailedMsg{url: dest, err: err}
		}
		node := &exploreNode{
			provider: "joplin", kind: exploreAttachment,
			label: res.displayName(), joplinID: id,
			resource: &res, context: ctxLabel,
		}
		md, err = loadJoplinDocumentNode(cfg, node)
		if err != nil {
			return webLoadFailedMsg{url: dest, err: err}
		}
		return openDocMsg{md: *md}
	}, true
}

func (m pagerModel) update(msg tea.Msg) (pagerModel, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)
	// The table-of-contents panel (design B1) anchors to the
	// text's scroll position; messages the walk does not handle
	// itself are checked against it in the fallthrough below.
	yBefore := m.viewport.YOffset()

	switch msg := msg.(type) {
	case tea.PasteMsg:
		if m.errDlg != nil || m.aboutDlg != nil || m.deleteNoteDlg != nil ||
			m.notes.conflict != nil ||
			m.notes.reattach != nil || m.help != nil ||
			m.overlayImage >= 0 {
			return m, nil // modal/overlay, non-text (R6)
		}
		if m.notesFocused() {
			return m, m.notesPaste(msg)
		}
		if m.siteSearchDlg != nil {
			return m, m.siteSearchPaste(msg)
		}
		// Bracketed paste into the modal inputs (v2.4.6):
		// Save As and the search input claim it as they
		// claim keys; anywhere else it is inert.
		if m.saveAs != nil {
			return m, m.saveAsPaste(msg)
		}
		if m.search != nil && m.search.editing {
			return m, m.searchPaste(msg)
		}
		if m.sitePanelEdit != nil {
			return m, m.sitePanelPaste(msg)
		}
		if m.bookmarkDlg != nil {
			return m, m.bookmarkDialogPaste(msg)
		}
		if m.annDlg != nil {
			m.annotationDialogPaste(msg.Content)
			return m, nil
		}
		if m.explore.find != nil {
			// The EXPLORE find input owns the keyboard,
			// paste included.
			f := m.explore.find
			runes := []rune(f.query)
			text := []rune(sanitizePaste(msg.Content))
			runes = append(runes[:f.cursor],
				append(text, runes[f.cursor:]...)...)
			f.cursor += len(text)
			f.query = string(runes)
			return m, m.updateExploreFind()
		}
		return m, nil
	case notesSaveMsg:
		if msg.gen == m.notes.saveGen && m.notes.dirty {
			return m, m.flushNotes()
		}
		return m, nil

	case exploreChildrenMsg:
		cmd := m.onExploreChildren(msg)
		m.selectJoplinNotesNode()
		return m, cmd
	case exploreSearchMsg:
		return m, m.onExploreSearch(msg)
	case exploreFindTickMsg:
		return m, m.onExploreFindTick(msg)
	case exploreDownloadMsg:
		return m, m.onExploreDownload(msg)
	case annLoadedMsg:
		return m, m.onAnnLoaded(msg)
	case annSavedMsg:
		return m, m.onAnnSaved(msg)
	case refCreatedMsg:
		return m, m.onRefCreated(msg)
	case hypFollowMsg:
		return m, m.onHypFollow(msg)
	case joplinNoteLoadMsg:
		return m, m.onJoplinNoteLoad(msg)
	case joplinNoteSaveMsg:
		return m, m.onJoplinNoteSave(msg)

	case spinnerTickMsg:
		// The loading spinner's next frame (v1.10.0).
		return m, m.loads().tick(msg.id)

	case errMsg:
		// A failed render ends its loading state; the error
		// itself is only logged, as before.
		m.loads().end(msg.loadID)
		return m, nil

	case tea.KeyPressMsg:
		m.clearDialogHover()
		if m.errDlg != nil {
			return m, m.errorDialogKey(msg)
		}
		if m.deleteNoteDlg != nil {
			return m, m.deleteNoteKey(msg)
		}
		if m.aboutDlg != nil {
			return m, m.aboutDialogKey(msg)
		}
		if m.help != nil {
			return m, m.helpKey(msg)
		}
		// The reattach offer (design B38) is modal: an
		// explicit choice, Esc declines.
		if m.notes.reattach != nil {
			return m, m.reattachKey(msg)
		}
		if m.notes.conflict != nil {
			return m, m.conflictKey(msg)
		}
		// The bookmark dialog is modal (B37).
		if m.annDlg != nil {
			return m, m.annotationDialogKey(msg)
		}
		if m.bookmarkDlg != nil {
			return m, m.bookmarkDialogKey(msg)
		}
		// EXPLORE focus (R9): strong context; only the named
		// delegations fall through to the shared switch.
		if m.navFocus == navFocusExplore && m.tocOpen() &&
			!m.notesFocused() && m.saveAs == nil && m.siteSearchDlg == nil &&
			(m.search == nil || !m.search.editing) && !m.sourceView {
			if cmd, ok := m.exploreKey(msg); ok {
				return m, cmd
			}
		}
		// The focused notes editor (design B38) mutes
		// every shortcut: letters type, Esc leaves focus.
		if m.notesFocused() {
			return m, m.notesKey(msg)
		}
		// The focused site-search panel box (v2.9.9) mutes
		// every shortcut: letters type, Enter submits,
		// Esc leaves focus.
		if m.sitePanelEdit != nil {
			return m, m.sitePanelKey(msg)
		}
		// The Save As dialog (design B16) is modal: it takes
		// every key, Esc included, before anything else.
		if m.saveAs != nil {
			return m, m.saveAsKey(msg)
		}
		if m.siteSearchDlg != nil {
			return m, m.siteSearchKey(msg)
		}
		// The search input (design B15) is modal while open;
		// Esc precedence puts load-cancel above it, handled
		// just above, and input-cancel next.
		if m.search != nil && m.search.editing {
			return m, m.searchKey(msg)
		}
		if m.sourceView {
			// View source (design B19): its own key set.
			// Esc exits source before dismissing a status
			// message (R15) and never clears the text
			// selection (R22).
			return m, m.sourceViewKey(msg)
		}
		if m.overlayImage >= 0 {
			// Image overlay frame (v2.8.3) is modal:
			// scrolling and every other key are blocked.
			// Frame: Enter/Esc/q closes, `z` zooms
			// full-screen centred. Zoom: `z`/Esc/q
			// returns to the frame, Enter closes.
			switch msg.String() {
			case "i":
				idx := m.overlayImage
				return m, func() tea.Msg { return pageInfoMsg{imageIdx: idx} }
			case "q":
				return m, func() tea.Msg { return exitDialogMsg{} }
			case "enter":
				m.closeImageOverlay()
				return m, tea.ClearScreen
			case keyEsc:
				if m.overlayZoom {
					m.overlayZoom = false
				} else {
					m.closeImageOverlay()
				}
				return m, tea.ClearScreen
			case "z":
				if m.overlayZoom {
					m.overlayZoom = false
				} else {
					im := &m.canonImages[m.overlayImage]
					im.prepareFull(m.common.width, m.common.height,
						m.common.cfg.SixelCellW, m.common.cfg.SixelCellH)
					m.overlayZoom = im.full != ""
				}
				return m, tea.ClearScreen
			}
			return m, nil
		}
		// Typing while the site-search panel box is the
		// selected stop enters it inline (v2.9.10): a
		// printable key focuses the box and types, never
		// firing its shortcut — `S` included, which used
		// to open the dialog instead of typing.
		if m.selIdx >= 0 && m.selIdx < len(m.links) &&
			m.links[m.selIdx].kind == kindSiteSearch &&
			msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.enterSitePanelEdit()
			if m.sitePanelEdit != nil {
				return m, m.sitePanelKey(msg)
			}
		}
		// TOC focus (R8): claims heading movement; inert
		// keys stay inert; reading keys delegate below.
		if m.navFocus == navFocusContents && m.tocOpen() && !m.sourceView {
			switch msg.String() {
			case "j", "down":
				m.moveNavSelection(dirDown)
				return m, nil
			case "k", "up":
				m.moveNavSelection(dirUp)
				return m, nil
			case "space", "pgdown", "pgdn":
				m.pageNavSelection(1)
				return m, nil
			case "pgup":
				m.pageNavSelection(-1)
				return m, nil
			case "ctrl+d":
				m.pageNavSelectionHalf(1)
				return m, nil
			case "ctrl+u":
				m.pageNavSelectionHalf(-1)
				return m, nil
			case "g", "home":
				m.tocSel = 0
				m.clampNavOffset()
				return m, nil
			case "G", "end":
				m.tocSel = max(0, len(m.toc)-1)
				m.clampNavOffset()
				return m, nil
			case "delete", "a", "ctrl+r", "ctrl+shift+r",
				"ctrl+alt+d", "d", "u", "l":
				return m, nil
			}
		}
		// BREADCRUMBS / DOCNOTE title groups (v2.16.1):
		// cursor keys walk within the group; the rest
		// falls through to the shared switch (q/o/i,
		// Tab cycle, Esc ladder).
		if m.navFocus == navFocusBreadcrumbs {
			if cmd, ok := m.breadcrumbKey(msg); ok {
				return m, cmd
			}
		}
		if m.navFocus == navFocusDocnoteTitle &&
			m.notes.sidebar.open {
			if cmd, ok := m.docnoteTitleKey(msg); ok {
				return m, cmd
			}
		}
		switch msg.String() {
		case "q":
			return m, func() tea.Msg { return exitDialogMsg{} }
		case "o":
			return m, func() tea.Msg { return openDialogMsg{} }
		case "i":
			if m.ann.tipFocus != annCtlNone || m.ann.tipListOpen {
				if cmd, ok := m.annInfoKey(); ok {
					return m, cmd
				}
				return m, nil
			}
			return m, func() tea.Msg { return pageInfoMsg{imageIdx: -1} }
		case "ctrl+c":
			if m.tsel.active {
				return m, m.copySelectionSource()
			}
			return m, func() tea.Msg { return exitDialogMsg{} }
		case "ctrl+z":
			return m, tea.Suspend
		case "delete", "d", "u", "l":
			return m, nil
		case keyEsc:
			if m.annEsc() {
				return m, nil
			}
			if m.tsel.active {
				// Innermost document layer (v2.16.1):
				// clear the selection before panels.
				m.clearTextSelection()
				return m, nil
			}
			if m.search != nil {
				m.clearSearch()
				return m, nil
			}
			if m.notes.sidebar.open {
				return m, m.collapseNotesPanel()
			}
			if m.tocOpen() {
				inPanel := m.navFocus != navFocusBody
				m.collapseTocPanel()
				if inPanel {
					m.restoreTocSelection()
				}
				return m, nil
			}
			if cmd, ok := m.cancelCurrentLoad(); ok {
				return m, cmd
			}
			if m.state == pagerStateStatusMessage {
				m.state = pagerStateBrowse
				return m, nil
			}
			return m, func() tea.Msg { return exitDialogMsg{} }
		case "b":
			if cmd, ok := m.historyMove(-1); ok {
				return m, cmd
			}
			return m, nil
		case "f":
			if cmd, ok := m.historyMove(1); ok {
				return m, cmd
			}
			return m, nil
		// Scroll keys do not return here: they fall to the
		// post-message prune/panel re-anchor/scroll-memory
		// below, as the old library-keymap fallthrough did.
		case "home", "g":
			m.commitBodyWalk()
			m.viewport.GotoTop()
		case "end", "G":
			m.commitBodyWalk()
			m.viewport.GotoBottom()
		case "j":
			m.commitBodyWalk()
			m.viewport.ScrollDown(1)
		case "k":
			m.commitBodyWalk()
			m.viewport.ScrollUp(1)
		case "space":
			m.commitBodyWalk()
			m.viewport.PageDown()
		case "ctrl+d":
			m.commitBodyWalk()
			m.viewport.HalfPageDown()
		case "ctrl+u":
			m.commitBodyWalk()
			m.viewport.HalfPageUp()
		case "e":
			// EXPLORE tab (v2.12.1). No shortcut opens
			// an external editor.
			return m, m.openExploreTab()

		case "c":
			cmds = append(cmds, m.copyDocumentSource())

		case "y":
			// Re-copy the selection's Markdown source
			// (v2.15.1: source is the default form; a
			// completed drag already copied it).
			if m.tsel.active {
				cmds = append(cmds, m.copySelectionSource())
			}

		case "Y":
			// Copy the selection's rendered text, the
			// terminal-independent form of
			// Shift-release (v2.15.1).
			if m.tsel.active {
				cmds = append(cmds, m.copySelection())
			}

		case "a":
			// Annotate the selection, or edit the
			// annotation being walked (design B29).
			return m, m.annAnnotateKey()
		case "A":
			// Show/hide annotation links at rest.
			return m, m.toggleAnnLinks()
		case "ctrl+r":
			// Reference writes (design B46): focus to
			// the note after insertion.
			return m, m.createReference(false)
		case "ctrl+shift+r":
			// Reference collects (design B46): focus
			// stays in the text.
			return m, m.createReference(true)
		case "r", "f5":
			if m.currentDocument.joplinID != "" {
				return m, m.openJoplinCmd(m.currentDocument.joplinID, m.currentDocument.joplinContext)
			}
			// Reloading a remote document re-fetches and
			// re-converts it, bypassing the cache (design B3).
			if m.remoteBase != "" {
				return m, m.openRemoteCmd(m.currentDocument.localPath, true)
			}
			return m, loadLocalMarkdown(m.common.cfg, &m.currentDocument)

		case "?":
			m.openHelp()
			return m, nil

		case "p":
			// Pin/unpin the active sidenote (design B8).
			if idx := m.activeNoteIdx(); idx >= 0 {
				m.togglePin(idx)
				return m, tea.ClearScreen
			}
		case "h":
			// HISTORY accordion section (B37).
			return m, m.openHistoryTab()
		case "B":
			// BOOKMARKS accordion section (B37).
			return m, m.openExploreSection(sectionBookmarks)
		case "ctrl+b":
			// Bookmark the current document (B37); text
			// contexts handled their Ctrl+B above.
			if m.navFocus == navFocusExplore && m.tocOpen() {
				return m, m.bookmarkSelectedEntry()
			}
			return m, m.bookmarkCurrent()
		case "alt+left", "alt+right", "alt+up", "alt+down":
			// Annotation tooltip paging/layers first.
			if m.annAltKey(msg.String()) {
				return m, nil
			}
			// Panel pan with panel focus (B37); in the
			// body Alt+arrows keep any other meaning
			// (none) and do nothing.
			if (m.navFocus == navFocusContents ||
				m.navFocus == navFocusExplore) && m.tocOpen() &&
				(msg.String() == "alt+left" || msg.String() == "alt+right") {
				delta := m.panCfg().step
				if msg.String() == "alt+left" {
					delta = -delta
				}
				m.panNavPanel(delta)
				return m, nil
			}
			return m, nil

		case "tab":
			return m, m.cycleFocusRegion(1)
		case "shift+tab":
			return m, m.cycleFocusRegion(-1)
		case "]":
			if m.navFocus != navFocusBody &&
				m.navFocus != navFocusBreadcrumbs &&
				m.navFocus != navFocusDocnoteTitle && m.tocOpen() {
				return m, m.cycleNavTab(1)
			}
			return m, nil
		case "[":
			if m.navFocus != navFocusBody &&
				m.navFocus != navFocusBreadcrumbs &&
				m.navFocus != navFocusDocnoteTitle && m.tocOpen() {
				return m, m.cycleNavTab(-1)
			}
			return m, nil

		case "t":
			// Toggle the table-of-contents panel (design B1).
			m.toggleTocPanel()
			return m, nil

		case "m":
			// Notes sidepanel (design B38): open+focus,
			// collapse, or capture the selection.
			return m, m.toggleNotesPanel()

		case "M":
			// The notes index (B38; Joplin explorer
			// at Zogg/Notes when Joplin is the backend).
			return m, m.openNotesIndex()
		case "ctrl+alt+d":
			return m, m.confirmDeleteJoplinNote()

		case "s":
			if m.common.cfg.ShellMode {
				// Save As must not write in shell mode
				// (design B17).
				return m, m.showStatusMessage(pagerStatusMessage{"Save As is disabled in shell mode", true})
			}
			// Save As (design B16): write the document as
			// source Markdown or rendered text.
			m.openSaveAs()
			return m, nil

		case "S":
			// Site search (design B32).
			return m, m.openSiteSearch()

		case "/":
			// In-page search (design B15).
			m.openSearch()
			return m, nil

		case "n":
			if m.search != nil {
				return m, m.stepSearch(1)
			}

		case "N":
			if m.search != nil {
				return m, m.stepSearch(-1)
			}

		case "v":
			// View source (design B19): toggle to the
			// document's Markdown in original form. The
			// toggle back is `v` or Esc in source view.
			m.enterSourceView()
			return m, nil

		case "x", "z", "X", "Z", "C", "E":
			// Fold keys (design B2): x/z act on the selected
			// fold indicator, X/Z at its level within the
			// parent, E/C on the whole document.
			if m.foldKeyAction(msg.String()) {
				return m, tea.ClearScreen
			}

		case "enter":
			// With the walk in the table-of-contents panel,
			// Enter follows the entry (design B1); otherwise
			// it follows the selected link.
			if m.navFocus != navFocusBody &&
				m.navFocus != navFocusBreadcrumbs &&
				m.navFocus != navFocusDocnoteTitle && m.tocOpen() {
				if cmd, ok := m.followNavSelection(); ok {
					return m, cmd
				}
				return m, nil
			}
			if cmd, ok := m.followSelected(); ok {
				return m, cmd
			}
			return m, nil

		case "down":
			if m.annArrowKey(dirDown) {
				return m, nil
			}
			if m.moveLink(dirDown) {
				return m, nil
			}

		case "up":
			if m.annArrowKey(dirUp) {
				return m, nil
			}
			if m.moveLink(dirUp) {
				return m, nil
			}

		case "left":
			if m.annArrowKey(dirLeft) {
				return m, nil
			}
			if m.moveLink(dirLeft) {
				cmd := m.navCmd
				m.navCmd = nil
				return m, cmd
			}
			// No links and no panel: the key pans (design B9).
			m.panStep(dirLeft)
			return m, nil

		case "right":
			if m.annArrowKey(dirRight) {
				return m, nil
			}
			if m.moveLink(dirRight) {
				return m, nil
			}
			// No links at all: the key pans (design B9).
			m.panStep(dirRight)
			return m, nil

		case "pgup", "pgdown", "pgdn":
			// PgUp/PgDn page within the navbar while
			// walking it (v2.9.9), not the body; in the
			// body they fall through to the viewport.
			if m.navFocus != navFocusBody &&
				m.navFocus != navFocusBreadcrumbs &&
				m.navFocus != navFocusDocnoteTitle && m.tocOpen() {
				dir := 1
				if msg.String() == "pgup" {
					dir = -1
				}
				m.pageNavSelection(dir)
				return m, nil
			}
			m.commitBodyWalk()
			if msg.String() == "pgup" {
				m.viewport.PageUp()
			} else {
				m.viewport.PageDown()
			}

		case "shift+left":
			if cmd, ok := m.historyMove(-1); ok {
				return m, cmd
			}
			return m, nil

		case "shift+right":
			if cmd, ok := m.historyMove(1); ok {
				return m, cmd
			}
			return m, nil
		}
		// Keys that appended to cmds (c/y/Y) and the scroll
		// keys fall through to the prune/re-anchor/Batch
		// below; returning here discarded their commands.

	// zogg has rendered the content
	case contentRenderedMsg:
		log.Info("content rendered", "state", m.state)

		if m.loads().isCancelled(msg.loadID) {
			// A render Esc cancelled (v1.10.0): the reader
			// already landed back; the result is dropped.
			return m, nil
		}
		m.loads().end(msg.loadID)
		cmds = append(cmds, m.onContentRendered(msg))
		if m.notes.geometryDirty {
			// Collapsed-if-no-note changed the panel
			// geometry on navigation: re-render the
			// document at the body width it now has.
			m.notes.geometryDirty = false
			cmds = append(cmds, m.rerenderForNotes())
		}
		cmds = append(cmds, m.watchFile)

	case imageLoadedMsg:
		return m, m.onImageLoaded(msg)

	// A followed passage reference's target (design B41):
	// the highlight applies when its render lands.
	case docRefOpenMsg:
		m.pendingRefFollow = &pendingRefFollow{
			targetPath: msg.md.localPath,
			highlight:  msg.highlight,
		}
		m.exitSourceView()
		prev := m.currentDocument
		prevBase := m.remoteBase
		m.currentDocument = msg.md
		if isRemoteURL(msg.md.localPath) {
			m.remoteBase = msg.md.localPath
		} else {
			m.remoteBase = ""
		}
		body := string(utils.RemoveFrontmatter([]byte(msg.md.Body)))
		return m, m.renderCmd(body, &prev, prevBase, true)

	// The pager followed a link to another local file
	case openDocMsg:
		if m.loads().isCancelled(msg.loadID) {
			return m, nil
		}
		m.loads().end(msg.loadID)
		m.exitSourceView()
		prev := m.currentDocument
		prevBase := m.remoteBase
		m.currentDocument = msg.md
		m.pendingRemoteResume = ""
		if isRemoteURL(msg.md.localPath) {
			m.remoteBase = msg.md.localPath
		} else {
			m.remoteBase = ""
		}
		body := string(utils.RemoveFrontmatter([]byte(msg.md.Body)))
		return m, m.renderCmd(body, &prev, prevBase, true)

	// A remote load failed (design B3): no navigation; the
	// failure is reported, and a dead history or session stop is
	// dropped where the load was a restore.
	case webLoadFailedMsg:
		if m.loads().isCancelled(msg.loadID) {
			// Cancelled by Esc (v1.10.0): no error noise.
			return m, nil
		}
		m.loads().end(msg.loadID)
		return m, m.handleWebLoadFailure(msg)

	// An HTML target was followed with no converter configured
	// (design B3, Q12): the URL goes to the OS opener, as it did
	// before B3.
	case webExternalMsg:
		if m.loads().isCancelled(msg.loadID) {
			return m, nil
		}
		m.loads().end(msg.loadID)
		if m.common.cfg.ShellMode {
			return m, m.showStatusMessage(pagerStatusMessage{"Cannot open " + msg.url + " in shell mode", true})
		}
		if err := openExternal(msg.url); err != nil {
			return m, m.showStatusMessage(pagerStatusMessage{"Cannot open " + msg.url, true})
		}
		return m, nil

	// Mouse text selection (v1.3.0): a press records the anchor, a
	// drag selects, and the release decides — a drag leaves its
	// selection, a press released on its own cell is a click and
	// follows the link there, as Enter does (design F1). Some
	// terminals (Windows Terminal via ConPTY) report a press with
	// the motion bit set, so it arrives as a motion event, never a
	// click; dragTo treats a press-less motion as the press.
	// Wheel messages fall through to the viewport, which scrolls;
	// the prune below then clears a selection whose link left the
	// page.
	case tea.MouseClickMsg:
		// Modal/overlay claiming (R4/R7): one decision at
		// the owner-stack top.
		if m.aboutDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.aboutDialogClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.help != nil {
			return m, nil
		}
		if m.errDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.errorDialogClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.deleteNoteDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.deleteNoteClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.notes.conflict != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.conflictClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.siteSearchDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.siteSearchClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.notes.reattach != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.reattachClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.overlayImage >= 0 {
			// Overlay claims the mouse (v2.8.3): press
			// recorded, release closes; no selection.
			if msg.Button == tea.MouseLeft {
				m.overlayPress = true
			}
			return m, nil
		}
		if m.bookmarkDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.bookmarkDialogClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.annDlg != nil {
			if msg.Button == tea.MouseLeft {
				return m, m.annotationDialogClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.saveAs != nil {
			// The Save As dialog claims the mouse (B16,
			// v2.4.5 buttons): a click activates a button
			// or refocuses the input.
			if msg.Button == tea.MouseLeft {
				return m, m.saveAsClick(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.sitePanelEdit != nil && msg.Button == tea.MouseLeft {
			// Click in the box keeps focus; elsewhere
			// moves focus there and acts (R7).
			idx := m.linkAt(msg.X, msg.Y-m.topChromeHeight())
			if idx >= 0 && m.links[idx].kind == kindSiteSearch {
				return m, nil
			}
			m.sitePanelEdit = nil
		}
		// Source view (v2.4.7): presses start a text
		// selection there too; a click follows nothing,
		// as there are no links in the source (B19).
		if msg.Button == tea.MouseLeft {
			// The notes sidebar (design B38) claims its
			// strip, border and editor area.
			if cmd, ok := m.notesMouseClick(msg.X, msg.Y); ok {
				return m, cmd
			}
			// The BACK/FORWARD row (v2.10.0) and the
			// breadcrumb bar's row (design B12) claim
			// their presses; below them, screen rows
			// translate into viewport rows past the
			// frozen chrome.
			if cmd, ok := m.annMousePress(msg.X, msg.Y); ok {
				return m, cmd
			}
			if m.navButtonsRowHeight() > 0 && msg.Y == 0 {
				m.navButtonPressAt(msg.X)
				return m, nil
			}
			if m.breadcrumbVisible() && msg.Y == m.navButtonsRowHeight() {
				m.crumbPressAt(msg.X)
				return m, nil
			}
			m.pressAt(msg.X, msg.Y-m.navButtonsRowHeight()-m.breadcrumbHeight(), msg.Y-m.topChromeHeight())
			return m, nil
		}

	case tea.MouseMotionMsg:
		if m.tocPress == tocPressBorder && msg.Button == tea.MouseLeft {
			// Navbar separator drags live (R26).
			m.navWidth = min(max(msg.X+1, 20), max(20, m.viewport.Width()-10))
			m.refreshContent()
			return m, nil
		}
		if m.notes.dragBorder && msg.Button == tea.MouseLeft {
			m.notesMouseMotion(msg.X, msg.Y)
			return m, nil
		}
		if m.overlayImage >= 0 {
			return m, nil
		}
		if m.owner().modal() || m.help != nil {
			// Claimed; dialog-field drag handled by the
			// dialog slice via fieldDragMotion. No-button
			// motion records dialog hover (v2.16.5).
			if cmd, ok := m.fieldDragMotion(msg); ok {
				return m, cmd
			}
			if msg.Button == tea.MouseNone {
				m.modalHoverAt(msg.X, msg.Y)
			}
			return m, nil
		}
		if m.crumbPress {
			// Motion during a breadcrumb press is not a
			// text drag (design B12).
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			// A press-less motion is how some terminals
			// report the press itself (v1.3.0); on the
			// breadcrumb row it is a breadcrumb press.
			if m.navButtonsRowHeight() > 0 && msg.Y == 0 &&
				!m.tsel.pressSet && m.tocPress == tocPressNone {
				m.navButtonPressAt(msg.X)
				return m, nil
			}
			if m.breadcrumbVisible() && msg.Y == m.navButtonsRowHeight() &&
				!m.tsel.pressSet && m.tocPress == tocPressNone {
				m.crumbPressAt(msg.X)
				return m, nil
			}
			if !m.tsel.pressSet {
				if cmd, ok := m.annMousePress(msg.X, msg.Y); ok {
					return m, cmd
				}
			}
			m.dragTo(msg.X, msg.Y-m.navButtonsRowHeight()-m.breadcrumbHeight(), msg.Y-m.topChromeHeight())
			return m, nil
		}
		if msg.Button == tea.MouseNone {
			if m.sourceView {
				return m, nil // no panel or bar to hover (B19)
			}
			// No-button motion is hover (v2.16.5 ruling
			// 7): it bolds the element under the pointer
			// and moves neither focus nor selection.
			if msg.Y == 0 {
				m.tocHover = -1
				m.tabHoverPlus = 0
				m.handleHover = false
				m.linkHoverPlus = 0
				m.notesHoverAt(msg.X, msg.Y)
				m.navButtonHoverAt(msg.X)
				if m.breadcrumbVisible() {
					m.crumbHoverAt(msg.X)
				} else {
					m.crumbHover = -1
				}
				return m, nil
			}
			m.navButtonHover = navFocusBody
			m.crumbHover = -1
			m.tocHoverAt(msg.X,
				msg.Y-m.navButtonsRowHeight()-m.breadcrumbHeight())
			overNotes := m.notesHoverAt(msg.X, msg.Y)
			if m.annMouseHover(msg.X, msg.Y) {
				m.linkHoverPlus = 0
				return m, nil
			}
			m.hoverNote = -1
			m.ann.hoverIDs = nil
			m.ann.hoverIdx = -1
			m.linkHoverPlus = 0
			if !overNotes && m.tocHover < 0 &&
				m.tabHoverPlus == 0 && !m.handleHover {
				if idx := m.linkAt(msg.X, msg.Y-m.topChromeHeight()); idx >= 0 {
					m.linkHoverPlus = idx + 1
					if m.links[idx].kind == kindNote {
						m.hoverNote = m.links[idx].noteIdx
					}
					if m.links[idx].kind == kindAnnotation {
						m.ann.hoverIDs = m.links[idx].annIDs
						m.ann.hoverIdx = idx
					}
				}
			}
			return m, nil
		}

	case tea.MouseReleaseMsg:
		if msg.Button != tea.MouseLeft && msg.Button != tea.MouseNone {
			return m, nil // right-click inert (R26)
		}
		if m.owner().modal() || m.help != nil {
			if cmd, ok := m.fieldDragRelease(msg); ok {
				return m, cmd
			}
			return m, nil
		}
		if m.ann.tipPress {
			m.ann.tipPress = false
			return m, nil
		}
		if cmd, ok := m.notesMouseRelease(msg.X, msg.Y); ok {
			return m, cmd
		}
		if m.overlayImage >= 0 {
			if m.overlayPress {
				m.closeImageOverlay()
				return m, tea.ClearScreen
			}
			return m, nil
		}
		if m.crumbPress {
			if cmd, ok := m.crumbReleaseAt(msg.X, msg.Y); ok {
				return m, cmd
			}
			return m, nil
		}
		if cmd, ok := m.releaseAt(msg.X, msg.Y-m.navButtonsRowHeight()-m.breadcrumbHeight(), msg.Y-m.topChromeHeight(), msg.Mod&tea.ModShift != 0); ok {
			return m, cmd
		}

	// Shift+wheel pans the text area horizontally by one step
	// per notch (design B9); a plain wheel falls through to the
	// viewport, which scrolls vertically. Bubbletea reports the
	// shift modifier on the wheel message (Mouse.Mod).
	case tea.MouseWheelMsg:
		if m.owner().modal() || m.owner().overlay() {
			if m.help != nil && m.aboutDlg == nil {
				switch msg.Button {
				case tea.MouseWheelDown:
					m.help.scroll += 3
				case tea.MouseWheelUp:
					m.help.scroll = max(m.help.scroll-3, 0)
				}
			}
			return m, nil // never scrolls behind (R7)
		}
		// The wheel over the BACK/FORWARD row or the
		// breadcrumb bar does nothing: both are frozen,
		// and the text under them is not what the
		// pointer is on.
		if msg.Y < m.navButtonsRowHeight()+m.breadcrumbHeight() {
			return m, nil
		}
		// The wheel over the open notes panel (design
		// B38) scrolls the note; Shift+wheel and the
		// horizontal wheel pan it (B37). The body never
		// moves under the pointer there.
		if m.notes.sidebar.open && !m.sourceView {
			if x0, _, w, _ := m.notesPanelRect(); msg.X >= x0 && msg.X < x0+w {
				step := m.panCfg().step
				switch {
				case msg.Button == tea.MouseWheelRight ||
					(msg.Mod&tea.ModShift != 0 && msg.Button == tea.MouseWheelDown):
					m.notesPan = max(0, m.notesPan+step)
				case msg.Button == tea.MouseWheelLeft ||
					(msg.Mod&tea.ModShift != 0 && msg.Button == tea.MouseWheelUp):
					m.notesPan = max(0, m.notesPan-step)
				case msg.Button == tea.MouseWheelDown:
					m.notesMoveVisualRows(3, false)
				case msg.Button == tea.MouseWheelUp:
					m.notesMoveVisualRows(-3, false)
				}
				return m, nil
			}
		}
		// The wheel over the open navbar panel scrolls the
		// panel alone; Shift+wheel and the horizontal
		// wheel pan it (B37). Hidden in source view (B19).
		if !m.sourceView && m.tocOpen() && msg.X < m.tocPanelWidth() {
			step := m.panCfg().step
			switch {
			case msg.Button == tea.MouseWheelRight ||
				(msg.Mod&tea.ModShift != 0 && msg.Button == tea.MouseWheelDown):
				m.panNavPanel(step)
			case msg.Button == tea.MouseWheelLeft ||
				(msg.Mod&tea.ModShift != 0 && msg.Button == tea.MouseWheelUp):
				m.panNavPanel(-step)
			case msg.Button == tea.MouseWheelDown:
				m.scrollTocPanel(3)
			case msg.Button == tea.MouseWheelUp:
				m.scrollTocPanel(-3)
			}
			return m, nil
		}
		if msg.Mod&tea.ModShift != 0 {
			switch msg.Button {
			case tea.MouseWheelRight, tea.MouseWheelDown:
				m.panStep(dirRight)
			case tea.MouseWheelLeft, tea.MouseWheelUp:
				m.panStep(dirLeft)
			}
			return m, nil
		}
		// Body wheel, explicit (R6/R7): no library wheel,
		// no second pan state. Falls through to the
		// prune/panel re-anchor below; the text selection
		// persists across the wheel (R22).
		switch msg.Button {
		case tea.MouseWheelDown:
			m.viewport.ScrollDown(3)
		case tea.MouseWheelUp:
			m.viewport.ScrollUp(3)
		case tea.MouseWheelRight:
			m.panStep(dirRight)
		case tea.MouseWheelLeft:
			m.panStep(dirLeft)
		}

	// The file was changed on disk and we're reloading it. The
	// watcher never arms for a remote document, so this is the
	// local path in practice; the branch is defensive.
	case reloadMsg:
		if m.currentDocument.joplinID != "" {
			return m, nil
		}
		if m.remoteBase != "" {
			return m, m.openRemoteCmd(m.currentDocument.localPath, true)
		}
		return m, loadLocalMarkdown(m.common.cfg, &m.currentDocument)

	// We've received terminal dimensions, either for the first time or
	// after a resize
	case tea.WindowSizeMsg:
		if m.overlayImage >= 0 && m.overlayImage < len(m.canonImages) {
			// Refit the overlay frame/zoom to the new size.
			im := &m.canonImages[m.overlayImage]
			im.prepareOverlay(m.common.width, m.common.height,
				m.common.cfg.SixelCellW, m.common.cfg.SixelCellH)
			if m.overlayZoom {
				im.prepareFull(m.common.width, m.common.height,
					m.common.cfg.SixelCellW, m.common.cfg.SixelCellH)
			}
		}
		// A resize re-wraps the source view at the new text
		// width, keeping its place (v2.4.8).
		if m.sourceView {
			m.resizeSourceView()
		}
		// A resize re-evaluates the table-of-contents panel
		// against the space rule (design B1, v1.9.2), unless the
		// reader toggled it with `t`; the re-render below brings
		// the fresh margin the rule reads.
		m.tocResizeFollowsRule()
		m.notes.fitWidth = 0
		m.notes.syncEditorSize(&m)
		// A resize creating panel overlap while
		// BREADCRUMBS or MAIN holds focus closes the
		// panel (v2.16.4); a focused panel stays.
		if o := m.owner(); o == ownerBody ||
			o == ownerBreadcrumbs {
			m.closeOverlappingPanels()
		}
		if m.pendingRemoteResume != "" && m.renderedPath == "" {
			// A startup or session-restore load is in flight
			// and no document has rendered yet: rendering the
			// placeholder would create a history stop for a
			// document that has not landed.
			return m, nil
		}
		return m, m.renderCmd(m.currentDocument.Body, nil, "", false)

	case statusMessageTimeoutMsg:
		m.state = pagerStateBrowse
	}

	// R6: no fallthrough to the library keymap. Unhandled
	// keys/mouse are inert; body wheel is explicit above.
	_ = cmd

	// Any scroll the walk did not initiate can carry the selected link
	// off the page; the link selection then clears (design F1).
	// The text selection persists across keys and wheel (R22).
	if !m.sourceView {
		// In source view the scroll offset is the source's;
		// pruning the rendered selection against it would
		// destroy the position toggle-back restores (B19).
		switch msg.(type) {
		case tea.KeyPressMsg:
			// Selection persists (R22); scroll pruning below
			// still applies.
			m.pruneSelection()
			m.syncTocAfterScroll(yBefore)
		case tea.MouseWheelMsg:
			m.pruneSelection()
			m.syncTocAfterScroll(yBefore)
		case tea.MouseMsg:
			m.pruneSelection()
			m.syncTocAfterScroll(yBefore)
		}
		// Scroll memory (v2.13.4): saved as the reader
		// scrolls, not only when leaving.
		if m.viewport.YOffset() != yBefore {
			m.recordScroll()
			m.saveSession()
		}
	}

	return m, tea.Batch(cmds...)
}

func (m pagerModel) View() string {
	if o := m.owner(); o.modal() || o.overlay() && o != ownerTooltip {
		// No stale hover paints behind a modal/overlay
		// (v2.16.5 audit); dialog hover is the top
		// layer's own.
		m.clearBackgroundHover()
	}
	var b strings.Builder
	// The BACK/FORWARD row (v2.10.0) is the frame's first
	// row: the pair at the top-left edge, above the
	// navbar, one blank cell between them, each hidden
	// with no stop behind it.
	if m.navButtonsRowHeight() > 0 {
		row := m.paintNavButtons(strings.Repeat(" ", max(m.common.width, 0)))
		if !m.breadcrumbVisible() && !m.sourceView &&
			m.currentBookmarked() {
			// No breadcrumb bar to carry the star:
			// it stands on the buttons row, in the
			// gutter (v2.15.1).
			row = m.paintBookmarkStar(row, m.bookmarkStarX(0))
		}
		fmt.Fprint(&b, row+"\n")
	}
	// The breadcrumb bar (design B12) is frozen below it,
	// above the blank row and the viewport whose rows they
	// took; the chain starts at the text column's left edge.
	if m.breadcrumbVisible() {
		bar, _ := m.breadcrumbView()
		// BACK/FORWARD stand on the breadcrumb line,
		// aligned to the screen's left edge (v2.12.2);
		// the chain shifts right past them when the
		// margin is too narrow to hold both.
		bar = m.paintNavButtons(bar)
		fmt.Fprint(&b, bar+"\n")
	}
	// The table-of-contents panel is composited over the
	// viewport's painted lines (design B1), after the pan
	// transform, so it stays fixed while the text pans.
	// The corner frame (v2.4.6) paints after it, in the
	// separation column the panel leaves blank.
	view := m.paintCornerFrame(m.paintTocPanel(m.viewport.View()))
	if !m.breadcrumbVisible() && m.navButtonsRowHeight() == 0 &&
		!m.sourceView && m.currentBookmarked() {
		// Headingless and buttonless: the star is
		// frozen in the gutter of the first row, so
		// the bookmark state is never invisible
		// (v2.15.1). Source view carries no star.
		lines := strings.Split(view, "\n")
		if len(lines) > 0 {
			x := max(m.margin, m.tocOcclusion())
			lines[0] = m.paintBookmarkStar(lines[0], x)
			view = strings.Join(lines, "\n")
		}
	}
	fmt.Fprint(&b, view+"\n")

	// Footer
	m.statusBarView(&b)

	content := b.String()
	content = m.paintNotesPanel(m.paintSitePanelEdit(m.paintAnnotations(m.paintNoteOverlays(m.paintTextSelection(m.paintRefHighlight(m.paintSelection(m.paintLinkHover(content))))))))
	if m.overlayImage >= 0 &&
		m.overlayImage < len(m.canonImages) {
		// Image frame overlaying the text (v2.8.3; zoom
		// framed too, v2.9.2); the sixel paints inside
		// it, closing restores the text underneath.
		content = overlayModal(content, m.common.width,
			m.common.height, m.imageFrameBox())
	}
	if m.help != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.helpBox())
	}
	if m.aboutDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.aboutModal())
	}
	if m.deleteNoteDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.deleteNoteModal())
	}
	if m.saveAs != nil {
		// Save As is a centred modal over the page
		// (v2.3.3); the status bar stays underneath it.
		content = overlayModal(content, m.common.width,
			m.common.height, m.saveAsModal())
	}
	if m.siteSearchDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.siteSearchModal())
	}
	if m.bookmarkDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.bookmarkModal())
	}
	if m.annDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.annotationModal())
	}
	if m.notes.reattach != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.reattachModal())
	}
	if m.notes.conflict != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.conflictModal())
	}
	if m.errDlg != nil {
		content = overlayModal(content, m.common.width,
			m.common.height, m.errorModal())
	}
	return content
}

// copyDocumentSource copies the document's source
// contents (v2.15.1): the Markdown as authored, or the
// converted Markdown for a web/local HTML document —
// never the rendering.
func (m *pagerModel) copyDocumentSource() tea.Cmd {
	src := m.documentSource()
	termenv.Copy(src)
	_ = clipboard.WriteAll(src)
	return m.showStatusMessage(pagerStatusMessage{"Copied contents", false})
}

// linkNote builds the status-bar note for the selected link:
// "<index>/<total>  <destination as authored>". A destination too long
// for the bar is truncated from the left — the tail of a path or URL is
// the informative part (design F2).
func (m pagerModel) linkNote(logo, histHint, scrollPercent, helpNote string) string {
	link := m.links[m.selIdx]
	prefix := fmt.Sprintf("%d/%d  ", m.selIdx+1, len(m.links))
	dest := link.dest
	if link.kind == kindFold {
		dest = "enter: fold/unfold  " + link.text
	}
	if link.kind == kindNote && link.noteIdx < len(m.canonNotes) {
		dest = "enter/p: pin note  " + m.canonNotes[link.noteIdx].text
	}
	if link.kind == kindAnnotation {
		dest = "a: edit · alt+←/→ page · alt+↑/↓ layer  " + link.text
	}
	if link.kind == kindImage && link.imageIdx < len(m.canonImages) {
		dest = m.canonImages[link.imageIdx].src
	}
	if link.kind == kindSiteSearch {
		if m.sitePanelEdit != nil {
			dest = "type to search · enter: submit · esc: leave  " + link.dest
		} else {
			dest = "type in box · enter/click: focus · S: dialog  " + link.dest
		}
	}
	avail := m.common.width -
		ansi.PrintableRuneWidth(logo) -
		ansi.PrintableRuneWidth(histHint) -
		ansi.PrintableRuneWidth(scrollPercent) -
		ansi.PrintableRuneWidth(helpNote) -
		ansi.PrintableRuneWidth(prefix) - 2 // the spaces the bar wraps around the note
	if avail > 1 && runewidth.StringWidth(dest) > avail {
		dest = ellipsis + tailToWidth(dest, avail-1)
	}
	return prefix + dest
}

// tailToWidth returns the longest suffix of s fitting in w cells.
func tailToWidth(s string, w int) string {
	runes := []rune(s)
	total := 0
	for i := len(runes) - 1; i >= 0; i-- {
		rw := runewidth.RuneWidth(runes[i])
		if total+rw > w {
			return string(runes[i+1:])
		}
		total += rw
	}
	return s
}

// textSelectionActive reports whether the current text
// owner holds a selection Ctrl+C/Ctrl+X would act on
// (v2.16.1): the editor, a dialog field, a prompt/find
// field, or a root dialog field (statusSelection).
func (m *pagerModel) textSelectionActive(owner ownerKind) bool {
	switch owner {
	case ownerEditor:
		return m.notes.selActive
	case ownerEditorPrompt:
		return m.notes.promptFE.sel
	case ownerExploreFind:
		return m.explore.find != nil && m.explore.find.fe.sel
	case ownerSitePanel:
		return m.sitePanelEdit != nil && m.sitePanelEdit.fe.sel
	case ownerSaveAs:
		return m.saveAs != nil && !m.saveAs.buttonsFocused &&
			m.saveAs.fe.sel
	case ownerSiteSearchDlg:
		return m.siteSearchDlg != nil &&
			!m.siteSearchDlg.buttonsFocused && m.siteSearchDlg.fe.sel
	case ownerBookmarkDlg:
		if m.bookmarkDlg == nil {
			return false
		}
		switch m.bookmarkDlg.focus {
		case 0:
			return m.bookmarkDlg.feTitle.sel
		case 1:
			return m.bookmarkDlg.feSecond.sel
		}
	case ownerAnnotationDlg:
		if m.annDlg == nil {
			return false
		}
		switch m.annDlg.focus {
		case annFocusExplanation:
			return m.annDlg.editor.sel
		case annFocusHyperlink:
			return m.annDlg.feLink.sel
		case annFocusLayer:
			return m.annDlg.layerCreating && m.annDlg.feLayer.sel
		}
	case ownerOpen:
		return m.statusSelection
	}
	return false
}

// statusHintText is the status bar's hint segment
// (v2.16.1): one composition everywhere — owner, Esc next
// action, the most important keys for this owner and
// state, then the fixed global segment q/o/i where those
// keys are true. Hints follow state, not just owner: a
// selection replaces the standing context keys with the
// copy keys. No hint advertises a dead key: q/o/i type
// in text contexts and are omitted there; overlays show
// only the globals that act there (help: q; image: q/i).
// statusHintParts is the hint composition in segments:
// owner+Esc, context, globals.
func (m *pagerModel) statusHintParts(owner ownerKind) (string, string, string) {
	head := owner.name() + " · " + m.escActionFor(owner)
	var context string
	switch owner {
	case ownerBody, ownerBreadcrumbs, ownerDocnoteTitle:
		if m.tsel.active {
			context = "Ctrl+C/y copy source · Y copy rendered" +
				" · a annotate · Ctrl+r reference"
		} else if owner == ownerBreadcrumbs {
			context = "←/→ walk · Enter jump"
		} else if owner == ownerDocnoteTitle {
			context = "Enter info · ↓ edit"
		} else if m.search != nil && !m.search.editing {
			context = "n/N next/previous match"
		} else {
			context = "b Back · f Forward"
			if m.siteSearch != nil {
				context += " · S Site search"
			}
		}
	case ownerTOC:
		context = "Enter jump · j/k move"
	case ownerBackForward:
		context = "Enter go · ←/→ choose"
	case ownerExplore:
		context = "j/k move · Enter open · / find"
	case ownerHelp:
		context = "←/→ page · ↑/↓ scroll"
	case ownerImage:
		context = "z zoom"
	case ownerTooltip:
		context = "◀ ▶ page · Enter activate"
	case ownerSaveAs, ownerSiteSearchDlg, ownerBookmarkDlg,
		ownerAnnotationDlg, ownerOpen:
		if m.textSelectionActive(owner) {
			context = "Ctrl+C copy · Ctrl+X cut"
		} else {
			context = "Tab fields/buttons · Alt+letter shortcut"
		}
	case ownerEditor, ownerEditorPrompt, ownerExploreFind,
		ownerSitePanel:
		if m.textSelectionActive(owner) {
			context = "Ctrl+C copy · Ctrl+X cut"
		} else if owner != ownerEditor {
			context = "Enter confirm"
		}
	case ownerSearchInput:
		context = "Enter confirm"
	case ownerPageInfo, ownerError, ownerAbout:
		context = "Enter OK"
	case ownerExit, ownerReattach, ownerConflict,
		ownerDeleteNote:
		context = "←/→ choose · Enter confirm"
	}
	// The fixed global segment, only where true.
	globals := ""
	switch owner {
	case ownerBody, ownerTOC, ownerExplore, ownerBackForward,
		ownerBreadcrumbs, ownerDocnoteTitle, ownerTooltip:
		globals = "q quit · o open · i info"
	case ownerHelp:
		globals = "q quit · i about"
	case ownerImage:
		globals = "q quit · i info"
	}
	return head, context, globals
}

func (m *pagerModel) statusHintText(owner ownerKind) string {
	head, context, globals := m.statusHintParts(owner)
	parts := []string{head}
	if context != "" {
		parts = append(parts, context)
	}
	if globals != "" {
		parts = append(parts, globals)
	}
	return " " + strings.Join(parts, " · ") + " "
}

// statusHintFit fits the hint segment to maxWidth cells:
// the standing context segment yields first, preserving
// owner, Esc and the globals; a selection's copy keys
// outrank the globals, since they are the point of the
// state. Truncation is the last resort (R27).
func (m *pagerModel) statusHintFit(owner ownerKind, maxWidth int) string {
	full := m.statusHintText(owner)
	if runewidthOf(full) <= maxWidth {
		return full
	}
	head, context, globals := m.statusHintParts(owner)
	selection := m.tsel.active || m.textSelectionActive(owner)
	var variants [][]string
	if selection && context != "" {
		variants = append(variants, []string{head, context})
	}
	if globals != "" {
		variants = append(variants, []string{head, globals})
	}
	if context != "" {
		variants = append(variants, []string{head, context})
	}
	fit := ""
	for _, kept := range variants {
		cand := " " + strings.Join(kept, " · ") + " "
		if runewidthOf(cand) <= maxWidth {
			fit = cand
			break
		}
		if fit == "" {
			fit = cand
		}
	}
	if fit == "" {
		fit = " " + head + " "
	}
	if runewidthOf(fit) > maxWidth {
		fit = truncate.StringWithTail(fit,
			uint(max(maxWidth, 0)), ellipsis)
	}
	return fit
}

func (m pagerModel) statusBarView(b *strings.Builder) {
	const (
		minPercent               float64 = 0.0
		maxPercent               float64 = 1.0
		percentToStringMagnitude float64 = 100.0
	)

	// The search input (design B15) owns the bottom line
	// while it is open. Save As (design B16) is a centred
	// modal since v2.3.3 and leaves the bar alone.
	if m.search != nil && m.search.editing {
		fmt.Fprint(b, m.searchView())
		return
	}

	showStatusMessage := m.state == pagerStateStatusMessage
	styles := m.common.styles

	// The loading spinner (v1.10.0) wins the status bar while
	// a load runs past its appearance delay: frame and label
	// at the bar's left end, scroll percent and help kept.
	if spin, ok := m.loads().spinnerText(time.Now()); ok {
		percent := math.Max(minPercent, math.Min(maxPercent, m.viewport.ScrollPercent()))
		scrollPercent := styles.statusBarScrollPosStyle(fmt.Sprintf(" %3.f%% ", percent*percentToStringMagnitude))
		helpNote := styles.statusBarHelpStyle(" " + m.escAction() + " ")
		note := truncate.StringWithTail(" "+spin+" ", uint(max(0, //nolint:gosec
			m.common.width-
				ansi.PrintableRuneWidth(scrollPercent)-
				ansi.PrintableRuneWidth(helpNote),
		)), ellipsis)
		note = styles.statusBarNoteStyle(note)
		padding := max(0,
			m.common.width-
				ansi.PrintableRuneWidth(note)-
				ansi.PrintableRuneWidth(scrollPercent)-
				ansi.PrintableRuneWidth(helpNote),
		)
		fmt.Fprintf(b, "%s%s%s%s",
			note,
			styles.statusBarNoteStyle(strings.Repeat(" ", padding)),
			scrollPercent,
			helpNote,
		)
		return
	}

	// Logo
	logo := zoggLogoView(m.common.styles)

	// Scroll percent
	percent := math.Max(minPercent, math.Min(maxPercent, m.viewport.ScrollPercent()))
	scrollPercent := fmt.Sprintf(" %3.f%% ", percent*percentToStringMagnitude)
	if showStatusMessage {
		scrollPercent = styles.statusBarMessageScrollPosStyle(scrollPercent)
	} else {
		scrollPercent = styles.statusBarScrollPosStyle(scrollPercent)
	}

	// Owner + Esc-next + true hints only (R25): the bar
	// names the input owner and what Esc does next; hints
	// show only where pressing the key does that thing.
	// Contextual hints live here and nowhere else.
	owner := m.owner()
	if m.statusOwner != nil {
		owner = *m.statusOwner
	}
	var helpNote string
	if owner == ownerBody || owner == ownerTOC ||
		owner == ownerExplore || owner == ownerBackForward ||
		owner == ownerBreadcrumbs || owner == ownerDocnoteTitle {
		if showStatusMessage {
			helpNote = styles.statusBarMessageHelpStyle(" ? Help ")
		} else {
			helpNote = styles.statusBarHelpStyle(" ? Help ")
		}
	}
	// Hints yield before the bar overflows (R27), and
	// yield to the note: reserve room for the destination
	// or document name the bar also carries.
	// A link destination is content and reserves its
	// width; a document name yields to the hints.
	noteReserve := min(max(len(m.currentDocument.Note)+2, 8), 12)
	if m.selIdx >= 0 && m.selIdx < len(m.links) {
		noteReserve = min(max(len(m.links[m.selIdx].dest)+8, 8), 48)
	}
	if showStatusMessage {
		noteReserve = min(max(len(m.statusMessage)+2, 8), 48)
	}
	maxHint := max(m.common.width-ansi.PrintableRuneWidth(logo)-
		ansi.PrintableRuneWidth(scrollPercent)-
		ansi.PrintableRuneWidth(helpNote)-noteReserve, 0)
	histHintText := m.statusHintFit(owner, maxHint)
	var histHint string
	if showStatusMessage {
		histHint = styles.statusBarMessageStyle(histHintText)
	} else {
		histHint = styles.statusBarNoteStyle(histHintText)
	}

	// Note
	var note string
	if showStatusMessage {
		note = m.statusMessage
	} else if m.search != nil {
		// An active search shows its position and string
		// (design B15).
		note = m.searchNote()
	} else if m.navFocus == navFocusBack {
		note = "BACK"
	} else if m.navFocus == navFocusForward {
		note = "FORWARD"
	} else if m.navTab == navTabExplore && m.tocOpen() && m.navFocus == navFocusExplore {
		note = m.exploreStatusLine()
		if note == "" {
			if n := m.exploreSelected(); n != nil {
				note = n.label
			}
		}
	} else if m.navTab == navTabContents && m.navFocus == navFocusContents && m.tocSel >= 0 && m.tocSel < len(m.toc) {
		// zogg: show the table-of-contents entry the walk is
		// on (design B1), as the link note shows a selected link.
		note = fmt.Sprintf("%d/%d  %s", m.tocSel+1, len(m.toc), m.toc[m.tocSel].text)
	} else if m.sourceView {
		// View source (design B19): the bar says so.
		note = "[source] " + m.currentDocument.Note
	} else if m.selIdx >= 0 && m.selIdx < len(m.links) {
		// zogg: show the selected link's destination (design F2).
		note = m.linkNote(logo, histHint, scrollPercent, helpNote)
	} else {
		note = m.currentDocument.Note
	}
	note = truncate.StringWithTail(" "+note+" ", uint(max(0, //nolint:gosec
		m.common.width-
			ansi.PrintableRuneWidth(logo)-
			ansi.PrintableRuneWidth(histHint)-
			ansi.PrintableRuneWidth(scrollPercent)-
			ansi.PrintableRuneWidth(helpNote),
	)), ellipsis)
	if showStatusMessage {
		note = styles.statusBarMessageStyle(note)
	} else {
		note = styles.statusBarNoteStyle(note)
	}

	// Empty space
	padding := max(0,
		m.common.width-
			ansi.PrintableRuneWidth(logo)-
			ansi.PrintableRuneWidth(histHint)-
			ansi.PrintableRuneWidth(note)-
			ansi.PrintableRuneWidth(scrollPercent)-
			ansi.PrintableRuneWidth(helpNote),
	)
	emptySpace := strings.Repeat(" ", padding)
	if showStatusMessage {
		emptySpace = styles.statusBarMessageStyle(emptySpace)
	} else {
		emptySpace = styles.statusBarNoteStyle(emptySpace)
	}

	fmt.Fprintf(b, "%s%s%s%s%s%s",
		logo,
		histHint,
		note,
		emptySpace,
		scrollPercent,
		helpNote,
	)
}

// COMMANDS

// renderCmd renders md through glamour as a tracked load
// (v1.10.0): the status-bar spinner covers the render —
// Mermaid substitution included — and Esc can cancel a
// navigation render back to prevDoc, the document it replaces
// (nil for a same-document render: resize, reload, first
// paint). The render's copy of the model carries the load's
// context, so cancelling kills its renderer subprocesses.
func (m *pagerModel) renderCmd(md string, prevDoc *markdown, prevRemoteBase string, supersedeWeb bool) tea.Cmd {
	if supersedeWeb {
		// This render replaces the document; a fetch still in
		// flight for another one is moot. A resize render
		// passes false: it re-renders the document showing and
		// must not cancel the load it happens during.
		m.loads().cancelWeb()
	}
	ctx, cancel := context.WithCancel(context.Background())
	l, tick := m.beginLoad(loadRender, "Rendering", cancel)
	l.prevDoc = prevDoc
	l.prevRemoteBase = prevRemoteBase
	id := l.id
	m.renderCtx = ctx
	snapshot := *m
	render := func() tea.Msg {
		b, err := glamourRender(snapshot, md)
		if err != nil {
			log.Error("error rendering with Glamour", "error", err)
			return errMsg{err: err, loadID: id}
		}
		return contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, headings: b.headings, margin: b.margin, srcMap: b.srcMap, srcLines: b.srcLines, details: b.details, paragraphs: b.paragraphs, notes: b.notes, images: b.images, width: snapshot.bodyAreaWidth(), loadID: id}
	}
	return tea.Batch(tick, render)
}

// centredIndent returns the left indent that centres a textWidth-wide
// column in a termWidth-wide terminal: half the surplus, capped at
// maxIndent and never negative — a terminal no wider than the column
// gets indent 0.
func centredIndent(termWidth, textWidth, maxIndent int) int {
	if termWidth <= textWidth {
		return 0
	}
	return min((termWidth-textWidth)/2, max(0, maxIndent))
}

// This is where the magic happens.
func glamourRender(m pagerModel, markdown string) (linkBuild, error) {
	if !m.common.cfg.GlamourEnabled {
		lines := strings.Split(markdown, "\n")
		srcMap := make([]srcRange, len(lines))
		for i := range srcMap {
			srcMap[i] = srcRange{i, i}
		}
		return linkBuild{content: markdown, srcMap: srcMap, srcLines: lines}, nil
	}

	// The original source lines, for source copy (design B10);
	// the substitution below reports how its lines map back.
	srcLines := strings.Split(markdown, "\n")

	// A remote document is always Markdown — fetched Markdown, or
	// a converter's output — whatever its URL's extension says
	// (design B3).
	// A local HTML document's body is converted Markdown
	// (v2.9.3), never code, whatever its extension says.
	isCode := m.remoteBase == "" && !utils.IsMarkdownFile(m.currentDocument.Note) &&
		!isHTMLPath(m.currentDocument.Note)

	// <details> regions become ordinary Markdown — summary
	// paragraph plus body — so the body renders as Markdown
	// and the region folds to its summary (design B2).
	// detailsMap maps transformed lines back to the original
	// source for source copy.
	var detailsMap []srcRange
	var detailsRegions []detailsRegionSrc
	if !isCode {
		markdown, detailsMap, detailsRegions = transformDetails(markdown)
	}

	// Passage references (design B41) become compact ¶
	// links; line-preserving, like the transforms below.
	if !isCode {
		markdown = m.transformDocRefs(markdown)
	}

	// Wikilinks become standard Markdown links (design B23),
	// resolved against the document; line-preserving, so the
	// source map still addresses the original text.
	if !isCode {
		markdown = m.transformWikilinks(markdown)
	}

	// Sidenotes (design B8) lift out; images (design B28)
	// become placeholder links when the terminal can show
	// them. Both line-preserving for the source map.
	var notes []sideNote
	var images []docImage
	if !isCode {
		mode := m.common.cfg.Sidenotes
		if mode != "pinned" && mode != "endnotes" {
			mode = "tooltip"
		}
		markdown, notes = transformSidenotes(markdown, mode)
		if m.common.cfg.SixelSupported {
			markdown, images = transformImages(markdown)
		}
	}

	// Mermaid blocks are rendered by the external renderer before
	// glamour sees the document (design B14).
	var subst []srcRange
	markdown, subst = m.substituteMermaidDiagrams(markdown)
	// The notes panel (design B38) takes the right margin
	// first; the column may shift left into empty margin
	// but never under the navbar and never narrower
	// (v2.16.5): the render area is the viewport less the
	// panel's reserved width, capped beside the column,
	// and any excess panel width overlaps the text.
	area := m.bodyAreaWidth()
	width := max(0, min(int(m.common.cfg.GlamourMaxWidth), area)) //nolint:gosec
	if !isCode {
		// The gutter is kept on narrow terminals by
		// shrinking the column (v2.15.1).
		width = max(1, min(width, area-textGutter))
	}
	if isCode {
		width = 0
	}

	// zogg: the centred column's margin. The margin centres the
	// column: half the terminal's surplus over the column width,
	// capped at the configured MaxIndent (default 50), so a very
	// wide terminal does not push the text out to the middle of
	// nowhere. Lines are NOT clipped here (design B9): the
	// canonical content keeps every line's full extent — code
	// lines run past the terminal's right edge in it — and the
	// pager's pan transform clips the shifted lines to the
	// viewport at display time, so the overflow stays reachable
	// by panning and link fragments carry their true extents.
	margin := 0
	if !isCode {
		// Preserve the full-width left margin while it
		// fits beside the panel (the panel then lives
		// purely in the right margin and the text does
		// not move); eat into it only as needed. The
		// gutter stands right of the margin, eating
		// into the right surplus, so the text shifts
		// exactly two cells right and the panel/corner
		// geometry anchored on the margin is unchanged
		// (v2.15.1).
		fullWidth := max(0, min(int(m.common.cfg.GlamourMaxWidth), m.viewport.Width()))    //nolint:gosec
		margin = centredIndent(m.viewport.Width(), fullWidth, int(m.common.cfg.MaxIndent)) //nolint:gosec
		margin = min(margin, max(area-width-textGutter, 0))
	}
	// columnMargin is where the rendered column starts:
	// margin plus the fold-indicator gutter.
	columnMargin := margin
	if !isCode {
		columnMargin += textGutter
	}

	styleOpt := utils.GlamourStyle(m.common.cfg.GlamourStyle, isCode)
	diagramStyleOpt := styleOpt
	if !isCode {
		styleOpt = utils.GlamourStyleForPager(m.common.cfg.GlamourStyle)
		// Externally rendered diagrams ignore the
		// stylesheet's code_block style (v2.4.7).
		diagramStyleOpt = utils.GlamourStyleForPagerDiagram(m.common.cfg.GlamourStyle)
	}
	docMargin, _ := utils.DocumentMargin(m.common.cfg.GlamourStyle)

	// The zogg renderer configuration (design F0-F3, B4). This is the
	// fork's intended combination: hide link destinations everywhere they
	// would be printed, locate them from the rendered link map instead;
	// frame tables with heavy box borders; indent sections by heading
	// level; give top-level lists a small inside indent; render H1 in
	// ALL CAPS. Implicit filesystem links and reference-definition
	// links are supplied as extra links and may match inside code
	// blocks.
	//
	// sectionIndent says whether the fork's own section indentation is
	// responsible for the segment: it is for a segment that starts at a
	// top-level heading (the fork can track the heading), and off for a
	// continuation segment, which starts mid-section and is indented here.
	newRenderer := func(wrap int, sectionIndent bool, extra []glamour.ExtraLink, diagram bool, bodyWidth, wideWidth int) (*glamour.TermRenderer, error) {
		segStyleOpt := styleOpt
		if diagram {
			segStyleOpt = diagramStyleOpt
		}
		options := []glamour.TermRendererOption{
			segStyleOpt,
			glamour.WithWordWrap(wrap),
			glamour.WithLinkDestinationPolicy(glamansi.LinkDestinationsHidden),
			glamour.WithTableFrame(glamansi.TableFrameHeavyBox),
			glamour.WithListBaseIndent(2),
			glamour.WithListItemParagraphSeparation(),
			glamour.WithH1Uppercase(),
			glamour.WithLinksInCodeBlocks(),
			// Code block wrap widths (v2.6.1): inert
			// unless the stylesheet sets code_block
			// "wrap": "body" or "wide"; externally
			// rendered diagrams clear the whole
			// code_block style, wrap included.
			glamour.WithCodeBlockWrapWidths(bodyWidth, wideWidth),
			// Truecolor chroma (v2.6.2): stylesheet hex
			// colours render as authored (48;2;…), not
			// quantised to the 256-colour palette.
			glamour.WithChromaFormatter("terminal16m"),
		}
		if sectionIndent {
			// Zero selects the fork's default step of 3, cap 12; the
			// body content sits one column deeper than its heading.
			options = append(options, glamour.WithSectionIndentation(0))
		}
		if len(extra) > 0 {
			options = append(options, glamour.WithExtraLinks(extra...))
		}
		if m.common.cfg.PreserveNewLines {
			options = append(options, glamour.WithPreservedNewLines())
		}
		return glamour.NewTermRenderer(options...)
	}

	if isCode {
		markdown = utils.WrapCodeBlock(markdown, filepath.Ext(m.currentDocument.Note))
	}

	// The source analysis must model the case the style renders
	// headings in: the pager forces H1 uppercase, and the style
	// itself may uppercase any level (Paulo's stylesheet sets
	// `upper` on the base heading block, which glamour cascades
	// to every level). A heading whose rendered form is not
	// modelled is never located in the rendered text and loses
	// its anchor and its table-of-contents entry (design B1,
	// v1.9.2). A style that cannot be resolved falls back to the
	// H1-only model; the renderer fails on it below anyway.
	upper := [7]bool{1: true}
	if flags, err := utils.HeadingUpperFlags(m.common.cfg.GlamourStyle); err == nil {
		for level := range flags {
			upper[level] = upper[level] || flags[level]
		}
	}
	a := analyzeSourceUpper(markdown, upper)
	// Extra links for the fork: reference-definition links (design
	// B5) first, so they win over implicit filesystem links of the
	// same text, then implicit links (design F0).
	var extra []srcLink
	if !isCode {
		extra = append(extra, scanRefDefLinks(a, m.mermaidArt)...)
		// Implicit links are filesystem-rooted: a remote
		// document has no directory to root them in (design
		// B3). Reference-definition links still apply.
		if m.common.cfg.ImplicitLinks && m.remoteBase == "" {
			extra = append(extra, scanImplicitLinks(a, markdown, m.currentDocument.localPath)...)
		}
	}

	var out string
	var outLinks []glamour.Link
	var renSegs []renderedSegment
	var sizingShift []int
	var srcMap []srcRange
	if isCode {
		r, err := newRenderer(width, false, nil, false, m.viewport.Width(), m.viewport.Width())
		if err != nil {
			return linkBuild{}, fmt.Errorf("error creating glamour renderer: %w", err)
		}
		out, err = r.Render(markdown)
		if err != nil {
			return linkBuild{}, fmt.Errorf("error rendering markdown: %w", err)
		}
		out = strings.TrimSpace(out)
	} else {
		var err error
		out, outLinks, renSegs, err = renderWithSegments(newRenderer, markdown, width, m.viewport.Width(), columnMargin, docMargin, a, extra, m.mermaidArt)
		if err != nil {
			return linkBuild{}, err
		}
		// The rendered-line to source-line map (design B10),
		// built on the pre-sizing output; sizing expands it
		// below alongside the link fragments.
		srcMap = buildSourceMap(out, renSegs, subst, strings.Split(markdown, "\n"))
		// Text sizing enlarges headings by adding terminal rows. The link
		// map was produced before sizing, so shift its line numbers to
		// match the content the pager will display.
		sized := utils.ApplyTextSizing(out)
		if sized != out {
			shift := utils.TextSizingLineShift(out)
			sizingShift = shift
			for i := range outLinks {
				for j := range outLinks[i].Fragments {
					line := outLinks[i].Fragments[j].Line
					if line >= 0 && line < len(shift) {
						outLinks[i].Fragments[j].Line = line + shift[line]
					}
				}
			}
			// Expand the source map over the added rows: a
			// sized heading's extra rows map where its line
			// maps.
			sizedLines := strings.Count(sized, "\n") + 1
			expanded := make([]srcRange, sizedLines)
			for i := range expanded {
				expanded[i] = srcRange{-1, -1}
			}
			for i, r := range srcMap {
				if i < len(shift) && i+shift[i] < sizedLines {
					expanded[i+shift[i]] = r
				}
			}
			fillUnmapped(expanded)
			srcMap = expanded
			out = sized
		}
	}

	// trim lines
	lines := strings.Split(out, "\n")

	var content strings.Builder
	for i, s := range lines {
		if isCode || m.common.cfg.ShowLineNumbers {
			content.WriteString(m.common.styles.lineNumberStyle(fmt.Sprintf("%"+fmt.Sprint(lineNumberWidth)+"d", i+1)))
		}
		content.WriteString(s)

		// don't add an artificial newline after the last split
		if i+1 < len(lines) {
			content.WriteRune('\n')
		}
	}

	rendered := content.String()
	if isCode {
		// A code document shows its source; rendered lines map
		// to source lines in order, clamped at the end.
		renLines := strings.Split(rendered, "\n")
		srcMap = make([]srcRange, len(renLines))
		for i := range srcMap {
			ln := min(i, len(srcLines)-1)
			srcMap[i] = srcRange{ln, ln}
		}
		return linkBuild{content: rendered, srcMap: srcMap, srcLines: srcLines}, nil
	}

	// Centre the column: every line gets the margin prefix, so the
	// rendered content and the link map's cell columns both shift by the
	// same amount (buildLinkBuild adds it to the fragments).
	if columnMargin > 0 {
		// Wide-table lines (v2.4.7) omit part of the margin
		// prefix: their frame centres on the column and
		// breaks into the margin. renSegs address the
		// pre-sizing output; sizingShift maps them forward.
		trimByLine := map[int]int{}
		for _, rs := range renSegs {
			if rs.prefixTrim == 0 || rs.renLo < 0 {
				continue
			}
			for ln := rs.renLo; ln <= rs.renHi; ln++ {
				at := ln
				if ln < len(sizingShift) {
					at = ln + sizingShift[ln]
				}
				trimByLine[at] = rs.prefixTrim
			}
		}
		lines = strings.Split(rendered, "\n")
		for i := range lines {
			lines[i] = strings.Repeat(" ", max(columnMargin-trimByLine[i], 0)) + lines[i]
		}
		rendered = strings.Join(lines, "\n")
	}

	build := buildLinkBuild(rendered, outLinks, a, columnMargin, extra)
	// The recorded margin stays the centring anchor;
	// heading indents are relative to the text column.
	build.margin = margin
	// Details regions in rendered coordinates, read off the
	// source map while it still addresses transformed lines;
	// then compose the map back to the original source.
	if len(detailsRegions) > 0 {
		build.details = detailsFoldables(detailsRegions, srcMap)
	}
	build.paragraphs = paragraphFoldables(a.paragraphs, subst, srcMap)
	if detailsMap != nil {
		for i, r := range srcMap {
			if r.lo < 0 {
				continue
			}
			lo := min(r.lo, len(detailsMap)-1)
			hi := min(max(r.hi, lo), len(detailsMap)-1)
			srcMap[i] = srcRange{detailsMap[lo].lo, detailsMap[hi].hi}
		}
	}
	build.srcMap = srcMap
	build.srcLines = srcLines
	// Explicit fragment targets (v2.7.5) join the heading
	// slugs in the anchor table, resolved to rendered lines
	// through the source map. An explicit id wins over a
	// heading slug of the same name, as in a browser.
	// Note/image stops (designs B8/B28): placeholder
	// destinations become their kinds, tables attached.
	build.notes = notes
	build.images = images
	for i := range build.links {
		l := &build.links[i]
		switch {
		case strings.HasPrefix(l.dest, "zogg-note:"):
			l.kind = kindNote
			fmt.Sscanf(l.dest, "zogg-note:%d", &l.noteIdx)
			if l.noteIdx >= 0 && l.noteIdx < len(build.notes) {
				build.notes[l.noteIdx].canonLine = l.firstLine()
			}
		case strings.HasPrefix(l.dest, "zogg-image:"):
			l.kind = kindImage
			fmt.Sscanf(l.dest, "zogg-image:%d", &l.imageIdx)
			if l.imageIdx >= 0 && l.imageIdx < len(build.images) {
				build.images[l.imageIdx].canonLine = l.firstLine()
			}
		}
	}
	if m.common.cfg.ShowImages {
		// Preload by default (design B28, v2.8.3 reading):
		// decode in the render so the overlay frame opens
		// at once on click/Enter; no overlay auto-opens.
		for i := range build.images {
			if data, err := m.loadImageBytes(build.images[i].src); err == nil {
				if img, err := decodeImage(data); err == nil {
					build.images[i].decoded = img
				}
			}
		}
	}
	plainLines := strings.Split(buildPlainMap(build.content).plain, "\n")
	// Index the source map once (v2.9.0): resolving each
	// anchor by scanning every rendered line was
	// O(anchors × lines) — 1326 × 22385 on a Gutenberg
	// book, the bulk of its render time.
	anchorIdx := buildAnchorIndex(srcMap, plainLines)
	for _, tgt := range a.anchorTargets {
		if line, ok := anchorIdx.lookup(tgt); ok {
			build.anchors[tgt.id] = line
		}
	}
	return build, nil
}

// anchorIndex resolves explicit anchor targets against the
// source map in O(1) per target after one pass.
type anchorIndex struct {
	// bySourceLine[sourceLine] is the first non-blank
	// rendered line whose source range covers it.
	bySourceLine map[int]int
	// nextAfter[sourceLine] is the first non-blank rendered
	// line whose source range starts after it.
	nextAfter map[int]int
	last      int
}

func buildAnchorIndex(srcMap []srcRange, plainLines []string) anchorIndex {
	idx := anchorIndex{
		bySourceLine: map[int]int{},
		nextAfter:    map[int]int{},
		last:         len(srcMap) - 1,
	}
	nonBlank := func(i int) bool {
		return i < len(plainLines) &&
			strings.TrimSpace(plainLines[i]) != ""
	}
	maxSrc := -1
	for _, r := range srcMap {
		if r.hi > maxSrc {
			maxSrc = r.hi
		}
	}
	// nextAfter: sweep rendered lines from the bottom,
	// remembering the first non-blank line seen whose
	// range starts after each source line.
	next := -1
	// firstStartAfter[s] via ranges sorted by lo is not
	// guaranteed monotonic in rendered order, but source
	// ranges are monotonic in practice (alignment is
	// monotonic); collect candidate per lo first.
	firstByLo := map[int]int{}
	for i, r := range srcMap {
		if r.lo < 0 || !nonBlank(i) {
			continue
		}
		if _, ok := firstByLo[r.lo]; !ok {
			firstByLo[r.lo] = i
		}
		if r.hi-r.lo > 4096 {
			continue // a whole-fence range; nextAfter covers it
		}
		for s := r.lo; s <= r.hi; s++ {
			if _, ok := idx.bySourceLine[s]; !ok {
				idx.bySourceLine[s] = i
			}
		}
	}
	for s := maxSrc; s >= 0; s-- {
		if next >= 0 {
			idx.nextAfter[s] = next
		}
		if i, ok := firstByLo[s+1]; ok {
			// A rendered line starting at s+1 is the first
			// starting after s unless an earlier rendered
			// line starts later-but-smaller; rendered order
			// follows source order, so keep the minimum
			// rendered index among starts > s.
			if next < 0 || i < next {
				next = i
			}
		}
	}
	return idx
}

func (idx anchorIndex) lookup(tgt anchorTarget) (int, bool) {
	if !tgt.sole {
		if line, ok := idx.bySourceLine[tgt.line]; ok {
			return line, true
		}
	}
	if line, ok := idx.nextAfter[tgt.line]; ok {
		return line, true
	}
	if idx.last >= 0 {
		return idx.last, true
	}
	return 0, false
}

// renderedLineForAnchor maps an explicit anchor target's
// source line to a rendered line through the source map
// (v2.7.5). A marker alone on its line targets the next
// non-blank content line after it; an inline marker
// targets the rendered line its own source line produced.
func renderedLineForAnchor(srcMap []srcRange, plainLines []string, tgt anchorTarget) (int, bool) {
	nonBlank := func(i int) bool {
		return i < len(plainLines) &&
			strings.TrimSpace(plainLines[i]) != ""
	}
	if !tgt.sole {
		for i, r := range srcMap {
			if r.lo >= 0 && r.lo <= tgt.line && tgt.line <= r.hi &&
				nonBlank(i) {
				return i, true
			}
		}
	}
	for i, r := range srcMap {
		if r.lo > tgt.line && nonBlank(i) {
			return i, true
		}
	}
	if len(srcMap) > 0 {
		return len(srcMap) - 1, true
	}
	return 0, false
}

func (m *pagerModel) initWatcher() {
	var err error
	m.watcher, err = fsnotify.NewWatcher()
	if err != nil {
		log.Error("error creating fsnotify watcher", "error", err)
	}
}

func (m *pagerModel) watchFile() tea.Msg {
	// No watcher (creation failed, e.g. fd exhaustion):
	// nothing to watch with.
	if m.watcher == nil {
		return nil
	}
	// A remote document has no directory to watch (design B3).
	if isRemoteURL(m.currentDocument.localPath) {
		return nil
	}
	dir := m.localDir()

	if err := m.watcher.Add(dir); err != nil {
		log.Error("error adding dir to fsnotify watcher", "error", err)
		return nil
	}

	log.Info("fsnotify watching dir", "dir", dir)

	for {
		select {
		case event, ok := <-m.watcher.Events:
			if !ok || event.Name != m.currentDocument.localPath {
				continue
			}

			if !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) {
				continue
			}

			log.Debug("fsnotify event", "file", event.Name, "event", event.Op)
			return reloadMsg{}
		case err, ok := <-m.watcher.Errors:
			if !ok {
				continue
			}
			log.Debug("fsnotify error", "dir", dir, "error", err)
		}
	}
}

func (m *pagerModel) unwatchFile() {
	if isRemoteURL(m.currentDocument.localPath) {
		return
	}
	dir := m.localDir()

	err := m.watcher.Remove(dir)
	if err == nil {
		log.Debug("fsnotify dir unwatched", "dir", dir)
	} else {
		log.Error("fsnotify fail to unwatch dir", "dir", dir, "error", err)
	}
}

func (m *pagerModel) localDir() string {
	return filepath.Dir(m.currentDocument.localPath)
}

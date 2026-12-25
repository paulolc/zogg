// Package ui provides the main UI for the zogg application.
package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/log"
	"github.com/paulolc/zogg/src/utils"
)

const (
	statusMessageTimeout = time.Second * 3 // how long to show status messages like "stashed!"
	ellipsis             = "…"
)

// NewProgram returns a new Tea program. The returned cleanup function
// restores the terminal state and must be called after the program exits.
func NewProgram(cfg Config, content string) (*tea.Program, func()) {
	log.Debug(
		"Starting zogg",
		"glamour",
		cfg.GlamourEnabled,
	)

	m := newModel(cfg, content)

	if utils.TextSizingEnabled() {
		if tty, state, err := openRawTerminal(); err == nil {
			painter := newRawPainter(os.Stdout, tty, state, cfg.EnableMouse)
			prog := tea.NewProgram(
				paintModel{inner: m, painter: painter},
				tea.WithoutRenderer(),
				tea.WithInput(tty),
			)
			painter.watchResize(prog)
			return prog, painter.stop
		}
	}

	return tea.NewProgram(m), func() {}
}

// FinalLocation is the line zogg prints to stdout after the
// TUI quits (design B20): the full path or address of what it
// was showing, ready to copy and paste from the terminal. It
// takes the final model prog.Run returned — the plain model,
// or the text-sizing paintModel wrapping it — and returns ""
// when print_location_on_exit is off or there is nothing to
// print (piped input).
func FinalLocation(final tea.Model) string {
	switch m := final.(type) {
	case model:
		return m.exitLocation()
	case paintModel:
		return FinalLocation(m.inner)
	}
	return ""
}

// ExitCode is the process exit code for the final model
// (v2.9.3): ExitRestart when the reader chose RESTART in
// the shell-mode exit dialog, ExitDisconnect otherwise.
// The wrapper loop (scripts/zogg-shell.sh) restarts on
// ExitRestart and breaks — disconnecting — on anything
// else.
func ExitCode(final tea.Model) int {
	switch m := final.(type) {
	case model:
		if m.restart {
			return ExitRestart
		}
	case paintModel:
		return ExitCode(m.inner)
	}
	return ExitDisconnect
}

// exitLocation computes the B20 line from the final state: the
// current document's absolute path or final URL (with
// #fragment on an anchor stop), or the start directory's
// absolute path when quitting from EXPLORE with no
// document loaded.
func (m model) exitLocation() string {
	if m.common.cfg.ShellMode || !m.common.cfg.PrintLocationOnExit {
		return ""
	}
	if loc := m.pager.exitLocation(); loc != "" {
		return loc
	}
	if m.pager.renderedPath != "" ||
		m.pager.currentDocument.localPath != "" ||
		m.pager.currentDocument.Body != "" {
		return ""
	}
	// No document (EXPLORE startup): the browsed directory.
	dir := m.common.cwd
	if dir == "" {
		dir = m.common.cfg.Path
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		// The configured path names a file (a document was
		// opened from it and the reader returned to the
		// listing): the listing browses its directory.
		dir = filepath.Dir(dir)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// exitLocation is the pager's B20 line: the current stop's
// absolute file path as opened (symlinks not resolved) or a
// remote document's final URL, with #fragment appended on an
// anchor stop. Piped input has no path and prints nothing; a
// startup URL load that never landed still prints its address.
func (m *pagerModel) exitLocation() string {
	path := m.renderedPath
	if path == "" {
		path = m.currentDocument.localPath
	}
	if path == "" {
		return ""
	}
	loc := path
	if !isRemoteURL(path) && !isJoplinURI(path) {
		if abs, err := filepath.Abs(path); err == nil {
			loc = abs
		}
	}
	if m.histIdx >= 0 && m.histIdx < len(m.hist) {
		if e := m.hist[m.histIdx]; e.anchor && e.anchorSlug != "" && e.path == path {
			loc += "#" + e.anchorSlug
		}
	}
	return loc
}

type errMsg struct {
	err error
	// loadID ties a render failure to its tracked load
	// (v1.10.0), so the spinner ends with it.
	loadID int
}

func (e errMsg) Error() string { return e.err.Error() }

type statusMessageTimeoutMsg applicationContext

// fetchedMarkdownMsg carries a loaded local document.
type fetchedMarkdownMsg *markdown

// applicationContext indicates the area of the application something applies
// to. Occasionally used as an argument to commands and messages.
type applicationContext int

const pagerContext applicationContext = iota

// state is the top-level application state.
type state int

const stateShowDocument state = iota

func (s state) String() string {
	return map[state]string{
		stateShowDocument: "showing document",
	}[s]
}

// Common stuff we'll need to access in all models.
type commonModel struct {
	cfg    Config
	cwd    string
	width  int
	height int
	styles Styles

	// webCache is the session's remote-document cache (design
	// B3); it lives here so it outlives any one document.
	// Created lazily by the pager's remoteCache accessor.
	webCache *webCache

	// docRefCache is the B41 hash-to-snapshot index and
	// resolution cache, shared by renders.
	docRefCache *docRefCache

	// openHistory is the Open dialog's recorded opens
	// (design B22), most-recent-first; loaded from and
	// persisted with the session state, RAM-only under
	// session_persistence: memory (design B21).
	openHistory []string

	// dlgCache is the session dialog-contents cache and
	// field history (v2.16.3), created lazily.
	dlgCache *dialogCacheState

	// persistedFolds is the per-document fold state loaded
	// from the state file (design B2, persist_folds).
	persistedFolds map[string]map[string]bool

	// scrollPositions is the per-document scroll memory
	// (v2.13.4), loaded from and saved with the session
	// state; RAM-only under session_persistence: memory.
	scrollPositions map[string]int

	// notesWidth / notesCollapsed are the notes panel's
	// remembered geometry (design B38), loaded from the
	// state file for the pager's initial panel state.
	notesWidth         int
	notesWidthManual   bool
	notesCollapsed     bool
	navWidth           int
	sortFiles          string
	sortJoplin         string
	sortBookmarks      string
	lastBookmarkFolder string
}

type model struct {
	common   *commonModel
	state    state
	fatalErr error

	// exitDlg is the exit confirmation showing (v2.4.5):
	// EXIT/STAY in both modes, RESTART between them in
	// shell mode (v2.9.3), STAY the default. exitButton
	// is the focused button index into exitButtonsFor.
	// restart records a RESTART choice for ExitCode.
	exitDlg    bool
	exitButton int
	restart    bool

	// openDlg is the Open dialog (design B22), non-nil while
	// it shows over the pager or the listing; pendingOpen is
	// a submitted open whose load is still in flight.
	openDlg     *openDialogState
	pendingOpen *pendingOpen

	// infoDlg is the page info dialog (design B27),
	// non-nil while it shows over the pager or listing.
	infoDlg *pageInfoState

	// sixelGen debounces deferred sixel repaints (v2.8.1):
	// only the latest scheduled repaint paints.
	sixelGen int

	// sixelPainted is the set of sixel rectangles
	// currently on screen (v2.8.2). The root model is
	// the sole sixel painter and tracks them so stale
	// copies are cleared when they move or vanish.
	sixelPainted []sixelRect

	// sixelPaintedRows is the frame text at the painted
	// rectangles' rows when they were painted. While it
	// is unchanged the renderer writes nothing there and
	// the sixel is intact, so no repaint is emitted —
	// repainting on every update flooded the terminal
	// (48 emissions on load, PTY Dec 17, 2026).
	sixelPaintedRows string

	// sixelHealPending: a clear has erased rows and the
	// full repaint healing the text underneath is due on
	// the next sync (v2.9.1 — batched clear+repaint raced
	// and the erase left a hole until scroll).
	sixelHealPending bool

	// Sub-models
	pager pagerModel
}

// openExplore lands in the EXPLORE tab (v2.12.1): the
// old flat file listing is disabled and no route opens
// it — startup with no document, history exhausted,
// Delete, and a cancelled startup load all land here,
// over whatever body is showing (empty at startup).
func (m *model) openExplore() tea.Cmd {
	m.state = stateShowDocument
	m.pager.selIdx = -1
	return m.pager.switchNavTab(navTabExplore)
}

// armHistoryAppend loads the saved history stack for an
// explicit document start (v2.9.8): history is kept across
// sessions and the loaded document appends to it, whatever
// the resume switch says — resume only controls bare-start
// reopening. Memory persistence reads nothing. Saved stops
// outside the shell root are dropped, confinement as ever.
func armHistoryAppend(m *model, cfg Config) {
	if cfg.StateFile == "" || cfg.sessionPersistence() == "memory" {
		return
	}
	sess := loadSession(cfg.StateFile)
	if sess == nil {
		return
	}
	if cfg.ShellMode {
		kept := sess.Stops[:0]
		newIndex := -1
		for i, stop := range sess.Stops {
			if isJoplinURI(stop.Path) && cfg.ShellAnonymous {
				continue
			}
			if !isRemoteURL(stop.Path) && !isJoplinURI(stop.Path) && !cfg.servedPath(stop.Path) {
				continue
			}
			if i <= sess.Index {
				newIndex = len(kept)
			}
			kept = append(kept, stop)
		}
		if len(kept) == 0 {
			return
		}
		if newIndex < 0 {
			newIndex = 0
		}
		sess.Stops, sess.Index = kept, newIndex
	}
	m.pager.pendingSession = sess
	m.pager.pendingAppend = true
}

func newModel(cfg Config, content string) tea.Model {
	notesWidth, notesWidthManual, notesCollapsed := loadNotesPanelState(cfg)
	navWidth, sortFiles, sortJoplin, sortBookmarks, lastBookmarkFolder := loadNavState(cfg)
	common := commonModel{
		cfg:                cfg,
		styles:             newStyles(true),
		openHistory:        loadOpenHistory(cfg),
		persistedFolds:     loadPersistedFolds(cfg),
		scrollPositions:    loadScrollPositions(cfg),
		notesWidth:         notesWidth,
		notesWidthManual:   notesWidthManual,
		notesCollapsed:     notesCollapsed,
		navWidth:           navWidth,
		sortFiles:          sortFiles,
		sortJoplin:         sortJoplin,
		sortBookmarks:      sortBookmarks,
		lastBookmarkFolder: lastBookmarkFolder,
	}

	m := model{
		common: &common,
		state:  stateShowDocument,
		pager:  newPagerModel(&common),
	}

	path := cfg.Path
	if path == "" && content != "" {
		m.state = stateShowDocument
		m.pager.currentDocument = markdown{Body: content}
		return m
	}

	// A URL argument (design B3, v1.9.0): an http(s) URL as the
	// argument opens the pager on that URL, loaded exactly as a
	// clicked external link is — cache-first, else fetched,
	// classified, and converted — becoming the first history
	// stop under its final URL. An explicit argument, so session
	// resume (B11) does not apply.
	if isRemoteURL(path) {
		m.state = stateShowDocument
		// A fragment on the URL argument jumps to its
		// anchor once the page loads (v2.7.6:
		// .../justwar/#H4 opened at the top); the
		// document identity is the bare URL.
		pathPart, frag := splitFragment(path)
		if frag != "" {
			m.pager.pendingAnchor = frag
			m.pager.pendingAnchorPath = pathPart
		}
		m.pager.currentDocument = markdown{localPath: pathPart, Note: pathPart}
		m.pager.pendingRemoteResume = pathPart
		armHistoryAppend(&m, cfg)
		return m
	}

	// Resume start (design B11): with no file argument and the
	// resume switch on, reopen the saved session where it left
	// off instead of the file browser. The pager adopts the saved
	// history stack on its first render.
	if path == "" && cfg.Resume && cfg.StateFile != "" && cfg.sessionPersistence() != "memory" {
		if sess := loadSession(cfg.StateFile); sess != nil {
			cur := sess.Stops[sess.Index]
			if cfg.ShellMode && !isRemoteURL(cur.Path) && !isJoplinURI(cur.Path) && !cfg.servedPath(cur.Path) {
				// A saved stop outside the shell root is not
				// resumed into (design B17 confinement).
				sess = nil
			}
			if sess != nil {
				if isJoplinURI(cur.Path) && !cfg.ShellAnonymous {
					m.state = stateShowDocument
					m.pager.currentDocument = markdown{localPath: cur.Path, Note: cur.Note}
					m.pager.pendingSession = sess
					m.pager.pendingRemoteResume = cur.Path
					return m
				}
				if isRemoteURL(cur.Path) {
					// A remote current stop (design B3): the
					// document loads asynchronously — cache-first,
					// else by fetch — and the pager adopts the
					// session when it renders. A load that fails
					// drops the stop and tries the next candidate
					// (see the pager's handleWebLoadFailure).
					m.state = stateShowDocument
					m.pager.currentDocument = markdown{localPath: cur.Path, Note: cur.Note}
					m.pager.pendingSession = sess
					m.pager.pendingRemoteResume = cur.Path
					return m
				}
				if body, err := loadLocalDocumentBody(cfg, cur.Path); err == nil {
					cwd, _ := os.Getwd()
					m.state = stateShowDocument
					m.pager.currentDocument = markdown{
						localPath: cur.Path,
						Note:      stripAbsolutePath(cur.Path, cwd),
						Body:      string(utils.RemoveFrontmatter([]byte(body))),
					}
					if info, err := os.Stat(cur.Path); err == nil {
						m.pager.currentDocument.Modtime = info.ModTime()
					}
					m.pager.pendingSession = sess
					return m
				}
			}
		}
	}

	// A local file argument with a fragment (v2.13.4):
	// the document identity is the bare path, the
	// fragment jumps on first render and overrides the
	// remembered scroll position.
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			if i := strings.LastIndex(path, "#"); i > 0 {
				if info, err := os.Stat(path[:i]); err == nil &&
					!info.IsDir() {
					m.pager.pendingAnchor = path[i+1:]
					m.pager.pendingAnchorPath = path[:i]
					path = path[:i]
				}
			}
		}
	}
	if path == "" && cfg.ShellMode {
		path = cfg.ShellStartPath()
	}
	if cfg.ShellMode && path != "" && !cfg.servedPath(path) {
		// Confinement (design B17; v2.9.3 deep links are
		// validated in main, this is the backstop): a start
		// path outside the served root never opens; the
		// session starts at the root browser instead.
		path = cfg.shellRoot()
	}
	if path == "" {
		path = "."
	}
	info, err := os.Stat(path)
	if err != nil {
		log.Error("unable to stat file", "file", path, "error", err)
		m.fatalErr = err
		return m
	}
	if info.IsDir() {
		// index.md/README.md as the history root (v2.4.6;
		// README v2.6.0, index priority): with no resumed
		// document (handled above), a start directory
		// containing one opens it as the first history
		// stop. Without one, EXPLORE opens over an empty
		// body rooted at the directory (v2.12.1; the old
		// flat listing is disabled). Shell confinement
		// applies to it as to any file.
		for _, name := range []string{"index.md", "README.md"} {
			index := filepath.Join(path, name)
			if !cfg.servedPath(index) {
				continue
			}
			data, err := os.ReadFile(index)
			if err != nil {
				continue
			}
			idxInfo, err := os.Stat(index)
			if err != nil || idxInfo.IsDir() {
				continue
			}
			note := index
			if path == "." {
				note = name
			}
			m.state = stateShowDocument
			m.pager.currentDocument = markdown{
				localPath: index,
				Note:      note,
				Body:      string(utils.RemoveFrontmatter(data)),
				Modtime:   idxInfo.ModTime(),
			}
			armHistoryAppend(&m, cfg)
			return m
		}
		m.state = stateShowDocument
		if abs, err := filepath.Abs(path); err == nil {
			m.common.cwd = abs
		} else {
			m.common.cwd = path
		}
		m.pager.navTab = navTabExplore
		m.pager.navFocus = navFocusExplore
		m.pager.tocOverride = tocOvrOpen
		m.pager.tocSel = 0
		// Build the roots here: Init's value receiver
		// cannot keep them; Init issues the children load.
		_ = m.pager.ensureExplorer()
		if len(m.pager.explore.roots) > 0 {
			// Its load command is discarded here; Init
			// re-issues it.
			m.pager.explore.roots[0].loading = false
		}
	} else {
		cwd, _ := os.Getwd()
		m.state = stateShowDocument
		m.pager.currentDocument = markdown{
			localPath: path,
			Note:      stripAbsolutePath(path, cwd),
			Modtime:   info.ModTime(),
		}
		content, err := loadLocalDocumentBody(cfg, path)
		if err != nil {
			log.Error("unable to read file", "file", path, "error", err)
			m.fatalErr = err
			return m
		}
		m.pager.currentDocument.Body = string(utils.RemoveFrontmatter([]byte(content)))
		armHistoryAppend(&m, cfg)
	}

	return m
}

func (m model) Init() tea.Cmd {
	// No file-listing search runs at startup (v2.12.1):
	// the old flat listing is disabled; EXPLORE loads its
	// own roots on entry.
	cmds := []tea.Cmd{tea.RequestBackgroundColor}
	if m.pager.navTab == navTabExplore && len(m.pager.explore.roots) > 0 {
		cmds = append(cmds, m.pager.loadExploreNode(m.pager.explore.roots[0]))
	}

	switch m.state {
	case stateShowDocument:
		if url := m.pager.pendingRemoteResume; url != "" {
			if id, ok := parseJoplinNoteURI(url); ok {
				cmds = append(cmds, m.pager.openJoplinCmd(id, ""))
			} else {
				cmds = append(cmds, m.pager.openRemoteCmd(url, false))
			}
		} else {
			body := m.pager.currentDocument.Body
			if m.pager.currentDocument.localPath == "" {
				// Piped input: the body is the input as piped
				// (view source shows it whole, design B19);
				// frontmatter comes off for the render only.
				body = string(utils.RemoveFrontmatter([]byte(body)))
			}
			cmds = append(cmds, m.pager.renderCmd(body, nil, "", true))
		}
	}

	return tea.Batch(cmds...)
}

// sanitizePaste flattens pasted text for single-line
// fields (v2.4.6; R23): newline runs collapse to one
// space, tabs become spaces, other control characters
// are dropped, and the ends are trimmed, so a multi-line
// paste joins into one line instead of submitting,
// erroring, or gluing words together.
func sanitizePaste(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			space = true
		case r < 0x20 || r == 0x7f:
			// dropped
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// sixelRepaintMsg asks for the sixel state to be synced
// after the current frame has painted (v2.8.1, reworked
// v2.8.2). The cell renderer writes text over the
// reserved image rows on every repaint, and terminals
// (Windows Terminal over ssh, verified Dec 17, 2026)
// clear sixel graphics under written cells — a thumbnail
// painted once via tea.Raw flashed and disappeared.
// Repainting deferred past the frame paint keeps it on
// screen; but repainting blindly also stacked copies
// and bled behind other documents, because nothing
// cleared the previous position. The root model is
// therefore the sole painter: it tracks the painted
// rectangles, clears them (erase-in-line per row, then
// a full frame repaint to heal any text underneath)
// whenever the desired set moves or vanishes — scroll,
// navigation, dialog, off-screen — and only then paints
// the new set, exactly once at its reserved position.
type sixelRepaintMsg struct{ gen int }

func sixelRectsEqual(a, b []sixelRect) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sixelClearSeq erases the given rectangles: each row
// is erased from the rectangle's left edge to the end
// of the line, which clears sixel graphics there
// without writing cells that could wrap and scroll.
func sixelClearSeq(rects []sixelRect) string {
	var b strings.Builder
	b.WriteString("\x1b7\x1b[0m")
	for _, r := range rects {
		for row := r.row; row < r.row+r.rows; row++ {
			if row < 0 {
				continue
			}
			fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[K", row+1, max(r.col, 0)+1)
		}
	}
	b.WriteString("\x1b8")
	return b.String()
}

func sixelPaintSeq(rects []sixelRect) string {
	var b strings.Builder
	for _, r := range rects {
		fmt.Fprintf(&b, "\x1b7\x1b[%d;%dH%s\x1b8", r.row+1, max(r.col, 0)+1, r.seq)
	}
	return b.String()
}

// sixelRowSignature is the current frame text at the
// rectangles' rows.
func (m model) sixelRowSignature(rects []sixelRect) string {
	lines := strings.Split(m.View().Content, "\n")
	var b strings.Builder
	for _, r := range rects {
		for row := r.row; row < r.row+r.rows; row++ {
			if row >= 0 && row < len(lines) {
				// Only the image's own cells: text outside
				// the frame changing must not repaint it.
				b.WriteString(cellSlice(plainishLine(lines[row]),
					max(r.col, 0), max(r.col, 0)+r.cols))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// fullRepaintSeq repaints every frame row by absolute
// cursor positioning: erase line, then the row text.
// Written in the same raw sequence as a sixel clear so
// no renderer diff can interleave (v2.9.2: the v2.9.1
// erase-then-ClearScreen heal still left a hole in
// Windows Terminal — the erase landed after the text
// repaint and ClearScreen did not force the identical
// frame back).
func (m model) fullRepaintSeq() string {
	lines := strings.Split(m.View().Content, "\n")
	var b strings.Builder
	b.WriteString("\x1b7\x1b[0m")
	for row := 0; row < m.common.height; row++ {
		fmt.Fprintf(&b, "\x1b[%d;1H\x1b[K", row+1)
		if row < len(lines) {
			b.WriteString(lines[row])
		}
	}
	b.WriteString("\x1b[0m\x1b8")
	return b.String()
}

// sixelSync reconciles the painted sixel set with the
// desired one. A moved/vanished set is cleared and the
// whole frame repainted atomically in one raw write
// (v2.9.2); the next sync then paints the new set over
// the healed frame — exiting zoom returns to the
// overlay dialog, closing restores the text, neither
// with a hole. An unchanged set is re-emitted only
// when the frame wrote over its cells.
func (m model) sixelSync() (tea.Model, tea.Cmd) {
	var desired []sixelRect
	if m.state == stateShowDocument && !m.exitDlg &&
		m.openDlg == nil && m.infoDlg == nil &&
		m.pager.errDlg == nil {
		desired = m.pager.desiredSixelRects()
	}
	if len(m.sixelPainted) > 0 && !sixelRectsEqual(desired, m.sixelPainted) {
		heal := tea.Raw(sixelClearSeq(m.sixelPainted) + m.fullRepaintSeq())
		m.sixelPainted = nil
		m.sixelPaintedRows = ""
		m.sixelHealPending = false
		m.sixelGen++
		gen := m.sixelGen
		next := tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg {
			return sixelRepaintMsg{gen: gen}
		})
		return m, tea.Batch(heal, next)
	}
	m.sixelHealPending = false
	if len(desired) > 0 {
		rows := m.sixelRowSignature(desired)
		if sixelRectsEqual(desired, m.sixelPainted) && rows == m.sixelPaintedRows {
			return m, nil // frame wrote nothing over the image
		}
		m.sixelPainted = desired
		m.sixelPaintedRows = rows
		return m, tea.Raw(sixelPaintSeq(desired))
	}
	m.sixelPainted = nil
	m.sixelPaintedRows = ""
	return m, nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if r, ok := msg.(sixelRepaintMsg); ok {
		if r.gen == m.sixelGen {
			return m.sixelSync()
		}
		return m, nil
	}
	reservedBefore := m.pager.notesReservedWidth()
	navOpenBefore, navWidthBefore := m.pager.tocOpen(), m.pager.navWidth
	next, cmd := m.update(msg)
	nm, ok := next.(model)
	if !ok {
		return next, cmd
	}
	// The docnote's reserved cap depends on the navbar
	// (v2.16.5): opening, closing or dragging the navbar
	// while the docnote is open can change the text
	// geometry, which only a re-render lands. Resize and
	// docnote toggles already re-render on their own paths.
	if _, isResize := msg.(tea.WindowSizeMsg); !isResize &&
		nm.pager.notesReservedWidth() != reservedBefore &&
		(nm.pager.tocOpen() != navOpenBefore ||
			nm.pager.navWidth != navWidthBefore) {
		cmd = tea.Batch(cmd, nm.pager.rerenderForNotes())
	}
	if o := nm.owner(); o.modal() {
		nm.pager.statusOwner = &o
	} else {
		nm.pager.statusOwner = nil
	}
	nm.pager.statusSelection = nm.openDlg != nil &&
		!nm.openDlg.buttonsFocused && nm.openDlg.fe.sel
	if len(nm.sixelPainted) > 0 ||
		(nm.state == stateShowDocument &&
			nm.pager.overlayImage >= 0) {
		nm.sixelGen++
		gen := nm.sixelGen
		repaint := tea.Tick(30*time.Millisecond, func(time.Time) tea.Msg {
			return sixelRepaintMsg{gen: gen}
		})
		return nm, tea.Batch(cmd, repaint)
	}
	return nm, cmd
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// If there's been an error, any key exits
	if m.fatalErr != nil {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return m, tea.Quit
		}
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.common.styles = newStyles(msg.IsDark())
	case tea.PasteMsg:
		// R23/R6: paste goes to the top owner only if it is
		// a text context, otherwise dropped, never routed
		// underneath.
		switch m.owner() {
		case ownerOpen:
			return m, m.openDialogPaste(msg)
		case ownerEditor, ownerEditorPrompt, ownerExploreFind,
			ownerSearchInput, ownerSitePanel, ownerSaveAs,
			ownerSiteSearchDlg, ownerBookmarkDlg,
			ownerAnnotationDlg:
			var cmd tea.Cmd
			m.pager, cmd = m.pager.update(msg)
			return m, cmd
		}
		return m, nil
	case tea.KeyPressMsg:
		// Owner dispatch (R1): the topmost owner claims the
		// key. Root dialogs first; everything else is the
		// pager's owner stack. No root preemption: q/o/i/
		// Delete/Ctrl+C/Ctrl+Z mean what the owner says.
		switch m.owner() {
		case ownerExit:
			return m, m.exitDialogKey(msg)
		case ownerPageInfo:
			return m, m.pageInfoKey(msg)
		case ownerOpen:
			return m, m.openDialogKey(msg)
		}
		// Delegated q/o/i from document contexts (R3)
		// take effect at once at the root; overlays and
		// text/modal owners keep their own meanings in
		// the pager.
		switch m.owner() {
		case ownerBody, ownerTOC, ownerExplore, ownerBackForward:
			switch msg.String() {
			case "q":
				return m.update(exitDialogMsg{})
			case "o":
				return m.update(openDialogMsg{})
			case "i":
				if m.pager.ann.tipFocus == annCtlNone &&
					!m.pager.ann.tipListOpen {
					return m.update(pageInfoMsg{imageIdx: -1})
				}
			case "ctrl+c":
				if !m.pager.tsel.active {
					return m.update(exitDialogMsg{})
				}
			case "esc":
				if m.pager.escAction() == "Esc exit dialog" {
					return m.update(exitDialogMsg{})
				}
			}
		}
		var cmd tea.Cmd
		m.pager, cmd = m.pager.update(msg)
		return m, cmd
	case tea.MouseMsg:
		// Modals/overlays claim the mouse everywhere (R4/R7).
		switch m.owner() {
		case ownerExit:
			if motion, ok := msg.(tea.MouseMotionMsg); ok &&
				motion.Button == tea.MouseNone {
				m.rootModalHoverAt(motion.X, motion.Y)
				return m, nil
			}
			if click, ok := msg.(tea.MouseClickMsg); ok &&
				click.Button == tea.MouseLeft {
				buttons := exitButtonsFor(m.common.cfg.ShellMode)
				box := exitModal(m.common.width, m.exitButton,
					m.common.cfg.ShellMode)
				if i := dialogButtonAtN(box, m.common.width,
					m.common.height, click.X, click.Y,
					len(buttons)); i >= 0 {
					return m, m.activateExitButton(i)
				}
			}
			return m, nil
		case ownerPageInfo:
			if motion, ok := msg.(tea.MouseMotionMsg); ok &&
				motion.Button == tea.MouseNone {
				m.rootModalHoverAt(motion.X, motion.Y)
				return m, nil
			}
			if click, ok := msg.(tea.MouseClickMsg); ok &&
				click.Button == tea.MouseLeft {
				m.pageInfoClick(click.X, click.Y)
			}
			return m, nil
		case ownerOpen:
			switch msg := msg.(type) {
			case tea.MouseClickMsg:
				if msg.Button == tea.MouseLeft {
					cmd, repaint := m.openDialogClick(msg.X, msg.Y)
					if repaint && cmd == nil {
						cmd = tea.ClearScreen
					}
					return m, cmd
				}
			case tea.MouseMotionMsg:
				if m.openFieldDragMotion(msg) {
					return m, nil
				}
				if msg.Button == tea.MouseNone {
					m.rootModalHoverAt(msg.X, msg.Y)
				}
			case tea.MouseReleaseMsg:
				if m.openFieldDragRelease() {
					return m, nil
				}
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.pager, cmd = m.pager.update(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.common.width = msg.Width
		m.common.height = msg.Height
		m.pager.setSize(msg.Width, msg.Height)

	case openDocMsg:
		// A document the pager opened. Routed here so an
		// Open-dialog submit from the listing (design B22)
		// reaches the pager while the listing still shows;
		// contentRenderedMsg flips the state. A dialog open
		// that lands is recorded in its history under the
		// document's final identity — the final URL after
		// redirects, the absolute file path.
		if m.pendingOpen != nil {
			m.common.recordOpenHistory(msg.md.localPath)
			m.pendingOpen = nil
		}
		var cmd tea.Cmd
		m.pager, cmd = m.pager.update(msg)
		return m, cmd

	case webLoadFailedMsg:
		if m.pendingOpen != nil &&
			!m.pager.loads().isCancelled(msg.loadID) {
			// The dialog's load failed (v2.16.3): the
			// error dialog names it, the input is cached
			// for the next Open, nothing recorded.
			m.pager.loads().end(msg.loadID)
			dc := m.common.dialogCache()
			dc.open, dc.openCached = m.pendingOpen.input, true
			m.pendingOpen = nil
			return m, m.pager.showErrorDialog(
				loadFailureMessage(msg))
		}
		m.pendingOpen = nil
		// Fall through to the child routing below.

	case webExternalMsg:
		if m.pendingOpen != nil && m.common.cfg.ShellMode {
			// HTML with no converter, in shell mode the
			// OS-opener hand-off is inert: the error
			// dialog says so (v2.16.3), input cached.
			m.pager.loads().end(msg.loadID)
			dc := m.common.dialogCache()
			dc.open, dc.openCached = m.pendingOpen.input, true
			m.pendingOpen = nil
			return m, m.pager.showErrorDialog(
				"Cannot load " + msg.url +
					": HTML page and no converter configured")
		}
		m.pendingOpen = nil
		// Fall through to the child routing below.

	case fetchedMarkdownMsg:
		// We've loaded a markdown file's contents for rendering.
		// A reload landing while the source shows returns to
		// the rendered view (design B19).
		m.pager.exitSourceView()
		prev := m.pager.currentDocument
		prevBase := m.pager.remoteBase
		m.pager.currentDocument = *msg
		body := string(utils.RemoveFrontmatter([]byte(msg.Body)))
		if prev.localPath != "" && prev.localPath != msg.localPath {
			// Opening a different document (from the listing):
			// Esc during its render lands back on the previous
			// one (v1.10.0).
			cmds = append(cmds, m.pager.renderCmd(body, &prev, prevBase, true))
		} else {
			cmds = append(cmds, m.pager.renderCmd(body, nil, "", true))
		}

	case contentRenderedMsg:
		m.state = stateShowDocument

	case openDialogMsg:
		m.openOpenDialog()
		return m, nil

	case pageInfoMsg:
		if msg.rows != nil {
			m.infoDlg = &pageInfoState{rows: msg.rows,
				copyRow: 0, copyValue: msg.copyVal}
		} else if msg.imageIdx >= 0 {
			m.infoDlg = m.pager.imageInfo(msg.imageIdx)
		} else {
			m.openPageInfo()
		}
		return m, nil

	case exitDialogMsg:
		// Esc in the pager (v2.9.8) opens the exit dialog;
		// Esc in the dialog closes it (exitDialogKey).
		m.openExitDialog()
		return m, nil

	case openExploreMsg:
		// History exhausted / startup load cancelled:
		// land in EXPLORE (v2.12.1).
		return m, m.openExplore()

	}

	// Process children
	switch m.state {
	case stateShowDocument:
		newPagerModel, cmd := m.pager.update(msg)
		m.pager = newPagerModel
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m model) View() tea.View {
	// R27: below the minimum, one plain message with the
	// current and minimum size; recovers on resize, state
	// untouched.
	if m.common.width > 0 && m.common.height > 0 &&
		(m.common.width < 40 || m.common.height < 10) {
		msg := fmt.Sprintf("Terminal too small: %dx%d (minimum 40x10)",
			m.common.width, m.common.height)
		v := tea.NewView(msg)
		v.AltScreen = true
		v.MouseMode = tea.MouseModeAllMotion
		return v
	}
	if o := m.owner(); o.modal() {
		m.pager.statusOwner = &o
	} else {
		m.pager.statusOwner = nil
	}
	m.pager.statusSelection = m.openDlg != nil &&
		!m.openDlg.buttonsFocused && m.openDlg.fe.sel
	if m.exitDlg || m.openDlg != nil || m.infoDlg != nil {
		m.pager.clearBackgroundHover()
	}
	var content string
	switch {
	case m.fatalErr != nil:
		content = errorView(m.common.styles, m.fatalErr, true)
	default:
		content = m.pager.View()
	}

	if m.infoDlg != nil {
		// The page info dialog is a centred modal over
		// pager or listing (design B27).
		content = overlayModal(content, m.common.width,
			m.common.height, m.pageInfoModal())
	}

	if m.openDlg != nil {
		// The Open dialog is a centred modal over pager
		// or listing (design B22).
		content = overlayModal(content, m.common.width,
			m.common.height, m.openDialogModal())
	}

	if m.exitDlg {
		// The exit dialog is a centred modal over
		// whichever view is showing (v2.4.5), pager or
		// listing; it composites last, above even the
		// Save As modal Ctrl+C may have interrupted.
		content = overlayModal(content, m.common.width,
			m.common.height,
			exitModalHover(m.common.width, m.exitButton,
				m.common.cfg.ShellMode,
				m.pager.dlgButtonHover()))
	}

	v := tea.NewView(content)
	v.AltScreen = true
	if m.common.cfg.EnableMouse {
		// All-motion reporting (v1.9.2): cell motion plus motion
		// with no button held, which the table-of-contents hover
		// needs (design B1). Button motion — drags — is reported
		// exactly as under cell motion.
		v.MouseMode = tea.MouseModeAllMotion
	}
	return v
}

// openExitDialog shows the exit confirmation (v2.4.5) with
// STAY focused — the safe default in both modes.
func (m *model) openExitDialog() {
	m.exitDlg = true
	m.exitButton = len(exitButtonsFor(m.common.cfg.ShellMode)) - 1
}

// activateExitButton performs exit-dialog button i: EXIT
// quits (disconnect), RESTART quits with the restart
// recorded for ExitCode, STAY closes the dialog.
func (m *model) activateExitButton(i int) tea.Cmd {
	switch exitButtonsFor(m.common.cfg.ShellMode)[i].label {
	case "EXIT":
		m.pager.flushNotes()
		// Persist where the reader actually is (v2.13.2):
		// scroll, history index and panel geometry changed
		// since the last render were lost on exit before,
		// because only renders and unload saved.
		m.pager.saveSession()
		return tea.Quit
	case "RESTART":
		m.pager.flushNotes()
		m.pager.saveSession()
		m.restart = true
		return tea.Quit
	default: // STAY
		m.exitDlg = false
		return nil
	}
}

// exitDialogKey handles one key press while the exit dialog
// shows (v2.4.5): Left/Right and Tab/Shift+Tab cycle the
// buttons, Enter activates the focused one, E/R/S are the
// shortcut letters (R only where RESTART exists), Esc
// stays. Anything else — q and Ctrl+C included — does
// nothing.
func (m *model) exitDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	buttons := exitButtonsFor(m.common.cfg.ShellMode)
	switch msg.String() {
	case keyEsc, "s", "S":
		m.exitDlg = false
	case "e", "E":
		return m.activateExitButton(0)
	case "r", "R":
		if m.common.cfg.ShellMode {
			return m.activateExitButton(1)
		}
	case "left", "shift+tab":
		m.exitButton = (m.exitButton + len(buttons) - 1) % len(buttons)
	case "right", "tab":
		m.exitButton = (m.exitButton + 1) % len(buttons)
	case keyEnter:
		return m.activateExitButton(m.exitButton)
	}
	return nil
}

func errorView(styles Styles, err error, fatal bool) string {
	exitMsg := "press any key to "
	if fatal {
		exitMsg += "exit"
	} else {
		exitMsg += "return"
	}
	s := fmt.Sprintf("%s\n\n%v\n\n%s",
		styles.errorTitleStyle.Render("ERROR"),
		err,
		styles.subtleStyle.Render(exitMsg),
	)
	return "\n" + indent(s, 3)
}

func waitForStatusMessageTimeout(appCtx applicationContext, t *time.Timer) tea.Cmd {
	return func() tea.Msg {
		<-t.C
		return statusMessageTimeoutMsg(appCtx)
	}
}

func stripAbsolutePath(fullPath, cwd string) string {
	fp, _ := filepath.EvalSymlinks(fullPath)
	cp, _ := filepath.EvalSymlinks(cwd)
	return strings.ReplaceAll(fp, cp+string(os.PathSeparator), "")
}

// Lightweight version of reflow's indent function.
func indent(s string, n int) string {
	if n <= 0 || s == "" {
		return s
	}
	l := strings.Split(s, "\n")
	b := strings.Builder{}
	i := strings.Repeat(" ", n)
	for _, v := range l {
		fmt.Fprintf(&b, "%s%s\n", i, v)
	}
	return b.String()
}

// zoggLogoView is the status-bar logo.
func zoggLogoView(styles Styles) string {
	return styles.logoStyle.Render(" Zogg ")
}

// loadLocalMarkdown loads a local document for the pager:
// Markdown as-is, HTML through the conversion route.
func loadLocalMarkdown(cfg Config, md *markdown) tea.Cmd {
	return func() tea.Msg {
		if md.localPath == "" {
			return errMsg{err: errors.New("could not load file: missing path")}
		}
		body, err := loadLocalDocumentBody(cfg, md.localPath)
		if err != nil {
			log.Debug("error reading local file", "error", err)
			return errMsg{err: err}
		}
		md.Body = body
		return fetchedMarkdownMsg(md)
	}
}

// Package ui provides the main UI for the zogg application.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/log"
	"github.com/muesli/gitcha"
	"github.com/paulolc/zogg/src/utils"
)

const (
	statusMessageTimeout = time.Second * 3 // how long to show status messages like "stashed!"
	ellipsis             = "…"
)

// markdownExtensions are the listing's file patterns:
// Markdown, plus local HTML (v2.9.3), which opens through
// the web conversion route.
var markdownExtensions = []string{
	"*.md", "*.mdown", "*.mkdn", "*.mkd", "*.markdown",
	"*.html", "*.htm", "*.xhtml", "*.HTML", "*.HTM", "*.XHTML",
}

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
// #fragment on an anchor stop), or the browsed directory's
// absolute path when quitting from the file listing.
func (m model) exitLocation() string {
	if m.common.cfg.ShellMode || !m.common.cfg.PrintLocationOnExit {
		return ""
	}
	if m.state == stateShowDocument {
		return m.pager.exitLocation()
	}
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

type (
	initLocalFileSearchMsg struct {
		cwd string
		ch  chan gitcha.SearchResult
	}
)

type (
	foundLocalFileMsg       gitcha.SearchResult
	localFileSearchFinished struct{}
	statusMessageTimeoutMsg applicationContext
)

// applicationContext indicates the area of the application something applies
// to. Occasionally used as an argument to commands and messages.
type applicationContext int

const (
	stashContext applicationContext = iota
	pagerContext
)

// state is the top-level application state.
type state int

const (
	stateShowStash state = iota
	stateShowDocument
)

func (s state) String() string {
	return map[state]string{
		stateShowStash:    "showing file listing",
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

	// openHistory is the Open dialog's recorded opens
	// (design B22), most-recent-first; loaded from and
	// persisted with the session state, RAM-only under
	// session_persistence: memory (design B21).
	openHistory []string

	// persistedFolds is the per-document fold state loaded
	// from the state file (design B2, persist_folds).
	persistedFolds map[string]map[string]bool

	// notesWidth / notesCollapsed are the notes panel's
	// remembered geometry (design B38), loaded from the
	// state file for the pager's initial panel state.
	notesWidth     int
	notesCollapsed bool
	navWidth       int
	sortFiles      string
	sortJoplin     string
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
	stash stashModel
	pager pagerModel

	// Channel that receives paths to local markdown files
	// (via the github.com/muesli/gitcha package)
	localFileFinder chan gitcha.SearchResult
}

// unloadDocument unloads a document from the pager. Note that while this
// method alters the model we also need to send along any commands returned.
// returnToLastDocument reopens the last document from
// the file listing (v2.9.0): Esc there is not a pit. The
// pager kept its history and current document through
// unload; the stop restores scroll/selection/folds.
func (m *model) returnToLastDocument() (tea.Cmd, bool) {
	path := m.pager.currentDocument.localPath
	if path == "" || m.pager.histIdx < 0 || m.pager.histIdx >= len(m.pager.hist) {
		return nil, false
	}
	stop := m.pager.hist[m.pager.histIdx]
	m.pager.pendingRestore = &stop
	m.stash.viewState = stashStateLoadingDocument
	if isRemoteURL(path) {
		return m.pager.openRemoteCmd(path, false), true
	}
	if id, ok := parseJoplinNoteURI(path); ok {
		return m.pager.openJoplinCmd(id, stop.context), true
	}
	return m.pager.openFileCmd(path, stop.note), true
}

func (m *model) unloadDocument() []tea.Cmd {
	m.state = stateShowStash
	m.stash.viewState = stashStateReady
	m.pager.unload()
	m.pager.showHelp = false

	var batch []tea.Cmd
	if !m.stash.shouldSpin() {
		batch = append(batch, m.stash.spinner.Tick)
	}
	return batch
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
	notesWidth, notesCollapsed := loadNotesPanelState(cfg)
	navWidth, sortFiles, sortJoplin := loadNavState(cfg)
	common := commonModel{
		cfg:            cfg,
		styles:         newStyles(true),
		openHistory:    loadOpenHistory(cfg),
		persistedFolds: loadPersistedFolds(cfg),
		notesWidth:     notesWidth,
		notesCollapsed: notesCollapsed,
		navWidth:       navWidth,
		sortFiles:      sortFiles,
		sortJoplin:     sortJoplin,
	}

	m := model{
		common: &common,
		state:  stateShowStash,
		pager:  newPagerModel(&common),
		stash:  newStashModel(&common),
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
		// stop; the file browser shows only when no file
		// is loaded. Esc from the root reaches the listing
		// as from any oldest stop. Shell confinement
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
		m.state = stateShowStash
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
	// The file listing is populated whatever the initial state
	// (v2.3.2): a session that resumes into a document, or
	// opens a file or URL directly, must still find the
	// listing full when Esc returns to it. The search is
	// async and runs once here; 'r' in the listing re-runs it.
	cmds := []tea.Cmd{m.stash.spinner.Tick, tea.RequestBackgroundColor, findLocalFiles(*m.common)}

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

// sanitizePaste flattens pasted text for the single-line
// modal inputs (v2.4.6): newlines and other control
// characters are dropped, so a multi-line paste joins into
// one line instead of submitting or garbling the input.
func sanitizePaste(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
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
		m.openDlg == nil && m.infoDlg == nil {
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
	next, cmd := m.update(msg)
	nm, ok := next.(model)
	if !ok {
		return next, cmd
	}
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
		m.stash.stylePaginators(m.common.styles)
	case tea.PasteMsg:
		// Bracketed paste (Shift+Insert in Paulo's terminal,
		// v2.4.6): the modal inputs claim it as they claim
		// keys. It used to fall through to the children,
		// which is why the file browser find input — reached
		// by that fallthrough — pasted while the Open/Save
		// dialogs and the search input, routed only
		// KeyPressMsg, did not.
		if m.exitDlg || m.infoDlg != nil {
			return m, nil
		}
		if m.openDlg != nil {
			return m, m.openDialogPaste(msg)
		}
		if m.state == stateShowDocument &&
			(m.pager.saveAs != nil || m.pager.siteSearchDlg != nil || m.pager.sitePanelEdit != nil || m.pager.notesFocused() || (m.pager.search != nil && m.pager.search.editing)) {
			var cmd tea.Cmd
			m.pager, cmd = m.pager.update(msg)
			return m, cmd
		}
		// Otherwise fall through to the children below: the
		// listing's find input receives it there.
	case tea.KeyPressMsg:
		if m.exitDlg {
			// The exit dialog (v2.4.5) takes the key.
			return m, m.exitDialogKey(msg)
		}
		if m.infoDlg != nil && msg.String() != "ctrl+c" {
			// The page info dialog (design B27) is modal;
			// Ctrl+C still opens the exit dialog below.
			return m, m.pageInfoKey(msg)
		}
		if m.openDlg != nil && msg.String() != "ctrl+c" {
			// The Open dialog (design B22) is modal over
			// pager or listing: it owns the keyboard;
			// Ctrl+C still opens the exit dialog below,
			// as with Save As.
			return m, m.openDialogKey(msg)
		}
		if m.state == stateShowDocument && (m.pager.saveAs != nil || m.pager.siteSearchDlg != nil || m.pager.sitePanelEdit != nil || m.pager.notesFocused() || m.pager.notes.reattach != nil || (m.pager.search != nil && m.pager.search.editing)) &&
			(msg.String() != "ctrl+c" || m.pager.notesFocused()) {
			// Ctrl+C is copy in the focused notes editor
			// (design B40); elsewhere it still opens the
			// exit dialog below.
			// A modal input (Save As B16, search B15)
			// owns the keyboard: typed q/h must not exit or
			// unload the document. Ctrl+C still opens the
			// exit dialog below.
			var cmd tea.Cmd
			m.pager, cmd = m.pager.update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "esc":
			if m.stash.viewState == stashStateLoadingDocument {
				batch := m.unloadDocument()
				return m, tea.Batch(batch...)
			}
			if m.state == stateShowStash &&
				m.stash.viewState == stashStateReady &&
				!m.stash.filterApplied() {
				// Esc in the file listing returns to the
				// last open document (v2.9.0); with none
				// it stays in the listing. A filter clears
				// first (the stash routing below).
				if cmd, ok := m.returnToLastDocument(); ok {
					return m, cmd
				}
				return m, nil
			}
			// In the document view Esc belongs to the pager: it is
			// history Previous there, and the pager asks to return
			// to the listing via exitPagerMsg at the oldest stop
			// (design B6). Fall through to the pager routing below.
		case "r", "f5", "ctrl+r":
			var cmd tea.Cmd
			if m.state == stateShowStash {
				// pass through all keys if we're editing the filter
				if m.stash.filterState == filtering {
					m.stash, cmd = m.stash.update(msg)
					return m, cmd
				}
				m.stash.markdowns = nil
				return m, m.Init()
			}

		case "q":
			var cmd tea.Cmd

			switch m.state { //nolint:exhaustive
			case stateShowStash:
				// pass through all keys if we're editing the filter
				if m.stash.filterState == filtering {
					m.stash, cmd = m.stash.update(msg)
					return m, cmd
				}
			}

			// q opens the exit dialog in both modes
			// (v2.4.5); it never exits directly.
			m.openExitDialog()
			return m, nil

		case "delete":
			if m.state == stateShowDocument {
				cmds = append(cmds, m.unloadDocument()...)
				return m, tea.Batch(cmds...)
			}

		case "o":
			// Open dialog (design B22), from pager or
			// listing. While filtering the listing the
			// key is filter text; the pager's modal
			// inputs already claimed it above.
			if m.state == stateShowStash && m.stash.filterState == filtering {
				var cmd tea.Cmd
				m.stash, cmd = m.stash.update(msg)
				return m, cmd
			}
			if m.state == stateShowStash &&
				m.stash.viewState == stashStateShowingError {
				break // any key leaves the error view
			}
			m.openOpenDialog()
			return m, nil

		case "i":
			// Page info dialog (design B27), from pager
			// or listing. While filtering the listing
			// the key is filter text.
			if m.state == stateShowStash && m.stash.filterState == filtering {
				var cmd tea.Cmd
				m.stash, cmd = m.stash.update(msg)
				return m, cmd
			}
			if m.state == stateShowStash &&
				m.stash.viewState == stashStateShowingError {
				break // any key leaves the error view
			}
			m.openPageInfo()
			return m, nil

		case "ctrl+z":
			return m, tea.Suspend

		// Ctrl+C opens the exit dialog no matter where in
		// the application you are (v2.4.5) — over a modal
		// input too, STAY returning to it.
		case "ctrl+c":
			m.openExitDialog()
			return m, nil
		}

	case tea.MouseMsg:
		if m.exitDlg {
			// The exit dialog claims the mouse as it
			// claims the keyboard (v2.4.5): a click on a
			// button activates it, no click reaches the
			// page beneath.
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
		}
		if m.infoDlg != nil {
			// The page info dialog claims the mouse
			// (design B27): CLOSE closes, the source
			// row copies.
			if click, ok := msg.(tea.MouseClickMsg); ok &&
				click.Button == tea.MouseLeft {
				m.pageInfoClick(click.X, click.Y)
			}
			return m, nil
		}
		if m.openDlg != nil {
			// The Open dialog claims the mouse as it
			// claims the keyboard (design B22, v2.4.5
			// buttons): a click activates a button,
			// completes to a dropdown suggestion, or
			// refocuses the input.
			if click, ok := msg.(tea.MouseClickMsg); ok &&
				click.Button == tea.MouseLeft {
				cmd, repaint := m.openDialogClick(click.X, click.Y)
				if repaint && cmd == nil {
					cmd = tea.ClearScreen
				}
				return m, cmd
			}
			return m, nil
		}
	// Window size is received when starting up and on every resize
	case tea.WindowSizeMsg:
		m.common.width = msg.Width
		m.common.height = msg.Height
		m.stash.setSize(msg.Width, msg.Height)
		m.pager.setSize(msg.Width, msg.Height)

	case initLocalFileSearchMsg:
		m.localFileFinder = msg.ch
		m.common.cwd = msg.cwd
		cmds = append(cmds, findNextLocalFile(m))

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
		if m.pendingOpen != nil && m.pendingOpen.fromStash &&
			m.state == stateShowStash &&
			!m.pager.loads().isCancelled(msg.loadID) {
			// The dialog's URL failed from the listing,
			// where the pager's status bar cannot show
			// it: reopen the dialog with the reason, the
			// input intact, nothing recorded (B22).
			m.pager.loads().end(msg.loadID)
			input := m.pendingOpen.input
			m.pendingOpen = nil
			m.openOpenDialog()
			m.openDlg.input.SetValue(input)
			m.openDlg.input.CursorEnd()
			m.openDlg.err = "Cannot load " + msg.url + ": " + msg.err.Error()
			return m, nil
		}
		m.pendingOpen = nil
		// Fall through to the child routing below.

	case webExternalMsg:
		if m.pendingOpen != nil && m.pendingOpen.fromStash &&
			m.state == stateShowStash && m.common.cfg.ShellMode {
			// HTML with no converter, in shell mode the
			// OS-opener hand-off is inert: the dialog
			// says so instead of failing silently (B22).
			m.pager.loads().end(msg.loadID)
			input := m.pendingOpen.input
			m.pendingOpen = nil
			m.openOpenDialog()
			m.openDlg.input.SetValue(input)
			m.openDlg.input.CursorEnd()
			m.openDlg.err = "HTML page and no converter configured: " + msg.url
			return m, nil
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

	case exitDialogMsg:
		// Esc in the pager (v2.9.8) opens the exit dialog;
		// Esc in the dialog closes it (exitDialogKey).
		m.openExitDialog()
		return m, nil

	case exitPagerMsg:
		// The pager's history is exhausted; return to the listing.
		if m.state == stateShowDocument {
			batch := m.unloadDocument()
			return m, tea.Batch(batch...)
		}

	case localFileSearchFinished:
		// Always pass these messages to the stash so we can keep it updated
		// about network activity, even if the user isn't currently viewing
		// the stash.
		stashModel, cmd := m.stash.update(msg)
		m.stash = stashModel
		return m, cmd

	case foundLocalFileMsg:
		if !m.common.cfg.servedPath(gitcha.SearchResult(msg).Path) {
			// Outside the shell root or hidden (design B17):
			// not listed.
			cmds = append(cmds, findNextLocalFile(m))
			return m, tea.Batch(cmds...)
		}
		newMd := localFileToMarkdown(m.common.cwd, gitcha.SearchResult(msg))
		m.stash.addMarkdowns(newMd)
		if m.stash.filterApplied() {
			newMd.buildFilterValue()
		}
		if m.stash.shouldUpdateFilter() {
			cmds = append(cmds, filterMarkdowns(m.stash))
		}
		cmds = append(cmds, findNextLocalFile(m))

	case filteredMarkdownMsg:
		if m.state == stateShowDocument {
			newStashModel, cmd := m.stash.update(msg)
			m.stash = newStashModel
			cmds = append(cmds, cmd)
		}
	}

	// Process children
	switch m.state {
	case stateShowStash:
		newStashModel, cmd := m.stash.update(msg)
		m.stash = newStashModel
		cmds = append(cmds, cmd)

	case stateShowDocument:
		newPagerModel, cmd := m.pager.update(msg)
		m.pager = newPagerModel
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m model) View() tea.View {
	var content string
	switch {
	case m.fatalErr != nil:
		content = errorView(m.common.styles, m.fatalErr, true)
	case m.state == stateShowDocument:
		content = m.pager.View()
	default:
		content = m.stash.view()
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
			exitModal(m.common.width, m.exitButton,
				m.common.cfg.ShellMode))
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
		return tea.Quit
	case "RESTART":
		m.pager.flushNotes()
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

// COMMANDS

func findLocalFiles(m commonModel) tea.Cmd {
	return func() tea.Msg {
		log.Info("findLocalFiles")
		var (
			cwd = m.cfg.Path
			err error
		)
		if m.cfg.ShellMode {
			cwd = m.cfg.shellRoot()
		}

		if cwd == "" {
			cwd, err = os.Getwd()
		} else {
			// cfg.Path may name a document (file or URL
			// argument, shell_start) rather than the listing
			// root, now that the search also runs on a
			// document start (v2.3.2): a file roots the
			// listing at its directory; anything else that
			// is not a directory (a URL, piped input's
			// empty path handled above) roots it at the
			// working directory.
			var info os.FileInfo
			info, err = os.Stat(cwd)
			switch {
			case err == nil && info.IsDir():
				cwd, err = filepath.Abs(cwd)
			case err == nil:
				cwd, err = filepath.Abs(filepath.Dir(cwd))
			default:
				cwd, err = os.Getwd()
			}
		}

		// Note that this is one error check for both cases above
		if err != nil {
			log.Error("error finding local files", "error", err)
			return errMsg{err: err}
		}

		log.Debug("local directory is", "cwd", cwd)

		// Switch between FindFiles and FindAllFiles to bypass .gitignore rules
		var ch chan gitcha.SearchResult
		if m.cfg.ShowAllFiles {
			ch, err = gitcha.FindAllFilesExcept(cwd, markdownExtensions, nil)
		} else {
			ch, err = gitcha.FindFilesExcept(cwd, markdownExtensions, ignorePatterns(m))
		}

		if err != nil {
			log.Error("error finding local files", "error", err)
			return errMsg{err: err}
		}

		return initLocalFileSearchMsg{ch: ch, cwd: cwd}
	}
}

func findNextLocalFile(m model) tea.Cmd {
	return func() tea.Msg {
		res, ok := <-m.localFileFinder

		if ok {
			// Okay now find the next one
			return foundLocalFileMsg(res)
		}
		// We're done
		log.Debug("local file search finished")
		return localFileSearchFinished{}
	}
}

func waitForStatusMessageTimeout(appCtx applicationContext, t *time.Timer) tea.Cmd {
	return func() tea.Msg {
		<-t.C
		return statusMessageTimeoutMsg(appCtx)
	}
}

// ETC

// Convert a Gitcha result to an internal representation of a markdown
// document. Note that we could be doing things like checking if the file is
// a directory, but we trust that gitcha has already done that.
func localFileToMarkdown(cwd string, res gitcha.SearchResult) *markdown {
	return &markdown{
		localPath: res.Path,
		Note:      stripAbsolutePath(res.Path, cwd),
		Modtime:   res.Info.ModTime(),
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

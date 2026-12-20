package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/log"
)

// Session persistence (design B11): the pager's history stack is
// written to a state file on every navigation, so a later start
// with no file argument can reopen the session where it left off —
// the full stack, not just the last document — when the resume
// config switch is on. With session_persistence: memory
// (design B21; the shell-mode default) nothing is read or
// written: the stack lives in RAM and dies with the session.

// sessionPersistence resolves the configured persistence:
// an explicit "disk" or "memory" wins in either mode; empty
// or invalid values select memory only in the anonymous
// shared shell (design B21: concurrent ssh users would
// clobber one state file) and disk everywhere else — a
// personalized shell account is one reader, whose history
// persists across sessions like a direct start (v2.13.2;
// before, every shell defaulted to memory and a
// personalized account silently lost its history).
func (c Config) sessionPersistence() string {
	switch strings.ToLower(strings.TrimSpace(c.SessionPersistence)) {
	case "disk":
		return "disk"
	case "memory":
		return "memory"
	}
	if c.ShellMode && c.ShellAnonymous {
		return "memory"
	}
	return "disk"
}

type sessionStop struct {
	Path   string `json:"path"`
	Note   string `json:"note"`
	Yoff   int    `json:"yoff"`
	Sel    int    `json:"sel"`
	Hoff   int    `json:"hoff,omitempty"`
	Anchor bool   `json:"anchor,omitempty"`
	// AnchorSlug is an anchor stop's fragment, for the exit
	// line (design B20).
	AnchorSlug string `json:"anchorSlug,omitempty"`
	// Folds is the stop's explicit fold state (design B2).
	Folds map[string]bool `json:"folds,omitempty"`
	// Title/Context for Joplin stops (B34), whose path
	// alone does not name the document.
	Title   string `json:"title,omitempty"`
	Context string `json:"context,omitempty"`
}

type sessionState struct {
	Version int           `json:"version"`
	Stops   []sessionStop `json:"stops"`
	Index   int           `json:"index"`
	// OpenHistory is the Open dialog's recorded opens
	// (design B22), most-recent-first. It rides in the
	// session state file, so session_persistence: memory
	// (B21) keeps it in RAM only with the rest.
	OpenHistory []string `json:"openHistory,omitempty"`
	// Folds is the persisted fold state per document
	// (design B2, persist_folds), keyed by document path.
	Folds map[string]map[string]bool `json:"folds,omitempty"`
	// Scroll is the remembered scroll position per
	// document (v2.13.4), keyed by document identity
	// (normalised URL, absolute path, Joplin URI):
	// reopening a document restores where the reader
	// left it, whatever route reopened it.
	Scroll map[string]int `json:"scroll,omitempty"`
	// NotesWidth / NotesCollapsed are the notes panel's
	// remembered geometry (design B38). Collapsed is a
	// pointer so "never set" (collapsed, the first-run
	// state) differs from an explicit open.
	NotesWidth     int   `json:"notesWidth,omitempty"`
	NotesCollapsed *bool `json:"notesCollapsed,omitempty"`
	// NotesWidthManual marks NotesWidth as reader-dragged
	// (v2.13.2): a manual width is respected always; without
	// it the panel follows the default expansion rule and
	// no width is stored. State files from before v2.13.2
	// carry a width with no flag: a value other than the
	// old fixed default (42) can only have come from a drag,
	// so it is read as manual; exactly 42 is read as never
	// dragged and joins the default rule.
	NotesWidthManual bool `json:"notesWidthManual,omitempty"`
	// Navbar/explorer state (B33): drag width and sorts.
	NavWidth   int    `json:"navWidth,omitempty"`
	SortFiles  string `json:"sortFiles,omitempty"`
	SortJoplin string `json:"sortJoplin,omitempty"`
	// Bookmarks sort and last-used folder (B37).
	SortBookmarks      string `json:"sortBookmarks,omitempty"`
	LastBookmarkFolder string `json:"lastBookmarkFolder,omitempty"`
}

const sessionVersion = 1

// loadSession reads and validates a saved session. Stops whose
// files no longer exist are dropped; the index is adjusted to the
// nearest surviving stop at or before it (or the first survivor).
// Remote stops (design B3) cannot be stat'ed: they survive this
// filter and are validated when restored — cache-first, else by
// fetch — dropping only when neither yields the document. It
// returns nil when no usable stop remains.
func loadSession(path string) *sessionState {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		log.Debug("ignoring unreadable session state", "err", err)
		return nil
	}
	if len(s.Stops) == 0 {
		return nil
	}
	if s.Index < 0 {
		s.Index = 0
	}
	if s.Index >= len(s.Stops) {
		s.Index = len(s.Stops) - 1
	}
	kept := make([]sessionStop, 0, len(s.Stops))
	newIndex := -1
	for i, stop := range s.Stops {
		// Collapse consecutive exact duplicates (v2.13.2):
		// same-document reference follows before this
		// release appended an identical anchor stop per
		// click, and a saved stack can carry a dozen. A
		// duplicate of the previous kept stop — same
		// document, offset, selection and anchor — is not
		// a place back should land twice.
		if n := len(kept); n > 0 {
			prev := kept[n-1]
			if sameDocPath(prev.Path, stop.Path) &&
				prev.Yoff == stop.Yoff && prev.Sel == stop.Sel &&
				prev.Anchor == stop.Anchor &&
				prev.AnchorSlug == stop.AnchorSlug {
				if i <= s.Index {
					newIndex = n - 1
				}
				continue
			}
		}
		if !isRemoteURL(stop.Path) && !isJoplinURI(stop.Path) {
			info, err := os.Stat(stop.Path)
			if err != nil || info.IsDir() {
				continue
			}
		}
		if i <= s.Index {
			newIndex = len(kept)
		}
		kept = append(kept, stop)
	}
	if len(kept) == 0 {
		return nil
	}
	if newIndex < 0 {
		newIndex = 0
	}
	s.Stops = kept
	s.Index = newIndex
	return &s
}

// saveSession persists the current history stack. It is
// best-effort: a session that cannot be written simply means the
// next start opens the file browser. The current stop is captured
// first, so the saved offset and selection are the live ones.
func (m *pagerModel) saveSession() {
	if m.common.cfg.sessionPersistence() == "memory" {
		return // ephemeral history (design B21): never written
	}
	path := m.common.cfg.StateFile
	if path == "" || m.histIdx < 0 || len(m.hist) == 0 {
		return
	}
	m.captureCurrentEntry()
	// The remembered state, not the effective one: an
	// unnoted document's forced collapse (v2.11.0) must
	// not overwrite what the reader chose for noted ones.
	collapsed := !m.notes.rememberedOpen
	s := sessionState{Version: sessionVersion, Index: m.histIdx,
		OpenHistory:        m.common.openHistory,
		Scroll:             m.common.scrollPositions,
		NotesCollapsed:     &collapsed,
		NavWidth:           m.navWidth,
		SortFiles:          m.explore.sortFiles,
		SortJoplin:         m.explore.sortJoplin,
		SortBookmarks:      m.explore.sortBookmarks,
		LastBookmarkFolder: m.explore.lastBookmarkFolder}
	if m.notes.sidebar.manualWidth {
		s.NotesWidth = m.notes.sidebar.width
		s.NotesWidthManual = true
	}
	// Persisted folds (design B2): carry the loaded map and
	// refresh the current document's entry when enabled.
	if m.common.cfg.PersistFolds {
		s.Folds = m.common.persistedFolds
		if s.Folds == nil {
			s.Folds = map[string]map[string]bool{}
		}
		if m.renderedPath != "" {
			s.Folds[m.renderedPath] = copyFolds(m.foldState)
		}
		m.common.persistedFolds = s.Folds
	} else if m.common.persistedFolds != nil {
		s.Folds = m.common.persistedFolds
	}
	for _, e := range m.hist {
		s.Stops = append(s.Stops, sessionStop{
			Path: e.path, Note: e.note, Yoff: e.yoff, Sel: e.sel, Hoff: e.hoff, Anchor: e.anchor, AnchorSlug: e.anchorSlug, Folds: e.folds, Title: e.title, Context: e.context,
		})
	}
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil { //nolint:gosec // state file, not a secret
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Debug("could not save session state", "err", err)
	}
}

// loadOpenHistory reads the Open dialog's recorded opens
// (design B22) from the session state file. Memory
// persistence (design B21) reads nothing: the history starts
// empty and lives in RAM.
func loadOpenHistory(cfg Config) []string {
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return nil
	}
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return nil
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil
	}
	// Defensive: deduplicate and cap whatever was on disk.
	seen := map[string]bool{}
	hist := s.OpenHistory[:0]
	for _, h := range s.OpenHistory {
		if h == "" || seen[h] || len(hist) >= openHistoryCap {
			continue
		}
		seen[h] = true
		hist = append(hist, h)
	}
	return hist
}

// persistOpenHistory writes the Open dialog's history into
// the session state file, preserving the saved history stack
// beside it — recording an open from the listing must not
// clobber a resumable session, and saveSession carries the
// history the other way. Memory persistence writes nothing.
func persistOpenHistory(cfg Config, hist []string) {
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return
	}
	var s sessionState
	if data, err := os.ReadFile(cfg.StateFile); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	s.Version = sessionVersion
	s.OpenHistory = hist
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(cfg.StateFile), 0o755); err != nil { //nolint:gosec
		return
	}
	tmp := cfg.StateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil { //nolint:gosec // state file, not a secret
		return
	}
	if err := os.Rename(tmp, cfg.StateFile); err != nil {
		log.Debug("could not save open history", "err", err)
	}
}

// loadPersistedFolds reads the persisted fold state
// (design B2, persist_folds) from the session state file.
// Memory persistence (design B21) reads nothing.
func loadPersistedFolds(cfg Config) map[string]map[string]bool {
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return nil
	}
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return nil
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil
	}
	return s.Folds
}

// loadNotesPanelState reads the notes panel's remembered
// width/collapsed state (design B38) from the session
// state file. Memory persistence (design B21) reads
// nothing: the panel starts collapsed at default width.
func loadNotesPanelState(cfg Config) (width int, manual, collapsed bool) {
	width, collapsed = notesDefaultWidth, true
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return width, manual, collapsed
	}
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return width, manual, collapsed
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return width, manual, collapsed
	}
	if s.NotesWidth > 0 {
		width = s.NotesWidth
		// Pre-v2.13.2 files have no flag: only a drag
		// could move the width off the old fixed default.
		manual = s.NotesWidthManual || s.NotesWidth != notesDefaultWidth
	}
	if s.NotesCollapsed != nil {
		collapsed = *s.NotesCollapsed
	}
	return width, manual, collapsed
}

// loadNavState reads navbar width and explorer sorts.
func loadNavState(cfg Config) (width int, sortFiles, sortJoplin,
	sortBookmarks, lastBookmarkFolder string) {
	sortFiles, sortJoplin, sortBookmarks = "name", "updated", "manual"
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return width, sortFiles, sortJoplin, sortBookmarks, lastBookmarkFolder
	}
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return width, sortFiles, sortJoplin, sortBookmarks, lastBookmarkFolder
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return width, sortFiles, sortJoplin, sortBookmarks, lastBookmarkFolder
	}
	if s.SortFiles != "" {
		sortFiles = s.SortFiles
	}
	if s.SortJoplin != "" {
		sortJoplin = s.SortJoplin
	}
	if s.SortBookmarks != "" {
		sortBookmarks = s.SortBookmarks
	}
	return s.NavWidth, sortFiles, sortJoplin, sortBookmarks,
		s.LastBookmarkFolder
}

// loadScrollPositions reads the per-document scroll
// positions (v2.13.4) from the session state file.
// Memory persistence (design B21) reads nothing: the
// anonymous shell's positions live in RAM only.
func loadScrollPositions(cfg Config) map[string]int {
	if cfg.sessionPersistence() == "memory" || cfg.StateFile == "" {
		return nil
	}
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return nil
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil
	}
	return s.Scroll
}

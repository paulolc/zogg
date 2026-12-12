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
// or invalid values select disk normally and memory in shell
// mode.
func (c Config) sessionPersistence() string {
	switch strings.ToLower(strings.TrimSpace(c.SessionPersistence)) {
	case "disk":
		return "disk"
	case "memory":
		return "memory"
	}
	if c.ShellMode {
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
}

type sessionState struct {
	Version int           `json:"version"`
	Stops   []sessionStop `json:"stops"`
	Index   int           `json:"index"`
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
		if !isRemoteURL(stop.Path) {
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
	s := sessionState{Version: sessionVersion, Index: m.histIdx}
	for _, e := range m.hist {
		s.Stops = append(s.Stops, sessionStop{
			Path: e.path, Note: e.note, Yoff: e.yoff, Sel: e.sel, Hoff: e.hoff, Anchor: e.anchor, AnchorSlug: e.anchorSlug,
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

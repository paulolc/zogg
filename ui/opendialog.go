package ui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
	"github.com/paulolc/zogg/utils"
)

// Open dialog (design B22, Paulo Dec 12, 2026): `o` in the
// pager or the file listing opens a centred modal — the
// v2.3.3 modal machinery — taking a file path or a URL, with
// Tab completion and Up/Down history recall. The input kind
// is inferred: `#anchor` jumps in the current document,
// an http(s) URL loads through the web pipeline (design B3),
// anything else is a filesystem path (absolute, `~/…`, or
// relative to the current document's directory, resp. the
// listing root) opened as a history stop. A directory, a
// missing file, a non-Markdown file, a bad anchor and an
// invalid URL all keep the dialog open with the reason shown;
// nothing is fetched or opened on a rejected input.
//
// URLs are sanitised to browser limits before anything is
// fetched (Paulo's requirement): at most 2048 characters,
// RFC 3986 characters only, http/https scheme, a host
// present. Spaces, controls and non-URL characters are
// rejected, never silently encoded. The validation applies
// to dialog input only; link following is unchanged.
//
// Successful opens are recorded most-recent-first,
// deduplicated, capped at 100, persisted with the session
// state — and RAM-only under session_persistence: memory
// (design B21), so ssh users of the shared shell account
// share no history. Anchor jumps are not recorded: a bare
// `#slug` recalled in another document would name the wrong
// heading. In shell mode paths stay inside the root
// (design B17 confinement, hidden components included) and
// URLs need shell_web.

const (
	// openURLMaxLength is the conservative browser URL length
	// limit the dialog enforces.
	openURLMaxLength = 2048
	// openHistoryCap bounds the recorded opens.
	openHistoryCap = 100
	// openCandidateRows bounds the completion candidates the
	// modal lists; the rest collapse into a count row.
	openCandidateRows = 6
)

type openDialogState struct {
	input textinput.Model
	// err is the reason the last submit (or load) was
	// rejected, shown in the modal until the input changes.
	err string
	// candidates are the ambiguous completions from the last
	// Tab, listed under the input.
	candidates []string
	// histIdx is the history entry being recalled, -1 when
	// the input is the reader's own text (kept in saved).
	histIdx int
	saved   string
	// fromStash records where the dialog was opened, so a
	// failed load from the listing can reopen it there.
	fromStash bool
	// baseDir resolves relative paths and completion: the
	// current document's directory, or the listing root.
	baseDir string
}

// pendingOpen is a dialog submit whose load is in flight: the
// open is recorded in history only when it lands, and a
// failure from the listing reopens the dialog with the
// reason.
type pendingOpen struct {
	input     string
	fromStash bool
}

// openBaseDir is the directory relative dialog paths resolve
// against.
func (m model) openBaseDir() string {
	if m.state == stateShowDocument {
		if p := m.pager.currentDocument.localPath; p != "" && !isRemoteURL(p) {
			if abs, err := filepath.Abs(filepath.Dir(p)); err == nil {
				return abs
			}
		}
	}
	if m.common.cwd != "" {
		return m.common.cwd
	}
	if m.common.cfg.ShellMode {
		return m.common.cfg.shellRoot()
	}
	// The listing search may not have reported its root yet
	// (it is async): the configured path names it meanwhile.
	if p := m.common.cfg.Path; p != "" && !isRemoteURL(p) {
		if info, err := os.Stat(p); err == nil {
			if !info.IsDir() {
				p = filepath.Dir(p)
			}
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}

func (m *model) openOpenDialog() {
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	ti.Focus()
	m.openDlg = &openDialogState{
		input:     ti,
		histIdx:   -1,
		fromStash: m.state == stateShowStash,
		baseDir:   m.openBaseDir(),
	}
}

// openDialogKey handles one key press while the dialog is
// open. The dialog is modal: Esc cancels, Enter opens, Tab
// completes, Up/Down recall history, everything else edits.
func (m *model) openDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.openDlg
	switch msg.String() {
	case keyEsc:
		m.openDlg = nil
		return nil
	case "enter":
		return m.submitOpenDialog()
	case "tab", "shift+tab":
		st.complete(m.common)
		return nil
	case "up":
		st.recall(m.common.openHistory, 1)
		return nil
	case "down":
		st.recall(m.common.openHistory, -1)
		return nil
	}
	var cmd tea.Cmd
	before := st.input.Value()
	st.input, cmd = st.input.Update(msg)
	if st.input.Value() != before {
		// Editing ends a recall and clears the stale reason
		// and candidate list.
		st.histIdx = -1
		st.err = ""
		st.candidates = nil
	}
	return cmd
}

// recall walks the open history: dir +1 goes older (Up),
// -1 newer (Down), past the newest restoring the text the
// reader had typed before recalling.
func (st *openDialogState) recall(history []string, dir int) {
	if len(history) == 0 {
		return
	}
	if st.histIdx < 0 {
		if dir < 0 {
			return
		}
		st.saved = st.input.Value()
		st.histIdx = 0
	} else {
		st.histIdx += dir
		if st.histIdx >= len(history) {
			st.histIdx = len(history) - 1
		}
	}
	st.err = ""
	st.candidates = nil
	if st.histIdx < 0 {
		st.input.SetValue(st.saved)
	} else {
		st.input.SetValue(history[st.histIdx])
	}
	st.input.CursorEnd()
}

// complete applies Tab completion to the input: filesystem
// paths complete against the directory the typed prefix
// names, URL input against history entries. The longest
// common prefix is filled in; an ambiguous set is listed in
// the modal, and Tab again after typing more narrows it.
func (st *openDialogState) complete(common *commonModel) {
	completed, candidates := completeOpenInput(common.cfg,
		st.baseDir, st.input.Value(), common.openHistory)
	st.err = ""
	st.candidates = candidates
	if completed != st.input.Value() {
		st.histIdx = -1
		st.input.SetValue(completed)
		st.input.CursorEnd()
	}
}

// submitOpenDialog validates the input and opens it, or
// keeps the dialog open with the reason.
func (m *model) submitOpenDialog() tea.Cmd {
	st := m.openDlg
	input := strings.TrimSpace(st.input.Value())
	reject := func(format string, args ...any) tea.Cmd {
		st.err = fmt.Sprintf(format, args...)
		st.candidates = nil
		return nil
	}
	if input == "" {
		return reject("enter a file path or URL")
	}

	// #anchor: a jump in the current document.
	if strings.HasPrefix(input, "#") {
		slug := strings.TrimPrefix(input, "#")
		if st.fromStash || m.state != stateShowDocument {
			return reject("#anchor needs an open document")
		}
		if slug == "" {
			return reject("enter an anchor after #")
		}
		if _, ok := m.pager.anchors[slug]; !ok {
			return reject("no such anchor: #%s", slug)
		}
		m.openDlg = nil
		m.pager.exitSourceView()
		cmd, _ := m.pager.jumpToAnchor(slug)
		return cmd
	}

	// A scheme makes it a URL, sanitised to browser limits
	// before anything is fetched.
	if schemeRe.MatchString(input) {
		if err := sanitizeOpenURL(input); err != nil {
			return reject("%v", err)
		}
		if !m.common.cfg.webAllowed() {
			return reject("web fetching is disabled in shell mode")
		}
		fromStash := st.fromStash
		m.openDlg = nil
		m.pendingOpen = &pendingOpen{input: input, fromStash: fromStash}
		cmd, _ := m.pager.followWebLink(input)
		return cmd
	}

	// Otherwise a filesystem path.
	target := resolveOpenPath(input, st.baseDir)
	if m.common.cfg.ShellMode && !m.common.cfg.servedPath(target) {
		// Confinement first (design B17): the dialog must
		// not confirm what exists outside the root.
		return reject("outside the served root: %s", input)
	}
	info, err := os.Stat(target)
	switch {
	case err != nil:
		return reject("no such file: %s", input)
	case info.IsDir():
		return reject("%s is a directory — enter a file path", input)
	case !utils.IsMarkdownFile(target):
		return reject("not a Markdown file: %s", input)
	}
	fromStash := st.fromStash
	m.openDlg = nil
	m.pendingOpen = &pendingOpen{input: input, fromStash: fromStash}
	return m.pager.openFileCmd(target,
		stripAbsolutePath(target, m.common.cwd))
}

// resolveOpenPath expands a leading ~/ and resolves a
// relative path against baseDir, returning a clean absolute
// path.
func resolveOpenPath(input, baseDir string) string {
	p := expandSavePath(input)
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// sanitizeOpenURL validates a dialog URL against browser
// limits: at most 2048 characters, RFC 3986 characters only
// (percent-escapes well-formed), http/https scheme, and a
// host. Anything else is rejected with the reason; nothing
// is silently encoded or repaired.
func sanitizeOpenURL(s string) error {
	if len(s) > openURLMaxLength {
		return fmt.Errorf("URL too long: %d characters, limit is %d",
			len(s), openURLMaxLength)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '%' {
			if i+2 >= len(s) || !isHexDigit(s[i+1]) || !isHexDigit(s[i+2]) {
				return fmt.Errorf("invalid percent-escape in URL at position %d", i+1)
			}
			i += 2
			continue
		}
		if !isURLChar(c) {
			return fmt.Errorf("character %q is not allowed in a URL", rune(c))
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("invalid URL: %v", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("only http and https URLs can be opened")
	}
	if u.Hostname() == "" {
		return fmt.Errorf("URL has no host")
	}
	return nil
}

// isURLChar reports whether c is an RFC 3986 URL character:
// unreserved, reserved, or the percent of an escape (checked
// separately). Space, controls, non-ASCII and <>"{}|\^` are
// not URL characters.
func isURLChar(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.ContainsRune("-._~:/?#[]@!$&'()*+,;=", rune(c))
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// completeOpenInput computes Tab completion for the dialog
// input. URL-shaped input completes from history entries;
// anything else completes as a filesystem path against
// baseDir, respecting shell confinement and the hidden-file
// rule (hidden names complete only when the typed prefix
// starts with a dot, or `all` shows system files). It
// returns the completed input — the longest common prefix of
// the matches, the match itself when unique — and the
// candidate list when the completion is ambiguous.
func completeOpenInput(cfg Config, baseDir, input string, history []string) (string, []string) {
	if strings.HasPrefix(input, "#") {
		return input, nil
	}
	if schemeRe.MatchString(input) {
		var matches []string
		for _, h := range history {
			if strings.HasPrefix(h, input) && h != input {
				matches = append(matches, h)
			}
		}
		return commonPrefixCompletion(input, matches)
	}

	dirPart, prefix := splitTypedPath(input)
	fsDir := resolveOpenPath(dirPart, baseDir)
	if dirPart == "" {
		fsDir = baseDir
	}
	if cfg.ShellMode && !cfg.servedPath(fsDir) {
		// The directory being completed in is itself
		// outside the root: listing it would leak what
		// is there (design B17).
		return input, nil
	}
	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return input, nil
	}
	var matches []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") &&
			!cfg.ShowAllFiles {
			continue
		}
		full := filepath.Join(fsDir, name)
		if cfg.ShellMode && !cfg.servedPath(full) {
			continue // never complete outside the root (B17)
		}
		display := dirPart + name
		if e.IsDir() {
			display += "/"
		}
		matches = append(matches, display)
	}
	sort.Strings(matches)
	return commonPrefixCompletion(input, matches)
}

// splitTypedPath splits the input as typed into its directory
// part (with trailing slash, possibly empty or ~/…) and the
// final component prefix being completed.
func splitTypedPath(input string) (dirPart, prefix string) {
	if i := strings.LastIndex(input, "/"); i >= 0 {
		return input[:i+1], input[i+1:]
	}
	return "", input
}

// commonPrefixCompletion fills in the longest common prefix
// of matches when it extends the input; a unique match
// completes whole. The candidate list is returned only when
// ambiguous.
func commonPrefixCompletion(input string, matches []string) (string, []string) {
	switch len(matches) {
	case 0:
		return input, nil
	case 1:
		return matches[0], nil
	}
	common := matches[0]
	for _, m := range matches[1:] {
		for !strings.HasPrefix(m, common) {
			common = common[:len(common)-1]
		}
	}
	if len(common) > len(input) {
		return common, matches
	}
	return input, matches
}

// recordOpenHistory records a successful open,
// most-recent-first, deduplicated, capped, and persists it
// with the session state unless persistence is memory
// (design B21).
func (c *commonModel) recordOpenHistory(entry string) {
	if entry == "" {
		return
	}
	hist := []string{entry}
	for _, h := range c.openHistory {
		if h != entry && len(hist) < openHistoryCap {
			hist = append(hist, h)
		}
	}
	c.openHistory = hist
	persistOpenHistory(c.cfg, hist)
}

// openDialogModal renders the dialog as a centred modal box:
// title, the input with its cursor, the rejection reason or
// the ambiguous candidates under it, < OPEN > < CANCEL >
// buttons (v2.4.1; mouse-clickable, keyboard focus stays in
// the input where Tab completes), and the keys hint. It
// returns the box with its inner width and buttons, for
// button hit-testing.
func (m model) openDialogModal() ([]string, int, []modalButton) {
	st := m.openDlg
	const title = "Open"
	const hint = "tab: complete · ↑/↓: history · enter: open · esc: cancel"
	buttons := []modalButton{
		{label: "OPEN", selected: true},
		{label: "CANCEL"},
	}
	inner := modalInnerWidth(m.common.width,
		max(min(max(runewidth.StringWidth(st.input.Value())+1, 48), 64),
			modalButtonsWidth(buttons)),
		title, hint)
	st.input.SetWidth(max(inner-1, 1))
	body := []modalRow{modalRow(st.input.View())}
	switch {
	case st.err != "":
		body = append(body, modalRow(fitModalText(st.err, inner)))
	case len(st.candidates) > 0:
		shown := st.candidates
		if len(shown) > openCandidateRows {
			shown = shown[:openCandidateRows]
		}
		for _, c := range shown {
			body = append(body, modalRow(fitModalText(c, inner)))
		}
		if rest := len(st.candidates) - len(shown); rest > 0 {
			body = append(body,
				modalRow(fmt.Sprintf("… %d more", rest)))
		}
	}
	return modalBoxButtons(m.common.styles, inner, title, body, buttons, hint), inner, buttons
}

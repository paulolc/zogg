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
	"github.com/muesli/reflow/ansi"
	"github.com/paulolc/zogg/src/utils"
)

// Open dialog (design B22, Paulo Dec 12, 2026): `o` in the
// pager or the file listing opens a centred modal — the
// v2.3.3 modal machinery — taking a file path or a URL, with
// an autocomplete dropdown and Up/Down history recall. The input kind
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
	// openCandidateRows bounds the dropdown suggestions the
	// modal lists.
	openCandidateRows = 6
)

type openDialogState struct {
	input textinput.Model
	fe    fieldEdit
	// typed is the reader's own text while a suggestion
	// previews in the field (R19); dismissed records an
	// Esc that hid the list/ghost until the text changes.
	typed     string
	dismissed bool
	// confirm is the R16 dirty guard (initial value is
	// empty, so any typed text is unsaved).
	confirm discardConfirm
	// err is the reason the last submit (or load) was
	// rejected, shown in the modal until the input changes.
	err string
	// sel is the dropdown suggestion highlighted with
	// Up/Down, -1 when none is: the highlighted entry
	// previews in the field, Enter opens it directly
	// (a directory fills and keeps suggesting), and
	// Enter with none highlighted opens what was typed
	// (R19). Tab is focus movement only (R18).
	sel int
	// histIdx is the history entry being recalled, -1 when
	// the input is the reader's own text (kept in saved).
	histIdx int
	saved   string
	// baseDir resolves relative paths and completion: the
	// current document's directory, or the listing root.
	baseDir string
	// buttonsFocused is the focus (v2.4.5): the input by
	// default, the buttons after Down past the dropdown
	// (Up returns). button is the focused/default button
	// in reverse video — 0 OPEN, 1 CANCEL.
	buttonsFocused bool
	button         int
}

// openButtons are the dialog's buttons (v2.4.5).
var openButtons = [2]dialogButton{{"OPEN"}, {"CANCEL"}}

// focusButtons moves focus from the input to the buttons,
// blurring the input so its cursor leaves. Any dropdown
// selection clears: OPEN then submits the input as typed.
func (st *openDialogState) focusButtons() {
	st.restoreTyped()
	st.buttonsFocused = true
	st.input.Blur()
}

// restoreTyped ends a suggestion preview: the field shows
// the reader's own text again (R19).
func (st *openDialogState) restoreTyped() {
	if st.sel >= 0 {
		st.fe.setInputValue(&st.input, st.typed, false)
	}
	st.sel = -1
}

// baseValue is the text suggestions and the dirty check
// are computed from: the typed text, not a preview.
func (st *openDialogState) baseValue() string {
	if st.sel >= 0 {
		return st.typed
	}
	return st.input.Value()
}

func (st *openDialogState) dirty() bool {
	return st.baseValue() != ""
}

// refreshGhost recomputes the dimmed completion (R19).
func (st *openDialogState) refreshGhost(common *commonModel) {
	st.fe.ghost = ""
	if st.sel >= 0 || st.dismissed || st.buttonsFocused {
		return
	}
	if st.input.Position() != len([]rune(st.input.Value())) {
		return
	}
	sugg := openSuggestions(common.cfg, st.baseDir,
		st.input.Value(), common.openHistory)
	st.fe.ghost = ghostSuffix(st.input.Value(), sugg)
}

// focusInput returns focus to the input.
func (st *openDialogState) focusInput() {
	st.buttonsFocused = false
	st.input.Focus()
}

// pendingOpen is a dialog submit whose load is in flight: the
// open is recorded in history only when it lands, and a
// failure from the listing reopens the dialog with the
// reason.
type pendingOpen struct {
	input string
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
		input:   ti,
		sel:     -1,
		histIdx: -1,
		baseDir: m.openBaseDir(),
	}
}

// openDialogKey handles one key press while the dialog is
// open, under the one dialog grammar (R18/R19): Tab and
// Shift+Tab move focus input -> OPEN -> CANCEL wrapping
// and do nothing else (Tab no longer completes); Enter
// opens the highlighted suggestion directly — a directory
// fills the field and keeps suggesting — or what was
// typed; Right/End at the end accepts the ghost; Esc
// first dismisses list/ghost restoring the typed text,
// Esc again cancels under the R16 dirty guard; Up/Down
// navigate suggestions (previewing) and history, Down
// past the last suggestion reaching the buttons.
// Alt+O/Alt+C activate from anywhere (neither is a
// word-edit letter); plain O/C only with buttons focused.
func (m *model) openDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.openDlg
	hadDropdown := len(openSuggestions(m.common.cfg, st.baseDir,
		st.baseValue(), m.common.openHistory)) > 0 && !st.dismissed
	repaintIfFlipped := func() tea.Cmd {
		has := m.openDlg != nil && !st.dismissed &&
			len(openSuggestions(m.common.cfg, st.baseDir,
				st.baseValue(), m.common.openHistory)) > 0
		if has != hadDropdown {
			return tea.ClearScreen
		}
		return nil
	}
	if st.confirm.active {
		if st.confirm.key(msg) == "discard" {
			m.openDlg = nil
			return tea.ClearScreen
		}
		return nil
	}
	if i := altShortcut(msg, openButtons[:], !st.buttonsFocused); i >= 0 {
		return m.openDialogActivate(i)
	}
	if st.buttonsFocused {
		switch msg.String() {
		case keyEsc:
			return m.openDialogCancel()
		case "up", "down":
			st.focusInput()
			st.refreshGhost(m.common)
		case "left", "right":
			st.button = 1 - st.button
		case "tab":
			if st.button == 0 {
				st.button = 1
			} else {
				st.focusInput()
				st.refreshGhost(m.common)
			}
		case "shift+tab":
			if st.button == 1 {
				st.button = 0
			} else {
				st.focusInput()
				st.refreshGhost(m.common)
			}
		case keyEnter, "space":
			return m.openDialogActivate(st.button)
		default:
			if i := plainShortcut(msg, openButtons[:]); i >= 0 {
				return m.openDialogActivate(i)
			}
			// Ctrl+C and everything else: inert in a
			// modal with no text field focused (R21).
		}
		return nil
	}
	switch msg.String() {
	case keyEsc:
		if st.sel >= 0 || (st.fe.ghost != "" && !st.dismissed) {
			st.restoreTyped()
			st.dismissed = true
			st.fe.ghost = ""
			return repaintIfFlipped()
		}
		return m.openDialogCancel()
	case keyEnter:
		if st.sel >= 0 {
			sugg := openSuggestions(m.common.cfg, st.baseDir,
				st.typed, m.common.openHistory)
			if st.sel < len(sugg) {
				entry := sugg[st.sel]
				if strings.HasSuffix(entry, "/") {
					// A directory fills the field
					// and keeps suggesting (R19).
					st.sel = -1
					st.dismissed = false
					st.fe.setInputValue(&st.input, entry, true)
					st.histIdx = -1
					st.err = ""
					st.refreshGhost(m.common)
					return repaintIfFlipped()
				}
				st.sel = -1
				st.fe.setInputValue(&st.input, entry, false)
			}
		}
		return m.submitOpenDialog()
	case "tab":
		st.focusButtons()
		st.button = 0
		return nil
	case "shift+tab":
		st.focusButtons()
		st.button = 1
		return nil
	case "up":
		st.openDialogUpDown(m.common, -1)
		return nil
	case "down":
		st.openDialogUpDown(m.common, 1)
		return nil
	case "right", "end":
		// Right/End at the end accepts the ghost (R19).
		if st.fe.ghost != "" &&
			st.input.Position() == len([]rune(st.input.Value())) {
			st.fe.setInputValue(&st.input,
				st.input.Value()+st.fe.ghost, true)
			st.histIdx = -1
			st.err = ""
			st.refreshGhost(m.common)
			return repaintIfFlipped()
		}
	}
	before := st.input.Value()
	if st.fe.keyInput(&st.input, msg) {
		if st.input.Value() != before {
			st.histIdx = -1
			st.sel = -1
			st.dismissed = false
			st.err = ""
		}
		st.refreshGhost(m.common)
		return repaintIfFlipped()
	}
	return nil
}

// openDialogCancel is Esc/CANCEL under the dirty guard
// (R16): typed text confirms DISCARD/KEEP EDITING with
// KEEP the default; a clean dialog closes immediately.
func (m *model) openDialogCancel() tea.Cmd {
	st := m.openDlg
	if st.dirty() {
		st.confirm.open()
		return nil
	}
	m.openDlg = nil
	return tea.ClearScreen
}

// openDialogPaste inserts bracketed-paste text flattened
// to one line (R23), replacing the selection. With the
// buttons focused it routes to the input, the dialog's
// first (only) text field; during the discard
// confirmation it is inert.
func (m *model) openDialogPaste(msg tea.PasteMsg) tea.Cmd {
	st := m.openDlg
	if st == nil || st.confirm.active {
		return nil
	}
	st.restoreTyped()
	st.fe.pasteInput(&st.input, msg.Content)
	st.histIdx = -1
	st.dismissed = false
	st.err = ""
	st.refreshGhost(m.common)
	return tea.ClearScreen
}

// openDialogActivate presses button i: OPEN submits the
// input as typed, CANCEL cancels under the dirty guard.
func (m *model) openDialogActivate(i int) tea.Cmd {
	if i == 1 {
		return m.openDialogCancel()
	}
	m.openDlg.restoreTyped()
	return m.submitOpenDialog()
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
	st.sel = -1
	st.dismissed = false
	if st.histIdx < 0 {
		st.input.SetValue(st.saved)
	} else {
		st.input.SetValue(history[st.histIdx])
	}
	st.input.CursorEnd()
}

// openDialogUpDown resolves Up/Down between the dropdown,
// history recall and the buttons (R19). Down walks through
// the suggestions — the highlighted entry previews in the
// field — past the last on to the buttons, back to newer
// history while recalling, and straight to the buttons
// when neither applies. Up walks back up the suggestions,
// clearing the highlight at the first (typed text
// restored), then older history.
func (st *openDialogState) openDialogUpDown(common *commonModel, dir int) {
	base := st.baseValue()
	var sugg []string
	if !st.dismissed {
		sugg = openSuggestions(common.cfg, st.baseDir,
			base, common.openHistory)
	}
	preview := func(idx int) {
		if st.sel < 0 {
			st.typed = st.input.Value()
		}
		st.sel = idx
		st.err = ""
		st.fe.ghost = ""
		st.fe.setInputValue(&st.input, sugg[idx], false)
	}
	if dir > 0 {
		switch {
		case st.sel >= 0 && st.sel < len(sugg)-1:
			preview(st.sel + 1)
		case st.sel >= 0:
			st.focusButtons() // past the last suggestion
			st.button = 0
		case st.histIdx >= 0:
			st.recall(common.openHistory, -1)
			st.refreshGhost(common)
		case len(sugg) > 0:
			preview(0)
		default:
			st.focusButtons()
			st.button = 0
		}
		return
	}
	switch {
	case st.sel > 0:
		preview(st.sel - 1)
	case st.sel == 0:
		st.restoreTyped()
		st.refreshGhost(common)
	default:
		st.recall(common.openHistory, 1)
		st.refreshGhost(common)
	}
}

// completeTo fills the input with dropdown suggestion idx
// (a directory click, or a suggestion click that then
// opens). Completion never happens on its own while
// typing.
func (st *openDialogState) completeTo(common *commonModel, idx int) {
	sugg := openSuggestions(common.cfg, st.baseDir,
		st.baseValue(), common.openHistory)
	if idx < 0 || idx >= len(sugg) {
		return
	}
	st.err = ""
	st.sel = -1
	st.histIdx = -1
	st.dismissed = false
	st.fe.setInputValue(&st.input, sugg[idx], true)
	st.refreshGhost(common)
}

// submitOpenDialog validates the input and opens it, or
// keeps the dialog open with the reason.
func (m *model) submitOpenDialog() tea.Cmd {
	st := m.openDlg
	input := strings.TrimSpace(st.input.Value())
	reject := func(format string, args ...any) tea.Cmd {
		// Inline error, focus to the offending field,
		// nothing closes or loads (R18/R20).
		st.err = fmt.Sprintf(format, args...)
		st.sel = -1
		st.focusInput()
		return nil
	}
	if input == "" {
		return reject("enter a file path or URL")
	}

	// #anchor: a jump in the current document.
	if strings.HasPrefix(input, "#") {
		slug := strings.TrimPrefix(input, "#")
		if m.state != stateShowDocument || m.pager.renderedPath == "" && m.pager.currentDocument.localPath == "" {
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
	submitWeb := func(rawURL string) tea.Cmd {
		if err := sanitizeOpenURL(rawURL); err != nil {
			return reject("%v", err)
		}
		if !m.common.cfg.webAllowed() {
			return reject("web fetching is disabled in shell mode")
		}
		m.openDlg = nil
		m.pendingOpen = &pendingOpen{input: rawURL}
		cmd, _ := m.pager.followWebLink(rawURL)
		return cmd
	}
	// Search templates (design B32): `w: term` etc.,
	// before the scheme test (`w:` is not a scheme here).
	if expanded := expandSearchTemplate(m.common.cfg, input); expanded != "" {
		return submitWeb(expanded)
	}
	if schemeRe.MatchString(input) {
		return submitWeb(input)
	}

	// Otherwise a filesystem path — unless no such file
	// exists and the input is host-shaped, when it loads
	// as a web page with http:// added (Paulo Dec 16,
	// 2026: en.wikipedia.org needs no protocol prefix).
	target := resolveOpenPath(input, st.baseDir)
	if m.common.cfg.ShellMode && !m.common.cfg.servedPath(target) {
		// Confinement first (design B17): the dialog must
		// not confirm what exists outside the root. A
		// host-shaped input is not a path probe, though:
		// it may still load as a page when shell_web
		// allows fetching.
		if looksLikeHost(input) {
			return submitWeb("http://" + input)
		}
		return reject("outside the served root: %s", input)
	}
	info, err := os.Stat(target)
	switch {
	case err != nil && looksLikeHost(input):
		return submitWeb("http://" + input)
	case err != nil:
		return reject("no such file: %s", input)
	case info.IsDir():
		return reject("%s is a directory — enter a file path", input)
	case !utils.IsMarkdownFile(target) && !isHTMLPath(target):
		return reject("not a Markdown or HTML file: %s", input)
	}
	m.openDlg = nil
	m.pendingOpen = &pendingOpen{input: input}
	return m.pager.openFileCmd(target,
		stripAbsolutePath(target, m.common.cwd))
}

// looksLikeHost reports whether input is host-shaped: a
// dotted hostname (labels of letters, digits and hyphens,
// final label not all-numeric unless the whole is an IPv4
// address), optionally with :port and a /path, ?query or
// #fragment. A Markdown filename (notes.md) is not a
// host, however dotted: it names a file the reader meant
// to open, and its absence is a rejection, not a page.
func looksLikeHost(input string) bool {
	host := input
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, ":"); i >= 0 {
		port := host[i+1:]
		if port == "" {
			return false
		}
		for _, r := range port {
			if r < '0' || r > '9' {
				return false
			}
		}
		host = host[:i]
	}
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") ||
		strings.HasSuffix(host, ".") {
		return false
	}
	if lower := strings.ToLower(host); strings.HasSuffix(lower, ".md") ||
		strings.HasSuffix(lower, ".markdown") ||
		strings.HasSuffix(lower, ".html") ||
		strings.HasSuffix(lower, ".htm") ||
		strings.HasSuffix(lower, ".xhtml") {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || strings.HasPrefix(label, "-") ||
			strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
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

// openSuggestions computes the autocomplete dropdown for
// the dialog input (v2.4.2): up to openCandidateRows best
// completions, best first, recomputed as the reader types.
// URL-shaped input completes from history entries by prefix,
// in recency order. Path input offers matching history
// entries first (prefix match, then basename match for a
// bare fragment — history paths are absolute), then
// filesystem matches in the directory the typed prefix
// names, alphabetical, directories with a trailing slash.
// Shell confinement and the hidden-file rule apply as in
// B22: a directory outside the root is not even listed, and
// hidden names appear only for a dot prefix or `all`. An
// entry equal to the input is not suggested. Empty input
// and #anchors have no dropdown — Up recalls history there.
func openSuggestions(cfg Config, baseDir, input string, history []string) []string {
	if input == "" || strings.HasPrefix(input, "#") {
		return nil
	}
	var out []string
	seen := map[string]bool{input: true}
	add := func(c string) {
		if c != "" && !seen[c] && len(out) < openCandidateRows {
			seen[c] = true
			out = append(out, c)
		}
	}
	if schemeRe.MatchString(input) {
		for _, h := range history {
			if strings.HasPrefix(h, input) {
				add(h)
			}
		}
		return out
	}
	for _, h := range history {
		if strings.HasPrefix(h, input) {
			add(h)
		}
	}
	if !strings.Contains(input, "/") {
		for _, h := range history {
			if strings.HasPrefix(filepath.Base(h), input) {
				add(h)
			}
		}
	}
	for _, m := range openPathMatches(cfg, baseDir, input) {
		add(m)
	}
	return out
}

// openPathMatches lists the filesystem completions of a
// typed path prefix, as display strings in the form typed.
func openPathMatches(cfg Config, baseDir, input string) []string {
	dirPart, prefix := splitTypedPath(input)
	fsDir := resolveOpenPath(dirPart, baseDir)
	if dirPart == "" {
		fsDir = baseDir
	}
	if cfg.ShellMode && !cfg.servedPath(fsDir) {
		// The directory being completed in is itself
		// outside the root: listing it would leak what
		// is there (design B17).
		return nil
	}
	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return nil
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
	return matches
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

// openDialogModal renders the dialog: title OPEN centred
// in CAPS in the top border, the input pill (reverse
// while focused, plain with the buttons focused, ghost
// dimmed after the cursor), the inline rejection reason,
// the autocomplete dropdown under the input with the
// highlighted entry reversed, and OPEN/CANCEL buttons —
// the default button reversed only while it is focused
// or clearly the default (R13): with the input focused
// OPEN is the Enter default and shows reversed; tabbing
// to the buttons moves the reverse with focus. The
// dropdown area is a fixed openCandidateRows tall when
// suggestions show and not dismissed.
func (m model) openDialogModal() []string {
	st := m.openDlg
	if st.confirm.active {
		return st.confirm.modal(m.common.width)
	}
	const title = "OPEN"
	var sugg []string
	if !st.dismissed {
		sugg = openSuggestions(m.common.cfg, st.baseDir,
			st.baseValue(), m.common.openHistory)
	}
	inner := modalInnerWidth(m.common.width, 56, title)
	body := inputPillRowsFE(&st.input, &st.fe, inner, !st.buttonsFocused)
	if st.err != "" {
		body = append(body, modalRow("⚠ "+fitModalText(st.err, max(inner-2, 1))))
	}
	if len(sugg) > 0 {
		for i := 0; i < openCandidateRows; i++ {
			if i >= len(sugg) {
				body = append(body, modalRow(""))
				continue
			}
			text := fitModalText(sugg[i], max(inner-2, 1))
			if i == st.sel && !st.buttonsFocused {
				pad := inner - 2 - runewidth.StringWidth(text)
				body = append(body, modalRow(revVideoOn+"› "+text+
					strings.Repeat(" ", max(pad, 0))+revVideoOff))
			} else {
				body = append(body, modalRow("  "+text))
			}
		}
	}
	focused := st.button
	if !st.buttonsFocused {
		focused = 0 // OPEN is the Enter default
	}
	return modalBox(inner, title, body, openButtons, focused)
}

// openDialogClick handles a mouse click while the dialog
// shows: a button click activates it, a suggestion click
// opens it (a directory fills and keeps suggesting), an
// input click focuses, places the cursor, and arms a
// drag selection (double-click word, triple-click line;
// release copies nothing, R22). Drag motion in the Open
// field needs root mouse routing to reach here; the
// press geometry is armed regardless.
func (m *model) openDialogClick(x, y int) (tea.Cmd, bool) {
	st := m.openDlg
	if st.confirm.active {
		if st.confirm.click(m.common.width, m.common.height, x, y) == "discard" {
			m.openDlg = nil
			return tea.ClearScreen, true
		}
		return nil, false
	}
	box := m.openDialogModal()
	if i := dialogButtonAt(box, m.common.width, m.common.height, x, y); i >= 0 {
		st.button = i
		return m.openDialogActivate(i), true
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	boxW := ansi.PrintableRuneWidth(box[0])
	inner := boxW - 4
	if y == boxY+3 && x > boxX && x < boxX+boxW {
		st.focusInput()
		st.restoreTyped()
		x0 := boxX + 4 // frame, padding, pill border, space
		cur := armFieldDrag(&st.fe, st.input.Value(), 0, y, x0, max(inner-4, 1), x, y)
		st.input.SetCursor(cur)
		return nil, false
	}
	if st.dismissed {
		return nil, false
	}
	sugg := openSuggestions(m.common.cfg, st.baseDir,
		st.baseValue(), m.common.openHistory)
	if len(sugg) == 0 {
		return nil, false
	}
	firstRow := boxY + 5 // top border, blank, pill box
	if st.err != "" {
		firstRow++
	}
	idx := y - firstRow
	if idx < 0 || idx >= len(sugg) ||
		x < boxX+2 || x >= boxX+boxW-2 {
		return nil, false
	}
	st.focusInput()
	entry := sugg[idx]
	st.completeTo(m.common, idx)
	if strings.HasSuffix(entry, "/") {
		return nil, true
	}
	return m.submitOpenDialog(), true
}

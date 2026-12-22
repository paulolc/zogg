package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.4.0: the Open dialog (design B22) — URL
// sanitising to browser limits, path resolution and shell
// confinement, the autocomplete dropdown (v2.4.2), and
// history persistence modes.

func TestSanitizeOpenURL(t *testing.T) {
	ok := []string{
		"https://example.com/page",
		"http://example.com:8080/a/b?x=1&y=2#frag",
		"https://example.com/a%20b",
		"https://user@example.com/~me/(notes)",
		"https://example.com/" + strings.Repeat("a", 2028), // exactly 2048
	}
	for _, u := range ok {
		if err := sanitizeOpenURL(u); err != nil {
			t.Errorf("sanitizeOpenURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"https://example.com/" + strings.Repeat("a", 2029), // 2049
		"https://example.com/a b",                          // space
		"https://example.com/<script>",                     // non-URL chars
		"https://example.com/a|b",
		"https://example.com/a^b",
		"https://example.com/café",  // non-ASCII
		"https://example.com/a%2",   // short escape
		"https://example.com/a%zz",  // bad escape
		"ftp://example.com/file",    // scheme
		"file:///etc/passwd",        // scheme
		"javascript:alert(1)",       // scheme
		"https:///no-host",          // host
		"https://",                  // host
		"example.com/no-scheme",     // no scheme
		"https://example.com/\x01x", // control
		"https://example.com/\"quoted\"",
	}
	for _, u := range bad {
		if err := sanitizeOpenURL(u); err == nil {
			t.Errorf("sanitizeOpenURL(%q) = nil, want rejection", u)
		}
	}
}

func openTestTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{
		"alpha.md", "alpine.md", "beta.md", ".hidden.md",
		"sub/gamma.md", "sub/delta.md",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOpenSuggestionsPaths(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{}

	// Path matches, alphabetical, best first.
	got := openSuggestions(cfg, dir, "al", nil)
	if len(got) != 2 || got[0] != "alpha.md" || got[1] != "alpine.md" {
		t.Errorf("suggestions(al) = %v, want [alpha.md alpine.md]", got)
	}
	// Directory: trailing slash, then completes inside it.
	got = openSuggestions(cfg, dir, "su", nil)
	if len(got) != 1 || got[0] != "sub/" {
		t.Errorf("suggestions(su) = %v, want [sub/]", got)
	}
	got = openSuggestions(cfg, dir, "sub/", nil)
	if len(got) != 2 || got[0] != "sub/delta.md" {
		t.Errorf("suggestions(sub/) = %v, want delta then gamma", got)
	}
	// Hidden names stay hidden until the prefix asks; empty
	// input and anchors have no dropdown.
	if got := openSuggestions(cfg, dir, "", nil); got != nil {
		t.Errorf("suggestions(empty) = %v, want nil", got)
	}
	if got := openSuggestions(cfg, dir, "#al", nil); got != nil {
		t.Errorf("suggestions(#al) = %v, want nil", got)
	}
	got = openSuggestions(cfg, dir, ".h", nil)
	if len(got) != 1 || got[0] != ".hidden.md" {
		t.Errorf("suggestions(.h) = %v, want [.hidden.md]", got)
	}
	// No match, and an exact match is not suggested.
	if got := openSuggestions(cfg, dir, "zzz", nil); len(got) != 0 {
		t.Errorf("suggestions(zzz) = %v, want none", got)
	}
	if got := openSuggestions(cfg, dir, "beta.md", nil); len(got) != 0 {
		t.Errorf("suggestions(beta.md) = %v, want none", got)
	}
	// History ranks before filesystem matches: prefix match,
	// then basename match for a bare fragment.
	history := []string{"/elsewhere/alpha-notes.md"}
	got = openSuggestions(cfg, dir, "al", history)
	want := []string{"/elsewhere/alpha-notes.md", "alpha.md", "alpine.md"}
	if len(got) != len(want) {
		t.Fatalf("suggestions with history = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("suggestion %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestOpenSuggestionsShellConfinement(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{ShellMode: true, ShellRoot: dir}

	// Hidden files never complete in shell mode.
	if got := openSuggestions(cfg, dir, ".h", nil); len(got) != 0 {
		t.Errorf("shell suggestions(.h) = %v, want none", got)
	}
	// Escaping the root completes nothing.
	if got := openSuggestions(cfg, dir, "../", nil); len(got) != 0 {
		t.Errorf("shell suggestions(../) = %v, want none", got)
	}
	// Inside the root completes as usual.
	got := openSuggestions(cfg, dir, "bet", nil)
	if len(got) != 1 || got[0] != "beta.md" {
		t.Errorf("shell suggestions(bet) = %v, want [beta.md]", got)
	}
}

func TestOpenSuggestionsURLHistory(t *testing.T) {
	history := []string{
		"https://example.com/alpha",
		"https://example.com/alpine",
		"https://other.example/beta",
		"/some/file.md",
	}
	// Recency order, capped, exact input excluded.
	got := openSuggestions(Config{}, "/tmp",
		"https://example.com/al", history)
	if len(got) != 2 || got[0] != "https://example.com/alpha" {
		t.Errorf("URL suggestions = %v, want alpha then alpine", got)
	}
	got = openSuggestions(Config{}, "/tmp",
		"https://example.com/alpha", history)
	if len(got) != 0 {
		t.Errorf("URL suggestions exact = %v, want none", got)
	}
}

func TestOpenDialogDropdownKeys(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	m.openDlg.input.SetValue("al")

	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	// Typing alone never completes; the ghost shows
	// the best extension dimmed, Tab moves focus only
	// (R18/R19), Right at the end accepts the ghost.
	if got := m.openDlg.input.Value(); got != "al" {
		t.Fatalf("input changed without a key: %q", got)
	}
	m.openDlg.refreshGhost(m.common)
	if m.openDlg.fe.ghost != "pha.md" {
		t.Errorf("ghost = %q, want pha.md", m.openDlg.fe.ghost)
	}
	m.openDialogKey(tab)
	if !m.openDlg.buttonsFocused || m.openDlg.input.Value() != "al" {
		t.Errorf("tab: buttons=%v input=%q, want focus move only",
			m.openDlg.buttonsFocused, m.openDlg.input.Value())
	}
	m.openDialogKey(up) // back to the input
	m.openDialogKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if got := m.openDlg.input.Value(); got != "alpha.md" {
		t.Errorf("right accepts ghost = %q, want alpha.md", got)
	}

	// Down highlights with preview, Enter opens the
	// highlighted entry directly (R19).
	m.openDlg.input.SetValue("al")
	m.openDlg.input.CursorEnd()
	m.openDialogKey(down)
	if m.openDlg.input.Value() != "alpha.md" || m.openDlg.sel != 0 {
		t.Fatalf("down preview = %q sel=%d, want alpha.md/0",
			m.openDlg.input.Value(), m.openDlg.sel)
	}
	m.openDialogKey(down)
	if m.openDlg.sel != 1 {
		t.Fatalf("down down sel = %d, want 1", m.openDlg.sel)
	}
	m.openDialogKey(enter)
	if m.openDlg != nil {
		t.Errorf("enter on highlighted file did not open it")
	}

	// Esc dismisses the list restoring typed text; Esc
	// again reaches the dirty guard.
	m.openOpenDialog()
	m.openDlg.input.SetValue("al")
	m.openDlg.input.CursorEnd()
	m.openDialogKey(down)
	m.openDialogKey(kEsc)
	if m.openDlg == nil || m.openDlg.input.Value() != "al" ||
		!m.openDlg.dismissed {
		t.Errorf("esc dismiss: dlg=%v input=%q dismissed=%v",
			m.openDlg != nil, m.openDlg.input.Value(),
			m.openDlg.dismissed)
	}
	m.openDialogKey(kEsc)
	if m.openDlg == nil || !m.openDlg.confirm.active {
		t.Error("second esc did not open the discard guard")
	}
	m.openDialogKey(kEsc) // KEEP EDITING default
	if m.openDlg == nil || m.openDlg.confirm.active {
		t.Error("esc in guard did not keep editing")
	}
	m.openDlg.input.SetValue("al")
	m.openDlg.dismissed = false

	// The modal shows the dropdown rows.
	m.openDlg.input.SetValue("al")
	box := strings.Join(m.openDialogModal(), "\n")
	for _, want := range []string{"alpha.md", "alpine.md"} {
		if !strings.Contains(box, want) {
			t.Errorf("modal missing suggestion %q", want)
		}
	}
}

func TestOpenHistoryPersistenceModes(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "zogg-state.json")

	// Disk: recorded, deduplicated, reloaded; the saved
	// session stack beside it survives.
	stopFile := filepath.Join(dir, "stop.md")
	if err := os.WriteFile(stopFile, []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state,
		[]byte(`{"version":1,"stops":[{"path":"`+stopFile+`","note":"x"}],"index":0}`),
		0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{cfg: Config{StateFile: state}}
	common.recordOpenHistory("/a.md")
	common.recordOpenHistory("https://example.com/")
	common.recordOpenHistory("/a.md") // dedupe: moves to front
	if got := loadOpenHistory(common.cfg); len(got) != 2 ||
		got[0] != "/a.md" || got[1] != "https://example.com/" {
		t.Errorf("disk history = %v, want [/a.md https://example.com/]", got)
	}
	if sess := loadSession(state); sess == nil || len(sess.Stops) != 1 {
		t.Errorf("session stack clobbered by history write: %+v", sess)
	}

	// Memory: nothing read, nothing written.
	memState := filepath.Join(dir, "mem-state.json")
	mem := &commonModel{cfg: Config{
		StateFile: memState, SessionPersistence: "memory"}}
	mem.recordOpenHistory("/a.md")
	if _, err := os.Stat(memState); !os.IsNotExist(err) {
		t.Errorf("memory mode wrote a state file")
	}
	if got := loadOpenHistory(mem.cfg); got != nil {
		t.Errorf("memory history load = %v, want nil", got)
	}
	if len(mem.openHistory) != 1 {
		t.Errorf("memory history in RAM = %v, want one entry", mem.openHistory)
	}

	// Anonymous shell default is memory: same, without the
	// explicit key (v2.13.2: personalized shell persists).
	shell := &commonModel{cfg: Config{StateFile: memState,
		ShellMode: true, ShellAnonymous: true}}
	shell.recordOpenHistory("/a.md")
	if _, err := os.Stat(memState); !os.IsNotExist(err) {
		t.Errorf("shell-default mode wrote a state file")
	}
}

func TestOpenHistoryCap(t *testing.T) {
	common := &commonModel{cfg: Config{SessionPersistence: "memory"}}
	for i := 0; i < openHistoryCap+5; i++ {
		common.recordOpenHistory(string(rune('a'+i%26)) +
			strings.Repeat("x", i) + ".md")
	}
	if len(common.openHistory) != openHistoryCap {
		t.Errorf("history len = %d, want cap %d",
			len(common.openHistory), openHistoryCap)
	}
}

// submitDialog opens the dialog on a fresh listing model,
// types input and presses Enter, returning the model and
// the command.
func submitDialog(t *testing.T, cfg Config, input string) (model, tea.Cmd) {
	t.Helper()
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 100, 30
	m.openOpenDialog()
	m.openDlg.input.SetValue(input)
	return m, m.submitOpenDialog()
}

func TestSubmitOpenDialogRejections(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}

	for input, want := range map[string]string{
		"":                        "enter a file path or URL",
		"missing.md":              "no such file",
		"sub":                     "is a directory",
		"#heading":                "needs an open document",
		"ftp://example.com/x":     "only http and https",
		"https://example.com/a b": "not allowed in a URL",
		"https:///no-host":        "no host",
	} {
		m, cmd := submitDialog(t, cfg, input)
		if m.openDlg == nil {
			t.Errorf("submit(%q) closed the dialog, want rejection", input)
			continue
		}
		if cmd != nil {
			t.Errorf("submit(%q) returned a command on rejection", input)
		}
		if !strings.Contains(m.openDlg.err, want) {
			t.Errorf("submit(%q) err = %q, want containing %q",
				input, m.openDlg.err, want)
		}
		if m.pendingOpen != nil {
			t.Errorf("submit(%q) left a pending open", input)
		}
	}

	// Shell mode: outside the root and web-off are refused
	// in the dialog.
	shellCfg := cfg
	shellCfg.ShellMode = true
	shellCfg.ShellRoot = dir
	for input, want := range map[string]string{
		"../outside.md":         "outside the served root",
		".hidden.md":            "outside the served root",
		"https://example.com/x": "web fetching is disabled",
	} {
		m, _ := submitDialog(t, shellCfg, input)
		if m.openDlg == nil || !strings.Contains(m.openDlg.err, want) {
			t.Errorf("shell submit(%q) err = %v, want containing %q",
				input, m.openDlg, want)
		}
	}
}

func TestSubmitOpenDialogFileRecordsOnLand(t *testing.T) {
	dir := openTestTree(t)
	state := filepath.Join(t.TempDir(), "zogg-state.json")
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark",
		Path: dir, StateFile: state}

	m, cmd := submitDialog(t, cfg, "beta.md")
	if m.openDlg != nil || cmd == nil || m.pendingOpen == nil {
		t.Fatalf("valid submit: dlg=%v cmd=%v pending=%v",
			m.openDlg, cmd, m.pendingOpen)
	}
	msg := cmd()
	open, ok := msg.(openDocMsg)
	if !ok {
		t.Fatalf("open command returned %T, want openDocMsg", msg)
	}
	// Nothing recorded until it lands through Update.
	if len(m.common.openHistory) != 0 {
		t.Errorf("recorded before landing: %v", m.common.openHistory)
	}
	updated, _ := m.Update(open)
	m = updated.(model)
	want := filepath.Join(dir, "beta.md")
	if len(m.common.openHistory) != 1 || m.common.openHistory[0] != want {
		t.Errorf("history = %v, want [%s]", m.common.openHistory, want)
	}
	if got := loadOpenHistory(cfg); len(got) != 1 || got[0] != want {
		t.Errorf("persisted history = %v, want [%s]", got, want)
	}
}

func TestOpenDialogHistoryRecall(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}
	m := newModel(cfg, "").(model)
	m.common.openHistory = []string{"/newest.md", "/older.md"}
	m.openOpenDialog()
	m.openDlg.input.SetValue("typed")

	up := tea.KeyPressMsg{Code: tea.KeyUp}
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	m.openDialogKey(up)
	if got := m.openDlg.input.Value(); got != "/newest.md" {
		t.Errorf("up = %q, want /newest.md", got)
	}
	m.openDialogKey(up)
	m.openDialogKey(up) // past the oldest: stays
	if got := m.openDlg.input.Value(); got != "/older.md" {
		t.Errorf("up up up = %q, want /older.md", got)
	}
	m.openDialogKey(down)
	m.openDialogKey(down) // past the newest: typed text back
	if got := m.openDlg.input.Value(); got != "typed" {
		t.Errorf("down down = %q, want typed", got)
	}
}

// TestOpenDialogDownPastDropdownToButtons (v2.4.5): Down
// walks the dropdown first, then past its last suggestion
// to the buttons; Up returns to the input. History recall
// stays reachable with no selection.
func TestOpenDialogDownPastDropdownToButtons(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	m.openDlg.input.SetValue("al")

	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	m.openDialogKey(down) // first suggestion
	m.openDialogKey(down) // second (last) suggestion
	if m.openDlg.buttonsFocused || m.openDlg.sel != 1 {
		t.Fatalf("sel=%d buttons=%v, want last suggestion selected",
			m.openDlg.sel, m.openDlg.buttonsFocused)
	}
	m.openDialogKey(down) // past the last: the buttons
	if !m.openDlg.buttonsFocused || m.openDlg.sel != -1 {
		t.Fatalf("Down past dropdown: buttons=%v sel=%d, want buttons, no selection",
			m.openDlg.buttonsFocused, m.openDlg.sel)
	}
	m.openDialogKey(up)
	if m.openDlg.buttonsFocused {
		t.Error("Up from buttons did not return to the input")
	}
}

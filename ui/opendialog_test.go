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
// confinement, Tab completion, and history persistence modes.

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

func TestCompleteOpenInputPaths(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{}

	// Ambiguous: common prefix filled, candidates listed.
	got, cands := completeOpenInput(cfg, dir, "al", nil)
	if got != "alp" || len(cands) != 2 {
		t.Errorf("complete(al) = %q %v, want alp + 2 candidates", got, cands)
	}
	// Unique: completes whole, no list.
	got, cands = completeOpenInput(cfg, dir, "bet", nil)
	if got != "beta.md" || cands != nil {
		t.Errorf("complete(bet) = %q %v, want beta.md", got, cands)
	}
	// Directory: trailing slash, then completes inside it.
	got, _ = completeOpenInput(cfg, dir, "su", nil)
	if got != "sub/" {
		t.Errorf("complete(su) = %q, want sub/", got)
	}
	got, cands = completeOpenInput(cfg, dir, "sub/", nil)
	if got != "sub/" || len(cands) != 2 {
		t.Errorf("complete(sub/) = %q %v, want sub/ + 2 candidates", got, cands)
	}
	// Hidden names stay hidden until the prefix asks.
	got, cands = completeOpenInput(cfg, dir, "", nil)
	for _, c := range cands {
		if strings.HasPrefix(c, ".") {
			t.Errorf("complete(empty) offered hidden %q", c)
		}
	}
	got, _ = completeOpenInput(cfg, dir, ".h", nil)
	if got != ".hidden.md" {
		t.Errorf("complete(.h) = %q, want .hidden.md", got)
	}
	// No match: input unchanged.
	got, cands = completeOpenInput(cfg, dir, "zzz", nil)
	if got != "zzz" || cands != nil {
		t.Errorf("complete(zzz) = %q %v, want unchanged", got, cands)
	}
}

func TestCompleteOpenInputShellConfinement(t *testing.T) {
	dir := openTestTree(t)
	cfg := Config{ShellMode: true, ShellRoot: dir}

	// Hidden files never complete in shell mode.
	got, _ := completeOpenInput(cfg, dir, ".h", nil)
	if got != ".h" {
		t.Errorf("shell complete(.h) = %q, want unchanged (hidden)", got)
	}
	// Escaping the root completes nothing.
	got, cands := completeOpenInput(cfg, dir, "../", nil)
	if got != "../" || cands != nil {
		t.Errorf("shell complete(../) = %q %v, want unchanged", got, cands)
	}
	// Inside the root completes as usual.
	got, _ = completeOpenInput(cfg, dir, "bet", nil)
	if got != "beta.md" {
		t.Errorf("shell complete(bet) = %q, want beta.md", got)
	}
}

func TestCompleteOpenInputURLHistory(t *testing.T) {
	history := []string{
		"https://example.com/alpha",
		"https://example.com/alpine",
		"https://other.example/beta",
		"/some/file.md",
	}
	got, cands := completeOpenInput(Config{}, "/tmp",
		"https://example.com/al", history)
	if got != "https://example.com/alp" || len(cands) != 2 {
		t.Errorf("URL complete = %q %v, want common prefix + 2", got, cands)
	}
	got, cands = completeOpenInput(Config{}, "/tmp",
		"https://other", history)
	if got != "https://other.example/beta" || cands != nil {
		t.Errorf("URL complete unique = %q %v", got, cands)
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

	// Shell default is memory: same, without the explicit key.
	shell := &commonModel{cfg: Config{StateFile: memState, ShellMode: true}}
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

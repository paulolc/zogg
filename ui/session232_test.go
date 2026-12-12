package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.3.2: the listing is populated on a document
// start (empty-listing bug), and ephemeral session history
// (design B21, session_persistence).

func TestSessionPersistenceResolution(t *testing.T) {
	cases := []struct {
		value string
		shell bool
		want  string
	}{
		{"", false, "disk"},
		{"", true, "memory"},    // shell default flips
		{"disk", false, "disk"}, //
		{"disk", true, "disk"},  // explicit disk overrides shell
		{"memory", false, "memory"},
		{"memory", true, "memory"},
		{"bogus", false, "disk"},  // invalid: mode default
		{"bogus", true, "memory"}, //
		{" Memory ", false, "memory"},
	}
	for _, c := range cases {
		cfg := Config{SessionPersistence: c.value, ShellMode: c.shell}
		if got := cfg.sessionPersistence(); got != c.want {
			t.Errorf("sessionPersistence(%q, shell=%v) = %q, want %q", c.value, c.shell, got, c.want)
		}
	}
}

func TestMemoryPersistenceDoesNotResume(t *testing.T) {
	f := makeAnchorCorpus(t)
	stateFile := writeSessionFile(t, []sessionStop{
		{Path: f.start, Note: "start.md"},
		{Path: f.target, Note: "target.md", Sel: -1},
	}, 1)

	base := Config{
		GlamourEnabled: true, GlamourStyle: "dark", Resume: true, StateFile: stateFile,
	}

	// Explicit memory outside shell mode: no resume.
	cfg := base
	cfg.SessionPersistence = "memory"
	if md := newModel(cfg, "").(model); md.state != stateShowStash {
		t.Errorf("memory start state = %v, want the file browser (no resume)", md.state)
	}

	// Shell mode, unset: memory by default, no resume even
	// though a state file is present.
	cfg = base
	cfg.ShellMode = true
	cfg.ShellRoot = f.dir
	if md := newModel(cfg, "").(model); md.state != stateShowStash {
		t.Errorf("shell default start state = %v, want the file browser (no resume)", md.state)
	}

	// Shell mode, explicit disk: resume as before.
	cfg.SessionPersistence = "disk"
	md := newModel(cfg, "").(model)
	if md.state != stateShowDocument || md.pager.currentDocument.localPath != f.target {
		t.Errorf("shell disk start = state %v doc %q, want resumed target.md", md.state, md.pager.currentDocument.localPath)
	}

	// Invalid value outside shell mode: disk, resume.
	cfg = base
	cfg.SessionPersistence = "bogus"
	if md := newModel(cfg, "").(model); md.state != stateShowDocument {
		t.Errorf("invalid-value start state = %v, want resumed document", md.state)
	}
}

func TestMemoryPersistenceWritesNoStateFile(t *testing.T) {
	f := makeAnchorCorpus(t)
	stateFile := filepath.Join(t.TempDir(), "zogg-state.json")

	m := sessionPager(t, f.dir, f.start, "start.md", stateFile, 80, 24)
	// The initial render already persisted once (disk default);
	// remove it so only the memory save below could recreate it.
	if err := os.Remove(stateFile); err != nil {
		t.Fatal(err)
	}
	m.common.cfg.SessionPersistence = "memory"
	m.hist = []histEntry{{path: f.start, note: "start.md", sel: -1}}
	m.histIdx = 0
	m.saveSession()
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Errorf("memory saveSession wrote %q (stat err = %v), want no state file", stateFile, err)
	}

	// Disk still writes.
	m.common.cfg.SessionPersistence = "disk"
	m.saveSession()
	if _, err := os.Stat(stateFile); err != nil {
		t.Errorf("disk saveSession did not write %q: %v", stateFile, err)
	}
}

// A document start (file argument) must still populate the
// listing, rooted at the file's directory, so Esc back does
// not land on an empty stash.
func TestListingPopulatedOnDocumentStart(t *testing.T) {
	dir := t.TempDir()
	start := filepath.Join(dir, "start.md")
	other := filepath.Join(dir, "other.md")
	for _, p := range []string{start, other} {
		if err := os.WriteFile(p, []byte("# Title\n\nText.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80,
		MaxIndent: 50, Path: start,
	}
	md := newModel(cfg, "").(model)
	if md.state != stateShowDocument {
		t.Fatalf("file start state = %v, want the document view", md.state)
	}
	tm, _ := md.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	md = tm.(model)

	// Execute Init's commands concurrently (spinner ticks and
	// renders may lag) and feed messages back until the file
	// search reports finished.
	msgs := make(chan tea.Msg, 64)
	var exec func(cmd tea.Cmd)
	exec = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			switch msg := cmd().(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					exec(c)
				}
			case nil:
			default:
				msgs <- msg
			}
		}()
	}
	exec(md.Init())

	deadline := time.After(10 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if init, ok := msg.(initLocalFileSearchMsg); ok {
				if resolved, err := filepath.EvalSymlinks(dir); err == nil && init.cwd != resolved && init.cwd != dir {
					t.Errorf("listing root = %q, want the file's directory %q", init.cwd, dir)
				}
			}
			tm, cmd := md.Update(msg)
			md = tm.(model)
			exec(cmd)
			if _, ok := msg.(localFileSearchFinished); ok {
				if len(md.stash.markdowns) != 2 {
					t.Fatalf("listing holds %d files, want 2 (start.md, other.md)", len(md.stash.markdowns))
				}
				return
			}
		case <-deadline:
			t.Fatalf("file search never finished; listing holds %d files", len(md.stash.markdowns))
		}
	}
}

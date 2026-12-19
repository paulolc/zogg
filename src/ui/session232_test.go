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
		anon  bool
		want  string
	}{
		{"", false, false, "disk"},
		{"", true, true, "memory"}, // anonymous shell flips
		{"", true, false, "disk"},  // personalized shell persists (v2.13.2)
		{"disk", false, false, "disk"},
		{"disk", true, true, "disk"}, // explicit disk overrides
		{"memory", false, false, "memory"},
		{"memory", true, false, "memory"},
		{"bogus", false, false, "disk"},
		{"bogus", true, true, "memory"},
		{"bogus", true, false, "disk"},
		{" Memory ", false, false, "memory"},
	}
	for _, c := range cases {
		cfg := Config{SessionPersistence: c.value, ShellMode: c.shell,
			ShellAnonymous: c.anon}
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
	if md := newModel(cfg, "").(model); md.state != stateShowDocument ||
		md.pager.navTab != navTabExplore || md.pager.currentDocument.localPath != "" {
		t.Errorf("memory start = state %v tab %v doc %q, want EXPLORE over empty body (no resume)",
			md.state, md.pager.navTab, md.pager.currentDocument.localPath)
	}

	// Anonymous shell, unset: memory by default, no resume
	// even though a state file is present.
	cfg = base
	cfg.ShellMode = true
	cfg.ShellAnonymous = true
	cfg.ShellRoot = f.dir
	if md := newModel(cfg, "").(model); md.state != stateShowDocument ||
		md.pager.navTab != navTabExplore || md.pager.currentDocument.localPath != "" {
		t.Errorf("shell default start = state %v tab %v doc %q, want EXPLORE over empty body (no resume)",
			md.state, md.pager.navTab, md.pager.currentDocument.localPath)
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
// v2.12.1: no file-listing search runs at startup; the
// old listing is disabled and EXPLORE loads its own roots.
func TestNoListingSearchOnDocumentStart(t *testing.T) {
	dir := t.TempDir()
	start := filepath.Join(dir, "start.md")
	for _, name := range []string{"start.md", "other.md"} {
		if err := os.WriteFile(filepath.Join(dir, name),
			[]byte("# T\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 80,
		MaxIndent: 50, Path: start,
	}
	md := newModel(cfg, "").(model)
	tm, _ := md.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	md = tm.(model)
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
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if _, ok := msg.(initLocalFileSearchMsg); ok {
				t.Fatal("Init started the disabled file-listing search")
			}
			tm, cmd := md.Update(msg)
			md = tm.(model)
			exec(cmd)
			if md.pager.renderedPath == start {
				if len(md.stash.markdowns) != 0 {
					t.Fatalf("listing holds %d files, want 0 (disabled)",
						len(md.stash.markdowns))
				}
				return
			}
		case <-deadline:
			t.Fatal("document never rendered")
		}
	}
}

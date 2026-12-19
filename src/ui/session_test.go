package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Tests for design B11: session persistence and resume.

func sessionPager(t *testing.T, dir, path, note, stateFile string, w, h int) pagerModel {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
			ImplicitLinks:   true,
			Resume:          true,
			StateFile:       stateFile,
		},
		styles: newStyles(true),
		width:  w,
		height: h,
		cwd:    dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: path, Note: note, Body: string(data)}
	m.setSize(w, h)
	b, err := glamourRender(m, string(data))
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
	return m
}

func TestSessionRoundTrip(t *testing.T) {
	f := makeAnchorCorpus(t)
	stateFile := filepath.Join(t.TempDir(), "zogg-state.json")

	m := sessionPager(t, f.dir, f.start, "start.md", stateFile, 80, 24)
	m = followDest(t, m, "target.md#middle")
	midLine := m.anchors["middle"]

	sess := loadSession(stateFile)
	if sess == nil {
		t.Fatal("no session was saved")
	}
	if len(sess.Stops) != 2 || sess.Index != 1 {
		t.Fatalf("saved session = %d stops, index %d; want 2 stops, index 1", len(sess.Stops), sess.Index)
	}
	if !sess.Stops[1].Anchor || sess.Stops[1].Yoff != midLine {
		t.Errorf("saved current stop = anchor %v yoff %d, want anchor at %d",
			sess.Stops[1].Anchor, sess.Stops[1].Yoff, midLine)
	}

	// Resume: a fresh pager adopting the session lands on the
	// target document at the anchor, with the stack intact and the
	// anchor-arrival selection applied.
	m2 := sessionPagerNoRender(t, f.dir, f.target, "target.md", stateFile)
	m2.pendingSession = sess
	renderInto(t, &m2, f.target)
	if len(m2.hist) != 2 || m2.histIdx != 1 {
		t.Fatalf("resumed history = idx %d len %d, want 1/2", m2.histIdx, len(m2.hist))
	}
	if m2.viewport.YOffset() != midLine {
		t.Errorf("resumed YOffset = %d, want %d", m2.viewport.YOffset(), midLine)
	}
	if m2.selIdx < 0 || m2.links[m2.selIdx].dest != "start.md" {
		t.Errorf("resumed selection should be the Back link (anchor arrival); selIdx = %d", m2.selIdx)
	}

	// And Esc walks the restored stack back to the start document.
	cmd, ok := m2.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("back over the resumed stack should load the start file")
	}
	m2 = driveFollow(t, m2, cmd)
	if filepath.Base(m2.currentDocument.localPath) != "start.md" {
		t.Errorf("after back, doc = %q, want start.md", m2.currentDocument.localPath)
	}
}

func sessionPagerNoRender(t *testing.T, dir, path, note, stateFile string) pagerModel {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
			ImplicitLinks:   true,
			Resume:          true,
			StateFile:       stateFile,
		},
		styles: newStyles(true),
		width:  80,
		height: 24,
		cwd:    dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: path, Note: note, Body: string(data)}
	m.setSize(80, 24)
	return m
}

func renderInto(t *testing.T, m *pagerModel, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := glamourRender(*m, string(data))
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{content: b.content, links: b.links, anchors: b.anchors, width: m.viewport.Width()})
}

func writeSessionFile(t *testing.T, stops []sessionStop, index int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "state.json")
	data, err := json.Marshal(sessionState{Version: sessionVersion, Stops: stops, Index: index})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadSessionFiltersMissingFiles(t *testing.T) {
	f := makeAnchorCorpus(t)
	bogus := filepath.Join(f.dir, "gone.md")

	p := writeSessionFile(t, []sessionStop{
		{Path: f.start, Note: "start.md"},
		{Path: bogus, Note: "gone.md"},
		{Path: f.target, Note: "target.md"},
	}, 2)
	s := loadSession(p)
	if s == nil || len(s.Stops) != 2 {
		t.Fatalf("filtered session = %v, want 2 stops", s)
	}
	if s.Index != 1 || s.Stops[1].Path != f.target {
		t.Errorf("index = %d (%q), want 1 (target.md)", s.Index, s.Stops[s.Index].Path)
	}

	// Index on the vanished stop: fall back to the nearest
	// surviving stop at or before it.
	p = writeSessionFile(t, []sessionStop{
		{Path: f.start, Note: "start.md"},
		{Path: bogus, Note: "gone.md"},
		{Path: f.target, Note: "target.md"},
	}, 1)
	s = loadSession(p)
	if s == nil || s.Index != 0 || s.Stops[0].Path != f.start {
		t.Errorf("index-on-vanished = %v, want index 0 at start.md", s)
	}

	// Nothing usable left: no session.
	p = writeSessionFile(t, []sessionStop{{Path: bogus, Note: "gone.md"}}, 0)
	if s := loadSession(p); s != nil {
		t.Errorf("all-vanished session = %v, want nil", s)
	}
	if s := loadSession(filepath.Join(t.TempDir(), "absent.json")); s != nil {
		t.Errorf("missing state file = %v, want nil", s)
	}
}

func TestNewModelResumeStart(t *testing.T) {
	f := makeAnchorCorpus(t)
	stateFile := writeSessionFile(t, []sessionStop{
		{Path: f.start, Note: "start.md"},
		{Path: f.target, Note: "target.md", Yoff: 12, Sel: -1, Anchor: true},
	}, 1)

	cfg := Config{
		GlamourEnabled: true, GlamourStyle: "dark", Resume: true, StateFile: stateFile,
	}
	tm := newModel(cfg, "")
	md, ok := tm.(model)
	if !ok {
		t.Fatalf("newModel returned %T, want the ui model", tm)
	}
	if md.state != stateShowDocument {
		t.Fatalf("resume start state = %v, want the document view", md.state)
	}
	if md.pager.currentDocument.localPath != f.target {
		t.Errorf("resumed document = %q, want target.md", md.pager.currentDocument.localPath)
	}
	if md.pager.pendingSession == nil {
		t.Error("the pager does not hold the session to adopt")
	}

	// The switch off: EXPLORE over an empty body (v2.12.1).
	cfg.Resume = false
	tm = newModel(cfg, "")
	md, _ = tm.(model)
	if md.state != stateShowDocument || md.pager.navTab != navTabExplore ||
		md.pager.currentDocument.localPath != "" {
		t.Errorf("resume-off start = state %v tab %v doc %q, want EXPLORE/empty",
			md.state, md.pager.navTab, md.pager.currentDocument.localPath)
	}
}

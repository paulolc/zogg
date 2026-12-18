package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for design B6: anchor jumps as first-class history stops,
// the configurable history cap, and Esc as history Previous.

// anchorFixture writes a start document linking into the middle of
// a target document, whose middle section links back and to its own
// top by filename.
type anchorFixture struct {
	dir    string
	start  string
	target string
}

func makeAnchorCorpus(t *testing.T) anchorFixture {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(dir, rel)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var tb strings.Builder
	tb.WriteString("# Target Top\n\n")
	for i := 0; i < 20; i++ {
		tb.WriteString("Filler before the middle section.\n\n")
	}
	tb.WriteString("## Middle\n\n")
	tb.WriteString("Middle text. [Back](start.md) and [Top](target.md#target-top).\n\n")
	for i := 0; i < 10; i++ {
		tb.WriteString("Filler after the middle section.\n\n")
	}
	target := write("target.md", tb.String())

	var sb strings.Builder
	sb.WriteString("# Start\n\n")
	sb.WriteString("Go to [the middle](target.md#middle).\n\n")
	for i := 0; i < 10; i++ {
		sb.WriteString("Start filler.\n\n")
	}
	start := write("start.md", sb.String())
	return anchorFixture{dir: dir, start: start, target: target}
}

func renderPagerFor(t *testing.T, dir, path, note string, w, h int) pagerModel {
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

// driveFollow runs a follow/history command chain (open + render)
// to completion.
func driveFollow(t *testing.T, m pagerModel, cmd tea.Cmd) pagerModel {
	t.Helper()
	msg := runCmd(t, cmd)
	openMsg, ok := msg.(openDocMsg)
	if !ok {
		t.Fatalf("command produced %T, want openDocMsg", msg)
	}
	var cmd2 tea.Cmd
	m, cmd2 = m.update(openMsg)
	if cmd2 == nil {
		t.Fatal("openDocMsg should trigger a render")
	}
	m, _ = m.update(runCmd(t, cmd2))
	return m
}

func followDest(t *testing.T, m pagerModel, dest string) pagerModel {
	t.Helper()
	for i, l := range m.links {
		if l.dest == dest {
			m.selIdx = i
			cmd, ok := m.followSelected()
			if !ok {
				t.Fatalf("follow %q not consumed", dest)
			}
			if cmd == nil {
				// An in-document anchor jump happens synchronously.
				return m
			}
			return driveFollow(t, m, cmd)
		}
	}
	t.Fatalf("link %q not found in %v", dest, m.links)
	return m
}

func TestCrossFileAnchorIsItsOwnStop(t *testing.T) {
	f := makeAnchorCorpus(t)
	m := renderPagerFor(t, f.dir, f.start, "start.md", 80, 24)

	m = followDest(t, m, "target.md#middle")
	if filepath.Base(m.currentDocument.localPath) != "target.md" {
		t.Fatalf("current doc = %q", m.currentDocument.localPath)
	}
	midLine := m.anchors["middle"]
	if m.viewport.YOffset() != midLine {
		t.Fatalf("YOffset = %d, want anchor line %d", m.viewport.YOffset(), midLine)
	}
	if len(m.hist) != 2 || m.histIdx != 1 {
		t.Fatalf("history = idx %d len %d, want 1/2", m.histIdx, len(m.hist))
	}
	e := m.hist[1]
	if !e.anchor {
		t.Error("the cross-file anchor stop is not marked as an anchor stop")
	}
	if e.yoff != midLine {
		t.Errorf("anchor stop yoff = %d, want %d (not the 0 of a plain file stop)", e.yoff, midLine)
	}

	// Back, then forward: arrival at the anchor stop selects the
	// first link at/after the destination heading.
	cmd, ok := m.historyMove(-1)
	if !ok || cmd == nil {
		t.Fatal("back should load the start file")
	}
	m = driveFollow(t, m, cmd)
	cmd, ok = m.historyMove(1)
	if !ok || cmd == nil {
		t.Fatal("forward should reload the target file")
	}
	m = driveFollow(t, m, cmd)
	if m.viewport.YOffset() != midLine {
		t.Fatalf("after forward, YOffset = %d, want %d", m.viewport.YOffset(), midLine)
	}
	if m.selIdx < 0 || m.links[m.selIdx].dest != "start.md" {
		sel := -1
		if m.selIdx >= 0 {
			sel = m.selIdx
		}
		t.Fatalf("arrival at the anchor stop should select the Back link; selIdx = %d", sel)
	}
}

func TestSameFileAnchorByFilenamePushesStop(t *testing.T) {
	f := makeAnchorCorpus(t)
	m := renderPagerFor(t, f.dir, f.start, "start.md", 80, 24)
	m = followDest(t, m, "target.md#middle")
	before := len(m.hist)

	// Follow target.md#target-top from inside target.md: a fresh
	// anchor stop, not a silent scroll.
	m = followDest(t, m, "target.md#target-top")
	if len(m.hist) != before+1 {
		t.Fatalf("same-file anchor follow should push a stop (%d -> %d)", before, len(m.hist))
	}
	e := m.hist[m.histIdx]
	if !e.anchor || e.yoff != m.anchors["target-top"] {
		t.Errorf("new stop = anchor %v yoff %d, want anchor at %d", e.anchor, e.yoff, m.anchors["target-top"])
	}

	// Following it again, already sitting on it: no new stop.
	m = followDest(t, m, "target.md#target-top")
	if len(m.hist) != before+1 {
		t.Fatalf("no-op anchor follow pushed a stop (%d -> %d)", before+1, len(m.hist))
	}
}

func TestAnchorJumpNoOpCreatesNoStop(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	m = followDest(t, m, "#books-of-the-bible")
	before := len(m.hist)
	m = followDest(t, m, "#books-of-the-bible")
	if len(m.hist) != before {
		t.Fatalf("re-following the anchor already at the top pushed a stop (%d -> %d)", before, len(m.hist))
	}
}

func TestHistoryCapIsConfigurable(t *testing.T) {
	f := makeAnchorCorpus(t)
	m := renderPagerFor(t, f.dir, f.start, "start.md", 80, 24)
	m.common.cfg.HistorySize = 3

	m = followDest(t, m, "target.md#middle") // 2 stops
	m = followDest(t, m, "start.md")         // 3 stops
	m = followDest(t, m, "target.md#middle") // would be 4: oldest dropped
	if len(m.hist) != 3 {
		t.Fatalf("history len = %d, want the configured cap 3", len(m.hist))
	}
	if m.histIdx != 2 {
		t.Fatalf("histIdx = %d, want 2 (the current stop survives trimming)", m.histIdx)
	}
	if filepath.Base(m.hist[2].path) != "target.md" || !m.hist[2].anchor {
		t.Errorf("current stop = %v, want the target.md anchor stop", m.hist[2])
	}
}

func TestBackKeyAndEscExit(t *testing.T) {
	f := makeCorpus(t)
	m := renderPager(t, f, 80, 24)
	m = followDest(t, m, "other.md")
	if filepath.Base(m.currentDocument.localPath) != "other.md" {
		t.Fatalf("current doc = %q", m.currentDocument.localPath)
	}

	var cmd tea.Cmd
	m, cmd = m.update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	if cmd == nil {
		t.Fatal("b in the second document should go back")
	}
	m = driveFollow(t, m, cmd)
	if filepath.Base(m.currentDocument.localPath) != "bible-books.md" {
		t.Fatalf("after b, doc = %q, want bible-books.md", m.currentDocument.localPath)
	}
	// f goes forward again.
	m, cmd = m.update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	m = driveFollow(t, m, cmd)
	if filepath.Base(m.currentDocument.localPath) != "other.md" {
		t.Fatalf("after f, doc = %q, want other.md", m.currentDocument.localPath)
	}
	// Esc opens the exit dialog (v2.9.8).
	m, cmd = m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("Esc should emit the exit-dialog command")
	}
	if _, isExit := cmd().(exitDialogMsg); !isExit {
		t.Fatalf("expected exitDialogMsg, got %T", cmd())
	}
}

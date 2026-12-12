package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for design B14: mermaid blocks rendered by an external
// mermaid-to-text command, using a stub renderer.

const mermaidDoc = "# Title\n\nBefore.\n\n```mermaid\ngraph TD\n  A --> B\n```\n\n```go\nfmt.Println(\"hi\")\n```\n\nAfter.\n"

// writeStubRenderer creates an executable stub that discards its
// stdin, appends one line to a count file, and prints fixed art —
// or fails, when fail is set.
func writeStubRenderer(t *testing.T, fail bool) (cmd, countFile string) {
	t.Helper()
	dir := t.TempDir()
	countFile = filepath.Join(dir, "count")
	cmd = filepath.Join(dir, "stub-renderer")
	script := "#!/bin/sh\ncat > /dev/null\necho x >> " + countFile + "\n"
	if fail {
		script += "exit 1\n"
	} else {
		script += "printf 'ART-LINE-1\\nART-LINE-2\\n'\n"
	}
	if err := os.WriteFile(cmd, []byte(script), 0o755); err != nil { //nolint:gosec
		t.Fatal(err)
	}
	return cmd, countFile
}

func mermaidPager(renderer, cacheDir string) pagerModel {
	common := &commonModel{
		cfg: Config{
			GlamourEnabled:  true,
			GlamourStyle:    "dark",
			GlamourMaxWidth: 80,
			MaxIndent:       50,
			MermaidRenderer: renderer,
			MermaidCacheDir: cacheDir,
		},
		styles: newStyles(true),
		width:  80,
		height: 24,
	}
	return newPagerModel(common)
}

func stubInvocations(t *testing.T, countFile string) int {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "x\n")
}

func TestMermaidSubstitution(t *testing.T) {
	stub, _ := writeStubRenderer(t, false)
	m := mermaidPager(stub, t.TempDir())
	out, _ := m.substituteMermaidDiagrams(mermaidDoc)
	if !strings.Contains(out, "```\nART-LINE-1\nART-LINE-2\n```") {
		t.Errorf("rendered art not substituted in a plain fence:\n%s", out)
	}
	if strings.Contains(out, "graph TD") {
		t.Errorf("mermaid source survived substitution:\n%s", out)
	}
	if !strings.Contains(out, "```go\nfmt.Println(\"hi\")\n```") {
		t.Errorf("the ordinary code block was disturbed:\n%s", out)
	}
}

func TestMermaidCacheHit(t *testing.T) {
	stub, count := writeStubRenderer(t, false)
	m := mermaidPager(stub, t.TempDir())
	_, _ = m.substituteMermaidDiagrams(mermaidDoc)
	_, _ = m.substituteMermaidDiagrams(mermaidDoc)
	if n := stubInvocations(t, count); n != 1 {
		t.Errorf("renderer invoked %d times for two renders of one diagram, want 1 (cache)", n)
	}
}

func TestMermaidFailureKeepsSource(t *testing.T) {
	stub, _ := writeStubRenderer(t, true)
	m := mermaidPager(stub, t.TempDir())
	if out, _ := m.substituteMermaidDiagrams(mermaidDoc); out != mermaidDoc {
		t.Errorf("failing renderer changed the document:\n%s", out)
	}

	m = mermaidPager(filepath.Join(t.TempDir(), "no-such-binary"), t.TempDir())
	if out, _ := m.substituteMermaidDiagrams(mermaidDoc); out != mermaidDoc {
		t.Errorf("missing renderer changed the document:\n%s", out)
	}
}

func TestMermaidDisabledWithoutRenderer(t *testing.T) {
	m := mermaidPager("", t.TempDir())
	if out, _ := m.substituteMermaidDiagrams(mermaidDoc); out != mermaidDoc {
		t.Errorf("no renderer configured but the document changed:\n%s", out)
	}
}

func TestMermaidRenderedIntoPagerContent(t *testing.T) {
	stub, _ := writeStubRenderer(t, false)
	m := mermaidPager(stub, t.TempDir())
	m.currentDocument = markdown{localPath: "doc.md", Note: "doc.md", Body: mermaidDoc}
	m.setSize(80, 24)
	b, err := glamourRender(m, mermaidDoc)
	if err != nil {
		t.Fatal(err)
	}
	plain := buildPlainMap(b.content).plain
	if !strings.Contains(plain, "ART-LINE-1") {
		t.Errorf("rendered pager content lacks the diagram art:\n%s", plain)
	}
	if strings.Contains(plain, "graph TD") {
		t.Errorf("rendered pager content still shows the mermaid source:\n%s", plain)
	}
}

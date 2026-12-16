package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scanDefs runs the reference-definition scan over src and returns
// the occurrences it binds, in document order.
func scanDefs(t *testing.T, src string, art [][2]int) []srcLink {
	t.Helper()
	a := analyzeSource(src)
	return scanRefDefLinks(a, art)
}

func defSummary(links []srcLink) []string {
	var out []string
	for _, l := range links {
		out = append(out, l.text+"->"+l.dest)
	}
	return out
}

func expectDefs(t *testing.T, src string, art [][2]int, want []string) {
	t.Helper()
	got := defSummary(scanDefs(t, src, art))
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("defs = %v, want %v\nsource:\n%s", got, want, src)
	}
}

func TestRefDefSectionScope(t *testing.T) {
	src := "# One\n\nGenesis appears here.\n\n[Genesis]: books/Genesis.md\n\n" +
		"# Two\n\nGenesis appears here too.\n"
	// The occurrence before the definition binds (the whole
	// section block is the scope); the one in section Two does not.
	expectDefs(t, src, nil, []string{"Genesis->books/Genesis.md"})
}

func TestRefDefSubsectionInScope(t *testing.T) {
	src := "# One\n\n[Genesis]: g.md\n\n## Sub\n\nGenesis here.\n\n" +
		"# Two\n\nGenesis there.\n"
	expectDefs(t, src, nil, []string{"Genesis->g.md"})
}

func TestRefDefPreambleScope(t *testing.T) {
	src := "Genesis in the preamble.\n\n[Genesis]: g.md\n\n# Head\n\nGenesis under a heading.\n"
	expectDefs(t, src, nil, []string{"Genesis->g.md"})
}

func TestRefDefDuplicateFirstWins(t *testing.T) {
	src := "# S\n\nAlpha and Alpha.\n\n[Alpha]: first.md\n[Alpha]: second.md\n"
	expectDefs(t, src, nil, []string{"Alpha->first.md", "Alpha->first.md"})
}

func TestRefDefCodeBlockScope(t *testing.T) {
	src := "# S\n\n```\nGenesis in code\n```\n[Genesis]: code.md\n\nGenesis in prose.\n"
	// Block scope replaces section scope: only the occurrence
	// inside the code block binds.
	expectDefs(t, src, nil, []string{"Genesis->code.md"})
}

func TestRefDefCodeBlockScopeBlankLine(t *testing.T) {
	src := "# S\n\nGenesis before.\n\n```\nGenesis in code\n```\n\n[Genesis]: code.md\n"
	expectDefs(t, src, nil, []string{"Genesis->code.md"})
}

func TestRefDefSectionDefBindsInCodeBlock(t *testing.T) {
	src := "# S\n\n[Genesis]: g.md\n\n```\nGenesis in code\n```\n"
	expectDefs(t, src, nil, []string{"Genesis->g.md"})
}

func TestRefDefMermaidArtExcluded(t *testing.T) {
	// The substituted document: diagram art in a plain fence.
	src := "# S\n\n```\n+---------+\n| Genesis |\n+---------+\n```\n\n" +
		"[Genesis]: g.md\n\nGenesis in prose.\n"
	art := [][2]int{{2, 6}}
	// The definition block after the art is not block-scoped, and
	// no occurrence inside the art binds; the prose one does.
	expectDefs(t, src, art, []string{"Genesis->g.md"})
}

func TestRefDefUnrenderedMermaidNotBlockScoped(t *testing.T) {
	src := "# S\n\n```mermaid\ngraph TD\n  A[Genesis]\n```\n\n" +
		"[Genesis]: g.md\n\nGenesis in prose.\n"
	links := scanDefs(t, src, nil)
	found := false
	for _, l := range links {
		if l.dest == "g.md" {
			found = true
		}
	}
	if !found {
		t.Errorf("prose occurrence not bound; defs after a mermaid block should fall back to section scope, got %v", defSummary(links))
	}
}

func TestRefDefFigureScopeBindsNothingElse(t *testing.T) {
	src := "# S\n\n![Genesis diagram](img.png)\n[Genesis]: g.md\n\nGenesis in prose.\n"
	// The definitions are scoped to the figure: the prose
	// occurrence must not bind.
	expectDefs(t, src, nil, nil)
}

func TestRefDefDestinationForms(t *testing.T) {
	src := "# S\n\nGenesis and Exodus.\n\n" +
		"[Genesis]: <books/Genesis Book.md>\n[Exodus]: ex.md \"The Title\"\n"
	expectDefs(t, src, nil, []string{"Genesis->books/Genesis Book.md", "Exodus->ex.md"})
}

func TestRefDefDestinationOnNextLine(t *testing.T) {
	src := "# S\n\nGenesis.\n\n[Genesis]:\n  books/Genesis.md\n"
	expectDefs(t, src, nil, []string{"Genesis->books/Genesis.md"})
}

func TestRefDefMidParagraphIsNotADefinition(t *testing.T) {
	src := "# S\n\nSome text\n[Genesis]: g.md\n\nGenesis.\n"
	expectDefs(t, src, nil, nil)
}

func TestRefDefWordBoundariesAndLongestMatch(t *testing.T) {
	src := "# S\n\nGenesisX and aGenesis and Genesis, plus Book of Genesis end.\n\n" +
		"[Genesis]: g.md\n[Book of Genesis]: bg.md\n"
	expectDefs(t, src, nil, []string{"Genesis->g.md", "Book of Genesis->bg.md"})
}

func TestRefDefExplicitLinkTextNotMatched(t *testing.T) {
	src := "# S\n\nAn [Genesis](other.md) link and a plain Genesis.\n\n[Genesis]: g.md\n"
	// The explicit link's text is excluded; the plain occurrence binds.
	expectDefs(t, src, nil, []string{"Genesis->g.md"})
}

// --- render level ---

func TestRefDefRenderedLinksAndDroppedDefinitions(t *testing.T) {
	src := "# S\n\nGenesis plain, and [Genesis] bracketed.\n\n[Genesis]: g.md\n"
	b := renderPlain(t, src)
	plain := buildPlainMap(b.content).plain
	if strings.Contains(plain, "[Genesis]:") {
		t.Errorf("definition line rendered:\n%s", plain)
	}
	if strings.Contains(plain, "g.md") {
		t.Errorf("destination visible in rendered output:\n%s", plain)
	}
	n := 0
	for _, l := range b.links {
		if l.dest == "g.md" {
			n++
		}
	}
	if n < 2 {
		t.Errorf("links to g.md = %d, want >= 2 (bare and bracketed): %+v", n, b.links)
	}
}

func TestRefDefRenderedCodeBlockScope(t *testing.T) {
	src := "# S\n\n```\nGenesis in code\n```\n[Genesis]: code.md\n\nGenesis in prose.\n"
	b := renderPlain(t, src)
	n := 0
	for _, l := range b.links {
		if l.dest == "code.md" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("links to code.md = %d, want 1 (code block only): %+v", n, b.links)
	}
}

func TestRefDefWinsOverImplicit(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "test")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Genesis.md"), []byte("# Genesis\n"), 0o644); err != nil {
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
		width:  100,
		height: 40,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md", localPath: filepath.Join(dir, "test.md")}
	m.setSize(100, 40)
	src := "# S\n\nGenesis here.\n\n[Genesis]: refdest.md\n"
	b, err := glamourRender(m, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range b.links {
		if l.text == "Genesis" {
			if l.dest != "refdest.md" {
				t.Errorf("Genesis dest = %q, want refdest.md (definition wins over implicit)", l.dest)
			}
			return
		}
	}
	t.Errorf("no Genesis link in %+v", b.links)
}

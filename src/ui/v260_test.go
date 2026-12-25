package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/paulolc/zogg/src/utils"
)

// v2.6.0: F5/Ctrl+R reload, README default, Open pill box,
// C/Z/E/X fold keys, link underline style, B23 wikilinks.

func TestFoldKeysZXLevelWithinParent(t *testing.T) {
	body := "# One\n\n## A1\n\nA1 body.\n\n### A1 Sub\n\nSub body.\n\n## A2\n\nA2 body.\n\n# Two\n\n## B1\n\nB1 body.\n"
	m := renderTocPager(t, body, 200, 40)
	// Z on A1 collapses A1 and A2 (H2 under One), not B1,
	// and does not change A1 Sub's own state.
	selectFold(t, &m, "A1")
	m, _ = m.update(tea.KeyPressMsg{Code: 'Z', Text: "Z"})
	plain := dispPlain(m)
	if strings.Contains(plain, "A1 body") || strings.Contains(plain, "A2 body") {
		t.Error("Z did not collapse H2 siblings within parent")
	}
	if !strings.Contains(plain, "B1 body") {
		t.Error("Z collapsed H2 under another H1")
	}
	// X on A1 expands the level again; Sub body returns,
	// proving its state was untouched.
	selectFold(t, &m, "A1")
	m, _ = m.update(tea.KeyPressMsg{Code: 'X', Text: "X"})
	plain = dispPlain(m)
	if !strings.Contains(plain, "A1 body") || !strings.Contains(plain, "A2 body") ||
		!strings.Contains(plain, "Sub body") {
		t.Errorf("X did not expand level within parent:\n%s", plain)
	}
}

func TestWikilinksRenderAndResolve(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"target.md":     "# Target\n\n## Deep Heading\n\nDeep.\n",
		"sub/nested.md": "# Nested\n",
		"pic.png":       "x",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := "# Doc\n\nSee [[target]], [[target|the alias]], [[nested]], " +
		"[[target#Deep Heading]], [[#Doc]], [[missing-page]] and `[[target]]` code.\n\n![[pic.png]]\n"
	doc := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	common := &commonModel{
		cfg: Config{GlamourEnabled: true, GlamourStyle: "dark",
			GlamourMaxWidth: 80, MaxIndent: 50},
		styles: newStyles(true), width: 200, height: 40, cwd: dir,
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{localPath: doc, Note: "doc.md", Body: body}
	m.setSize(200, 40)
	b, err := glamourRender(m, body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, details: b.details,
		paragraphs: b.paragraphs, width: m.viewport.Width(),
	})
	plain := dispPlain(m)
	if strings.Contains(plain, "[[target]]") && !strings.Contains(plain, "`[[target]]`") {
		// code span keeps brackets; prose must not
		if strings.Count(plain, "[[") > 1 {
			t.Errorf("wikilink brackets rendered:\n%s", plain)
		}
	}
	dests := map[string]string{}
	for _, l := range m.links {
		if l.kind != kindFold {
			dests[l.text] = l.dest
		}
	}
	want := map[string]string{
		"target":                "target.md",
		"the alias":             "target.md",
		"nested":                "sub/nested.md",
		"target › Deep Heading": "target.md#deep-heading",
		"Doc":                   "#doc",
		"missing-page":          "missing-page.md",
	}
	for text, dest := range want {
		if dests[text] != dest {
			t.Errorf("wikilink %q dest = %q, want %q (all %v)", text, dests[text], dest, dests)
		}
	}
	// Broken target: following reports, no navigation.
	for i, l := range m.links {
		if l.text == "missing-page" {
			m.selIdx = i
		}
	}
	cmd, handled := m.followSelected()
	if !handled || cmd == nil {
		t.Error("broken wikilink follow not handled with a status command")
	}
}

func TestReadmeDefaultIndexPriority(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Path: dir, GlamourStyle: "dark", SessionPersistence: "memory"}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newModel(cfg, "").(model)
	if m.state != stateShowDocument ||
		!strings.HasSuffix(m.pager.currentDocument.localPath, "README.md") {
		t.Fatalf("README not loaded as root: state %v path %q",
			m.state, m.pager.currentDocument.localPath)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = newModel(cfg, "").(model)
	if !strings.HasSuffix(m.pager.currentDocument.localPath, "index.md") {
		t.Errorf("index.md should win over README.md, got %q",
			m.pager.currentDocument.localPath)
	}
}

func TestLinkUnderlineStyleRespected(t *testing.T) {
	dir := t.TempDir()
	style := filepath.Join(dir, "style.json")
	if err := os.WriteFile(style,
		[]byte(`{"link":{"color":"#ffffff","underline":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if utils.LinkUnderline(style) {
		t.Error("underline:false not respected")
	}
	if !utils.LinkUnderline("dark") {
		t.Error("dark style should keep underline")
	}
	links := []docLink{{text: "x", dest: "a.md",
		frags: []spanFrag{{line: 0, cstart: 0, cend: 1, start: 0, end: 1}}}}
	out := applyFragStyles("x", linkFragStyles(links, -1, false))
	if strings.Contains(out, "\x1b[4m") {
		t.Errorf("resting underline painted despite style: %q", out)
	}
	out = applyFragStyles("x", linkFragStyles(links, 0, false))
	if !strings.Contains(out, gramWalkOn) || strings.Contains(out, "\x1b[4m") {
		t.Errorf("selected mark should be bold inverse only: %q", out)
	}
}

func TestOpenDialogPillBoxFixedWidth(t *testing.T) {
	m := model{common: &commonModel{width: 200, height: 50,
		cfg: Config{SessionPersistence: "memory"}}}
	m.openOpenDialog()
	short := m.openDialogModal()
	m.openDlg.input.SetValue(strings.Repeat("verylongpath/", 20) + "file.md")
	m.openDlg.input.CursorEnd()
	long := m.openDialogModal()
	if len(short) != len(long) {
		t.Fatalf("dialog height changed with input: %d vs %d", len(short), len(long))
	}
	plain := buildPlainMap(strings.Join(long, "\n")).plain
	if !strings.Contains(plain, "╭") || !strings.Contains(plain, "╰") {
		t.Errorf("pill box missing:\n%s", plain)
	}
	wShort := len([]rune(buildPlainMap(short[0]).plain))
	wLong := len([]rune(buildPlainMap(long[0]).plain))
	if wShort != wLong {
		t.Errorf("dialog width expanded with string: %d vs %d", wShort, wLong)
	}
	// Long input scrolls: its tail is visible, head is not.
	if !strings.Contains(plain, "file.md") {
		t.Errorf("input tail not visible (no horizontal scroll):\n%s", plain)
	}
}

func TestReloadKeysF5CtrlR(t *testing.T) {
	m := renderTocPager(t, "# T\n\nBody.\n", 200, 40)
	for _, msg := range []tea.KeyPressMsg{
		{Code: tea.KeyF5},
		{Code: 'r', Mod: tea.ModCtrl},
	} {
		_, cmd := m.update(msg)
		if cmd == nil {
			t.Errorf("key %v produced no reload command", msg)
		}
	}
}

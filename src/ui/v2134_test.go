package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// v2.13.4: All Markdown removed, per-document scroll
// memory, Left at the editor's left edge leaves to the
// text, panel title truncation, "..." placeholder,
// table anchors, no empty table header, borderless
// HTML tables by default.

func TestExplorerNoAllMarkdown2134(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a.md", "sub/deep.md"} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte("# X\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := &exploreNode{id: "files:" + dir, provider: "files",
		kind: exploreRoot, label: "Files", path: dir, rootPath: dir,
		expandable: true, expanded: true}
	children, err := listExploreDir(Config{}, root, "name", false, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range children {
		if c.label == "All Markdown" {
			t.Errorf("All Markdown collection still listed: %+v", c)
		}
	}
	// ? recursive filename search remains.
	nodes, err := searchFileNodes(Config{}, dir, "deep", false)
	if err != nil || len(nodes) != 1 || nodes[0].label != "deep.md" {
		t.Errorf("recursive search = %v, %v", nodes, err)
	}
}

func longDocBody2134() string {
	var b strings.Builder
	b.WriteString("# Long\n\n")
	for i := 0; i < 120; i++ {
		b.WriteString("line of text here\n\n")
	}
	b.WriteString("## Target Heading\n\nend\n")
	return b.String()
}

func TestScrollMemory2134(t *testing.T) {
	body := longDocBody2134()
	m, dir := notesPager(t, body, 120, 40)
	doc := m.currentDocument.localPath
	// Scroll, record, persist.
	m.viewport.SetYOffset(30)
	m.recordScroll()
	m.saveSession()
	loaded := loadScrollPositions(m.common.cfg)
	if loaded[scrollKey(doc)] != 30 {
		t.Fatalf("persisted scroll = %v, want %s:30", loaded, scrollKey(doc))
	}
	// Reopen (fresh render, no history restore): the
	// remembered position restores.
	m2, _ := notesPager(t, body, 120, 40)
	m2.currentDocument.localPath = doc
	m2.common.scrollPositions = loaded
	m2.renderedPath = ""
	m2.hist = nil
	m2.histIdx = -1
	b, err := glamourRender(m2, body)
	if err != nil {
		t.Fatal(err)
	}
	m2.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, details: b.details,
		paragraphs: b.paragraphs, notes: b.notes, images: b.images,
		width: m2.bodyAreaWidth(),
	})
	if got := m2.viewport.YOffset(); got != 30 {
		t.Errorf("reopen yoff = %d, want 30", got)
	}
	// An explicit anchor overrides the remembered scroll.
	m3, _ := notesPager(t, body, 120, 40)
	m3.currentDocument.localPath = doc
	m3.common.scrollPositions = loaded
	m3.renderedPath = ""
	m3.hist = nil
	m3.histIdx = -1
	m3.pendingAnchor = "target-heading"
	m3.pendingAnchorPath = doc
	b, err = glamourRender(m3, body)
	if err != nil {
		t.Fatal(err)
	}
	m3.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, details: b.details,
		paragraphs: b.paragraphs, notes: b.notes, images: b.images,
		width: m3.bodyAreaWidth(),
	})
	if got := m3.viewport.YOffset(); got == 30 || got < 100 {
		t.Errorf("anchor yoff = %d, want target heading line (>100)", got)
	}
	// Key normalisation: percent variants and relative
	// paths name one document.
	if scrollKey("https://en.wikipedia.org/wiki/Apology_(Plato)") !=
		scrollKey("https://en.wikipedia.org/wiki/Apology_%28Plato%29") {
		t.Error("URL scroll keys differ for percent variants")
	}
	_ = dir
}

// v2.15.1 reverts the v2.13.4 left-edge exit: editor
// Left is always the previous character; Esc leaves.
func TestLeftNeverLeavesEditor2151(t *testing.T) {
	body := longDocBody2134()
	m, _ := notesPager(t, body, 160, 40)
	m.viewport.SetYOffset(20)
	m.selIdx = -1
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "abc")
	m, _ = m.update(kEnter)
	m = typeNotesKeys(m, "def")
	// Mid-line Left stays in the editor.
	m.notes.cursor = 6 // inside "def"
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if !m.notesFocused() || m.notes.cursor != 5 {
		t.Fatalf("mid-line Left: focused=%v cursor=%d", m.notesFocused(), m.notes.cursor)
	}
	// Left at line start wraps to the previous line's
	// end and stays; the body does not move.
	m.viewport.SetYOffset(0)
	m.notes.cursor = 4 // start of "def"
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if !m.notesFocused() {
		t.Fatal("Left at line start left the editor")
	}
	if m.notes.cursor != 3 {
		t.Errorf("cursor = %d, want 3 (end of previous line)", m.notes.cursor)
	}
	if got := m.viewport.YOffset(); got != 0 {
		t.Errorf("body yoff = %d, want 0 (untouched)", got)
	}
	// Esc leaves.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.notesFocused() || m.navFocus != navFocusBody {
		t.Errorf("Esc: focused=%v navFocus=%v, want body",
			m.notesFocused(), m.navFocus)
	}
}

func TestLeftNeverLeavesEditorVim2151(t *testing.T) {
	body := longDocBody2134()
	m, _ := notesPager(t, body, 160, 40)
	m.common.cfg.NotesEditorKeys = "vim"
	m.viewport.SetYOffset(15)
	m = typeNotesKeys(m, "m") // empty note: insert mode
	m = typeNotesKeys(m, "abc")
	m, _ = m.update(kEnter)
	m = typeNotesKeys(m, "def")
	// Vim-insert Left at line start wraps, stays.
	m.notes.cursor = 4
	m.viewport.SetYOffset(0)
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if !m.notesFocused() || m.notes.cursor != 3 {
		t.Fatalf("vim insert Left: focused=%v cursor=%d, want true/3",
			m.notesFocused(), m.notes.cursor)
	}
	// Esc to normal; h at column 0 stays put, focused.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.notes.vimMode != vimNormal {
		t.Fatalf("vimMode = %v, want normal", m.notes.vimMode)
	}
	m.notes.cursor = 4
	m = typeNotesKeys(m, "h")
	if !m.notesFocused() {
		t.Fatal("vim normal h at column 0 left the editor")
	}
	if m.notes.cursor != 4 {
		t.Errorf("cursor = %d, want 4 (h stays at column 0)", m.notes.cursor)
	}
	// Left arrow in normal mode likewise.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if !m.notesFocused() || m.notes.cursor != 4 {
		t.Errorf("vim normal Left: focused=%v cursor=%d, want true/4",
			m.notesFocused(), m.notes.cursor)
	}
	// Esc in normal mode leaves.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.notesFocused() {
		t.Error("vim normal Esc stayed in editor")
	}
}

func TestPanelTitleTruncation2134(t *testing.T) {
	title := "A Very Long Document Title That Goes On And On — With Ünïcode And More Words Than Fit"
	m, _ := notesPager(t, "# "+title+"\n\nText.\n", 80, 30)
	m = typeNotesKeys(m, "m")
	m.notes.sidebar.manualWidth = true
	m.notes.sidebar.width = 28
	m.setSize(80, 30)
	view := plainOf(m.View())
	for _, ln := range strings.Split(view, "\n") {
		if w := runewidth.StringWidth(ln); w > 80 {
			t.Errorf("view line width %d > 80: %q", w, ln)
		}
	}
	found := false
	for _, ln := range strings.Split(view, "\n") {
		if strings.Contains(ln, "DOCNOTE:") {
			found = true
			if !strings.Contains(ln, "▸ DOCNOTE: A Very") ||
				!strings.Contains(ln, "…") ||
				!strings.HasSuffix(strings.TrimSpace(ln), "╮") {
				t.Errorf("frame title line wrong: %q", ln)
			}
		}
	}
	if !found {
		t.Errorf("no frame title in view:\n%s", view)
	}
	// Direct width contract at several panel widths.
	for _, inner := range []int{10, 18, 26, 40, 80} {
		got := m.docnoteFrameTitle(inner)
		if w := runewidth.StringWidth(got); w > inner {
			t.Errorf("frame title width %d > inner %d: %q", w, inner, got)
		}
		if !strings.Contains(got, "▸") {
			t.Errorf("frame title lost arrow at inner %d: %q", inner, got)
		}
	}
}

func TestEmptyNotePlaceholder2134(t *testing.T) {
	m, _ := notesPager(t, "# Doc\n\nText.\n", 160, 40)
	m = typeNotesKeys(m, "m")
	view := plainOf(m.View())
	if strings.Contains(view, "Notes…") {
		t.Errorf("old placeholder still shown:\n%s", view)
	}
	if !strings.Contains(view, "│ ...") {
		t.Errorf("... placeholder missing:\n%s", view)
	}
	if m.notes.editor.Value() != "" {
		t.Errorf("placeholder stored in buffer: %q", m.notes.editor.Value())
	}
}

const gutenbergShapePage = `<html><head><title>Vishnu Purana</title></head><body>
<p>Om! <a class="footnote-reference" href="#id13" id="id1">[1]</a> Salutation unto Vasudeva, victory unto thee, O origin of the universe, O Hrishikesha, O great Purusha, who is eternal and indecayable, who is Brahma, the Isvara and the Purusha, who causeth the creation, the sustentation and the dissolution of the world consequent on the qualities being agitated, and from whom hath sprung the cosmos with Pradhana, Buddhi, etc.</p>
<table class="docutils footnote frame-void rules-none" id="id13">
<colgroup><col class="label"><col></colgroup>
<tbody style="vertical-align: top;">
<tr><td class="label"><a class="fn-backref" href="#id1">[1]</a></td><td>This mystic monosyllable plays a prominent part in Sanskrit scriptural literature.</td></tr>
</tbody></table>
<table border="1"><tr><th>Name</th></tr><tr><td>Bordered cell</td></tr></table>
<table class="wikitable"><tr><th>Wiki</th></tr><tr><td>Wiki cell</td></tr></table>
<table><tr><td>Plain</td><td>Cells</td></tr><tr><td>alpha</td><td>beta</td></tr></table>
</body></html>`

func TestGutenbergTableAnchors2134(t *testing.T) {
	md, err := convertHTMLNative(
		"https://www.gutenberg.org/cache/epub/66208/pg66208-images.html",
		[]byte(gutenbergShapePage))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "<!--zogg-anchor:id13-->") {
		t.Errorf("table anchor id13 lost in conversion:\n%s", md)
	}
	// Footnote and plain tables borderless; bordered and
	// wikitable keep their frame (no marker before them).
	if n := strings.Count(md, "zogg-borderless-table"); n != 2 {
		t.Errorf("borderless markers = %d, want 2 (footnote+plain):\n%s", n, md)
	}
	// Render the converted body (frontmatter stripped as
	// the pager does).
	body := md
	if strings.HasPrefix(body, "---\n") {
		if i := strings.Index(body[4:], "\n---"); i >= 0 {
			body = body[4+i+4:]
		}
	}
	build := renderPlain(t, body)
	plain := plainOf(build.content)
	lines := strings.Split(plain, "\n")
	// Anchor id13 resolves to the footnote row.
	line, ok := build.anchors["id13"]
	if !ok {
		t.Fatalf("anchor id13 not in anchor table: %v", build.anchors)
	}
	if line < 0 || line >= len(lines) ||
		!strings.Contains(lines[line], "mystic monosyllable") {
		t.Errorf("id13 -> line %d %q, want footnote row", line,
			lines[min(max(line, 0), len(lines)-1)])
	}
	// Footnote row: no box borders, no empty header row
	// or separator above it.
	for i, ln := range lines {
		if strings.Contains(ln, "mystic monosyllable") {
			if strings.ContainsAny(ln, "│┃") {
				t.Errorf("footnote row bordered: %q", ln)
			}
			for j := i - 1; j >= 0 && j >= i-3; j-- {
				if strings.ContainsAny(lines[j], "─━│┃") &&
					strings.Trim(lines[j], " ─━│┃┏┓┗┛┣┫┳┻╋") == "" {
					t.Errorf("empty header/border line above footnote: %q", lines[j])
				}
			}
		}
		if strings.Contains(ln, "Bordered cell") &&
			!strings.ContainsAny(ln, "│┃") {
			t.Errorf("bordered table lost its frame: %q", ln)
		}
		if strings.Contains(ln, "Wiki cell") &&
			!strings.ContainsAny(ln, "│┃") {
			t.Errorf("wikitable lost its frame: %q", ln)
		}
		if strings.Contains(ln, "Plain") &&
			strings.ContainsAny(ln, "│┃") {
			t.Errorf("plain borderless table framed: %q", ln)
		}
	}
}

func TestEmptyHeaderNativeTable2134(t *testing.T) {
	src := "# T\n\n|  |  |\n|---|---|\n| alpha | beta |\n| gamma | delta |\n"
	plain := plainOf(renderPlain(t, src).content)
	rules := 0
	for _, ln := range strings.Split(plain, "\n") {
		if strings.ContainsAny(ln, "─━") {
			rules++
		}
		if strings.Contains(ln, "alpha") && !strings.ContainsAny(ln, "│┃") {
			t.Errorf("native table lost frame: %q", ln)
		}
	}
	// Top border, the ordinary row separator between the
	// two data rows, bottom border — no header row and
	// no header separator.
	if rules != 3 {
		t.Errorf("rule lines = %d, want 3 (top+row-sep+bottom):\n%s",
			rules, plain)
	}
	// Control: a real header keeps its separator.
	src = "# T\n\n| Name | Value |\n|---|---|\n| alpha | beta |\n| gamma | delta |\n"
	plain = plainOf(renderPlain(t, src).content)
	rules = 0
	for _, ln := range strings.Split(plain, "\n") {
		if strings.ContainsAny(ln, "─━") {
			rules++
		}
	}
	if rules != 4 {
		t.Errorf("headed table rule lines = %d, want 4 (top+header-sep+row-sep+bottom):\n%s", rules, plain)
	}
}

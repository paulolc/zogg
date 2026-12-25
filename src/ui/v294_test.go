package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.9.4 queue: source view always Markdown, site-search
// pill input with reverse-video area in both dialogs, and
// navbar entry landing on the cursor's section.

func TestSourceViewAlwaysMarkdown(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page, []byte(localHTMLPage), 0o644); err != nil {
		t.Fatal(err)
	}
	m := renderCrumbPager(t, "# Doc\n\nText.\n", 120, 30)
	m.common.cfg.HTMLConverter = "native"
	body, err := loadLocalDocumentBody(m.common.cfg, page)
	if err != nil {
		t.Fatal(err)
	}
	m.currentDocument = markdown{
		localPath: page, Note: "page.html", Body: body}
	src := m.documentSource()
	if !strings.Contains(src, "# Local Heading") ||
		strings.Contains(src, "<h1>") {
		t.Errorf("source view = %q, want converted Markdown", src)
	}
	m.enterSourceView()
	joined := strings.Join(m.sourceViewLines, "\n")
	if strings.Contains(joined, "<html>") ||
		!strings.Contains(joined, "# Local Heading") {
		t.Errorf("source lines show document source:\n%s", joined)
	}
}

func TestDialogPillReverseInput(t *testing.T) {
	// Site search: pill frame around a reverse-video area.
	m := renderTocPager(t, "# Title\n\nText.\n", 160, 40)
	m.siteSearch = &siteSearchForm{
		Action: "https://example.com/search", Param: "q",
		Host: "example.com"}
	m, _ = m.update(tea.KeyPressMsg{Code: 'S', Text: "S"})
	if m.siteSearchDlg == nil {
		t.Fatal("S did not open site search dialog")
	}
	m.siteSearchDlg.input.SetValue(strings.Repeat("longquery ", 12))
	m.siteSearchDlg.input.CursorEnd()
	box := strings.Join(m.siteSearchModal(), "\n")
	if !strings.Contains(box, "╭") || !strings.Contains(box, "╰") {
		t.Errorf("site search dialog has no pill frame:\n%s", box)
	}
	if !strings.Contains(box, m.inputBgOn()) ||
		!strings.Contains(box, revVideoOn) {
		t.Errorf("site search input not input-bg with cursor:\n%q", box)
	}
	for _, line := range m.siteSearchModal() {
		if w := len([]rune(plainOf(line))); w > 60 {
			t.Errorf("dialog row widened by long input: %d cells", w)
		}
	}
	// Open dialog: same pill, reverse-video area.
	rows := inputPillRows(&m.siteSearchDlg.input, 52)
	if len(rows) != 3 || !strings.Contains(string(rows[1]), "48;2;") {
		t.Errorf("pill rows = %q, want input-bg middle row", rows)
	}
	if plain := plainOf(string(rows[1])); len([]rune(plain)) != 52 ||
		!strings.Contains(plain, "longquery") ||
		strings.Contains(plain, "…") {
		t.Errorf("pill middle row plain = %q (%d cells), "+
			"want 52 cells of scrolled input", plain,
			len([]rune(plain)))
	}
}

func TestNavbarEntryCursorSection(t *testing.T) {
	body := "# Alpha\n\nFirst.\n\n# Beta\n\nSecond with " +
		"[a link](other.md) here.\n\n# Gamma\n\nThird.\n"
	m := renderTocPager(t, body, 200, 40)
	// Cursor on Beta's fold icon / link, viewport top at
	// Alpha: entering the navbar lands on Beta, not Alpha.
	m.viewport.SetYOffset(0)
	m.selIdx = -1
	for i, l := range m.links {
		if l.dest == "other.md" {
			m.selIdx = i
		}
	}
	if m.selIdx < 0 {
		t.Fatal("fixture: link not walkable")
	}
	m.enterTocPanel()
	if m.tocSel < 0 || m.tocSel >= len(m.toc) ||
		!strings.Contains(m.toc[m.tocSel].text, "Beta") {
		t.Errorf("navbar entry tocSel=%d toc=%+v, want Beta",
			m.tocSel, m.toc)
	}
}

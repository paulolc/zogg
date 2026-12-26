package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v2.7.4 queue item: native conversion opens with the page
// H1 as a # heading, reinserted when readability drops it,
// never duplicated when extraction kept it.
func TestNativeConversionH1(t *testing.T) {
	para := strings.Repeat("The causewayed enclosure is a Neolithic site in Suffolk. ", 12)
	page := "<html><head><title>Freston causewayed enclosure - Wikipedia</title></head><body>" +
		"<h1 class=\"firstHeading\">Freston causewayed enclosure</h1>" +
		"<article><p>" + para + "</p><p>" + para + "</p></article></body></html>"
	md, err := convertHTMLNative(
		"https://en.wikipedia.org/wiki/Freston_causewayed_enclosure",
		[]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(md, "# Freston causewayed enclosure") != 1 {
		t.Errorf("H1 heading count != 1:\n%s", md)
	}
	// The heading comes before the article body.
	if strings.Index(md, "# Freston") > strings.Index(md, "Neolithic site") {
		t.Errorf("H1 not at document head:\n%s", md)
	}
}

// v2.7.4 B27: i opens PAGE INFO over the pager with the
// fields; a file path shows in full (Consistency I,
// ~ for home; root-relative only in shell mode); Enter
// copies with confirmation; Esc and i close.
func TestPageInfoDialogPager(t *testing.T) {
	m := exitFixture(t, false)
	root := m.common.cfg.Path
	sub := filepath.Join(root, "wiki")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sub, "note.md")
	body := "# Note Title\n\nSome words here. [ext](https://example.com/) [in](#note-title)\n\n## Section\n\nMore text.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	m.common.cwd = root
	m.state = stateShowDocument
	m.pager.currentDocument = markdown{
		localPath: path, Note: "wiki/note.md", Body: body,
		Modtime: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
	}
	m.pager.canonLinks = []docLink{
		{dest: "https://example.com/", kind: kindFile},
		{dest: "#note-title", kind: kindAnchor},
	}
	m2, _ := m.Update(key('i'))
	m = m2.(model)
	if m.infoDlg == nil {
		t.Fatal("i did not open page info")
	}
	view := plainOf(m.View().Content)
	for _, want := range []string{"PAGE INFO", "Note Title",
		"wiki/note.md", "Lines", "Chars", "Words",
		"Reading time", "Headings", "1 internal, 1 external",
		"Modified", "2026-12-16 10:00", "CLOSE"} {
		if !strings.Contains(view, want) {
			t.Errorf("dialog missing %q:\n%s", want, view)
		}
	}
	if m.infoDlg.copyValue != displayPath(path) {
		t.Errorf("copyValue = %q, want full path %q",
			m.infoDlg.copyValue, displayPath(path))
	}
	// Enter copies the source row, confirmation shows.
	m2, _ = m.Update(kEnter)
	m = m2.(model)
	if m.infoDlg == nil || !m.infoDlg.copied {
		t.Fatal("Enter did not copy")
	}
	if !strings.Contains(plainOf(m.View().Content), "Copied.") {
		t.Error("no copied confirmation")
	}
	// i closes.
	m2, _ = m.Update(key('i'))
	m = m2.(model)
	if m.infoDlg != nil {
		t.Fatal("i did not close page info")
	}
	// Reopen, Esc closes.
	m2, _ = m.Update(key('i'))
	m = m2.(model)
	m2, _ = m.Update(kEsc)
	m = m2.(model)
	if m.infoDlg != nil {
		t.Fatal("Esc did not close page info")
	}
}

// v2.7.4 B27: web page info shows the clickable URL,
// fetched time and conversion route; clicking the source
// row copies, clicking CLOSE closes.
func TestPageInfoDialogWeb(t *testing.T) {
	m := exitFixture(t, false)
	m.common.cfg.HTMLConverter = "native"
	m.state = stateShowDocument
	url := "https://en.wikipedia.org/wiki/Freston_causewayed_enclosure"
	m.pager.remoteBase = url
	m.pager.currentDocument = markdown{
		localPath: url, Note: url,
		Body:    "---\ntitle: \"Freston causewayed enclosure\"\nsource: \"" + url + "\"\n---\n\n# Freston causewayed enclosure\n\nText.\n",
		Modtime: time.Date(2026, 12, 16, 22, 0, 0, 0, time.UTC),
	}
	m2, _ := m.Update(key('i'))
	m = m2.(model)
	view := plainOf(m.View().Content)
	for _, want := range []string{"Freston causewayed enclosure",
		"Fetched", "Conversion", "native (readability)"} {
		if !strings.Contains(view, want) {
			t.Errorf("dialog missing %q:\n%s", want, view)
		}
	}
	if m.infoDlg.copyValue != url {
		t.Errorf("copyValue = %q, want URL", m.infoDlg.copyValue)
	}
	// Click the source row.
	box := m.pageInfoModal()
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	m.pageInfoClick(boxX+4, boxY+2+m.infoDlg.copyRow)
	if !m.infoDlg.copied {
		t.Error("source row click did not copy")
	}
	// Click CLOSE.
	m.pageInfoClick(boxX+4, boxY+len(box)-2)
	if m.infoDlg != nil {
		t.Error("CLOSE click did not close")
	}
}

// v2.7.4 B27: i with no document loaded shows root info.
func TestPageInfoDialogListing(t *testing.T) {
	m := exitFixture(t, false)
	root := m.common.cfg.Path
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name),
			[]byte("# T\n\nhello world\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m2, _ := m.Update(key('i'))
	m = m2.(model)
	if m.infoDlg == nil {
		t.Fatal("i did not open root info")
	}
	view := plainOf(m.View().Content)
	for _, want := range []string{"PAGE INFO", "Directory", "Files", "2", "Total size"} {
		if !strings.Contains(view, want) {
			t.Errorf("root info missing %q:\n%s", want, view)
		}
	}
	// The dialog itself shows no path (the FILES root
	// line behind it legitimately does, Consistency I).
	for _, r := range m.infoDlg.rows {
		if strings.Contains(r.value, root) {
			t.Errorf("root info row leaks full path: %+v", r)
		}
	}
}

package ui

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.16.3: dialog contents cached on cancel and restored
// on reopen (no save prompt), field history recall, and
// the load-failure / bot-challenge error dialog.

func TestV2163SubmitClearsCache(t *testing.T) {
	// Open: a successful submit clears the draft.
	dir := t.TempDir()
	target := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(target, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	om := exitFixture(t, false)
	om.openOpenDialog()
	om.openDlg.input.SetValue("draft")
	om.openDialogKey(kEsc)
	om.openOpenDialog()
	if om.openDlg.input.Value() != "draft" {
		t.Fatalf("cached draft = %q", om.openDlg.input.Value())
	}
	om.openDlg.input.SetValue(target)
	om.openDialogKey(kEnter)
	if om.openDlg != nil || om.common.dialogCache().openCached {
		t.Fatal("successful Open submit did not clear cache")
	}

	// Save As: write clears, history recalls the path.
	m := renderCrumbPager(t, saveBody, 120, 36)
	out := filepath.Join(dir, "saved.txt")
	m.openSaveAs()
	m.saveAs.input.SetValue(out)
	m, _ = m.update(kEnter)
	if m.saveAs != nil || m.common.dialogCache().saveAs != nil {
		t.Fatal("successful Save As did not clear cache")
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	m.openSaveAs()
	if m.saveAs.input.Value() == out {
		t.Fatal("reopen restored submitted Save As draft")
	}
	m.saveAs.input.SetValue("")
	m, _ = m.update(keyUpMsg)
	if m.saveAs.input.Value() != out {
		t.Fatalf("Save As history recall = %q, want %q",
			m.saveAs.input.Value(), out)
	}
	m, _ = m.update(keyDownMsg)
	if m.saveAs.input.Value() != "" {
		t.Fatalf("history down = %q, want typed text back",
			m.saveAs.input.Value())
	}
	m.saveAs = nil

	// Site search: submit clears the draft cache.
	m.siteSearch = &siteSearchForm{Host: "example.com",
		Action: "https://example.com/search", Param: "q"}
	m.openSiteSearch()
	typeInto(t, func(k tea.KeyPressMsg) { m, _ = m.update(k) }, "draftq")
	m, _ = m.update(kEsc)
	m.openSiteSearch()
	if m.siteSearchDlg.input.Value() != "draftq" {
		t.Fatalf("cached query = %q", m.siteSearchDlg.input.Value())
	}
	m, _ = m.update(kEnter) // submit
	if m.siteSearchDlg != nil || m.common.dialogCache().siteCached {
		t.Fatal("site search submit did not clear cache")
	}

	// Bookmark: save clears the document's draft; title
	// history recalls in another document's dialog.
	m.common.cfg.BookmarksFile = filepath.Join(dir, "bm.md")
	m.explore.bookmarks = nil
	m.openBookmarkDialog("https://example.com/", "Example")
	typeInto(t, func(k tea.KeyPressMsg) { m, _ = m.update(k) }, "x")
	m, _ = m.update(kEsc)
	m.openBookmarkDialog("https://example.com/", "Example")
	if m.bookmarkDlg.title.Value() != "Examplex" {
		t.Fatalf("cached bookmark title = %q", m.bookmarkDlg.title.Value())
	}
	m, _ = m.update(kEnter) // SAVE
	if m.bookmarkDlg != nil ||
		len(m.common.dialogCache().bookmark) != 0 {
		t.Fatal("bookmark save did not clear cache")
	}
	m.openBookmarkDialog("https://other.example/", "")
	m, _ = m.update(keyUpMsg)
	if m.bookmarkDlg.title.Value() != "Examplex" {
		t.Fatalf("bookmark title history = %q", m.bookmarkDlg.title.Value())
	}
}

func TestV2163AnnotationCacheScopeAndHistory(t *testing.T) {
	body := "# Purana\n\nNarada sings.\n\nVishnu listens.\n"
	m, _ := notesPager(t, body, 120, 40)
	m.common.cfg.HypothesisToken = "x"
	m.common.cfg.HypothesisStateDir = filepath.Join(t.TempDir(), "hyp")
	selectRenderedLine(t, &m, "Narada")
	_ = m.openAnnotationDialog()
	m = annType(m, "the sage")
	m = annKey(m, keyTabMsg) // hyperlink
	m = annType(m, "https://example.com/n")
	m = annKey(m, keyEscMsg)
	if m.annDlg != nil {
		t.Fatal("Esc did not close annotation dialog")
	}
	// Same selection restores.
	selectRenderedLine(t, &m, "Narada")
	_ = m.openAnnotationDialog()
	if m.annDlg.editor.value != "the sage" ||
		m.annDlg.hyperlink.Value() != "https://example.com/n" {
		t.Fatalf("restored draft body=%q link=%q",
			m.annDlg.editor.value, m.annDlg.hyperlink.Value())
	}
	m = annKey(m, keyEscMsg)
	// A different selection does not inherit the draft,
	// but hyperlink history recalls there.
	selectRenderedLine(t, &m, "Vishnu")
	_ = m.openAnnotationDialog()
	if m.annDlg.editor.value != "" {
		t.Fatalf("other selection inherited draft %q",
			m.annDlg.editor.value)
	}
	m = annKey(m, keyTabMsg) // hyperlink
	m = annKey(m, keyUpMsg)
	if m.annDlg.hyperlink.Value() != "https://example.com/n" {
		t.Fatalf("hyperlink history = %q", m.annDlg.hyperlink.Value())
	}
}

const redditChallengeFixture = `<!DOCTYPE html><html lang="en"><head>
<meta charset="UTF-8" /><title>Reddit</title>
<script nonce="abc">document.addEventListener("DOMContentLoaded",async function(){var e=document.forms[0],n=(e.onsubmit=function(t){return new URLSearchParams(document.location.search).forEach((e,n)=>t.target.appendChild(Object.assign(document.createElement("input"),{name:n,type:"hidden",value:e}))),!0},await(async e=>e+e)("749f6b23ea68026b"));e.elements.namedItem("solution").value=n,e.requestSubmit()},{once:!0});</script>
<style>main{align-items:center;display:flex;height:100vh;justify-content:center}</style>
</head><body><main><div class="logo">Reddit</div>
<form method="post"><input type="hidden" name="solution" /></form>
</main></body></html>`

func TestV2163BotChallengeDetection(t *testing.T) {
	if !botChallenge([]byte(redditChallengeFixture)) {
		t.Error("Reddit challenge shell not detected")
	}
	legit := `<html><head><title>Notes</title></head><body>
<h1>Notes</h1><p>A short page about captcha design and
cloudflare, with real sentences for a reader to read here.</p>
<p>More text follows so this is plainly a document, not a shell, and it keeps going with ordinary prose that a reader would actually read on a normal page.</p>
</body></html>`
	if botChallenge([]byte(legit)) {
		t.Error("legitimate small page flagged as challenge")
	}
	plain := `<html><body><h1>Hi</h1><p>Small but real.</p></body></html>`
	if botChallenge([]byte(plain)) {
		t.Error("plain small page flagged as challenge")
	}

	// Through the loader: challenge and HTTP error both
	// fail with a naming error, nothing cached as a page.
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/forbidden" {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, redditChallengeFixture)
		}))
	defer srv.Close()
	cfg := Config{HTMLConverter: "native", WebCache: "memory"}
	res := loadRemoteDocument(cfg, newWebCache(),
		srv.URL+"/r/Philosophy/", false)
	if res.err == nil ||
		!strings.Contains(res.err.Error(), "served a bot challenge") {
		t.Fatalf("challenge load err = %v", res.err)
	}
	res = loadRemoteDocument(cfg, newWebCache(),
		srv.URL+"/forbidden", false)
	if res.err == nil || !strings.Contains(res.err.Error(), "403") {
		t.Fatalf("HTTP error load err = %v", res.err)
	}
}

func TestV2163ErrorDialog(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m.navFocus = navFocusBody
	histLen, histIdx := len(m.hist), m.histIdx
	m, _ = m.update(webLoadFailedMsg{
		url: "https://www.reddit.com/r/Philosophy/",
		err: errors.New("reddit.com served a bot challenge")})
	if m.errDlg == nil || m.owner() != ownerError {
		t.Fatal("load failure did not present error dialog")
	}
	box := plainOf(strings.Join(m.errorModal(), "\n"))
	for _, want := range []string{"ERROR", "bot challenge", "OK",
		"reddit.com/r/Philosophy"} {
		if !strings.Contains(box, want) {
			t.Errorf("error dialog missing %q:\n%s", want, box)
		}
	}
	if hint := m.statusHintText(ownerError); !strings.Contains(hint, "ERROR") ||
		!strings.Contains(hint, "Enter OK") {
		t.Errorf("status hint = %q", hint)
	}
	// Other keys are inert; Enter acknowledges.
	m, _ = m.update(key('q'))
	if m.errDlg == nil {
		t.Fatal("q dismissed the error dialog")
	}
	m, _ = m.update(kEnter)
	if m.errDlg != nil {
		t.Fatal("Enter did not dismiss error dialog")
	}
	if m.navFocus != navFocusBody || len(m.hist) != histLen ||
		m.histIdx != histIdx {
		t.Error("dismissal moved focus or history")
	}
	// Esc dismisses; click on OK dismisses.
	m.showErrorDialog("Cannot load https://example.com/: 403 Forbidden")
	m, _ = m.update(kEsc)
	if m.errDlg != nil {
		t.Fatal("Esc did not dismiss error dialog")
	}
	m.showErrorDialog("Cannot load https://example.com/: 403 Forbidden")
	boxLines := m.errorModal()
	ox, oy := dialogOrigin(boxLines, m.common.width, m.common.height)
	m, _ = m.update(tea.MouseClickMsg{
		X: ox + 10, Y: oy + len(boxLines) - 3,
		Button: tea.MouseLeft})
	if m.errDlg != nil {
		t.Fatal("click on OK did not dismiss error dialog")
	}
}

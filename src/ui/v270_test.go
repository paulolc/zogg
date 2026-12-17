package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// v2.7.0: reference definitions after a code block are
// invisible and their labels linkable, internal anchors
// included; a footnote-style line elsewhere in the document
// must not poison the collected definitions.
func TestRefDefsAfterCodeBlockInvisible(t *testing.T) {
	src := "# Doc\n\n## Socrates and the Gadfly\n\nText[^1] here.\n\n" +
		"```\n┌──────────┐\n│ Socrates │\n└──────────┘\n```\n\n" +
		"[Socrates]: #socrates-and-the-gadfly\n" +
		"[Descartes]: https://iep.utm.edu/descarte/\n\n" +
		"[^1]: Footnotes are not definitions and this line is prose.\n"
	out := renderPlain(t, src)
	plain := plainish(out.content)
	if strings.Contains(plain, "socrates-and-the-gadfly") ||
		strings.Contains(plain, "iep.utm.edu/descarte") {
		t.Errorf("definition lines visible:\n%s", plain)
	}
	found := map[string]bool{}
	for _, l := range out.links {
		found[l.text+"->"+l.dest] = true
	}
	if !found["Socrates->#socrates-and-the-gadfly"] {
		t.Errorf("internal diagram link missing: %+v", out.links)
	}
}

// v2.7.0 B24: native conversion extracts the article,
// drops navigation, and prepends frontmatter.
func TestNativeHTMLConversion(t *testing.T) {
	para := strings.Repeat("Philosophy begins in wonder and proceeds by argument. ", 12)
	page := "<html><head><title>On Wonder</title></head><body>" +
		"<nav>Home About Contact Subscribe</nav>" +
		"<article><h1>On Wonder</h1><p>" + para + "</p><p>" + para + "</p></article>" +
		"<footer>Copyright nobody</footer></body></html>"
	md, err := convertHTMLNative("https://example.org/wonder", []byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "title: \"On Wonder\"") {
		t.Errorf("frontmatter title missing:\n%s", md)
	}
	if !strings.Contains(md, "Philosophy begins in wonder") {
		t.Errorf("article body missing:\n%s", md)
	}
	if strings.Contains(md, "Subscribe") {
		t.Errorf("navigation not extracted away:\n%s", md)
	}
}

// v2.7.0 B24: an external html_converter still wins over
// native; "native" converts without any external command.
func TestConverterSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><title>T</title></head><body><article><h1>T</h1><p>" +
			strings.Repeat("Body text for extraction purposes here. ", 12) + "</p></article></body></html>"))
	}))
	defer srv.Close()

	cfg := Config{HTMLConverter: "native", WebCache: "memory"}
	res := loadRemoteDocumentCtx(context.Background(), cfg, newWebCache(), srv.URL, false)
	if res.err != nil || !strings.Contains(res.md.Body, "Body text") {
		t.Fatalf("native load: %+v", res)
	}

	cfg.HTMLConverter = "printf 'EXTERNAL WINS'"
	res = loadRemoteDocumentCtx(context.Background(), cfg, newWebCache(), srv.URL, true)
	if res.err != nil || !strings.Contains(res.md.Body, "EXTERNAL WINS") {
		t.Fatalf("external load: %+v", res)
	}

	cfg.HTMLConverter = ""
	res = loadRemoteDocumentCtx(context.Background(), cfg, newWebCache(), srv.URL, true)
	if res.external == "" {
		t.Fatalf("disabled load should be external: %+v", res)
	}
}

// v2.7.0 framed panel, removed in v2.7.1: a code block
// with a background fills the background across the block
// with no frame characters (fork v2.2.8).
func TestCodeBlockFramedPanel(t *testing.T) {
	out := renderPlain(t, "# Doc\n\n```yaml\nkind: Thing\nname: x\n```\n")
	plain := plainish(out.content)
	for _, unwanted := range []string{"╭", "╮", "╰", "╯"} {
		if strings.Contains(plain, unwanted) {
			t.Errorf("frame character %q present:\n%s", unwanted, plain)
		}
	}
	if !strings.Contains(plain, "kind: Thing") {
		t.Errorf("code missing:\n%s", plain)
	}
}

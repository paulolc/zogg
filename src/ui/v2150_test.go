package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// B29/B46 (v2.15.0): hypothes.is references and
// annotations against a fake API server.

type fakeHyp struct {
	created []hypPayload
	patched map[string]hypPayload
	search  []hypAnnotation
	nextID  int
}

func (f *fakeHyp) server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/profile", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"userid": "acct:tester@hypothes.is"})
	})
	mux.HandleFunc("/annotations", func(w http.ResponseWriter, r *http.Request) {
		var p hypPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		f.created = append(f.created, p)
		f.nextID++
		_ = json.NewEncoder(w).Encode(hypAnnotation{
			ID: "id" + string(rune('0'+f.nextID)), URI: p.URI,
			Text: p.Text, Tags: p.Tags, Target: p.Target})
	})
	mux.HandleFunc("/annotations/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/annotations/")
		switch r.Method {
		case http.MethodPatch:
			var p hypPayload
			_ = json.NewDecoder(r.Body).Decode(&p)
			if f.patched == nil {
				f.patched = map[string]hypPayload{}
			}
			f.patched[id] = p
			_ = json.NewEncoder(w).Encode(hypAnnotation{
				ID: id, URI: p.URI, Text: p.Text, Tags: p.Tags, Target: p.Target})
		case http.MethodDelete:
			_ = json.NewEncoder(w).Encode(map[string]bool{"deleted": true})
		default:
			for _, a := range f.search {
				if a.ID == id {
					_ = json.NewEncoder(w).Encode(a)
					return
				}
			}
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"rows": f.search})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func hypCfg(t *testing.T, srv *httptest.Server) Config {
	return Config{
		HypothesisToken:    "test-token",
		HypothesisAPIURL:   srv.URL,
		HypothesisStateDir: filepath.Join(t.TempDir(), "hyp"),
	}
}

func TestReferenceFormAndCitation2150(t *testing.T) {
	cit := descriptiveCitation("R. Almeida", "Rebuilding the 1974 Lister pump",
		"the second gasket must seat before the housing closes")
	if !strings.Contains(cit, "R. Almeida") ||
		!strings.Contains(cit, "“the second gasket must seat…”") {
		t.Errorf("citation = %q", cit)
	}
	form := referenceForm("the second gasket must seat", cit, "a7B8c9")
	if !strings.HasPrefix(form, "> the second gasket") ||
		!strings.Contains(form, "](https://hyp.is/a7B8c9))") {
		t.Errorf("form = %q", form)
	}
	if id, ok := parseHypID("https://hyp.is/a7B8c9"); !ok || id != "a7B8c9" {
		t.Errorf("parseHypID hyp.is = %q %v", id, ok)
	}
	if id, ok := parseHypID("https://hypothes.is/a/a7B8c9/slug"); !ok || id != "a7B8c9" {
		t.Errorf("parseHypID hypothes.is = %q %v", id, ok)
	}
	if _, ok := parseHypID("https://example.com/a7B8c9"); ok {
		t.Error("foreign URL parsed as hyp.is")
	}
}

func TestWholeSnippetOccurrences2150(t *testing.T) {
	text := "Vishnu rests. Vishnus many. vishnu lower. Vishnu, again."
	occs := wholeSnippetOccurrences(text, "Vishnu")
	if len(occs) != 2 {
		t.Errorf("occurrences = %v, want 2 (exact, case-sensitive, whole word)", occs)
	}
	if got := briefOf("brief line\n\ndetail here"); got != "brief line" {
		t.Errorf("brief = %q", got)
	}
}

func TestReserveOffline2150(t *testing.T) {
	cfg := Config{
		HypothesisToken:    "x",
		HypothesisAPIURL:   "http://127.0.0.1:1",
		HypothesisStateDir: filepath.Join(t.TempDir(), "hyp"),
	}
	client := newHypClient(cfg)
	p := hypPayload{URI: "https://example.com/doc", Text: "t",
		Tags: []string{hypTagReference}}
	// Empty reserve offline: error, nothing provisional.
	if _, err := client.createWithReserve(context.Background(), cfg, p); err == nil {
		t.Fatal("empty reserve offline created something")
	}
	// One reserve ID: spent, PATCH queued.
	if err := saveHypReserve(cfg, hypReserve{IDs: []string{"reserve1"}}); err != nil {
		t.Fatal(err)
	}
	res, err := client.createWithReserve(context.Background(), cfg, p)
	if err != nil || res.ID != "reserve1" || !res.Queued {
		t.Fatalf("reserve spend = %+v, %v", res, err)
	}
	if hypPendingCount(cfg) != 1 {
		t.Errorf("pending = %d, want 1", hypPendingCount(cfg))
	}
}

func TestCreateReferenceWriteCollect2150(t *testing.T) {
	fake := &fakeHyp{}
	srv := fake.server(t)
	body := "# Book\n\nThe quoted passage stands here today.\n"
	m, _ := notesPager(t, body, 160, 40)
	cfg := hypCfg(t, srv)
	m.common.cfg.HypothesisToken = cfg.HypothesisToken
	m.common.cfg.HypothesisAPIURL = cfg.HypothesisAPIURL
	m.common.cfg.HypothesisStateDir = cfg.HypothesisStateDir

	// Collect: panel closed stays closed, focus in text.
	selectRenderedLine(t, &m, "quoted passage")
	cmd := m.createReference(true)
	msg := cmd()
	m, _ = m.update(msg)
	if m.notes.sidebar.open {
		t.Error("collect opened the closed panel")
	}
	if !strings.Contains(m.notes.editor.Value(), "https://hyp.is/") {
		t.Errorf("collect did not insert:\\n%s", m.notes.editor.Value())
	}
	// First creation is the reference; reserve
	// replenishment placeholders follow.
	if len(fake.created) == 0 || fake.created[0].Tags[0] != hypTagReference {
		t.Fatalf("created = %+v", fake.created)
	}
	// Local file identity: private.
	if len(fake.created[0].Permissions.Read) != 1 ||
		fake.created[0].Permissions.Read[0] != "acct:tester@hypothes.is" {
		t.Errorf("local reference not private: %+v", fake.created[0].Permissions)
	}

	// Write: focus to note, panel opens, cursor after.
	selectRenderedLine(t, &m, "quoted passage")
	cmd = m.createReference(false)
	m, _ = m.update(cmd())
	if !m.notes.sidebar.open || !m.notesFocused() {
		t.Error("write did not open+focus the note")
	}
	if n := strings.Count(m.notes.editor.Value(), "https://hyp.is/"); n != 2 {
		t.Errorf("references in note = %d, want 2:\\n%s", n, m.notes.editor.Value())
	}
}

func TestAnnotationOccurrencesAndLayers2150(t *testing.T) {
	body := "# Purana\n\nVishnu rests. Then Vishnu wakes. Narada sings.\n"
	m, _ := notesPager(t, body, 160, 40)
	mk := func(id, quote string, tags ...string) hypAnnotation {
		return hypAnnotation{ID: id, Text: "brief " + id + "\n\ndetail",
			Tags: tags,
			Target: []hypTarget{{Selector: []hypSelector{
				{Type: "TextQuoteSelector", Exact: quote}}}}}
	}
	m.ann.list = []hypAnnotation{
		mk("g1", "Vishnu", hypTagAnnotation, hypTagLayerPfx+"glossary", hypTagGlobal),
		mk("s1", "Narada", hypTagAnnotation, hypTagLayerPfx+"context"),
	}
	m.ann.active = map[string]bool{"glossary": true, "context": true}
	m.rebuildAnnotationLinks()
	count := 0
	for _, l := range m.links {
		if l.kind == kindAnnotation {
			count++
		}
	}
	if count != 3 { // Vishnu x2 global + Narada specific
		t.Errorf("annotation stops = %d, want 3", count)
	}
	// Disable glossary: only Narada remains.
	m.ann.active["glossary"] = false
	m.rebuildAnnotationLinks()
	count = 0
	for _, l := range m.links {
		if l.kind == kindAnnotation {
			count++
			if l.annIDs[0] != "s1" {
				t.Errorf("remaining stop = %v, want s1", l.annIDs)
			}
		}
	}
	if count != 1 {
		t.Errorf("after layer off stops = %d, want 1", count)
	}
	// Accordion nodes carry toggles and counts.
	nodes := m.annotationNodes()
	// hypEnabled false without token: unconfigured row.
	if len(nodes) != 1 {
		t.Errorf("nodes without token = %d", len(nodes))
	}
	m.common.cfg.HypothesisToken = "x"
	nodes = m.annotationNodes()
	if len(nodes) != 3 { // Default always exists, first
		t.Fatalf("layer nodes = %d, want 3", len(nodes))
	}
	if nodes[0].annLayer != annDefaultLayer {
		t.Errorf("first layer = %q, want Default", nodes[0].annLayer)
	}
}

func TestAnnotationDialogSave2150(t *testing.T) {
	fake := &fakeHyp{}
	srv := fake.server(t)
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m, _ := notesPager(t, body, 160, 40)
	cfg := hypCfg(t, srv)
	m.common.cfg.HypothesisToken = cfg.HypothesisToken
	m.common.cfg.HypothesisAPIURL = cfg.HypothesisAPIURL
	m.common.cfg.HypothesisStateDir = cfg.HypothesisStateDir

	selectRenderedLine(t, &m, "Narada")
	if cmd := m.openAnnotationDialog(); cmd != nil {
		_ = cmd()
	}
	if m.annDlg == nil {
		t.Fatal("dialog did not open")
	}
	m.annDlg.editor.setValue("the sage messenger\n\nMore detail.", 0)
	m.annDlg.layer = "glossary"
	m.annDlg.global = true
	cmd := m.saveAnnotationDialog()
	m, _ = m.update(cmd())
	if len(m.ann.list) != 1 {
		t.Fatalf("annotations = %d, want 1", len(m.ann.list))
	}
	if len(fake.created) == 0 {
		t.Fatal("nothing created")
	}
	p := fake.created[0]
	joined := strings.Join(p.Tags, ",")
	if !strings.Contains(joined, hypTagAnnotation) ||
		!strings.Contains(joined, "zogg-layer:glossary") ||
		!strings.Contains(joined, hypTagGlobal) {
		t.Errorf("tags = %v", p.Tags)
	}
	if p.Permissions.Read[0] != "acct:tester@hypothes.is" {
		t.Errorf("annotation not private: %+v", p.Permissions)
	}
	// Enter on the stop expands to edit.
	for i, l := range m.links {
		if l.kind == kindAnnotation {
			m.selIdx = i
			break
		}
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.annDlg == nil || m.annDlg.editID == "" {
		t.Fatal("Enter did not open annotation edit")
	}
}

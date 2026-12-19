package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.12.0 (B33+B34): EXPLORE filesystem/Joplin providers,
// preview/commit, Joplin-backed zogg notes.

type fakeJoplin struct {
	mu        sync.Mutex
	folders   []joplinFolder
	notes     []joplinNote
	tags      []joplinTag
	tagNotes  map[string][]string
	resources []joplinResource
	files     map[string][]byte
	seq       int
	clock     int64
}

func newFakeJoplin(t *testing.T) (*fakeJoplin, Config) {
	t.Helper()
	f := &fakeJoplin{
		tagNotes: map[string][]string{},
		files:    map[string][]byte{},
		clock:    1_700_000_000_000,
	}
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(srv.Close)
	cfg := Config{
		JoplinAPIURL: srv.URL, JoplinToken: "test-token",
		JoplinStateDir: t.TempDir(), NotesDir: t.TempDir(),
	}
	return f, cfg
}

func (f *fakeJoplin) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s%028d", prefix, f.seq)
}

func (f *fakeJoplin) tick() int64 {
	f.clock += 1000
	return f.clock
}

func (f *fakeJoplin) page(w http.ResponseWriter, items any, hasMore bool) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items": items, "has_more": hasMore,
	})
}

func (f *fakeJoplin) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("token") != "test-token" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	switch {
	case path == "/ping":
		fmt.Fprint(w, "JoplinClipperServer")
	case path == "/folders" && r.Method == http.MethodGet:
		f.page(w, f.folders, false)
	case path == "/folders" && r.Method == http.MethodPost:
		var in struct {
			Title    string `json:"title"`
			ParentID string `json:"parent_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		folder := joplinFolder{ID: f.nextID("f"), Title: in.Title,
			ParentID: in.ParentID, UpdatedTime: f.tick()}
		f.folders = append(f.folders, folder)
		_ = json.NewEncoder(w).Encode(folder)
	case strings.HasPrefix(path, "/folders/") && strings.HasSuffix(path, "/notes"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/folders/"), "/notes")
		var out []joplinNote
		for _, n := range f.notes {
			if n.ParentID == id {
				out = append(out, n)
			}
		}
		f.page(w, out, false)
	case path == "/notes" && r.Method == http.MethodGet:
		out := append([]joplinNote(nil), f.notes...)
		sort.Slice(out, func(i, j int) bool { return out[i].updated() > out[j].updated() })
		if limit, _ := strconv.Atoi(r.URL.Query().Get("limit")); limit > 0 && limit < len(out) {
			out = out[:limit]
		}
		f.page(w, out, false)
	case path == "/notes" && r.Method == http.MethodPost:
		var in struct {
			Title     string `json:"title"`
			Body      string `json:"body"`
			ParentID  string `json:"parent_id"`
			SourceURL string `json:"source_url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		now := f.tick()
		note := joplinNote{ID: f.nextID("n"), Title: in.Title, Body: in.Body,
			ParentID: in.ParentID, SourceURL: in.SourceURL,
			CreatedTime: now, UpdatedTime: now,
			UserCreatedTime: now, UserUpdatedTime: now}
		f.notes = append(f.notes, note)
		_ = json.NewEncoder(w).Encode(note)
	case strings.HasPrefix(path, "/notes/") && strings.HasSuffix(path, "/resources"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/notes/"), "/resources")
		var note *joplinNote
		for i := range f.notes {
			if f.notes[i].ID == id {
				note = &f.notes[i]
			}
		}
		var out []joplinResource
		if note != nil {
			for _, res := range f.resources {
				if strings.Contains(note.Body, ":/"+res.ID) ||
					(strings.Contains(note.Body, "zogg-note") &&
						strings.Contains(note.Body, res.ID)) {
					out = append(out, res)
				}
			}
		}
		f.page(w, out, false)
	case strings.HasPrefix(path, "/notes/"):
		id := strings.TrimPrefix(path, "/notes/")
		for i := range f.notes {
			if f.notes[i].ID != id {
				continue
			}
			if r.Method == http.MethodPut {
				var fields map[string]any
				_ = json.NewDecoder(r.Body).Decode(&fields)
				if v, ok := fields["title"].(string); ok {
					f.notes[i].Title = v
				}
				if v, ok := fields["body"].(string); ok {
					f.notes[i].Body = v
				}
				if v, ok := fields["source_url"].(string); ok {
					f.notes[i].SourceURL = v
				}
				if v, ok := fields["deleted_time"].(float64); ok {
					f.notes[i].DeletedTime = int64(v)
				}
				now := f.tick()
				f.notes[i].UpdatedTime = now
				f.notes[i].UserUpdatedTime = now
			}
			_ = json.NewEncoder(w).Encode(f.notes[i])
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	case path == "/tags" && r.Method == http.MethodGet:
		f.page(w, f.tags, false)
	case path == "/tags" && r.Method == http.MethodPost:
		var in struct {
			Title string `json:"title"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		tag := joplinTag{ID: f.nextID("t"), Title: in.Title}
		f.tags = append(f.tags, tag)
		_ = json.NewEncoder(w).Encode(tag)
	case strings.HasPrefix(path, "/tags/") && strings.HasSuffix(path, "/notes"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/tags/"), "/notes")
		if r.Method == http.MethodPost {
			var in struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.tagNotes[id] = append(f.tagNotes[id], in.ID)
			fmt.Fprint(w, "{}")
			return
		}
		var out []joplinNote
		for _, noteID := range f.tagNotes[id] {
			for _, n := range f.notes {
				if n.ID == noteID {
					out = append(out, n)
				}
			}
		}
		f.page(w, out, false)
	case path == "/search":
		query := r.URL.Query().Get("query")
		var out []joplinNote
		for _, n := range f.notes {
			if strings.HasPrefix(query, "tag:") {
				want := strings.TrimPrefix(query, "tag:")
				for _, tag := range f.tags {
					if tag.Title != want {
						continue
					}
					for _, noteID := range f.tagNotes[tag.ID] {
						if noteID == n.ID {
							out = append(out, n)
						}
					}
				}
				continue
			}
			if strings.Contains(strings.ToLower(n.Title+" "+n.Body),
				strings.ToLower(query)) {
				out = append(out, n)
			}
		}
		if !strings.Contains(r.URL.Query().Get("fields"), "body") {
			for i := range out {
				out[i].Body = ""
			}
		}
		f.page(w, out, false)
	case path == "/resources" && r.Method == http.MethodPost:
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var props struct {
			Title    string `json:"title"`
			Filename string `json:"filename"`
		}
		_ = json.Unmarshal([]byte(r.FormValue("props")), &props)
		file, _, err := r.FormFile("data")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := file.Read(buf)
			data = append(data, buf[:n]...)
			if err != nil {
				break
			}
		}
		res := joplinResource{ID: f.nextID("r"), Title: props.Title,
			Filename: props.Filename, Mime: "text/markdown",
			Size: int64(len(data)), UpdatedTime: f.tick()}
		f.resources = append(f.resources, res)
		f.files[res.ID] = data
		_ = json.NewEncoder(w).Encode(res)
	case strings.HasPrefix(path, "/resources/") && strings.HasSuffix(path, "/file"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/resources/"), "/file")
		data, ok := f.files[id]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case strings.HasPrefix(path, "/resources/"):
		id := strings.TrimPrefix(path, "/resources/")
		for _, res := range f.resources {
			if res.ID == id {
				_ = json.NewEncoder(w).Encode(res)
				return
			}
		}
		http.Error(w, "not found", http.StatusNotFound)
	default:
		http.Error(w, "unhandled "+path, http.StatusNotFound)
	}
}

func (f *fakeJoplin) addFolder(title, parent string) joplinFolder {
	f.mu.Lock()
	defer f.mu.Unlock()
	folder := joplinFolder{ID: f.nextID("f"), Title: title, ParentID: parent}
	f.folders = append(f.folders, folder)
	return folder
}

func (f *fakeJoplin) addNote(title, body, parent string) joplinNote {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.tick()
	note := joplinNote{ID: f.nextID("n"), Title: title, Body: body,
		ParentID: parent, CreatedTime: now, UpdatedTime: now,
		UserCreatedTime: now, UserUpdatedTime: now}
	f.notes = append(f.notes, note)
	return note
}

func TestExploreFilesystemListing(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"a.md": "# A\n", "b.txt": "text\n", "c.bin": "\x00\x01",
		".hidden.md": "# H\n", "ignored.md": "# I\n",
		".gitignore": "ignored.md\n", "Makefile": "all:\n\techo hi\n",
		"pic.png": "\x89PNG",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "deep.md"), []byte("# Deep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(dir, filepath.Join(dir, "loop"))
	_ = os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "broken.md"))

	root := &exploreNode{id: "files:" + dir, provider: "files",
		kind: exploreRoot, label: "Files", path: dir, rootPath: dir,
		expandable: true, expanded: true}
	children, err := listExploreDir(Config{}, root, "name", false, false)
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]*exploreNode{}
	for _, c := range children {
		labels[c.label] = c
	}
	for _, want := range []string{"All Markdown", "a.md", "b.txt", "Makefile", "pic.png", "sub", "broken.md"} {
		if labels[want] == nil {
			t.Errorf("missing %q in %v", want, labels)
		}
	}
	for _, unwanted := range []string{"c.bin", ".hidden.md", "ignored.md"} {
		if labels[unwanted] != nil {
			t.Errorf("unsupported/hidden/ignored %q listed by default", unwanted)
		}
	}
	if labels["loop"] == nil || !labels["loop"].broken {
		t.Errorf("symlink cycle not flagged: %+v", labels["loop"])
	}
	var counts string
	for _, c := range children {
		if c.kind == exploreInfo {
			counts = c.label
		}
	}
	if !strings.Contains(counts, "unsupported hidden") {
		t.Errorf("counts row = %q", counts)
	}
	// Toggles reveal them.
	children, _ = listExploreDir(Config{}, root, "name", true, true)
	labels = map[string]*exploreNode{}
	for _, c := range children {
		labels[c.label] = c
	}
	for _, want := range []string{"c.bin", ".hidden.md", "ignored.md"} {
		if labels[want] == nil {
			t.Errorf("toggle did not reveal %q", want)
		}
	}
	if !labels["ignored.md"].ignored {
		t.Error("ignored.md not marked ignored")
	}
	// All Markdown is recursive.
	all := &exploreNode{id: root.id + ":all-markdown", provider: "files",
		kind: exploreCollection, label: "All Markdown", path: dir, rootPath: dir}
	nodes, err := listAllMarkdown(Config{}, all, false)
	if err != nil {
		t.Fatal(err)
	}
	foundDeep := false
	for _, n := range nodes {
		if n.label == "deep.md" {
			foundDeep = true
		}
	}
	if !foundDeep {
		t.Error("All Markdown missed sub/deep.md")
	}
	// Filename search.
	nodes, err = searchFileNodes(Config{}, dir, "deep", false)
	if err != nil || len(nodes) != 1 {
		t.Errorf("search deep: %v %v", nodes, err)
	}
	// Bounded load + binary metadata.
	big := filepath.Join(dir, "big.md")
	_ = os.WriteFile(big, []byte(strings.Repeat("x", exploreLoadLimit+10)), 0o644)
	md, err := loadFileDocument(Config{}, &exploreNode{
		provider: "files", kind: exploreFile, label: "big.md", path: big})
	if err != nil || !strings.Contains(md.Body, "Showing first") {
		t.Errorf("big load: %v", err)
	}
	md, err = loadFileDocument(Config{}, &exploreNode{
		provider: "files", kind: exploreFile, label: "c.bin",
		path: filepath.Join(dir, "c.bin"), unsupported: true})
	if err != nil || !strings.Contains(md.Body, "Unsupported file type") {
		t.Errorf("binary load: %v %q", err, md.Body)
	}
}

// v2.12.1 navbar semantics: walking EXPLORE loads
// nothing; Enter on a directory expands in place; Enter
// on a document loads it and focuses the body; Right
// leaves the navbar for the body.
func TestExploreWalkNoLoadEnterLoads(t *testing.T) {
	m := renderTocPager(t, "# Title\n\n## Alpha\n\nText.\n", 200, 40)
	dir := m.common.cwd
	other := filepath.Join(dir, "other.md")
	if err := os.WriteFile(other, []byte("# Other\n\nOther text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	histBefore := len(m.hist)
	renderedBefore := m.renderedPath
	_ = m.switchNavTab(navTabExplore)
	root := m.explore.roots[0]
	children, err := loadExploreChildren(m.common.cfg, root, "name", "updated", false, false)
	if err != nil {
		t.Fatal(err)
	}
	m.onExploreChildren(exploreChildrenMsg{nodeID: root.id, children: children})
	// Walk every row: body and history untouched.
	for i := range m.explore.rows {
		m.tocSel = i
		m.moveExploreSelection(0)
		if m.renderedPath != renderedBefore || len(m.hist) != histBefore {
			t.Fatalf("walk loaded something at row %d (%s)", i, m.explore.rows[i].label)
		}
	}
	// Enter on the directory expands in place.
	subIdx := -1
	otherIdx := -1
	for i, row := range m.explore.rows {
		if row.label == "sub" {
			subIdx = i
		}
		if row.path == other {
			otherIdx = i
		}
	}
	if subIdx < 0 || otherIdx < 0 {
		t.Fatal("sub/other.md not in explorer rows")
	}
	m.tocSel = subIdx
	m.loadExploreSelection()
	if !m.explore.rows[subIdx].expanded || m.navFocus != navFocusExplore {
		t.Error("Enter on directory did not expand in place")
	}
	if m.renderedPath != renderedBefore {
		t.Error("Enter on directory changed the body")
	}
	// Right leaves the navbar for the body.
	if _, ok := m.exploreKey(tea.KeyPressMsg{Code: tea.KeyRight}); !ok {
		t.Fatal("right not consumed")
	}
	if m.navFocus != navFocusBody {
		t.Errorf("right: focus=%v, want body", m.navFocus)
	}
	// Back in, Enter on the document loads + focuses body.
	m.navFocus = navFocusExplore
	for i, row := range m.explore.rows {
		if row.path == other {
			otherIdx = i
		}
	}
	m.tocSel = otherIdx
	cmd := m.loadExploreSelection()
	if cmd == nil || m.navFocus != navFocusBody {
		t.Fatal("Enter on document did not load/focus body")
	}
	msg := cmd()
	open, ok := msg.(openDocMsg)
	if !ok {
		t.Fatalf("Enter produced %T, want openDocMsg", msg)
	}
	m.currentDocument = open.md
	b, err := glamourRender(m, open.md.Body)
	if err != nil {
		t.Fatal(err)
	}
	m.onContentRendered(contentRenderedMsg{
		content: b.content, links: b.links, anchors: b.anchors,
		headings: b.headings, margin: b.margin, srcMap: b.srcMap,
		srcLines: b.srcLines, width: m.bodyAreaWidth()})
	if len(m.hist) != histBefore+1 || m.hist[m.histIdx].path != other {
		t.Errorf("history after Enter = %+v idx %d", m.hist, m.histIdx)
	}
}

func TestJoplinProviderAndDocument(t *testing.T) {
	fake, cfg := newFakeJoplin(t)
	work := fake.addFolder("Work", "")
	project := fake.addFolder("Project", work.ID)
	note := fake.addNote("Plan", "Plan body with [link](:/placeholder).", project.ID)
	other := fake.addNote("Other", "Other body.", work.ID)
	// Internal link target.
	fake.mu.Lock()
	for i := range fake.notes {
		if fake.notes[i].ID == note.ID {
			fake.notes[i].Body = "Plan body. See [other](:/" + other.ID + ")."
		}
	}
	fake.mu.Unlock()
	todo := fake.addNote("Task", "", work.ID)
	fake.mu.Lock()
	for i := range fake.notes {
		if fake.notes[i].ID == todo.ID {
			fake.notes[i].IsTodo = 1
		}
	}
	fake.mu.Unlock()

	notebooks := &exploreNode{id: "joplin:notebooks", provider: "joplin",
		kind: exploreCollection, label: "Notebooks", expandable: true}
	children, err := loadJoplinChildren(cfg, notebooks, "updated")
	if err != nil || len(children) != 1 || children[0].label != "Work" {
		t.Fatalf("notebooks: %v %+v", err, children)
	}
	workNode := children[0]
	children, err = loadJoplinChildren(cfg, workNode, "updated")
	if err != nil {
		t.Fatal(err)
	}
	var sawProject, sawOther bool
	for _, c := range children {
		sawProject = sawProject || c.label == "Project"
		sawOther = sawOther || c.label == "Other"
	}
	if !sawProject || !sawOther {
		t.Errorf("Work children missing project/other: %+v", children)
	}
	todos := &exploreNode{id: "joplin:todos", provider: "joplin",
		kind: exploreCollection, label: "Todos", expandable: true}
	children, err = loadJoplinChildren(cfg, todos, "updated")
	if err != nil || len(children) != 1 || children[0].label != "Task" {
		t.Fatalf("todos: %v %+v", err, children)
	}
	nodes, err := searchJoplinNodes(cfg, "Plan", "updated")
	if err != nil || len(nodes) != 1 || !strings.Contains(nodes[0].detail, "Work/Project") {
		t.Fatalf("search: %v %+v", err, nodes)
	}
	md, err := loadJoplinDocument(cfg, note.ID, "Joplin/Notebooks/Work/Project")
	if err != nil {
		t.Fatal(err)
	}
	if md.localPath != joplinNoteURI(note.ID) || md.joplinNotebook != "Work/Project" ||
		!strings.HasPrefix(md.Body, "# Plan") {
		t.Errorf("document: %+v", md)
	}
	// Anonymous shell: no Joplin.
	anon := cfg
	anon.ShellAnonymous = true
	if joplinConfigured(anon) || notesBackendJoplin(anon) {
		t.Error("anonymous shell must not get Joplin")
	}
}

func TestJoplinZoggNotesLifecycle(t *testing.T) {
	fake, cfg := newFakeJoplin(t)
	ctx := context.Background()
	client := newJoplinClient(cfg)
	id := noteIdentity{kind: noteSourceWeb, source: "https://example.com/page?x=1"}
	saved, err := saveZoggNote(ctx, cfg, client, joplinSaveRequest{
		identity: id, title: "Example", userBody: "my note",
		sourceBody: "# Example\n\nSource.", sourceHash: "hash1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.exists || saved.noteID == "" {
		t.Fatal("note not created")
	}
	fake.mu.Lock()
	var stored *joplinNote
	for i := range fake.notes {
		if fake.notes[i].ID == saved.noteID {
			stored = &fake.notes[i]
		}
	}
	folders := append([]joplinFolder(nil), fake.folders...)
	resources := append([]joplinResource(nil), fake.resources...)
	fake.mu.Unlock()
	if stored == nil || stored.SourceURL != id.source {
		t.Fatalf("stored note: %+v", stored)
	}
	meta, userBody := parseZoggNoteMetadata(stored.Body)
	if meta == nil || userBody != "my note" || meta.SnapshotID == "" {
		t.Errorf("metadata/user body: %+v %q", meta, userBody)
	}
	if len(resources) != 1 || resources[0].ID != meta.SnapshotID {
		t.Errorf("snapshot resource: %+v", resources)
	}
	names := joplinNotebookNames(folders)
	if names[stored.ParentID] != "Zogg/Notes" {
		t.Errorf("notebook = %q", names[stored.ParentID])
	}
	// Lookup finds it (cache), and after cache loss (scan).
	found, err := findZoggNote(ctx, cfg, client, id)
	if err != nil || !found.exists || found.body != "my note" {
		t.Fatalf("find: %v %+v", err, found)
	}
	_ = os.Remove(joplinCachePath(cfg))
	found, err = findZoggNote(ctx, cfg, client, id)
	if err != nil || !found.exists {
		t.Fatalf("find after cache loss: %v %+v", err, found)
	}
	// Changed elsewhere -> conflict, no overwrite.
	_, err = client.updateNote(ctx, saved.noteID,
		map[string]any{"body": formatZoggNoteBody("remote edit", meta)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = saveZoggNote(ctx, cfg, client, joplinSaveRequest{
		identity: id, title: "Example", userBody: "local edit",
		sourceBody: "# Example", sourceHash: "hash1",
		noteID: saved.noteID, expectedUpdate: saved.updated, meta: meta,
	})
	if err == nil || !strings.Contains(err.Error(), "changed elsewhere") {
		t.Fatalf("want conflict, got %v", err)
	}
	// Outbox round trip.
	if err := writeJoplinOutbox(cfg, joplinOutboxEntry{
		Kind: "web", Source: id.source, Title: "Example", Body: "draft",
	}); err != nil {
		t.Fatal(err)
	}
	if out := readJoplinOutbox(cfg, id); out == nil || out.Body != "draft" {
		t.Errorf("outbox: %+v", out)
	}
	clearJoplinOutbox(cfg, id)
	if readJoplinOutbox(cfg, id) != nil {
		t.Error("outbox not cleared")
	}
	// Trash is explicit deletion.
	if err := client.trashNote(ctx, saved.noteID); err != nil {
		t.Fatal(err)
	}
	note, err := client.note(ctx, saved.noteID)
	if err != nil || note.DeletedTime == 0 {
		t.Errorf("trash: %v %+v", err, note)
	}
}

func TestJoplinSessionStop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	state := sessionState{Version: 1, Index: 0, Stops: []sessionStop{{
		Path: "joplin://note/abc", Note: "Plan", Title: "Plan",
		Context: "Joplin/Recent",
	}}}
	data, _ := json.Marshal(state)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := loadSession(path)
	if loaded == nil || len(loaded.Stops) != 1 ||
		loaded.Stops[0].Context != "Joplin/Recent" {
		t.Fatalf("session: %+v", loaded)
	}
}

func TestExploreKeysFilterSearchSort(t *testing.T) {
	m := renderTocPager(t, "# Title\n\nText.\n", 200, 40)
	_ = m.switchNavTab(navTabExplore)
	root := m.explore.roots[0]
	children, _ := loadExploreChildren(m.common.cfg, root, "name", "updated", false, false)
	m.onExploreChildren(exploreChildrenMsg{nodeID: root.id, children: children})
	// Filter input.
	if _, ok := m.exploreKey(tea.KeyPressMsg{Text: "/"}); !ok {
		t.Fatal("/ not consumed")
	}
	m.exploreKey(tea.KeyPressMsg{Text: "doc"})
	if m.explore.filter != "doc" {
		t.Errorf("filter = %q", m.explore.filter)
	}
	m.exploreKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.explore.inputMode != exploreInputNone {
		t.Error("filter input still open")
	}
	// Sort toggle.
	m.exploreKey(tea.KeyPressMsg{Text: "s"})
	if m.explore.sortFiles != "updated" {
		t.Errorf("sort = %q", m.explore.sortFiles)
	}
	// Search input opens.
	m.exploreKey(tea.KeyPressMsg{Text: "?"})
	if m.explore.inputMode != exploreInputSearch {
		t.Error("search input not open")
	}
	m.exploreKey(tea.KeyPressMsg{Code: tea.KeyEscape})
}

func TestJoplinSelfNoteProvenanceAndAttachments(t *testing.T) {
	fake, cfg := newFakeJoplin(t)
	ctx := context.Background()
	client := newJoplinClient(cfg)
	id := noteIdentity{kind: noteSourceWeb, source: "https://example.com/a"}
	saved, err := saveZoggNote(ctx, cfg, client, joplinSaveRequest{
		identity: id, title: "A", userBody: "note",
		sourceBody: "# A", sourceHash: "h1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Editing the zogg note itself must not rewrite its
	// provenance to joplin://note/<self> or snapshot itself.
	self := noteIdentity{kind: noteSourceJoplin, source: joplinNoteURI(saved.noteID)}
	again, err := saveZoggNote(ctx, cfg, client, joplinSaveRequest{
		identity: self, title: "A", userBody: "note v2",
		sourceBody: "note v2", sourceHash: "selfhash",
		noteID: saved.noteID, expectedUpdate: saved.updated, meta: saved.meta,
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.meta.Source != id.source || again.meta.Kind != "web" ||
		again.meta.SourceHash != "h1" {
		t.Errorf("provenance rewritten: %+v", again.meta)
	}
	fake.mu.Lock()
	nres := len(fake.resources)
	fake.mu.Unlock()
	if nres != 1 {
		t.Errorf("self-edit created a snapshot: %d resources", nres)
	}
	// Attachments collection under the note.
	node := &exploreNode{id: "joplin:note:" + saved.noteID, provider: "joplin",
		kind: exploreNote, joplinID: saved.noteID, expandable: true}
	children, err := loadJoplinChildren(cfg, node, "updated")
	if err != nil || len(children) != 1 || children[0].label != "Attachments" ||
		len(children[0].children) != 1 {
		t.Fatalf("attachments collection: %v %+v", err, children)
	}
}

func TestExploreInputTypingOwnsKeyboard(t *testing.T) {
	m := renderTocPager(t, "# Title\n\nText.\n", 200, 40)
	_ = m.switchNavTab(navTabExplore)
	m.exploreKey(tea.KeyPressMsg{Text: "?"})
	for _, r := range "beta mM[" {
		m, _ = m.update(tea.KeyPressMsg{Text: string(r)})
	}
	if m.explore.input != "beta mM[" {
		t.Errorf("search input = %q, want typed text", m.explore.input)
	}
	if m.navTab != navTabExplore {
		t.Errorf("typing switched tab to %v", m.navTab)
	}
}

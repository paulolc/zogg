package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Joplin provider for EXPLORE (design B34): Notebooks and
// Tags trees plus Recent/Todos/Search/Conflicts/Trash
// virtual collections, all through the Data API.

func joplinNoteNode(note joplinNote, context string, notebooks map[string]string) *exploreNode {
	n := note
	badges := []string{}
	if n.IsTodo != 0 {
		if n.TodoCompleted > 0 {
			badges = append(badges, "☑")
		} else {
			badges = append(badges, "☐")
		}
	}
	if n.IsConflict != 0 || n.ConflictOriginalID != "" {
		badges = append(badges, "⚠ conflict")
	}
	if n.DeletedTime > 0 {
		badges = append(badges, "🗑")
	}
	if n.EncryptionApplied != 0 {
		badges = append(badges, "🔒")
	}
	if strings.Contains(n.Body, ":/") {
		badges = append(badges, "📎")
	}
	notebook := notebooks[n.ParentID]
	detailParts := []string{}
	if notebook != "" {
		detailParts = append(detailParts, notebook)
	}
	if d := joplinTimeLabel(n.updated()); d != "" {
		detailParts = append(detailParts, d)
	}
	detailParts = append(detailParts, badges...)
	title := strings.TrimSpace(n.Title)
	if title == "" {
		title = "(untitled)"
	}
	return &exploreNode{
		id: "joplin:note:" + n.ID, provider: "joplin", kind: exploreNote,
		label: title, detail: strings.Join(detailParts, " · "),
		joplinID: n.ID, context: context, expandable: true,
		updated: n.updated(), note: &n, notebook: notebook,
	}
}

func joplinNotebookNames(folders []joplinFolder) map[string]string {
	byID := map[string]joplinFolder{}
	for _, f := range folders {
		byID[f.ID] = f
	}
	names := map[string]string{}
	var nameOf func(id string, depth int) string
	nameOf = func(id string, depth int) string {
		if depth > 32 {
			return ""
		}
		f, ok := byID[id]
		if !ok {
			return ""
		}
		if f.ParentID == "" {
			return f.Title
		}
		parent := nameOf(f.ParentID, depth+1)
		if parent == "" {
			return f.Title
		}
		return parent + "/" + f.Title
	}
	for _, f := range folders {
		names[f.ID] = nameOf(f.ID, 0)
	}
	return names
}

func loadJoplinChildren(cfg Config, n *exploreNode, sortMode string) ([]*exploreNode, error) {
	ctx := context.Background()
	client := newJoplinClient(cfg)
	switch {
	case n.id == "joplin:notebooks":
		folders, err := client.folders(ctx)
		if err != nil {
			return nil, err
		}
		return notebookTreeNodes(folders, ""), nil
	case n.kind == exploreNotebook:
		folders, err := client.folders(ctx)
		if err != nil {
			return nil, err
		}
		names := joplinNotebookNames(folders)
		children := notebookTreeNodes(folders, n.joplinID)
		notes, err := client.folderNotes(ctx, n.joplinID)
		if err != nil {
			return nil, err
		}
		sortJoplinNotes(notes, sortMode)
		for _, note := range notes {
			if note.DeletedTime > 0 {
				continue
			}
			children = append(children, joplinNoteNode(note,
				"Joplin/Notebooks/"+names[n.joplinID], names))
		}
		return children, nil
	case n.id == "joplin:tags":
		tags, err := client.tags(ctx)
		if err != nil {
			return nil, err
		}
		var nodes []*exploreNode
		for _, t := range tags {
			nodes = append(nodes, &exploreNode{
				id: "joplin:tag:" + t.ID, provider: "joplin",
				kind: exploreTag, label: t.Title, joplinID: t.ID,
				context: "Joplin/Tags/" + t.Title, expandable: true,
			})
		}
		return nodes, nil
	case n.kind == exploreTag:
		folders, _ := client.folders(ctx)
		names := joplinNotebookNames(folders)
		notes, err := client.tagNotes(ctx, n.joplinID)
		if err != nil {
			return nil, err
		}
		sortJoplinNotes(notes, sortMode)
		var nodes []*exploreNode
		for _, note := range notes {
			if note.DeletedTime == 0 {
				nodes = append(nodes, joplinNoteNode(note, n.context, names))
			}
		}
		return nodes, nil
	case n.id == "joplin:recent":
		return joplinCollectionNodes(ctx, client, "Joplin/Recent", sortMode,
			func(notes []joplinNote) []joplinNote {
				out := notes[:0]
				for _, note := range notes {
					if note.DeletedTime == 0 {
						out = append(out, note)
					}
				}
				if len(out) > 100 {
					out = out[:100]
				}
				return out
			})
	case n.id == "joplin:todos":
		return joplinCollectionNodes(ctx, client, "Joplin/Todos", sortMode,
			func(notes []joplinNote) []joplinNote {
				var out []joplinNote
				for _, note := range notes {
					if note.IsTodo != 0 && note.DeletedTime == 0 {
						out = append(out, note)
					}
				}
				return out
			})
	case n.id == "joplin:conflicts":
		return joplinCollectionNodes(ctx, client, "Joplin/Conflicts", sortMode,
			func(notes []joplinNote) []joplinNote {
				var out []joplinNote
				for _, note := range notes {
					if note.IsConflict != 0 || note.ConflictOriginalID != "" {
						out = append(out, note)
					}
				}
				return out
			})
	case n.id == "joplin:trash":
		return joplinCollectionNodes(ctx, client, "Joplin/Trash", sortMode,
			func(notes []joplinNote) []joplinNote {
				var out []joplinNote
				for _, note := range notes {
					if note.DeletedTime > 0 {
						out = append(out, note)
					}
				}
				return out
			})
	case n.id == "joplin:search":
		return []*exploreNode{{
			id: "joplin:search:hint", provider: "joplin",
			kind:  exploreInfo,
			label: "Press ? and type a Joplin query",
		}}, nil
	case n.kind == exploreNote:
		resources, err := client.noteResources(ctx, n.joplinID)
		if err != nil {
			return nil, err
		}
		if len(resources) == 0 {
			return []*exploreNode{{
				id: n.id + ":no-attachments", provider: "joplin",
				kind: exploreInfo, label: "No attachments",
			}}, nil
		}
		var nodes []*exploreNode
		for _, r := range resources {
			res := r
			nodes = append(nodes, &exploreNode{
				id: "joplin:resource:" + r.ID, provider: "joplin",
				kind: exploreAttachment, label: r.displayName(),
				detail:   strings.TrimSpace(r.Mime + " · " + humanSize(r.Size)),
				joplinID: r.ID, context: n.context,
				resource: &res, updated: r.UpdatedTime,
			})
		}
		// Design B34: attachments live in an expandable
		// Attachments collection under the note.
		return []*exploreNode{{
			id: "joplin:attachments:" + n.joplinID, provider: "joplin",
			kind: exploreCollection, label: "Attachments",
			detail:   fmt.Sprintf("%d", len(resources)),
			joplinID: n.joplinID, context: n.context,
			expandable: true, loaded: true, children: nodes,
		}}, nil
	}
	return nil, fmt.Errorf("unknown Joplin collection")
}

func notebookTreeNodes(folders []joplinFolder, parentID string) []*exploreNode {
	names := joplinNotebookNames(folders)
	var nodes []*exploreNode
	for _, f := range folders {
		if f.ParentID != parentID {
			continue
		}
		nodes = append(nodes, &exploreNode{
			id: "joplin:folder:" + f.ID, provider: "joplin",
			kind: exploreNotebook, label: f.Title, joplinID: f.ID,
			context:    "Joplin/Notebooks/" + names[f.ID],
			expandable: true, updated: f.UpdatedTime,
		})
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		return strings.ToLower(nodes[i].label) < strings.ToLower(nodes[j].label)
	})
	return nodes
}

func joplinCollectionNodes(ctx context.Context, client *joplinClient, contextLabel, sortMode string,
	filter func([]joplinNote) []joplinNote) ([]*exploreNode, error) {
	folders, _ := client.folders(ctx)
	names := joplinNotebookNames(folders)
	notes, err := client.notes(ctx, "user_updated_time", 0)
	if err != nil {
		return nil, err
	}
	notes = filter(notes)
	sortJoplinNotes(notes, sortMode)
	var nodes []*exploreNode
	for _, note := range notes {
		nodes = append(nodes, joplinNoteNode(note, contextLabel, names))
	}
	if len(nodes) == 0 {
		nodes = append(nodes, &exploreNode{
			id: "joplin:empty:" + contextLabel, provider: "joplin",
			kind: exploreInfo, label: "(empty)",
		})
	}
	return nodes, nil
}

func searchJoplinNodes(cfg Config, query, sortMode string) ([]*exploreNode, error) {
	ctx := context.Background()
	client := newJoplinClient(cfg)
	folders, _ := client.folders(ctx)
	names := joplinNotebookNames(folders)
	notes, err := client.search(ctx, query)
	if err != nil {
		return nil, err
	}
	// Search rank is Joplin's; only re-sort when the user
	// chose a non-default order.
	if sortMode != "updated" {
		sortJoplinNotes(notes, sortMode)
	}
	var nodes []*exploreNode
	for _, note := range notes {
		if note.DeletedTime > 0 {
			continue
		}
		node := joplinNoteNode(note, "Joplin/Search/"+query, names)
		if snippet := joplinSnippet(note.Body, query); snippet != "" {
			if node.detail != "" {
				node.detail += " · "
			}
			node.detail += snippet
		}
		if node.note != nil {
			node.note.Body = "" // do not retain bodies in the tree
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func joplinSnippet(body, query string) string {
	text := strings.Join(strings.Fields(body), " ")
	if text == "" {
		return ""
	}
	// First plain word of the query, ignoring Joplin
	// operators like tag: or notebook:.
	term := ""
	for _, w := range strings.Fields(query) {
		if !strings.Contains(w, ":") {
			term = strings.Trim(w, "\"'")
			break
		}
	}
	if term != "" {
		if idx := strings.Index(strings.ToLower(text), strings.ToLower(term)); idx >= 0 {
			start := max(0, idx-40)
			end := min(len(text), idx+80)
			s := text[start:end]
			if start > 0 {
				s = "…" + s
			}
			if end < len(text) {
				s += "…"
			}
			return s
		}
	}
	if len(text) > 100 {
		return text[:100] + "…"
	}
	return text
}

// loadJoplinDocument fetches a note and builds the pager
// document: title as heading, hidden zogg metadata
// stripped, attachments attached for page info.
func loadJoplinDocument(cfg Config, id, contextLabel string) (*markdown, error) {
	ctx := context.Background()
	client := newJoplinClient(cfg)
	note, err := client.note(ctx, id)
	if err != nil {
		return nil, err
	}
	resources, _ := client.noteResources(ctx, id)
	folders, _ := client.folders(ctx)
	names := joplinNotebookNames(folders)
	notebook := names[note.ParentID]
	meta, userBody := parseZoggNoteMetadata(note.Body)
	isZogg := meta != nil || notebook == "Zogg/Notes"
	body := userBody
	title := strings.TrimSpace(note.Title)
	if title == "" {
		title = "(untitled)"
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "# ") {
		body = "# " + title + "\n\n" + body
	}
	md := &markdown{
		localPath:         joplinNoteURI(id),
		Note:              title,
		Body:              body,
		Modtime:           time.UnixMilli(note.updated()),
		joplinID:          id,
		joplinContext:     contextLabel,
		joplinNotebook:    notebook,
		joplinUpdated:     note.updated(),
		joplinSourceURL:   note.SourceURL,
		joplinAttachments: resources,
		joplinIsZoggNote:  isZogg,
	}
	return md, nil
}

func loadJoplinPreview(cfg Config, n *exploreNode) (*markdown, error) {
	switch n.kind {
	case exploreNote:
		return loadJoplinDocument(cfg, n.joplinID, n.context)
	case exploreAttachment:
		if n.resource != nil && n.resource.isImage() {
			body := fmt.Sprintf("# %s\n\n![%s](:/%s)\n\n%s · %s\n",
				n.label, n.label, n.joplinID,
				n.resource.Mime, humanSize(n.resource.Size))
			return &markdown{
				localPath: "joplin://resource/" + n.joplinID,
				Note:      n.label, Body: body,
				joplinID: n.joplinID,
			}, nil
		}
		detail := n.detail
		body := fmt.Sprintf("# %s\n\nAttachment. Enter downloads it.\n\n%s\n", n.label, detail)
		return &markdown{
			localPath: "joplin://resource/" + n.joplinID,
			Note:      n.label, Body: body, joplinID: n.joplinID,
		}, nil
	default:
		body := "# " + n.label + "\n"
		if n.context != "" {
			body += "\n" + n.context + "\n"
		}
		body += "\nEnter expands; move to a note to preview it. Press ? for Joplin search.\n"
		return &markdown{Note: n.label, Body: body}, nil
	}
}

// downloadExploreAttachment saves a non-image attachment
// under ~/Downloads (never an OS opener hand-off).
func (m *pagerModel) downloadExploreAttachment(n *exploreNode) tea.Cmd {
	cfg := m.common.cfg
	id := n.joplinID
	name := n.label
	if n.resource != nil && n.resource.Filename != "" {
		name = n.resource.Filename
	}
	return func() tea.Msg {
		client := newJoplinClient(cfg)
		data, err := client.resourceFile(context.Background(), id)
		if err != nil {
			return exploreDownloadMsg{name: name, err: err}
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return exploreDownloadMsg{name: name, err: err}
		}
		dir := filepath.Join(home, "Downloads")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return exploreDownloadMsg{name: name, err: err}
		}
		path := filepath.Join(dir, filepath.Base(name))
		for i := 1; ; i++ {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				break
			}
			ext := filepath.Ext(name)
			path = filepath.Join(dir,
				fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(filepath.Base(name), ext), i, ext))
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return exploreDownloadMsg{name: name, err: err}
		}
		return exploreDownloadMsg{name: name, path: path}
	}
}

func (m *pagerModel) onExploreDownload(msg exploreDownloadMsg) tea.Cmd {
	if msg.err != nil {
		m.explore.status = "Download failed: " + msg.err.Error()
	} else {
		m.explore.status = "Downloaded to " + msg.path
	}
	return nil
}

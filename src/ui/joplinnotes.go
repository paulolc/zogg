package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Joplin-backed zogg notes (design B34 items 13–19): when
// Joplin is configured, newly created zogg notes live in
// Joplin's Zogg/Notes notebook instead of the filesystem
// store. Existing filesystem notes still open locally;
// migration is explicit, never automatic. The sidepanel
// editor shows only user text; provenance rides in a
// hidden metadata block, and the source snapshot is a
// Markdown resource attached to the note.

// zoggSnapshotMeta is one pinned snapshot version of a
// Joplin docnote (design B41): full hash, resource, and
// the snapshot Markdown form's converter version.
type zoggSnapshotMeta struct {
	Hash       string `json:"hash"`
	ResourceID string `json:"resource_id"`
	Converter  string `json:"converter,omitempty"`
}

type zoggNoteMeta struct {
	Version    int      `json:"version"`
	Kind       string   `json:"kind"` // web|file|joplin
	Source     string   `json:"source"`
	SourceHash string   `json:"source_hash,omitempty"`
	SnapshotID string   `json:"snapshot_id,omitempty"`
	History    []string `json:"history,omitempty"` // hash@rfc3339
	// Snapshots is the content-addressed snapshot set
	// (B41), deduplicated by hash, old versions retained
	// while referenced. SnapshotID/SourceHash name the
	// latest, for pre-B41 readers.
	Snapshots []zoggSnapshotMeta `json:"snapshots,omitempty"`
	Created   string             `json:"created,omitempty"`
	Updated   string             `json:"updated,omitempty"`
}

var zoggMetaRe = regexp.MustCompile(`(?s)\n*<!-- zogg-note:v1 (\{.*?\}) -->\s*$`)

// The snapshot reference (v2.12.2): Joplin associates a
// resource with a note only when the body carries a
// recognisable :/<id> link; the metadata ID alone left
// the snapshot unlisted in the note's resources. The
// link rides in an HTML comment so it never renders,
// and parse strips it with the metadata.
var zoggSnapshotRe = regexp.MustCompile(
	`\n*<!-- zogg-snapshot:( \[snapshot\]\(:/[^)]+\))+ -->\s*$`)

func parseZoggNoteMetadata(body string) (*zoggNoteMeta, string) {
	m := zoggMetaRe.FindStringSubmatchIndex(body)
	if m == nil {
		return nil, body
	}
	var meta zoggNoteMeta
	if err := json.Unmarshal([]byte(body[m[2]:m[3]]), &meta); err != nil {
		return nil, body
	}
	user := strings.TrimRight(body[:m[0]], "\n")
	user = strings.TrimRight(zoggSnapshotRe.ReplaceAllString(user, ""), "\n")
	return &meta, user
}

func formatZoggNoteBody(userBody string, meta *zoggNoteMeta) string {
	data, _ := json.Marshal(meta)
	out := strings.TrimRight(userBody, "\n")
	ids := []string{}
	seen := map[string]bool{}
	for _, snap := range meta.Snapshots {
		if snap.ResourceID != "" && !seen[snap.ResourceID] {
			seen[snap.ResourceID] = true
			ids = append(ids, snap.ResourceID)
		}
	}
	if meta.SnapshotID != "" && !seen[meta.SnapshotID] {
		ids = append(ids, meta.SnapshotID)
	}
	if len(ids) > 0 {
		out += "\n\n<!-- zogg-snapshot:"
		for _, id := range ids {
			out += " [snapshot](:/" + id + ")"
		}
		out += " -->"
	}
	return out + "\n\n<!-- zogg-note:v1 " + string(data) + " -->\n"
}

func identityKindName(kind noteSourceKind) string {
	switch kind {
	case noteSourceWeb:
		return "web"
	case noteSourceJoplin:
		return "joplin"
	default:
		return "file"
	}
}

func identityKey(id noteIdentity) string {
	sum := sha256.Sum256([]byte(identityKindName(id.kind) + "\x00" + id.source))
	return hex.EncodeToString(sum[:])
}

// notesBackendJoplin reports whether new notes go to
// Joplin: backend auto/joplin with Joplin configured, or
// backend joplin explicitly (outbox when unreachable).
func notesBackendJoplin(cfg Config) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.NotesBackend)) {
	case "filesystem":
		return false
	case "joplin":
		return !cfg.ShellAnonymous
	default: // auto
		return joplinConfigured(cfg)
	}
}

// --- local cache + outbox ---

type joplinNoteCacheEntry struct {
	NoteID     string `json:"note_id"`
	SourceHash string `json:"source_hash,omitempty"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	Updated    int64  `json:"updated,omitempty"`
}

func joplinCachePath(cfg Config) string {
	dir := joplinStateDir(cfg)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "notes-cache.json")
}

func loadJoplinCache(cfg Config) map[string]joplinNoteCacheEntry {
	out := map[string]joplinNoteCacheEntry{}
	path := joplinCachePath(cfg)
	if path == "" {
		return out
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out)
	return out
}

func saveJoplinCache(cfg Config, cache map[string]joplinNoteCacheEntry) {
	path := joplinCachePath(cfg)
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	}
}

type joplinOutboxEntry struct {
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	SourceBody string `json:"source_body,omitempty"`
	SourceHash string `json:"source_hash,omitempty"`
	NoteID     string `json:"note_id,omitempty"`
	Updated    string `json:"updated"`
}

func joplinOutboxPath(cfg Config, id noteIdentity) string {
	dir := joplinStateDir(cfg)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "outbox", identityKey(id)+".json")
}

func writeJoplinOutbox(cfg Config, e joplinOutboxEntry) error {
	id := noteIdentity{source: e.Source}
	switch e.Kind {
	case "web":
		id.kind = noteSourceWeb
	case "joplin":
		id.kind = noteSourceJoplin
	default:
		id.kind = noteSourceFile
	}
	path := joplinOutboxPath(cfg, id)
	if path == "" {
		return fmt.Errorf("no Joplin state directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	e.Updated = time.Now().Format(time.RFC3339)
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJoplinOutbox(cfg Config, id noteIdentity) *joplinOutboxEntry {
	path := joplinOutboxPath(cfg, id)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var e joplinOutboxEntry
	if json.Unmarshal(data, &e) != nil {
		return nil
	}
	return &e
}

func clearJoplinOutbox(cfg Config, id noteIdentity) {
	if path := joplinOutboxPath(cfg, id); path != "" {
		_ = os.Remove(path)
	}
}

// --- Joplin-side operations ---

func ensureZoggNotesFolder(ctx context.Context, client *joplinClient) (string, error) {
	folders, err := client.folders(ctx)
	if err != nil {
		return "", err
	}
	var zoggID string
	for _, f := range folders {
		if f.ParentID == "" && f.Title == "Zogg" {
			zoggID = f.ID
		}
	}
	if zoggID == "" {
		f, err := client.createFolder(ctx, "Zogg", "")
		if err != nil {
			return "", err
		}
		zoggID = f.ID
	}
	for _, f := range folders {
		if f.ParentID == zoggID && f.Title == "Notes" {
			return f.ID, nil
		}
	}
	f, err := client.createFolder(ctx, "Notes", zoggID)
	if err != nil {
		return "", err
	}
	return f.ID, nil
}

func ensureZoggTag(ctx context.Context, client *joplinClient) (string, error) {
	tags, err := client.tags(ctx)
	if err != nil {
		return "", err
	}
	for _, t := range tags {
		if t.Title == "zogg-note" {
			return t.ID, nil
		}
	}
	t, err := client.createTag(ctx, "zogg-note")
	return t.ID, err
}

type joplinNoteFound struct {
	noteID  string
	body    string // user text only
	meta    *zoggNoteMeta
	updated int64
	exists  bool
}

// findZoggNote locates the zogg note for an identity:
// cache first, then a scan of tagged notes (which also
// rebuilds the cache).
func findZoggNote(ctx context.Context, cfg Config, client *joplinClient, id noteIdentity) (*joplinNoteFound, error) {
	cache := loadJoplinCache(cfg)
	if entry, ok := cache[identityKey(id)]; ok && entry.NoteID != "" {
		note, err := client.note(ctx, entry.NoteID)
		if err == nil && note.DeletedTime == 0 {
			meta, userBody := parseZoggNoteMetadata(note.Body)
			if meta != nil && meta.Source == id.source &&
				meta.Kind == identityKindName(id.kind) {
				return &joplinNoteFound{
					noteID: note.ID, body: userBody, meta: meta,
					updated: note.updated(), exists: true,
				}, nil
			}
		}
	}
	// Scan the Zogg/Notes folder and the tag endpoint
	// directly (v2.12.2): tag:zogg-note search returned
	// empty minutes after creation — search indexing
	// lag must not hide a just-created note from lookup
	// or cache rebuild.
	notes, err := scanZoggNotes(ctx, client)
	if err != nil {
		return nil, err
	}
	var found *joplinNoteFound
	changed := false
	for _, note := range notes {
		if note.DeletedTime > 0 {
			continue
		}
		meta, userBody := parseZoggNoteMetadata(note.Body)
		if meta == nil {
			continue
		}
		key := identityKey(noteIdentity{
			kind:   kindFromName(meta.Kind),
			source: meta.Source,
		})
		cache[key] = joplinNoteCacheEntry{
			NoteID: note.ID, SourceHash: meta.SourceHash,
			SnapshotID: meta.SnapshotID, Updated: note.updated(),
		}
		changed = true
		if meta.Source == id.source && meta.Kind == identityKindName(id.kind) {
			found = &joplinNoteFound{
				noteID: note.ID, body: userBody, meta: meta,
				updated: note.updated(), exists: true,
			}
		}
	}
	if changed {
		saveJoplinCache(cfg, cache)
	}
	if found != nil {
		return found, nil
	}
	return &joplinNoteFound{}, nil
}

// scanZoggNotes lists zogg notes from the Zogg/Notes
// folder and the zogg-note tag endpoint, bodies
// included, deduplicated by note ID. Neither source
// creates anything; a missing folder/tag scans empty.
func scanZoggNotes(ctx context.Context, client *joplinClient) ([]joplinNote, error) {
	seen := map[string]bool{}
	var out []joplinNote
	add := func(notes []joplinNote) {
		for _, n := range notes {
			if !seen[n.ID] {
				seen[n.ID] = true
				out = append(out, n)
			}
		}
	}
	folders, err := client.folders(ctx)
	if err != nil {
		return nil, err
	}
	var zoggID, notesID string
	for _, f := range folders {
		if f.ParentID == "" && f.Title == "Zogg" {
			zoggID = f.ID
		}
	}
	for _, f := range folders {
		if f.ParentID == zoggID && zoggID != "" && f.Title == "Notes" {
			notesID = f.ID
		}
	}
	if notesID != "" {
		notes, err := client.folderNotesWithBody(ctx, notesID)
		if err != nil {
			return nil, err
		}
		add(notes)
	}
	tags, err := client.tags(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		if t.Title == "zogg-note" {
			notes, err := client.tagNotesWithBody(ctx, t.ID)
			if err != nil {
				return nil, err
			}
			add(notes)
		}
	}
	return out, nil
}

func kindFromName(name string) noteSourceKind {
	switch name {
	case "web":
		return noteSourceWeb
	case "joplin":
		return noteSourceJoplin
	default:
		return noteSourceFile
	}
}

type joplinConflictError struct {
	remoteBody    string
	remoteUpdated int64
	remoteMeta    *zoggNoteMeta
}

func (e *joplinConflictError) Error() string {
	return "Joplin note changed elsewhere"
}

type joplinSaveRequest struct {
	identity       noteIdentity
	title          string
	userBody       string
	sourceBody     string
	sourceHash     string
	noteID         string // existing note, "" to create
	expectedUpdate int64  // conflict check baseline, 0 = none
	meta           *zoggNoteMeta
	force          bool
}

// saveZoggNote creates or updates the zogg note, ensuring
// folder/tag/snapshot. A changed-elsewhere note returns
// *joplinConflictError instead of overwriting.
func saveZoggNote(ctx context.Context, cfg Config, client *joplinClient, req joplinSaveRequest) (*joplinNoteFound, error) {
	meta := req.meta
	if meta != nil {
		cp := *meta
		meta = &cp
	}
	// Editing a zogg note directly (current document is the
	// note itself): identity is joplin://note/<self>, but the
	// stored provenance still names the original source.
	// Preserve it, and do not snapshot the note into itself.
	preserveProvenance := meta != nil && meta.Source != "" &&
		(meta.Source != req.identity.source ||
			meta.Kind != identityKindName(req.identity.kind))
	if meta == nil {
		meta = &zoggNoteMeta{
			Version: 1, Kind: identityKindName(req.identity.kind),
			Source:  req.identity.source,
			Created: time.Now().Format(time.RFC3339),
		}
	}
	meta.Version = 1
	if !preserveProvenance {
		meta.Kind = identityKindName(req.identity.kind)
		meta.Source = req.identity.source
	}
	meta.Updated = time.Now().Format(time.RFC3339)
	if meta.Created == "" {
		meta.Created = meta.Updated
	}

	noteID := req.noteID
	if noteID != "" && !req.force && req.expectedUpdate > 0 {
		current, err := client.note(ctx, noteID)
		if err != nil {
			return nil, err
		}
		if current.updated() != req.expectedUpdate {
			remoteMeta, remoteBody := parseZoggNoteMetadata(current.Body)
			if remoteBody != req.userBody {
				return nil, &joplinConflictError{
					remoteBody: remoteBody, remoteUpdated: current.updated(),
					remoteMeta: remoteMeta,
				}
			}
		}
		if meta.SnapshotID == "" {
			if rm, _ := parseZoggNoteMetadata(current.Body); rm != nil {
				meta.SnapshotID = rm.SnapshotID
				meta.Snapshots = rm.Snapshots
				meta.History = rm.History
				meta.Created = rm.Created
			}
		}
	}

	// Snapshot set (B41): a version already pinned is
	// reused by hash; a new version uploads a new
	// resource, old ones retained while referenced.
	if !preserveProvenance && req.sourceHash != "" {
		fullHash := strings.TrimPrefix(req.sourceHash, "sha256:")
		found := ""
		for _, snap := range meta.Snapshots {
			if strings.TrimPrefix(snap.Hash, "sha256:") == fullHash {
				found = snap.ResourceID
				break
			}
		}
		if found == "" && meta.SnapshotID != "" &&
			strings.TrimPrefix(meta.SourceHash, "sha256:") == fullHash {
			// Pre-B41 single snapshot of this version:
			// adopt it into the set.
			found = meta.SnapshotID
			meta.Snapshots = append(meta.Snapshots, zoggSnapshotMeta{
				Hash: fullHash, ResourceID: found,
				Converter: snapshotConverterVersion,
			})
		}
		if found == "" {
			res, err := client.uploadResource(ctx,
				"Source snapshot: "+req.title, "snapshot.md",
				[]byte(req.sourceBody))
			if err != nil {
				return nil, err
			}
			found = res.ID
			meta.Snapshots = append(meta.Snapshots, zoggSnapshotMeta{
				Hash: fullHash, ResourceID: found,
				Converter: snapshotConverterVersion,
			})
			meta.History = append(meta.History,
				req.sourceHash+"@"+time.Now().Format(time.RFC3339))
		}
		meta.SnapshotID = found
		meta.SourceHash = req.sourceHash
	}

	body := formatZoggNoteBody(req.userBody, meta)
	sourceURL := ""
	if preserveProvenance {
		if meta.Kind == "web" {
			sourceURL = meta.Source
		}
	} else if req.identity.kind == noteSourceWeb {
		sourceURL = req.identity.source
	}
	var saved joplinNote
	var err error
	if noteID == "" {
		folderID, err := ensureZoggNotesFolder(ctx, client)
		if err != nil {
			return nil, err
		}
		saved, err = client.createNote(ctx, req.title, body, folderID, sourceURL)
		if err != nil {
			return nil, err
		}
		noteID = saved.ID
		if tagID, err := ensureZoggTag(ctx, client); err == nil {
			_ = client.tagNote(ctx, tagID, noteID)
		}
	} else {
		fields := map[string]any{"title": req.title, "body": body}
		if sourceURL != "" {
			fields["source_url"] = sourceURL
		}
		saved, err = client.updateNote(ctx, noteID, fields)
		if err != nil {
			return nil, err
		}
	}
	cache := loadJoplinCache(cfg)
	cacheKey := identityKey(req.identity)
	if preserveProvenance {
		cacheKey = identityKey(noteIdentity{
			kind: kindFromName(meta.Kind), source: meta.Source})
	}
	cache[cacheKey] = joplinNoteCacheEntry{
		NoteID: noteID, SourceHash: meta.SourceHash,
		SnapshotID: meta.SnapshotID, Updated: saved.updated(),
	}
	saveJoplinCache(cfg, cache)
	clearJoplinOutbox(cfg, req.identity)
	return &joplinNoteFound{
		noteID: noteID, body: req.userBody, meta: meta,
		updated: saved.updated(), exists: true,
	}, nil
}

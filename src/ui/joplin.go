package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Joplin Data API client (design B34, v2.12.0). Zogg is
// only a client of a dedicated Joplin CLI profile running
// `joplin server start`: Joplin owns sync, conflicts,
// revisions, resources, trash and encryption. Zogg never
// writes the Dropbox sync folder or the profile database.

const joplinDefaultAPIURL = "http://127.0.0.1:41185"

const (
	joplinFolderFields   = "id,title,parent_id,created_time,updated_time,deleted_time"
	joplinNoteFields     = "id,title,body,parent_id,created_time,updated_time,user_created_time,user_updated_time,is_todo,todo_due,todo_completed,source_url,encryption_applied,deleted_time,is_conflict,conflict_original_id"
	joplinNoteListFields = "id,title,parent_id,created_time,updated_time,user_updated_time,is_todo,todo_due,todo_completed,source_url,encryption_applied,deleted_time,is_conflict,conflict_original_id"
	joplinTagFields      = "id,title,created_time,updated_time"
	joplinResourceFields = "id,title,mime,filename,file_extension,size,created_time,updated_time,encryption_applied"
)

type joplinFolder struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	ParentID    string `json:"parent_id"`
	CreatedTime int64  `json:"created_time"`
	UpdatedTime int64  `json:"updated_time"`
	DeletedTime int64  `json:"deleted_time"`
}

type joplinNote struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Body               string `json:"body"`
	ParentID           string `json:"parent_id"`
	CreatedTime        int64  `json:"created_time"`
	UpdatedTime        int64  `json:"updated_time"`
	UserCreatedTime    int64  `json:"user_created_time"`
	UserUpdatedTime    int64  `json:"user_updated_time"`
	IsTodo             int    `json:"is_todo"`
	TodoDue            int64  `json:"todo_due"`
	TodoCompleted      int64  `json:"todo_completed"`
	SourceURL          string `json:"source_url"`
	EncryptionApplied  int    `json:"encryption_applied"`
	DeletedTime        int64  `json:"deleted_time"`
	IsConflict         int    `json:"is_conflict"`
	ConflictOriginalID string `json:"conflict_original_id"`
}

func (n joplinNote) updated() int64 {
	if n.UserUpdatedTime > 0 {
		return n.UserUpdatedTime
	}
	return n.UpdatedTime
}

func (n joplinNote) created() int64 {
	if n.UserCreatedTime > 0 {
		return n.UserCreatedTime
	}
	return n.CreatedTime
}

type joplinTag struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	CreatedTime int64  `json:"created_time"`
	UpdatedTime int64  `json:"updated_time"`
}

type joplinResource struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Mime              string `json:"mime"`
	Filename          string `json:"filename"`
	FileExtension     string `json:"file_extension"`
	Size              int64  `json:"size"`
	CreatedTime       int64  `json:"created_time"`
	UpdatedTime       int64  `json:"updated_time"`
	EncryptionApplied int    `json:"encryption_applied"`
}

func (r joplinResource) displayName() string {
	if strings.TrimSpace(r.Title) != "" {
		return r.Title
	}
	if strings.TrimSpace(r.Filename) != "" {
		return r.Filename
	}
	return r.ID
}

func (r joplinResource) isImage() bool {
	return strings.HasPrefix(strings.ToLower(r.Mime), "image/") &&
		!strings.Contains(strings.ToLower(r.Mime), "svg")
}

type joplinClient struct {
	base  string
	token string
	http  *http.Client
}

func joplinBaseURL(cfg Config) string {
	base := strings.TrimSpace(cfg.JoplinAPIURL)
	if base == "" {
		base = joplinDefaultAPIURL
	}
	return strings.TrimRight(base, "/")
}

// joplinConfigured reports whether the Joplin provider is
// available: a token is configured and this is not the
// shared anonymous shell account, where another person's
// notes must never appear (design B34 item 12).
func joplinConfigured(cfg Config) bool {
	return !cfg.ShellAnonymous && strings.TrimSpace(cfg.JoplinToken) != ""
}

func newJoplinClient(cfg Config) *joplinClient {
	return &joplinClient{
		base:  joplinBaseURL(cfg),
		token: strings.TrimSpace(cfg.JoplinToken),
		http:  &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *joplinClient) request(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	if c == nil || c.token == "" {
		return fmt.Errorf("Joplin is not configured")
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("token", c.token)
	u := c.base + path + "?" + query.Encode()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Joplin API unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 240 {
			msg = msg[:240]
		}
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("Joplin API %s %s: %s", method, path, msg)
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("Joplin API %s %s: bad response: %w", method, path, err)
	}
	return nil
}

type joplinPage[T any] struct {
	Items   []T  `json:"items"`
	HasMore bool `json:"has_more"`
}

func joplinList[T any](ctx context.Context, c *joplinClient, path string, query url.Values, limit int) ([]T, error) {
	if query == nil {
		query = url.Values{}
	}
	if limit <= 0 {
		limit = 100
	}
	var out []T
	for page := 1; ; page++ {
		q := url.Values{}
		for k, vs := range query {
			q[k] = append([]string(nil), vs...)
		}
		q.Set("page", strconv.Itoa(page))
		q.Set("limit", strconv.Itoa(limit))
		var p joplinPage[T]
		if err := c.request(ctx, http.MethodGet, path, q, nil, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if !p.HasMore || len(p.Items) == 0 {
			return out, nil
		}
	}
}

func (c *joplinClient) ping(ctx context.Context) error {
	// /ping returns plain text "JoplinClipperServer".
	q := url.Values{"token": {c.token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/ping?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Joplin API unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Joplin API ping: %s", resp.Status)
	}
	return nil
}

func (c *joplinClient) folders(ctx context.Context) ([]joplinFolder, error) {
	q := url.Values{"fields": {joplinFolderFields}, "order_by": {"title"}, "order_dir": {"ASC"}}
	folders, err := joplinList[joplinFolder](ctx, c, "/folders", q, 100)
	if err != nil {
		return nil, err
	}
	out := folders[:0]
	for _, f := range folders {
		if f.DeletedTime == 0 {
			out = append(out, f)
		}
	}
	return out, nil
}

func (c *joplinClient) createFolder(ctx context.Context, title, parentID string) (joplinFolder, error) {
	var f joplinFolder
	err := c.request(ctx, http.MethodPost, "/folders", nil,
		map[string]any{"title": title, "parent_id": parentID}, &f)
	return f, err
}

func (c *joplinClient) folderNotes(ctx context.Context, folderID string) ([]joplinNote, error) {
	q := url.Values{"fields": {joplinNoteListFields}, "order_by": {"user_updated_time"}, "order_dir": {"DESC"}}
	return joplinList[joplinNote](ctx, c, "/folders/"+url.PathEscape(folderID)+"/notes", q, 100)
}

// folderNotesWithBody is folderNotes with bodies, for
// the zogg-note metadata scan (v2.12.2).
func (c *joplinClient) folderNotesWithBody(ctx context.Context, folderID string) ([]joplinNote, error) {
	q := url.Values{"fields": {joplinNoteFields}, "order_by": {"user_updated_time"}, "order_dir": {"DESC"}}
	return joplinList[joplinNote](ctx, c, "/folders/"+url.PathEscape(folderID)+"/notes", q, 100)
}

func (c *joplinClient) notes(ctx context.Context, orderBy string, limit int) ([]joplinNote, error) {
	q := url.Values{"fields": {joplinNoteListFields}}
	if orderBy != "" {
		q.Set("order_by", orderBy)
		q.Set("order_dir", "DESC")
	}
	if limit > 0 && limit <= 100 {
		q.Set("limit", strconv.Itoa(limit))
		var p joplinPage[joplinNote]
		err := c.request(ctx, http.MethodGet, "/notes", q, nil, &p)
		return p.Items, err
	}
	return joplinList[joplinNote](ctx, c, "/notes", q, 100)
}

func (c *joplinClient) note(ctx context.Context, id string) (joplinNote, error) {
	var n joplinNote
	q := url.Values{"fields": {joplinNoteFields}}
	err := c.request(ctx, http.MethodGet, "/notes/"+url.PathEscape(id), q, nil, &n)
	return n, err
}

func (c *joplinClient) createNote(ctx context.Context, title, body, parentID, sourceURL string) (joplinNote, error) {
	var n joplinNote
	payload := map[string]any{"title": title, "body": body, "parent_id": parentID}
	if sourceURL != "" {
		payload["source_url"] = sourceURL
	}
	err := c.request(ctx, http.MethodPost, "/notes", nil, payload, &n)
	return n, err
}

func (c *joplinClient) updateNote(ctx context.Context, id string, fields map[string]any) (joplinNote, error) {
	var n joplinNote
	err := c.request(ctx, http.MethodPut, "/notes/"+url.PathEscape(id), nil, fields, &n)
	return n, err
}

// trashNote moves a note to Joplin's trash by setting
// deleted_time, the same field Joplin's own clients set;
// it never hard-deletes through the API.
func (c *joplinClient) trashNote(ctx context.Context, id string) error {
	_, err := c.updateNote(ctx, id, map[string]any{
		"deleted_time": time.Now().UnixMilli(),
	})
	return err
}

func (c *joplinClient) tags(ctx context.Context) ([]joplinTag, error) {
	q := url.Values{"fields": {joplinTagFields}, "order_by": {"title"}, "order_dir": {"ASC"}}
	return joplinList[joplinTag](ctx, c, "/tags", q, 100)
}

func (c *joplinClient) tagNotes(ctx context.Context, tagID string) ([]joplinNote, error) {
	q := url.Values{"fields": {joplinNoteListFields}, "order_by": {"user_updated_time"}, "order_dir": {"DESC"}}
	return joplinList[joplinNote](ctx, c, "/tags/"+url.PathEscape(tagID)+"/notes", q, 100)
}

// tagNotesWithBody is tagNotes with bodies, for the
// zogg-note metadata scan (v2.12.2).
func (c *joplinClient) tagNotesWithBody(ctx context.Context, tagID string) ([]joplinNote, error) {
	q := url.Values{"fields": {joplinNoteFields}, "order_by": {"user_updated_time"}, "order_dir": {"DESC"}}
	return joplinList[joplinNote](ctx, c, "/tags/"+url.PathEscape(tagID)+"/notes", q, 100)
}

func (c *joplinClient) createTag(ctx context.Context, title string) (joplinTag, error) {
	var t joplinTag
	err := c.request(ctx, http.MethodPost, "/tags", nil, map[string]any{"title": title}, &t)
	return t, err
}

func (c *joplinClient) tagNote(ctx context.Context, tagID, noteID string) error {
	return c.request(ctx, http.MethodPost,
		"/tags/"+url.PathEscape(tagID)+"/notes", nil,
		map[string]any{"id": noteID}, nil)
}

func (c *joplinClient) search(ctx context.Context, query string) ([]joplinNote, error) {
	q := url.Values{
		"query": {query},
		"type":  {"note"},
		// Body included: search snippets, the attachment
		// badge, and the zogg-note metadata scan
		// (tag:zogg-note) all need it.
		"fields": {joplinNoteFields},
	}
	return joplinList[joplinNote](ctx, c, "/search", q, 100)
}

func (c *joplinClient) noteResources(ctx context.Context, noteID string) ([]joplinResource, error) {
	q := url.Values{"fields": {joplinResourceFields}}
	return joplinList[joplinResource](ctx, c,
		"/notes/"+url.PathEscape(noteID)+"/resources", q, 100)
}

func (c *joplinClient) resource(ctx context.Context, id string) (joplinResource, error) {
	var r joplinResource
	q := url.Values{"fields": {joplinResourceFields}}
	err := c.request(ctx, http.MethodGet, "/resources/"+url.PathEscape(id), q, nil, &r)
	return r, err
}

func (c *joplinClient) resourceFile(ctx context.Context, id string) ([]byte, error) {
	q := url.Values{"token": {c.token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.base+"/resources/"+url.PathEscape(id)+"/file?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Joplin API unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("Joplin API resource file: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func (c *joplinClient) uploadResource(ctx context.Context, title, filename string, data []byte) (joplinResource, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	props, _ := json.Marshal(map[string]any{"title": title, "filename": filename})
	if err := w.WriteField("props", string(props)); err != nil {
		return joplinResource{}, err
	}
	part, err := w.CreateFormFile("data", filename)
	if err != nil {
		return joplinResource{}, err
	}
	if _, err := part.Write(data); err != nil {
		return joplinResource{}, err
	}
	if err := w.Close(); err != nil {
		return joplinResource{}, err
	}
	q := url.Values{"token": {c.token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base+"/resources?"+q.Encode(), &buf)
	if err != nil {
		return joplinResource{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return joplinResource{}, fmt.Errorf("Joplin API unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return joplinResource{}, err
	}
	if resp.StatusCode/100 != 2 {
		return joplinResource{}, fmt.Errorf("Joplin API upload resource: %s", strings.TrimSpace(string(body)))
	}
	var r joplinResource
	if err := json.Unmarshal(body, &r); err != nil {
		return joplinResource{}, err
	}
	return r, nil
}

// joplinStateDir resolves the cache/outbox directory.
func joplinStateDir(cfg Config) string {
	if cfg.JoplinStateDir != "" {
		return cfg.JoplinStateDir
	}
	if cfg.StateFile != "" {
		return filepath.Join(filepath.Dir(cfg.StateFile), "joplin")
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "zogg", "joplin")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "zogg", "joplin")
}

func sortJoplinNotes(notes []joplinNote, mode string) {
	sort.SliceStable(notes, func(i, j int) bool {
		switch mode {
		case "title":
			return strings.ToLower(notes[i].Title) < strings.ToLower(notes[j].Title)
		case "created":
			return notes[i].created() > notes[j].created()
		default: // updated
			return notes[i].updated() > notes[j].updated()
		}
	})
}

func joplinTimeLabel(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("2006-01-02")
}

func joplinNoteURI(id string) string { return "joplin://note/" + id }

func parseJoplinNoteURI(s string) (string, bool) {
	const prefix = "joplin://note/"
	if strings.HasPrefix(s, prefix) && len(s) > len(prefix) {
		return strings.TrimPrefix(s, prefix), true
	}
	return "", false
}

func isJoplinURI(s string) bool {
	_, ok := parseJoplinNoteURI(s)
	return ok
}

package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// hypothes.is client, reserve and shared object model
// (designs B46 references, B29 annotations, v2.15.0).
// One object serves both: a reference is an annotation
// tagged zogg-reference whose body is citation + quote;
// an annotation is tagged zogg-annotation with layer tags.
// Identity is the annotation URL; meaning is descriptive
// text. The token comes from hypothesis_token_file and is
// never shown or logged.

const (
	hypTagReference  = "zogg-reference"
	hypTagAnnotation = "zogg-annotation"
	hypTagGlobal     = "zogg-global"
	hypTagLayerPfx   = "zogg-layer:"
	hypTagReserve    = "zogg-reserve"
	hypReserveSize   = 50
	hypReserveURI    = "https://example.invalid/zogg-reserve"
)

// hypSelector is one target selector.
type hypSelector struct {
	Type   string `json:"type"`
	Exact  string `json:"exact,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Suffix string `json:"suffix,omitempty"`
	Start  *int   `json:"start,omitempty"`
	End    *int   `json:"end,omitempty"`
}

// hypTarget is an annotation target.
type hypTarget struct {
	Source   string        `json:"source,omitempty"`
	Selector []hypSelector `json:"selector,omitempty"`
}

// hypAnnotation is the hypothes.is annotation object as
// zogg uses it.
type hypAnnotation struct {
	ID          string   `json:"id"`
	URI         string   `json:"uri"`
	Text        string   `json:"text"`
	Tags        []string `json:"tags"`
	Group       string   `json:"group,omitempty"`
	Permissions struct {
		Read []string `json:"read"`
	} `json:"permissions"`
	Target []hypTarget `json:"target"`
	// Hyperlink is the annotation's optional hyperlink
	// (v2.15.1), stored as the namespaced top-level
	// extra field hypothes.is preserves and returns;
	// never the metadata object.
	Hyperlink string `json:"zogg_hyperlink,omitempty"`
	Links     struct {
		HTML string `json:"html"`
	} `json:"links"`
}

// quoteSelector returns the TextQuoteSelector, if any.
func (a hypAnnotation) quoteSelector() (hypSelector, bool) {
	for _, t := range a.Target {
		for _, s := range t.Selector {
			if s.Type == "TextQuoteSelector" {
				return s, true
			}
		}
	}
	return hypSelector{}, false
}

// positionSelector returns the TextPositionSelector.
func (a hypAnnotation) positionSelector() (start, end int, ok bool) {
	for _, t := range a.Target {
		for _, s := range t.Selector {
			if s.Type == "TextPositionSelector" && s.Start != nil && s.End != nil {
				return *s.Start, *s.End, true
			}
		}
	}
	return 0, 0, false
}

func (a hypAnnotation) hasTag(tag string) bool {
	for _, t := range a.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// layers returns the annotation's layer names, sorted.
func (a hypAnnotation) layers() []string {
	var out []string
	for _, t := range a.Tags {
		if strings.HasPrefix(t, hypTagLayerPfx) {
			out = append(out, strings.TrimPrefix(t, hypTagLayerPfx))
		}
	}
	sort.Strings(out)
	return out
}

func (a hypAnnotation) global() bool { return a.hasTag(hypTagGlobal) }

// hypURL is the reference identity URL for an annotation.
func hypURL(id string) string { return "https://hyp.is/" + id }

// parseHypID extracts an annotation ID from a hyp.is or
// hypothes.is annotation URL.
func parseHypID(dest string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(dest))
	if err != nil {
		return "", false
	}
	switch u.Host {
	case "hyp.is":
		id := strings.Trim(u.Path, "/")
		return id, id != "" && !strings.Contains(id, "/")
	case "hypothes.is", "www.hypothes.is":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] == "a" && parts[1] != "" {
			return parts[1], true
		}
	}
	return "", false
}

// hypPayload is a create/PATCH body.
type hypPayload struct {
	URI         string      `json:"uri"`
	Text        string      `json:"text"`
	Tags        []string    `json:"tags"`
	Group       string      `json:"group,omitempty"`
	Permissions hypPerms    `json:"permissions"`
	Target      []hypTarget `json:"target"`
	// Hyperlink: nil leaves the stored extra field
	// alone (references, reserve placeholders); a
	// pointer sends the value, empty clearing it.
	Hyperlink *string `json:"zogg_hyperlink,omitempty"`
}

type hypPerms struct {
	Read []string `json:"read"`
}

// hypClient talks to hypothes.is.
type hypClient struct {
	base  string
	token string
	acct  string // acct:<user>@hypothes.is, lazily fetched
	http  *http.Client
}

func newHypClient(cfg Config) *hypClient {
	token := strings.TrimSpace(cfg.HypothesisToken)
	if token == "" && cfg.HypothesisTokenFile != "" {
		if b, err := os.ReadFile(expandHome(cfg.HypothesisTokenFile)); err == nil {
			token = strings.TrimSpace(string(b))
		}
	}
	base := cfg.HypothesisAPIURL
	if base == "" {
		base = "https://hypothes.is/api"
	}
	return &hypClient{base: strings.TrimRight(base, "/"), token: token,
		http: &http.Client{Timeout: 20 * time.Second}}
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func (c *hypClient) configured() bool { return c != nil && c.token != "" }

func (c *hypClient) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hypothes.is %s %s: %s", method, path, resp.Status)
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// account fetches (once) the token owner's account ID.
func (c *hypClient) account(ctx context.Context) (string, error) {
	if c.acct != "" {
		return c.acct, nil
	}
	var prof struct {
		UserID string `json:"userid"`
	}
	if err := c.do(ctx, "GET", "/profile", nil, &prof); err != nil {
		return "", err
	}
	if prof.UserID == "" {
		return "", fmt.Errorf("hypothes.is profile has no userid")
	}
	c.acct = prof.UserID
	return c.acct, nil
}

// payload builds a create/PATCH body; private restricts
// reading to the account, public to the world group.
func (c *hypClient) payload(ctx context.Context, uri, text string, tags []string,
	quote, prefix, suffix string, posStart, posEnd int, private bool) (hypPayload, error) {
	read := []string{"group:__world__"}
	if private {
		acct, err := c.account(ctx)
		if err != nil {
			return hypPayload{}, err
		}
		read = []string{acct}
	}
	sels := []hypSelector{{Type: "TextQuoteSelector", Exact: quote, Prefix: prefix, Suffix: suffix}}
	if posEnd > posStart {
		s, e := posStart, posEnd
		sels = append(sels, hypSelector{Type: "TextPositionSelector", Start: &s, End: &e})
	}
	return hypPayload{
		URI: uri, Text: text, Tags: tags, Group: "__world__",
		Permissions: hypPerms{Read: read},
		Target:      []hypTarget{{Source: uri, Selector: sels}},
	}, nil
}

func (c *hypClient) create(ctx context.Context, p hypPayload) (hypAnnotation, error) {
	var a hypAnnotation
	err := c.do(ctx, "POST", "/annotations", p, &a)
	return a, err
}

func (c *hypClient) patch(ctx context.Context, id string, p hypPayload) (hypAnnotation, error) {
	p.Group = "" // group is immutable; never sent on PATCH
	var a hypAnnotation
	err := c.do(ctx, "PATCH", "/annotations/"+url.PathEscape(id), p, &a)
	return a, err
}

func (c *hypClient) get(ctx context.Context, id string) (hypAnnotation, error) {
	var a hypAnnotation
	err := c.do(ctx, "GET", "/annotations/"+url.PathEscape(id), nil, &a)
	return a, err
}

func (c *hypClient) delete(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/annotations/"+url.PathEscape(id), nil, nil)
}

// search finds annotations by URI and tag (own private and
// public both return for the token owner).
func (c *hypClient) search(ctx context.Context, uri, tag string) ([]hypAnnotation, error) {
	q := url.Values{}
	q.Set("uri", uri)
	if tag != "" {
		q.Set("tag", tag)
	}
	q.Set("limit", "200")
	var res struct {
		Rows []hypAnnotation `json:"rows"`
	}
	if err := c.do(ctx, "GET", "/search?"+q.Encode(), nil, &res); err != nil {
		return nil, err
	}
	return res.Rows, nil
}

// --- reserve + offline PATCH queue ---

// hypReserve is the on-disk reserve: pre-created IDs and
// PATCHes queued while offline.
type hypReserve struct {
	IDs   []string         `json:"ids"`
	Queue []hypQueuedPatch `json:"queue"`
}

type hypQueuedPatch struct {
	ID      string     `json:"id"`
	Payload hypPayload `json:"payload"`
}

func hypStateDir(cfg Config) string {
	if cfg.HypothesisStateDir != "" {
		return cfg.HypothesisStateDir
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "zogg", "hypothesis")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "zogg", "hypothesis")
}

func loadHypReserve(cfg Config) hypReserve {
	var r hypReserve
	b, err := os.ReadFile(filepath.Join(hypStateDir(cfg), "reserve.json"))
	if err == nil {
		_ = json.Unmarshal(b, &r)
	}
	return r
}

func saveHypReserve(cfg Config, r hypReserve) error {
	dir := hypStateDir(cfg)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "reserve.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "reserve.json"))
}

// hypCreateResult is one creation's outcome.
type hypCreateResult struct {
	ID     string
	Queued bool // spent from reserve; PATCH queued offline
}

// createWithReserve creates online; on network failure it
// spends a reserve ID and queues the PATCH. An empty
// reserve offline is an error and nothing is created —
// no provisional form (B46).
func (c *hypClient) createWithReserve(ctx context.Context, cfg Config, p hypPayload) (hypCreateResult, error) {
	// Flush any queued PATCHes first when online.
	c.flushQueue(ctx, cfg)
	a, err := c.create(ctx, p)
	if err == nil {
		c.replenish(ctx, cfg)
		return hypCreateResult{ID: a.ID}, nil
	}
	r := loadHypReserve(cfg)
	if len(r.IDs) == 0 {
		return hypCreateResult{}, fmt.Errorf(
			"offline and the hypothes.is reserve is empty — nothing created")
	}
	id := r.IDs[0]
	r.IDs = r.IDs[1:]
	r.Queue = append(r.Queue, hypQueuedPatch{ID: id, Payload: p})
	if serr := saveHypReserve(cfg, r); serr != nil {
		return hypCreateResult{}, serr
	}
	return hypCreateResult{ID: id, Queued: true}, nil
}

// flushQueue PATCHes queued reserve spends; failures stay
// queued. Returns how many remain.
func (c *hypClient) flushQueue(ctx context.Context, cfg Config) int {
	r := loadHypReserve(cfg)
	if len(r.Queue) == 0 {
		return 0
	}
	var left []hypQueuedPatch
	for _, q := range r.Queue {
		// Reserve-spend duplicate reconciliation (B46):
		// if the same reference/annotation was created
		// meanwhile, delete the reserve placeholder and
		// rewrite inserted links to the existing ID.
		if dup := c.queuedDuplicate(ctx, q); dup != "" {
			_ = c.delete(ctx, q.ID)
			rewriteHypLinks(cfg, q.ID, dup)
			continue
		}
		if _, err := c.patch(ctx, q.ID, q.Payload); err != nil {
			left = append(left, q)
		}
	}
	r.Queue = left
	_ = saveHypReserve(cfg, r)
	return len(left)
}

// replenish tops the reserve back up when it falls below
// half, best effort. Placeholders are private, born in
// the public group so they can be made public or stay
// private when spent.
func (c *hypClient) replenish(ctx context.Context, cfg Config) {
	r := loadHypReserve(cfg)
	if len(r.IDs) >= hypReserveSize/2 {
		return
	}
	acct, err := c.account(ctx)
	if err != nil {
		return
	}
	for len(r.IDs) < hypReserveSize {
		p := hypPayload{
			URI: hypReserveURI, Text: "zogg reserve placeholder",
			Tags: []string{hypTagReserve}, Group: "__world__",
			Permissions: hypPerms{Read: []string{acct}},
			Target: []hypTarget{{Source: hypReserveURI, Selector: []hypSelector{
				{Type: "TextQuoteSelector", Exact: "zogg reserve"}}}},
		}
		a, err := c.create(ctx, p)
		if err != nil {
			break
		}
		r.IDs = append(r.IDs, a.ID)
	}
	_ = saveHypReserve(cfg, r)
}

// hypPendingCount is the offline queue length for status.
func hypPendingCount(cfg Config) int {
	return len(loadHypReserve(cfg).Queue)
}

// --- shared text helpers ---

// openingWords is the passage's first words, for the
// descriptive citation discriminator.
func openingWords(quote string, n int) string {
	words := strings.Fields(quote)
	if len(words) > n {
		words = words[:n]
	}
	return strings.Join(words, " ")
}

// descriptiveCitation builds provenance + discriminator:
// author if known, title, opening words in quotes. A
// canonical locator is never inferred (B46).
func descriptiveCitation(author, title, quote string) string {
	var parts []string
	if strings.TrimSpace(author) != "" {
		parts = append(parts, strings.TrimSpace(author))
	}
	if strings.TrimSpace(title) != "" {
		parts = append(parts, strings.TrimSpace(title))
	}
	parts = append(parts, "“"+openingWords(quote, 5)+"…”")
	return strings.Join(parts, ", ")
}

// referenceForm is the inserted Markdown: blockquote quote
// in plain text, citation parenthetical hyperlinked.
func referenceForm(quote, citation, id string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(quote), "\n") {
		b.WriteString("> " + strings.TrimSpace(line) + "\n")
	}
	b.WriteString("> ([" + citation + "](" + hypURL(id) + "))")
	return b.String()
}

// briefOf is an annotation body's first paragraph (B29).
func briefOf(body string) string {
	body = strings.TrimSpace(body)
	if i := strings.Index(body, "\n\n"); i >= 0 {
		return strings.TrimSpace(body[:i])
	}
	return body
}

// wholeSnippetOccurrences finds exact, case-sensitive,
// whole-snippet occurrences of snippet in text (rune
// offsets). Boundaries: a word character at the snippet's
// edge must not be flanked by a word character.
func wholeSnippetOccurrences(text, snippet string) [][2]int {
	if snippet == "" {
		return nil
	}
	tr, sr := []rune(text), []rune(snippet)
	var out [][2]int
	for i := 0; i+len(sr) <= len(tr); i++ {
		match := true
		for j := range sr {
			if tr[i+j] != sr[j] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if isWordRune(sr[0]) && i > 0 && isWordRune(tr[i-1]) {
			continue
		}
		if isWordRune(sr[len(sr)-1]) && i+len(sr) < len(tr) && isWordRune(tr[i+len(sr)]) {
			continue
		}
		out = append(out, [2]int{i, i + len(sr)})
		i += len(sr) - 1
	}
	return out
}

// queuedDuplicate finds an existing annotation identical
// to a queued reserve spend (same URI, tag, exact quote
// and context), other than the reserve ID itself.
func (c *hypClient) queuedDuplicate(ctx context.Context, q hypQueuedPatch) string {
	tag := ""
	for _, tg := range q.Payload.Tags {
		if tg == hypTagReference || tg == hypTagAnnotation {
			tag = tg
		}
	}
	if tag == "" || len(q.Payload.Target) == 0 ||
		len(q.Payload.Target[0].Selector) == 0 {
		return ""
	}
	want := q.Payload.Target[0].Selector[0]
	existing, err := c.search(ctx, q.Payload.URI, tag)
	if err != nil {
		return ""
	}
	for _, a := range existing {
		if a.ID == q.ID {
			continue
		}
		if sel, ok := a.quoteSelector(); ok &&
			sel.Exact == want.Exact && sel.Prefix == want.Prefix &&
			sel.Suffix == want.Suffix {
			return a.ID
		}
	}
	return ""
}

// rewriteHypLinks rewrites hyp.is/<old> to hyp.is/<new>
// in docnote files under the notes root (best effort;
// Joplin-stored notes are not rewritten).
func rewriteHypLinks(cfg Config, oldID, newID string) {
	root := notesRoot(cfg)
	if root == "" || oldID == "" || newID == "" {
		return
	}
	oldURL, newURL := hypURL(oldID), hypURL(newID)
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() ||
			!strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil //nolint:nilerr
		}
		data, err := os.ReadFile(p) //nolint:gosec // notes root
		if err != nil || !strings.Contains(string(data), oldURL) {
			return nil //nolint:nilerr
		}
		_ = os.WriteFile(p,
			[]byte(strings.ReplaceAll(string(data), oldURL, newURL)),
			info.Mode().Perm())
		return nil
	})
}

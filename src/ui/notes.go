package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Notes storage (design B38, v2.10.0): one continuous
// Markdown note per document, centralized under the data
// directory (never beside the document, never in the web
// cache) in the web cache's wget-style mirrored layout, so
// the note's path itself identifies its source:
//
//	<notes>/web/<scheme>/<host>/<path>.md   web documents
//	<notes>/file/<absolute path>.md         local documents
//	<notes>/snapshots/<note path>/<hash>.md source snapshots
//	<notes>/index.md                        generated index
//
// Two changes from the cache scheme: segment encoding is
// reversible percent-encoding, not the cache's lossy
// sanitisation — a cache collision serves a wrong page, a
// notes collision would silently merge two documents'
// notes — and the scheme is a path segment, so http and
// https spellings of one host/path keep separate notes.
// The leaf always gains a ".md" suffix (foo.md becomes
// foo.md.md): appending unconditionally is what makes
// "foo" and "foo.md" distinct notes. A query string keeps
// the cache's "@<sanitised>-<hash>" suffix, whose hash
// makes collisions a non-issue; the canonical source in
// the frontmatter is the record, not the filename.
//
// Identity vs version: the note follows the document
// identity (final URL, fragment stripped, query kept
// exactly; absolute path for files), not a version.
// Provenance lives in the frontmatter: content hash,
// first/last seen, a hash history, and a snapshot of the
// source Markdown as displayed, stored when the note is
// first created, on citation capture, and when a changed
// source is opened against an existing note (Paulo's
// ruling, Dec 18, 2026). Version-freezing proper is B29
// annotations' job.

// noteSourceKind distinguishes web and file identities.
type noteSourceKind int

const (
	noteSourceWeb noteSourceKind = iota
	noteSourceFile
)

// noteIdentity is a document's canonical identity for
// notes purposes.
type noteIdentity struct {
	kind   noteSourceKind
	source string // final URL (no fragment) or absolute path
}

// notesRoot resolves the notes directory: the configured
// override, else zogg/notes under the user's data
// directory (~/.local/share on Linux).
func notesRoot(cfg Config) string {
	if cfg.NotesDir != "" {
		return cfg.NotesDir
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "zogg", "notes")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "zogg", "notes")
}

// notesEnabled reports whether notes work at all: the
// shared anonymous shell account (shell_anonymous: true)
// has them disabled — its notes would be public and
// homeless. A shell account without the flag is
// personalized (own home, own notes) and notes work.
func (c Config) notesEnabled() bool {
	return !c.ShellAnonymous
}

// encodeNoteSegment percent-encodes one path segment
// reversibly: unreserved bytes [A-Za-z0-9._~-] pass,
// everything else becomes %XX. A segment that is exactly
// "." or ".." has its dots encoded too, so no source can
// traverse out of the notes root. Overlong segments are
// truncated with a hash suffix (the frontmatter holds the
// canonical source; reversibility yields to the filename
// limit there, uniqueness does not).
func encodeNoteSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '-' || c == '_' || c == '~':
			b.WriteByte(c)
		case c == '.' && s != "." && s != "..":
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	out := b.String()
	if out == "" {
		out = "%00"
	}
	if len(out) > 200 {
		sum := sha256.Sum256([]byte(s))
		out = out[:180] + "-" + hex.EncodeToString(sum[:8])
	}
	return out
}

// noteRelPath maps an identity to its note path relative
// to the notes root, in the mirrored layout.
func noteRelPath(id noteIdentity) (string, error) {
	var parts []string
	switch id.kind {
	case noteSourceWeb:
		u, err := url.Parse(id.source)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("bad note source URL %q", id.source)
		}
		parts = []string{"web", encodeNoteSegment(u.Scheme),
			encodeNoteSegment(u.Host)}
		for _, seg := range strings.Split(u.Path, "/") {
			if seg == "" {
				continue
			}
			// The URL path segment as authored: decode
			// percent-escapes first so the encoding is
			// canonical (a%20b and a b in a path are the
			// same segment; the frontmatter keeps the URL
			// exactly as final).
			if dec, err := url.PathUnescape(seg); err == nil {
				seg = dec
			}
			parts = append(parts, encodeNoteSegment(seg))
		}
		if len(parts) == 3 || strings.HasSuffix(u.Path, "/") {
			parts = append(parts, "index")
		}
		leaf := parts[len(parts)-1]
		if u.RawQuery != "" {
			sum := sha256.Sum256([]byte(u.RawQuery))
			q := sanitiseCacheSegment(u.RawQuery)
			if len(q) > 48 {
				q = q[:48]
			}
			leaf += "@" + q + "-" + hex.EncodeToString(sum[:4])
		}
		parts[len(parts)-1] = leaf + ".md"
	case noteSourceFile:
		parts = []string{"file"}
		for _, seg := range strings.Split(id.source, "/") {
			if seg == "" {
				continue
			}
			parts = append(parts, encodeNoteSegment(seg))
		}
		if len(parts) == 1 {
			return "", fmt.Errorf("bad note source path %q", id.source)
		}
		parts[len(parts)-1] += ".md"
	}
	return filepath.Join(parts...), nil
}

// notePath is the absolute note file path for an identity.
func notePath(cfg Config, id noteIdentity) (string, error) {
	root := notesRoot(cfg)
	if root == "" {
		return "", fmt.Errorf("no notes directory")
	}
	rel, err := noteRelPath(id)
	if err != nil {
		return "", err
	}
	p := filepath.Join(root, rel)
	if !strings.HasPrefix(p, filepath.Clean(root)+string(os.PathSeparator)) {
		return "", fmt.Errorf("note path for %s escapes the notes root", id.source)
	}
	return p, nil
}

// snapshotRelPath is the snapshot file for one source
// version, relative to the notes root: the note's mirrored
// path as a directory under snapshots/, the content hash
// as the leaf.
func snapshotRelPath(noteRel, hash string) string {
	dir := strings.TrimSuffix(noteRel, ".md")
	short := strings.TrimPrefix(hash, "sha256:")
	if len(short) > 16 {
		short = short[:16]
	}
	return filepath.Join("snapshots", dir, short+".md")
}

// sourceContentHash hashes the source Markdown as
// displayed (frontmatter already removed by the caller).
func sourceContentHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// hashEntry is one recorded source version.
type hashEntry struct {
	hash     string
	seen     time.Time
	snapshot string // relative to the notes root, "" if none
}

// noteMeta is a note file's frontmatter.
type noteMeta struct {
	title      string
	source     string
	kind       noteSourceKind
	created    time.Time
	updated    time.Time
	firstSeen  time.Time
	lastSeen   time.Time
	sourceHash string
	changedAt  time.Time // last detected source change
	history    []hashEntry
	extra      []string // unknown frontmatter lines, preserved
}

// noteDoc is a loaded (or not yet created) note.
type noteDoc struct {
	identity noteIdentity
	path     string // absolute note file path
	rel      string // relative to the notes root
	exists   bool
	meta     noteMeta
	body     string
}

// yamlQuote renders a frontmatter scalar: double-quoted,
// with the escapes YAML double-quoted scalars take.
func yamlQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// yamlUnquote parses a scalar written by yamlQuote (or a
// plain scalar a reader wrote by hand).
func yamlUnquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if unq, err := strconv.Unquote(s); err == nil {
			return unq
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], `''`, `'`)
	}
	return s
}

func formatNoteTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	// Nano precision (trailing zeros trimmed) so a
	// source change detected in the same second as the
	// last note edit still orders after it.
	return t.Format(time.RFC3339Nano)
}

func parseNoteTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, yamlUnquote(s))
	return t
}

// renderNoteFile renders frontmatter plus body. The panel
// edits the body only; frontmatter is zogg's, with unknown
// lines a reader added preserved verbatim.
func renderNoteFile(meta noteMeta, body string) string {
	kind := "web"
	if meta.kind == noteSourceFile {
		kind = "file"
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", yamlQuote(meta.title))
	fmt.Fprintf(&b, "source: %s\n", yamlQuote(meta.source))
	fmt.Fprintf(&b, "source_kind: %s\n", kind)
	fmt.Fprintf(&b, "created: %s\n", formatNoteTime(meta.created))
	fmt.Fprintf(&b, "updated: %s\n", formatNoteTime(meta.updated))
	fmt.Fprintf(&b, "first_seen: %s\n", formatNoteTime(meta.firstSeen))
	fmt.Fprintf(&b, "last_seen: %s\n", formatNoteTime(meta.lastSeen))
	fmt.Fprintf(&b, "source_hash: %s\n", meta.sourceHash)
	if !meta.changedAt.IsZero() {
		fmt.Fprintf(&b, "source_changed_at: %s\n", formatNoteTime(meta.changedAt))
	}
	if len(meta.history) > 0 {
		b.WriteString("hash_history:\n")
		for _, h := range meta.history {
			fmt.Fprintf(&b, "  - hash: %s\n", h.hash)
			fmt.Fprintf(&b, "    seen: %s\n", formatNoteTime(h.seen))
			if h.snapshot != "" {
				fmt.Fprintf(&b, "    snapshot: %s\n", yamlQuote(h.snapshot))
			}
		}
	}
	for _, line := range meta.extra {
		b.WriteString(line + "\n")
	}
	b.WriteString("---\n")
	b.WriteString(body)
	if body != "" && !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}

// parseNoteFile splits a note file into frontmatter and
// body. A file without frontmatter is all body (a note
// the reader started by hand); its meta is empty.
func parseNoteFile(data string) (noteMeta, string) {
	var meta noteMeta
	meta.kind = noteSourceWeb
	if !strings.HasPrefix(data, "---\n") {
		return meta, data
	}
	rest := data[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	var head, body string
	switch {
	case end >= 0:
		head, body = rest[:end], rest[end+len("\n---\n"):]
	case strings.HasSuffix(rest, "\n---"):
		head, body = rest[:len(rest)-len("\n---")], ""
	default:
		return meta, data
	}
	inHistory := false
	for _, line := range strings.Split(head, "\n") {
		trimmed := strings.TrimSpace(line)
		if inHistory {
			switch {
			case strings.HasPrefix(trimmed, "- hash:"):
				meta.history = append(meta.history, hashEntry{
					hash: strings.TrimSpace(strings.TrimPrefix(trimmed, "- hash:")),
				})
				continue
			case strings.HasPrefix(trimmed, "seen:") && len(meta.history) > 0:
				meta.history[len(meta.history)-1].seen =
					parseNoteTime(strings.TrimPrefix(trimmed, "seen:"))
				continue
			case strings.HasPrefix(trimmed, "snapshot:") && len(meta.history) > 0:
				meta.history[len(meta.history)-1].snapshot =
					yamlUnquote(strings.TrimPrefix(trimmed, "snapshot:"))
				continue
			}
			inHistory = false
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if trimmed != "" {
				meta.extra = append(meta.extra, line)
			}
			continue
		}
		switch strings.TrimSpace(key) {
		case "title":
			meta.title = yamlUnquote(val)
		case "source":
			meta.source = yamlUnquote(val)
		case "source_kind":
			if yamlUnquote(val) == "file" {
				meta.kind = noteSourceFile
			}
		case "created":
			meta.created = parseNoteTime(val)
		case "updated":
			meta.updated = parseNoteTime(val)
		case "first_seen":
			meta.firstSeen = parseNoteTime(val)
		case "last_seen":
			meta.lastSeen = parseNoteTime(val)
		case "source_hash":
			meta.sourceHash = strings.TrimSpace(val)
		case "source_changed_at":
			meta.changedAt = parseNoteTime(val)
		case "hash_history":
			inHistory = true
		default:
			meta.extra = append(meta.extra, line)
		}
	}
	return meta, body
}

// loadNote reads the note for an identity, if it exists.
func loadNote(cfg Config, id noteIdentity) (*noteDoc, error) {
	p, err := notePath(cfg, id)
	if err != nil {
		return nil, err
	}
	rel, _ := noteRelPath(id)
	nd := &noteDoc{identity: id, path: p, rel: rel}
	data, err := os.ReadFile(p) //nolint:gosec // path built under the notes root
	if err != nil {
		if os.IsNotExist(err) {
			return nd, nil
		}
		return nil, err
	}
	nd.exists = true
	nd.meta, nd.body = parseNoteFile(string(data))
	if nd.meta.source == "" {
		nd.meta.source = id.source
		nd.meta.kind = id.kind
	}
	return nd, nil
}

// writeNoteFile writes a note atomically (tmp + rename, as
// the session state does).
func writeNoteFile(nd *noteDoc) error {
	if err := os.MkdirAll(filepath.Dir(nd.path), 0o755); err != nil { //nolint:gosec
		return err
	}
	tmp := nd.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(renderNoteFile(nd.meta, nd.body)), 0o644); err != nil { //nolint:gosec
		return err
	}
	if err := os.Rename(tmp, nd.path); err != nil {
		return err
	}
	nd.exists = true
	return nil
}

// ensureSnapshot stores the source Markdown copy for the
// note's current recorded hash if it is not already there,
// and records it in the hash history. Returns the snapshot
// path relative to the notes root.
func ensureSnapshot(cfg Config, nd *noteDoc, sourceBody string) (string, error) {
	hash := sourceContentHash(sourceBody)
	rel := snapshotRelPath(nd.rel, hash)
	abs := filepath.Join(notesRoot(cfg), rel)
	if _, err := os.Stat(abs); err != nil {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil { //nolint:gosec
			return "", err
		}
		tmp := abs + ".tmp"
		if err := os.WriteFile(tmp, []byte(sourceBody), 0o644); err != nil { //nolint:gosec
			return "", err
		}
		if err := os.Rename(tmp, abs); err != nil {
			return "", err
		}
	}
	for i := range nd.meta.history {
		if nd.meta.history[i].hash == hash {
			nd.meta.history[i].snapshot = rel
			return rel, nil
		}
	}
	nd.meta.history = append(nd.meta.history, hashEntry{
		hash: hash, seen: time.Now(), snapshot: rel,
	})
	return rel, nil
}

// recordSourceVersion folds one sighting of the source
// into the note's provenance: first/last seen, the current
// hash, a history entry and (when snapshot is set) a
// stored copy. It reports whether the source changed
// against the previously recorded hash.
func recordSourceVersion(cfg Config, nd *noteDoc, sourceBody string, snapshot bool) (bool, error) {
	now := time.Now()
	hash := sourceContentHash(sourceBody)
	changed := nd.exists && nd.meta.sourceHash != "" && nd.meta.sourceHash != hash
	if nd.meta.firstSeen.IsZero() {
		nd.meta.firstSeen = now
	}
	nd.meta.lastSeen = now
	if changed {
		nd.meta.changedAt = now
	}
	nd.meta.sourceHash = hash
	known := false
	for _, h := range nd.meta.history {
		if h.hash == hash {
			known = true
			break
		}
	}
	if !known {
		nd.meta.history = append(nd.meta.history, hashEntry{hash: hash, seen: now})
	}
	if snapshot {
		if _, err := ensureSnapshot(cfg, nd, sourceBody); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// scanNotes reads every note's frontmatter under the notes
// root (snapshots and the index excluded), newest-updated
// first. Only the head of each file is read.
func scanNotes(cfg Config) []*noteDoc {
	root := notesRoot(cfg)
	if root == "" {
		return nil
	}
	var out []*noteDoc
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil //nolint:nilerr // a vanishing entry must not fail the scan
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil //nolint:nilerr
		}
		if info.IsDir() {
			if rel == "snapshots" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "index.md" || !strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil
		}
		f, err := os.Open(p) //nolint:gosec // under the notes root
		if err != nil {
			return nil //nolint:nilerr
		}
		head := make([]byte, 16384)
		n, _ := f.Read(head)
		_ = f.Close()
		meta, _ := parseNoteFile(string(head[:n]))
		kind := meta.kind
		if meta.source == "" {
			// A hand-started note: kind from its tree.
			if strings.HasPrefix(rel, "file"+string(os.PathSeparator)) {
				kind = noteSourceFile
			}
		}
		out = append(out, &noteDoc{
			identity: noteIdentity{kind: kind, source: meta.source},
			path:     p,
			rel:      rel,
			exists:   true,
			meta:     meta,
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		return out[i].meta.updated.After(out[j].meta.updated)
	})
	return out
}

// noteSourceMissing reports whether a note's file source
// is gone. Web sources are never "missing" — the index
// shows their last-seen time instead.
func noteSourceMissing(nd *noteDoc) bool {
	if nd.meta.kind != noteSourceFile || nd.meta.source == "" {
		return false
	}
	_, err := os.Stat(nd.meta.source)
	return err != nil
}

// noteChangedFlag reports whether the index/panel should
// flag a source change: detected after the note was last
// edited, so the reader has not yet written against the
// new version.
func noteChangedFlag(meta noteMeta) bool {
	return !meta.changedAt.IsZero() && meta.changedAt.After(meta.updated)
}

// mdLinkDest renders a Markdown link destination, angle
// form when it carries spaces or parentheses.
func mdLinkDest(dest string) string {
	if strings.ContainsAny(dest, " ()<>") {
		return "<" + strings.ReplaceAll(dest, ">", "%3E") + ">"
	}
	return dest
}

// generateNotesIndex (re)writes index.md in the notes
// root: every note newest-updated first, linking the note
// and its source, source-missing and source-changed
// marked, web sources showing last seen. Returns the
// index path.
func generateNotesIndex(cfg Config) (string, error) {
	root := notesRoot(cfg)
	if root == "" {
		return "", fmt.Errorf("no notes directory")
	}
	if err := os.MkdirAll(root, 0o755); err != nil { //nolint:gosec
		return "", err
	}
	notes := scanNotes(cfg)
	var b strings.Builder
	b.WriteString("# Notes\n\n")
	if len(notes) == 0 {
		b.WriteString("No notes yet. Press `m` while reading to take one.\n")
	}
	for _, nd := range notes {
		title := nd.meta.title
		if title == "" {
			title = nd.meta.source
		}
		if title == "" {
			title = nd.rel
		}
		relLink := filepath.ToSlash(nd.rel)
		fmt.Fprintf(&b, "- [%s](%s)", title, mdLinkDest(relLink))
		if nd.meta.source != "" {
			fmt.Fprintf(&b, " — [source](%s)", mdLinkDest(nd.meta.source))
		}
		if !nd.meta.updated.IsZero() {
			fmt.Fprintf(&b, " · updated %s", nd.meta.updated.Format("2006-01-02 15:04"))
		}
		if nd.meta.kind == noteSourceWeb && !nd.meta.lastSeen.IsZero() {
			fmt.Fprintf(&b, " · last seen %s", nd.meta.lastSeen.Format("2006-01-02"))
		}
		if noteSourceMissing(nd) {
			b.WriteString(" · **source missing**")
		}
		if noteChangedFlag(nd.meta) {
			b.WriteString(" · **source changed**")
		}
		b.WriteString("\n")
	}
	p := filepath.Join(root, "index.md")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil { //nolint:gosec
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	return p, nil
}

// findReattachCandidate looks for an orphaned note whose
// recorded source hash matches the document just opened
// under a different identity — a moved file or a
// redirected URL. File notes qualify only when their
// source is actually missing; web notes qualify on hash
// alone (a redirect's old URL cannot be proven dead).
func findReattachCandidate(cfg Config, id noteIdentity, hash string) *noteDoc {
	for _, nd := range scanNotes(cfg) {
		if nd.meta.sourceHash != hash || nd.meta.source == "" {
			continue
		}
		if nd.meta.source == id.source && nd.meta.kind == id.kind {
			continue
		}
		if nd.meta.kind == noteSourceFile && !noteSourceMissing(nd) {
			continue
		}
		return nd
	}
	return nil
}

// reattachNote moves an orphaned note (and its snapshots)
// to a new identity, updating its frontmatter source.
// The note body and history are untouched.
func reattachNote(cfg Config, orphan *noteDoc, id noteIdentity, title string) (*noteDoc, error) {
	root := notesRoot(cfg)
	// Load the full note first: the scan only read heads.
	data, err := os.ReadFile(orphan.path) //nolint:gosec // under the notes root
	if err != nil {
		return nil, err
	}
	meta, body := parseNoteFile(string(data))
	nd, err := loadNote(cfg, id)
	if err != nil {
		return nil, err
	}
	if nd.exists {
		return nil, fmt.Errorf("a note already exists for %s", id.source)
	}
	nd.meta = meta
	nd.body = body
	nd.meta.source = id.source
	nd.meta.kind = id.kind
	if title != "" {
		nd.meta.title = title
	}
	nd.meta.lastSeen = time.Now()
	// Move snapshots to the new mirrored tree and rewrite
	// the history paths that point into it.
	oldSnapDir := filepath.Join(root, "snapshots",
		strings.TrimSuffix(orphan.rel, ".md"))
	newSnapDir := filepath.Join(root, "snapshots",
		strings.TrimSuffix(nd.rel, ".md"))
	if _, err := os.Stat(oldSnapDir); err == nil {
		if err := os.MkdirAll(filepath.Dir(newSnapDir), 0o755); err != nil { //nolint:gosec
			return nil, err
		}
		if err := os.Rename(oldSnapDir, newSnapDir); err != nil {
			return nil, err
		}
		oldPrefix := filepath.ToSlash(filepath.Join("snapshots",
			strings.TrimSuffix(orphan.rel, ".md"))) + "/"
		newPrefix := filepath.ToSlash(filepath.Join("snapshots",
			strings.TrimSuffix(nd.rel, ".md"))) + "/"
		for i := range nd.meta.history {
			nd.meta.history[i].snapshot = strings.Replace(
				filepath.ToSlash(nd.meta.history[i].snapshot),
				oldPrefix, newPrefix, 1)
		}
	}
	if err := writeNoteFile(nd); err != nil {
		return nil, err
	}
	if err := os.Remove(orphan.path); err != nil {
		return nil, err
	}
	_, _ = generateNotesIndex(cfg)
	return nd, nil
}

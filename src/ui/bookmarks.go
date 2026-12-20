package ui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Bookmarks (design B37, v2.14.0): one Markdown file —
// folders as nested headings, bookmarks as list links
// "- [Title](destination)". Lines zogg does not recognise
// are kept verbatim, in place, across rewrites. A bookmark
// is a document identity (final URL, absolute file path or
// joplin://note/<id>, fragment kept) plus a user title.

type bmKind int

const (
	bmFolder bmKind = iota
	bmBookmark
	bmRaw
)

type bmItem struct {
	kind     bmKind
	name     string // folder name, or bookmark title
	dest     string // bookmark destination
	raw      string // unrecognised line, verbatim
	children []*bmItem
	parent   *bmItem
}

func (it *bmItem) folderPath() string {
	var parts []string
	for p := it; p != nil && p.parent != nil; p = p.parent {
		parts = append([]string{p.name}, parts...)
	}
	return strings.Join(parts, " › ")
}

// parentFolderPath is the folder breadcrumb containing it.
func (it *bmItem) parentFolderPath() string {
	if it.parent == nil {
		return ""
	}
	return it.parent.folderPath()
}

func (it *bmItem) depth() int {
	d := 0
	for p := it.parent; p != nil && p.parent != nil; p = p.parent {
		d++
	}
	return d
}

func (it *bmItem) countBookmarks() int {
	n := 0
	if it.kind == bmBookmark {
		n++
	}
	for _, c := range it.children {
		n += c.countBookmarks()
	}
	return n
}

type bookmarkStore struct {
	path string
	root *bmItem // synthetic folder, name ""
}

func bookmarksEnabled(cfg Config) bool {
	return !(cfg.ShellMode && cfg.ShellAnonymous)
}

// bookmarksFilePath resolves config bookmarks_file, else
// zogg/bookmarks.md under the user data directory.
func bookmarksFilePath(cfg Config) string {
	if cfg.BookmarksFile != "" {
		p := cfg.BookmarksFile
		if strings.HasPrefix(p, "~/") {
			home := cfg.HomeDir
			if home == "" {
				home, _ = os.UserHomeDir()
			}
			p = filepath.Join(home, p[2:])
		}
		return p
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "zogg", "bookmarks.md")
	}
	home := cfg.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".local", "share", "zogg", "bookmarks.md")
}

func loadBookmarkStore(cfg Config) *bookmarkStore {
	st := &bookmarkStore{path: bookmarksFilePath(cfg),
		root: &bmItem{kind: bmFolder}}
	data, err := os.ReadFile(st.path)
	if err != nil {
		return st
	}
	st.root = parseBookmarks(string(data))
	return st
}

func parseBookmarks(text string) *bmItem {
	root := &bmItem{kind: bmFolder}
	// stack[level] is the open folder at heading level;
	// stack[0] is the root.
	stack := []*bmItem{root}
	current := func() *bmItem { return stack[len(stack)-1] }
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	// A trailing newline yields a final empty line; it is
	// not content.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for _, line := range lines {
		if level, name, ok := parseBookmarkHeading(line); ok {
			folder := &bmItem{kind: bmFolder, name: name}
			for len(stack) > level {
				stack = stack[:len(stack)-1]
			}
			parent := current()
			folder.parent = parent
			parent.children = append(parent.children, folder)
			stack = append(stack, folder)
			continue
		}
		if title, dest, ok := parseBookmarkLink(line); ok {
			parent := current()
			parent.children = append(parent.children, &bmItem{
				kind: bmBookmark, name: title, dest: dest, parent: parent})
			continue
		}
		parent := current()
		parent.children = append(parent.children, &bmItem{
			kind: bmRaw, raw: line, parent: parent})
	}
	return root
}

func parseBookmarkHeading(line string) (int, string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return 0, "", false
	}
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, "", false
	}
	rest := trimmed[level:]
	if rest != "" && !strings.HasPrefix(rest, " ") && !strings.HasPrefix(rest, "\t") {
		return 0, "", false
	}
	name := strings.TrimSpace(rest)
	// Closed ATX heading: trailing hashes.
	name = strings.TrimSpace(strings.TrimRight(name, "#"))
	return level, unescapeBookmarkText(name), true
}

// parseBookmarkLink parses "- [Title](dest)" (also * and +,
// optional indent). The destination may be <...> or bare.
func parseBookmarkLink(line string) (string, string, bool) {
	s := strings.TrimLeft(line, " \t")
	if len(s) < 2 || (s[0] != '-' && s[0] != '*' && s[0] != '+') {
		return "", "", false
	}
	s = strings.TrimLeft(s[1:], " \t")
	if !strings.HasPrefix(s, "[") {
		return "", "", false
	}
	// Find the unescaped ] closing the title.
	titleEnd := -1
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == ']' {
			titleEnd = i
			break
		}
	}
	if titleEnd < 0 || titleEnd+1 >= len(s) || s[titleEnd+1] != '(' {
		return "", "", false
	}
	title := unescapeBookmarkText(s[1:titleEnd])
	rest := s[titleEnd+2:]
	var dest string
	if strings.HasPrefix(rest, "<") {
		end := -1
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\\' {
				i++
				continue
			}
			if rest[i] == '>' {
				end = i
				break
			}
		}
		if end < 0 {
			return "", "", false
		}
		dest = unescapeBookmarkText(rest[1:end])
		rest = rest[end+1:]
	} else {
		depth := 0
		end := -1
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				i++
			case '(':
				depth++
			case ')':
				if depth == 0 {
					end = i
				} else {
					depth--
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return "", "", false
		}
		dest = unescapeBookmarkText(strings.TrimSpace(rest[:end]))
		rest = rest[end:]
	}
	if !strings.HasPrefix(rest, ")") {
		return "", "", false
	}
	if strings.TrimSpace(rest[1:]) != "" {
		return "", "", false
	}
	if dest == "" {
		return "", "", false
	}
	return title, dest, true
}

func unescapeBookmarkText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) &&
			strings.ContainsRune(`\[]()<>#`, rune(s[i+1])) {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func escapeBookmarkTitle(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)
	return r.Replace(s)
}

func escapeBookmarkDest(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `<`, `\<`, `>`, `\>`)
	return "<" + r.Replace(s) + ">"
}

func (st *bookmarkStore) render() string {
	var b strings.Builder
	var walk func(it *bmItem, level int)
	walk = func(it *bmItem, level int) {
		// Bookmarks and raw lines first, then subfolders:
		// a bookmark written after a subfolder heading
		// would reparse into that subfolder.
		for _, c := range it.children {
			switch c.kind {
			case bmBookmark:
				b.WriteString("- [" + escapeBookmarkTitle(c.name) +
					"](" + escapeBookmarkDest(c.dest) + ")\n")
			case bmRaw:
				b.WriteString(c.raw + "\n")
			}
		}
		for _, c := range it.children {
			if c.kind == bmFolder {
				lvl := min(level+1, 6)
				b.WriteString(strings.Repeat("#", lvl) + " " +
					escapeBookmarkTitle(c.name) + "\n")
				walk(c, level+1)
			}
		}
	}
	walk(st.root, 0)
	return b.String()
}

func (st *bookmarkStore) save() error {
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil { //nolint:gosec
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(st.render()), 0o644); err != nil { //nolint:gosec
		return err
	}
	return os.Rename(tmp, st.path)
}

// reload re-reads the file (external edits, on open/r).
func (st *bookmarkStore) reload() {
	data, err := os.ReadFile(st.path)
	if err != nil {
		st.root = &bmItem{kind: bmFolder}
		return
	}
	st.root = parseBookmarks(string(data))
}

// bookmarkSameDest compares destinations including the
// fragment: same document at a different heading is a
// different bookmark.
func bookmarkSameDest(a, b string) bool {
	ab, af := splitFragment(a)
	bb, bf := splitFragment(b)
	if af != bf {
		// Percent-encoding variants of one fragment.
		af2, bf2 := af, bf
		if d, err := decodeFragment(af); err == nil {
			af2 = d
		}
		if d, err := decodeFragment(bf); err == nil {
			bf2 = d
		}
		if af2 != bf2 {
			return false
		}
	}
	return sameDocPath(ab, bb)
}

func decodeFragment(s string) (string, error) {
	return url.PathUnescape(s)
}

// findBookmark returns the bookmark for dest anywhere, or
// in folder when folder is non-nil.
func (st *bookmarkStore) findBookmark(dest string, folder *bmItem) *bmItem {
	var found *bmItem
	var walk func(it *bmItem)
	walk = func(it *bmItem) {
		if found != nil {
			return
		}
		for _, c := range it.children {
			if c.kind == bmBookmark && bookmarkSameDest(c.dest, dest) {
				found = c
				return
			}
			walk(c)
		}
	}
	if folder != nil {
		for _, c := range folder.children {
			if c.kind == bmBookmark && bookmarkSameDest(c.dest, dest) {
				return c
			}
		}
		return nil
	}
	walk(st.root)
	return found
}

func (st *bookmarkStore) isBookmarked(dest string) bool {
	return dest != "" && st.findBookmark(dest, nil) != nil
}

// folderByPath resolves a "A › B" breadcrumb ("" is root).
func (st *bookmarkStore) folderByPath(path string) *bmItem {
	if strings.TrimSpace(path) == "" {
		return st.root
	}
	cur := st.root
	for _, part := range strings.Split(path, " › ") {
		var next *bmItem
		for _, c := range cur.children {
			if c.kind == bmFolder && strings.EqualFold(c.name, part) {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		cur = next
	}
	return cur
}

// folderPaths lists every folder breadcrumb, root first.
func (st *bookmarkStore) folderPaths() []string {
	paths := []string{""}
	var walk func(it *bmItem)
	walk = func(it *bmItem) {
		for _, c := range it.children {
			if c.kind == bmFolder {
				paths = append(paths, c.folderPath())
				walk(c)
			}
		}
	}
	walk(st.root)
	return paths
}

func siblingFolderExists(parent *bmItem, name string, except *bmItem) bool {
	for _, c := range parent.children {
		if c != except && c.kind == bmFolder &&
			strings.EqualFold(c.name, name) {
			return true
		}
	}
	return false
}

// ensureFolderPath creates the breadcrumb's folders as
// needed (the dialog's inline new folder, typed as a path).
func (st *bookmarkStore) ensureFolderPath(path string) (*bmItem, error) {
	cur := st.root
	if strings.TrimSpace(path) == "" {
		return cur, nil
	}
	for _, part := range strings.Split(path, " › ") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var next *bmItem
		for _, c := range cur.children {
			if c.kind == bmFolder && strings.EqualFold(c.name, part) {
				next = c
				break
			}
		}
		if next == nil {
			if cur.depth()+1 > 6 {
				return nil, fmt.Errorf("folders nest at most 6 deep (Markdown headings)")
			}
			next = &bmItem{kind: bmFolder, name: part, parent: cur}
			cur.children = append(cur.children, next)
		}
		cur = next
	}
	return cur, nil
}

// addOrEdit places dest with title in folder, editing an
// existing same-folder entry (item 6). It returns the item.
func (st *bookmarkStore) addOrEdit(folder *bmItem, title, dest string) *bmItem {
	if existing := st.findBookmark(dest, folder); existing != nil {
		existing.name = title
		return existing
	}
	it := &bmItem{kind: bmBookmark, name: title, dest: dest, parent: folder}
	folder.children = append(folder.children, it)
	return it
}

func removeBMItem(it *bmItem) {
	if it.parent == nil {
		return
	}
	sibs := it.parent.children
	for i, c := range sibs {
		if c == it {
			it.parent.children = append(sibs[:i], sibs[i+1:]...)
			break
		}
	}
	it.parent = nil
}

// moveBMItem moves it into folder, refusing cycles and
// same-folder duplicates.
func (st *bookmarkStore) moveBMItem(it, folder *bmItem) error {
	for p := folder; p != nil; p = p.parent {
		if p == it {
			return fmt.Errorf("cannot move a folder into itself")
		}
	}
	if it.kind == bmBookmark {
		if existing := st.findBookmark(it.dest, folder); existing != nil && existing != it {
			return fmt.Errorf("already in that folder")
		}
	}
	if it.kind == bmFolder && siblingFolderExists(folder, it.name, it) {
		return fmt.Errorf("a folder %q already exists there", it.name)
	}
	removeBMItem(it)
	it.parent = folder
	folder.children = append(folder.children, it)
	return nil
}

// reorderBMItem swaps it with the neighbouring visible
// sibling (folder or bookmark) in dir (-1/+1).
func reorderBMItem(it *bmItem, dir int) bool {
	if it.parent == nil {
		return false
	}
	sibs := it.parent.children
	idx := -1
	for i, c := range sibs {
		if c == it {
			idx = i
		}
	}
	if idx < 0 {
		return false
	}
	for j := idx + dir; j >= 0 && j < len(sibs); j += dir {
		if sibs[j].kind == bmRaw {
			continue
		}
		// Folders stay above bookmarks: only swap within
		// the same kind group.
		if sibs[j].kind != it.kind {
			return false
		}
		sibs[idx], sibs[j] = sibs[j], sibs[idx]
		return true
	}
	return false
}

// sortedBMChildren is a folder's display order: folders
// above bookmarks, then the sort mode. Raw lines are not
// displayed. Manual order is the file order; title sorts
// by name; recent reverses manual (newest appended last
// in the file, so reverse is most-recently-added first).
func sortedBMChildren(folder *bmItem, mode string) []*bmItem {
	var folders, marks []*bmItem
	for _, c := range folder.children {
		switch c.kind {
		case bmFolder:
			folders = append(folders, c)
		case bmBookmark:
			marks = append(marks, c)
		}
	}
	apply := func(items []*bmItem) {
		switch mode {
		case "title":
			sort.SliceStable(items, func(i, j int) bool {
				return strings.ToLower(items[i].name) <
					strings.ToLower(items[j].name)
			})
		case "recent":
			for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	apply(folders)
	apply(marks)
	return append(folders, marks...)
}

// searchBookmarks returns bookmarks matching query over
// title, destination and folder path.
func (st *bookmarkStore) searchBookmarks(query string) []*bmItem {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []*bmItem
	var walk func(it *bmItem)
	walk = func(it *bmItem) {
		for _, c := range it.children {
			if c.kind == bmBookmark {
				hay := strings.ToLower(c.name + " " + c.dest + " " +
					c.parentFolderPath())
				if q == "" || strings.Contains(hay, q) {
					out = append(out, c)
				}
			}
			walk(c)
		}
	}
	walk(st.root)
	return out
}

// bookmarkBroken reports a destination that cannot open:
// a missing local file, or a Joplin note with Joplin
// unconfigured. Web destinations are never probed.
func bookmarkBroken(cfg Config, dest string) string {
	base, _ := splitFragment(dest)
	switch {
	case isRemoteURL(base):
		return ""
	case isJoplinURI(base):
		if !joplinConfigured(cfg) {
			return "Joplin not configured"
		}
		return ""
	default:
		if _, err := os.Stat(base); err != nil {
			return "missing"
		}
		return ""
	}
}

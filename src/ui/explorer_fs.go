package ui

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/paulolc/zogg/src/utils"
)

// Filesystem provider for EXPLORE (design B33). Read-only
// navigation: directories plus files zogg can preview or
// open meaningfully. Unsupported files are hidden behind a
// dimmed count with a toggle (item 23 as revised).

var exploreTextExts = map[string]bool{
	".md": true, ".mdown": true, ".mkdn": true, ".mkd": true,
	".markdown": true, ".txt": true, ".text": true,
	".html": true, ".htm": true, ".xhtml": true,
	".go": true, ".py": true, ".js": true, ".ts": true,
	".tsx": true, ".jsx": true, ".rs": true, ".c": true,
	".h": true, ".cpp": true, ".cc": true, ".hpp": true,
	".java": true, ".rb": true, ".sh": true, ".bash": true,
	".zsh": true, ".fish": true, ".lua": true, ".pl": true,
	".php": true, ".swift": true, ".kt": true, ".scala": true,
	".json": true, ".yaml": true, ".yml": true, ".toml": true,
	".ini": true, ".cfg": true, ".conf": true, ".env": true,
	".xml": true, ".csv": true, ".tsv": true, ".sql": true,
	".css": true, ".scss": true, ".less": true,
	".gitignore": true, ".dockerignore": true,
	".log": true, ".org": true, ".rst": true, ".tex": true,
	".vim": true, ".el": true, ".lisp": true, ".clj": true,
	".ex": true, ".exs": true, ".erl": true, ".hs": true,
	".ml": true, ".r": true, ".jl": true, ".zig": true,
	".nix": true, ".tf": true, ".proto": true, ".graphql": true,
}

var exploreImageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".bmp": true,
}

func exploreFileSupported(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if exploreTextExts[ext] || exploreImageExts[ext] {
		return true
	}
	if ext != "" {
		return false
	}
	// Extensionless: sniff a prefix for text.
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	return looksLikeText(buf[:n])
}

func looksLikeText(b []byte) bool {
	if len(b) == 0 {
		return true
	}
	if !utf8.Valid(b) {
		// A truncated final rune is fine; NUL is not.
	}
	for _, c := range b {
		if c == 0 {
			return false
		}
	}
	return true
}

// --- .gitignore (small matcher) ---

type ignoreRule struct {
	pattern string
	negate  bool
	dirOnly bool
	base    string // directory the .gitignore lives in
}

func loadIgnoreRules(dir string) []ignoreRule {
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return nil
	}
	var rules []ignoreRule
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := ignoreRule{base: dir}
		if strings.HasPrefix(line, "!") {
			r.negate = true
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		r.pattern = strings.TrimPrefix(line, "/")
		if r.pattern != "" {
			rules = append(rules, r)
		}
	}
	return rules
}

func ignoreRulesFor(root, dir string) []ignoreRule {
	var rules []ignoreRule
	// Ancestors from root down to dir.
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return loadIgnoreRules(dir)
	}
	cur := root
	rules = append(rules, loadIgnoreRules(cur)...)
	if rel != "." {
		for _, part := range strings.Split(rel, string(os.PathSeparator)) {
			cur = filepath.Join(cur, part)
			rules = append(rules, loadIgnoreRules(cur)...)
		}
	}
	return rules
}

func (r ignoreRule) matches(p string, isDir bool) bool {
	if r.dirOnly && !isDir {
		// A directory pattern also ignores everything under
		// a matching directory; handled by prefix check.
	}
	rel, err := filepath.Rel(r.base, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	rel = filepath.ToSlash(rel)
	pat := r.pattern
	if !strings.Contains(pat, "/") {
		// Matches any path component.
		for _, part := range strings.Split(rel, "/") {
			if ok, _ := path.Match(pat, part); ok {
				return true
			}
		}
		return false
	}
	if ok, _ := path.Match(pat, rel); ok {
		return true
	}
	// Directory prefix.
	if strings.HasPrefix(rel, strings.TrimSuffix(pat, "/**")+"/") {
		return true
	}
	if strings.HasPrefix(pat, "**/") {
		if ok, _ := path.Match(pat[3:], path.Base(rel)); ok {
			return true
		}
	}
	return false
}

func isIgnored(rules []ignoreRule, p string, isDir bool) bool {
	ignored := false
	for _, r := range rules {
		if r.matches(p, isDir) {
			ignored = !r.negate
		}
	}
	return ignored
}

// --- listing ---

func sortExploreFiles(nodes []*exploreNode, mode string) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		aDir := a.kind == exploreDir || a.kind == exploreCollection
		bDir := b.kind == exploreDir || b.kind == exploreCollection
		if aDir != bDir {
			return aDir
		}
		switch mode {
		case "updated":
			if a.updated != b.updated {
				return a.updated > b.updated
			}
		case "size":
			if a.size != b.size {
				return a.size > b.size
			}
		}
		return strings.ToLower(a.label) < strings.ToLower(b.label)
	})
}

func listExploreDir(cfg Config, n *exploreNode, sortMode string, showHidden, showUnsupported bool) ([]*exploreNode, error) {
	dir := n.path
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	root := n.rootPath
	if root == "" {
		root = dir
	}
	rules := ignoreRulesFor(root, dir)
	var nodes []*exploreNode
	hiddenCount, unsupportedCount := 0, 0

	// Parent entry: personal mode can walk to the filesystem
	// root; shell mode stops at the confinement root.
	parent := filepath.Dir(dir)
	if parent != dir && (!cfg.ShellMode || cfg.servedPath(parent)) {
		if n.kind != exploreRoot || true {
			nodes = append(nodes, &exploreNode{
				id: "files:" + parent, provider: "files", kind: exploreDir,
				label: "..", detail: parent, path: parent, rootPath: root,
				expandable: true, ancestors: n.ancestors,
			})
		}
	}
	// All Markdown virtual collection at a Files root.
	if n.kind == exploreRoot {
		nodes = append(nodes, &exploreNode{
			id: n.id + ":all-markdown", provider: "files",
			kind: exploreCollection, label: "All Markdown",
			detail: "recursive", path: dir, rootPath: root,
			context: "Files/All Markdown", expandable: true,
		})
	}

	canonDir, _ := filepath.EvalSymlinks(dir)
	ancestors := append(append([]string(nil), n.ancestors...), canonDir)

	for _, e := range entries {
		name := e.Name()
		full := filepath.Join(dir, name)
		hidden := strings.HasPrefix(name, ".")
		if cfg.ShellMode && !cfg.servedPath(full) {
			// Shell confinement also hides dotfiles.
			if hidden {
				hiddenCount++
			}
			continue
		}
		if hidden && !showHidden {
			hiddenCount++
			continue
		}
		info, statErr := os.Stat(full) // follows symlinks
		linfo, _ := e.Info()
		isDir := false
		broken := false
		var size, updated int64
		if statErr != nil {
			broken = true
			if linfo != nil {
				size = linfo.Size()
				updated = linfo.ModTime().UnixMilli()
			}
		} else {
			isDir = info.IsDir()
			size = info.Size()
			updated = info.ModTime().UnixMilli()
		}
		ignored := isIgnored(rules, full, isDir)
		if ignored && !showHidden && !cfg.ShowAllFiles {
			hiddenCount++
			continue
		}
		node := &exploreNode{
			id: "files:" + full, provider: "files",
			label: name, path: full, rootPath: root,
			hidden: hidden, ignored: ignored, broken: broken,
			size: size, updated: updated, ancestors: ancestors,
			context: "Files/" + filepath.Dir(full),
		}
		if broken {
			node.kind = exploreFile
			node.detail = "⚠ broken symlink"
			nodes = append(nodes, node)
			continue
		}
		if isDir {
			node.kind = exploreDir
			node.expandable = true
			if canon, err := filepath.EvalSymlinks(full); err == nil {
				for _, a := range ancestors {
					if a == canon {
						node.detail = "↺ symlink cycle"
						node.expandable = false
						node.broken = true
					}
				}
			}
			if _, err := os.ReadDir(full); err != nil {
				node.detail = "⚠ unreadable"
			}
			nodes = append(nodes, node)
			continue
		}
		node.kind = exploreFile
		if !exploreFileSupported(full) {
			node.unsupported = true
			if !showUnsupported {
				unsupportedCount++
				continue
			}
			node.detail = "unsupported"
		}
		nodes = append(nodes, node)
	}
	sortExploreFiles(nodes, sortMode)
	// Keep .. and All Markdown first regardless of sort.
	var head, rest []*exploreNode
	for _, x := range nodes {
		if x.label == ".." || x.label == "All Markdown" {
			head = append(head, x)
		} else {
			rest = append(rest, x)
		}
	}
	sort.SliceStable(head, func(i, j int) bool { return head[i].label == ".." })
	nodes = append(head, rest...)
	if hiddenCount > 0 || unsupportedCount > 0 {
		var parts []string
		if unsupportedCount > 0 {
			parts = append(parts, fmt.Sprintf("%d unsupported hidden (u)", unsupportedCount))
		}
		if hiddenCount > 0 {
			parts = append(parts, fmt.Sprintf("%d hidden (.)", hiddenCount))
		}
		nodes = append(nodes, &exploreNode{
			id: n.id + ":counts", provider: "files", kind: exploreInfo,
			label: strings.Join(parts, " · "),
		})
	}
	return nodes, nil
}

func listAllMarkdown(cfg Config, n *exploreNode, showHidden bool) ([]*exploreNode, error) {
	root := n.path
	var nodes []*exploreNode
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") && !showHidden {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if cfg.ShellMode && !cfg.servedPath(p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".md" && ext != ".markdown" && ext != ".mdown" && ext != ".mkd" && ext != ".mkdn" {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		var updated int64
		if info, err := d.Info(); err == nil {
			updated = info.ModTime().UnixMilli()
		}
		nodes = append(nodes, &exploreNode{
			id: "files:" + p, provider: "files", kind: exploreFile,
			label: name, detail: filepath.Dir(rel), path: p,
			rootPath: n.rootPath, updated: updated,
			context: "Files/All Markdown",
		})
		if len(nodes) >= 5000 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.SliceStable(nodes, func(i, j int) bool {
		return strings.ToLower(nodes[i].path) < strings.ToLower(nodes[j].path)
	})
	return nodes, err
}

func searchFileNodes(cfg Config, root, query string, showHidden bool) ([]*exploreNode, error) {
	q := strings.ToLower(query)
	var nodes []*exploreNode
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") && !showHidden {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if cfg.ShellMode && !cfg.servedPath(p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.Contains(strings.ToLower(name), q) {
			return nil
		}
		if !exploreFileSupported(p) {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		nodes = append(nodes, &exploreNode{
			id: "files:" + p, provider: "files", kind: exploreFile,
			label: name, detail: filepath.Dir(rel), path: p,
			rootPath: root, context: "Files/Search/" + query,
		})
		if len(nodes) >= 1000 {
			return filepath.SkipAll
		}
		return nil
	})
	return nodes, err
}

// --- preview loading ---

const explorePreviewLimit = 1 << 20 // 1 MiB bounded prefix

func loadExplorePreview(cfg Config, n *exploreNode) (*markdown, error) {
	switch n.provider {
	case "joplin":
		return loadJoplinPreview(cfg, n)
	default:
		return loadFilePreview(cfg, n)
	}
}

func loadFilePreview(cfg Config, n *exploreNode) (*markdown, error) {
	switch n.kind {
	case exploreRoot, exploreDir, exploreCollection:
		body := fmt.Sprintf("# %s\n\n%s\n", n.label, n.path)
		if n.detail != "" && n.detail != n.path {
			body += "\n" + n.detail + "\n"
		}
		if entries, err := os.ReadDir(n.path); err == nil {
			body += fmt.Sprintf("\n%d entries. Enter expands; move to a file to preview it.\n", len(entries))
		}
		return &markdown{localPath: n.path, Note: n.label, Body: body}, nil
	case exploreInfo:
		return &markdown{Note: n.label, Body: "# " + n.label + "\n"}, nil
	}
	if n.broken {
		return &markdown{
			localPath: n.path, Note: n.label,
			Body: fmt.Sprintf("# %s\n\n⚠ %s\n\n`%s`\n", n.label, n.detail, n.path),
		}, nil
	}
	if cfg.ShellMode && !cfg.servedPath(n.path) {
		return nil, fmt.Errorf("outside the served root")
	}
	info, err := os.Stat(n.path)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(n.path))
	if exploreImageExts[ext] {
		body := fmt.Sprintf("# %s\n\n![%s](%s)\n\n%s · %s\n",
			n.label, n.label, n.path, humanSize(info.Size()),
			info.ModTime().Format("2006-01-02 15:04"))
		return &markdown{localPath: n.path, Note: n.label, Body: body, Modtime: info.ModTime()}, nil
	}
	if n.unsupported || !exploreFileSupported(n.path) {
		body := fmt.Sprintf("# %s\n\nUnsupported file type.\n\n- Path: `%s`\n- Size: %s\n- Modified: %s\n",
			n.label, n.path, humanSize(info.Size()),
			info.ModTime().Format("2006-01-02 15:04"))
		return &markdown{localPath: n.path, Note: n.label, Body: body, Modtime: info.ModTime()}, nil
	}
	if info.Size() > explorePreviewLimit && !utils.IsHTMLFile(n.path) {
		f, err := os.Open(n.path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, explorePreviewLimit))
		if err != nil {
			return nil, err
		}
		body := string(data)
		if !utils.IsMarkdownFile(n.path) {
			body = utils.WrapCodeBlock(body, strings.TrimPrefix(ext, "."))
		}
		body += fmt.Sprintf("\n\n---\n\nPreview truncated at %s of %s.\n",
			humanSize(explorePreviewLimit), humanSize(info.Size()))
		return &markdown{localPath: n.path, Note: n.label, Body: body, Modtime: info.ModTime()}, nil
	}
	body, err := loadLocalDocumentBody(cfg, n.path)
	if err != nil {
		return nil, err
	}
	return &markdown{localPath: n.path, Note: n.label, Body: body, Modtime: info.ModTime()}, nil
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GiB", float64(n)/(1024*1024*1024))
	}
}

// loadExploreChildren dispatches to the node's provider.
func loadExploreChildren(cfg Config, n *exploreNode, sortFiles, sortJoplin string, showHidden, showUnsupported bool) ([]*exploreNode, error) {
	if n.provider == "joplin" {
		return loadJoplinChildren(cfg, n, sortJoplin)
	}
	if n.kind == exploreCollection && strings.HasSuffix(n.id, ":all-markdown") {
		return listAllMarkdown(cfg, n, showHidden)
	}
	return listExploreDir(cfg, n, sortFiles, showHidden, showUnsupported)
}

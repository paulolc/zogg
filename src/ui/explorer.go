package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// EXPLORE tab (designs B33+B34, v2.12.0): one virtual
// explorer engine over two providers — the filesystem and
// Joplin. Moving the selection previews the document in the
// body without a history stop; Enter commits it to history
// and focuses the body; Esc abandons the preview and
// restores the previous document exactly.

type exploreKind int

const (
	exploreRoot exploreKind = iota
	exploreDir
	exploreFile
	exploreCollection // virtual collection (All Markdown, Recent, …)
	exploreNotebook
	exploreTag
	exploreNote
	exploreAttachment
	exploreInfo // non-openable row (counts, errors, empty)
)

type exploreNode struct {
	id       string
	provider string // "files" or "joplin"
	kind     exploreKind
	label    string
	detail   string // dim suffix: notebook, date, badges, snippet
	path     string // filesystem path, when any
	joplinID string // note/folder/tag/resource ID, when any
	context  string // collection context for history, e.g. Joplin/Tags/work

	parent   *exploreNode
	children []*exploreNode
	depth    int

	expandable bool
	expanded   bool
	loaded     bool
	loading    bool
	loadErr    string

	unsupported bool
	ignored     bool
	hidden      bool
	broken      bool
	size        int64
	updated     int64 // unix ms

	// Joplin note rows carry the list record so preview and
	// badges need no extra fetch; attachments likewise.
	note     *joplinNote
	resource *joplinResource
	notebook string

	// ancestors holds canonical directory paths for symlink
	// cycle detection (filesystem provider).
	ancestors []string
	// rootPath is the confinement/search root for a Files
	// root and everything under it.
	rootPath string
	// hiddenCount/unsupportedCount describe entries the
	// listing withheld, shown as a dimmed count row.
	hiddenCount      int
	unsupportedCount int
}

func (n *exploreNode) isDocument() bool {
	switch n.kind {
	case exploreFile, exploreNote, exploreAttachment:
		return !n.broken
	}
	return false
}

func (n *exploreNode) documentPath() string {
	switch n.kind {
	case exploreFile:
		return n.path
	case exploreNote:
		return joplinNoteURI(n.joplinID)
	case exploreAttachment:
		return "joplin://resource/" + n.joplinID
	}
	return ""
}

type exploreInputMode int

const (
	exploreInputNone exploreInputMode = iota
	exploreInputFilter
	exploreInputSearch
)

// previewSaved is the committed document/view an explorer
// preview temporarily displaced; Esc restores it.
type previewSaved struct {
	doc          markdown
	hasDoc       bool
	remoteBase   string
	renderedPath string
	renderedNote string
	histIdx      int
	yoff         int
	selIdx       int
	hoff         int
	folds        map[string]bool
	navTab       navTabKind
}

type explorerState struct {
	roots []*exploreNode
	rows  []*exploreNode
	byID  map[string]*exploreNode

	inputMode exploreInputMode
	input     string
	filter    string

	sortFiles  string // name|updated|size
	sortJoplin string // updated|title|created

	showHidden      bool
	showUnsupported bool
	status          string

	previewGen    int
	previewNodeID string
	previewActive bool
	saved         *previewSaved

	lastClickNode string
	lastClickAt   time.Time

	joplinStatus       string // "", "connected", error text
	pendingJoplinNotes bool
}

type exploreChildrenMsg struct {
	nodeID   string
	children []*exploreNode
	err      error
}

type explorePreviewTickMsg struct{ gen int }

type explorePreviewMsg struct {
	gen    int
	nodeID string
	md     *markdown
	err    error
}

type exploreSearchMsg struct {
	provider string
	query    string
	children []*exploreNode
	err      error
}

type exploreDownloadMsg struct {
	name string
	path string
	err  error
}

// ensureExplorer builds the roots on first use: Files at
// the current document's directory (shell root in shell
// mode), any configured extra roots, and Joplin when
// configured.
func (m *pagerModel) ensureExplorer() tea.Cmd {
	if m.explore.roots != nil {
		return nil
	}
	cfg := m.common.cfg
	if m.explore.sortFiles == "" {
		m.explore.sortFiles = "name"
	}
	if m.explore.sortJoplin == "" {
		m.explore.sortJoplin = "updated"
	}
	m.explore.showHidden = cfg.ShowAllFiles
	m.explore.byID = map[string]*exploreNode{}

	start := m.explorerStartDir()
	files := &exploreNode{
		id: "files:" + start, provider: "files", kind: exploreRoot,
		label: "Files", detail: start, path: start, rootPath: start,
		expandable: true, expanded: true,
	}
	m.explore.roots = append(m.explore.roots, files)

	names := make([]string, 0, len(cfg.ExplorerRoots))
	for name := range cfg.ExplorerRoots {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := cfg.ExplorerRoots[name]
		if !filepath.IsAbs(path) {
			path = filepath.Join(m.common.cwd, path)
		}
		path = filepath.Clean(path)
		if cfg.ShellMode && !cfg.servedPath(path) {
			continue
		}
		m.explore.roots = append(m.explore.roots, &exploreNode{
			id: "files:" + path, provider: "files", kind: exploreRoot,
			label: name, detail: path, path: path, rootPath: path,
			expandable: true,
		})
	}

	if joplinConfigured(cfg) {
		joplin := &exploreNode{
			id: "joplin:", provider: "joplin", kind: exploreRoot,
			label: "Joplin", expandable: true, expanded: true,
		}
		for _, c := range []struct{ id, label string }{
			{"joplin:notebooks", "Notebooks"},
			{"joplin:tags", "Tags"},
			{"joplin:recent", "Recent"},
			{"joplin:todos", "Todos"},
			{"joplin:search", "Search"},
			{"joplin:conflicts", "Conflicts"},
			{"joplin:trash", "Trash"},
		} {
			child := &exploreNode{
				id: c.id, provider: "joplin", kind: exploreCollection,
				label: c.label, context: "Joplin/" + c.label,
				expandable: true, parent: joplin, depth: 1,
			}
			joplin.children = append(joplin.children, child)
		}
		joplin.loaded = true
		m.explore.roots = append(m.explore.roots, joplin)
	}
	m.rebuildExploreRows()
	return m.loadExploreNode(files)
}

func (m *pagerModel) explorerStartDir() string {
	cfg := m.common.cfg
	if cfg.ShellMode {
		return cfg.shellRoot()
	}
	{
		p := m.currentDocument.localPath
		if p != "" && !isRemoteURL(p) && !isJoplinURI(p) {
			return filepath.Dir(p)
		}
	}
	if m.common.cwd != "" {
		return m.common.cwd
	}
	return "."
}

// rebuildExploreRows flattens the visible tree, applying
// the title filter (ancestors of matches are kept).
func (m *pagerModel) rebuildExploreRows() {
	m.explore.byID = map[string]*exploreNode{}
	var rows []*exploreNode
	var walk func(n *exploreNode)
	walk = func(n *exploreNode) {
		m.explore.byID[n.id] = n
		rows = append(rows, n)
		if n.expanded {
			for _, c := range n.children {
				c.parent = n
				c.depth = n.depth + 1
				walk(c)
			}
		}
	}
	for _, r := range m.explore.roots {
		r.depth = 0
		walk(r)
	}
	if f := strings.ToLower(strings.TrimSpace(m.explore.filter)); f != "" {
		keep := map[*exploreNode]bool{}
		for _, n := range rows {
			if strings.Contains(strings.ToLower(n.label+" "+n.detail), f) {
				for p := n; p != nil; p = p.parent {
					keep[p] = true
				}
			}
		}
		filtered := rows[:0]
		for _, n := range rows {
			if keep[n] {
				filtered = append(filtered, n)
			}
		}
		rows = filtered
	}
	m.explore.rows = rows
	if m.tocSel >= len(rows) {
		m.tocSel = max(0, len(rows)-1)
	}
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	m.clampTocOffset()
}

func (m *pagerModel) exploreSelected() *exploreNode {
	if m.tocSel < 0 || m.tocSel >= len(m.explore.rows) {
		return nil
	}
	return m.explore.rows[m.tocSel]
}

// loadExploreNode starts an async children load when the
// node is expandable and not yet loaded.
func (m *pagerModel) loadExploreNode(n *exploreNode) tea.Cmd {
	if n == nil || !n.expandable || n.loaded || n.loading {
		return nil
	}
	n.loading = true
	cfg := m.common.cfg
	sortFiles, sortJoplin := m.explore.sortFiles, m.explore.sortJoplin
	showHidden, showUnsupported := m.explore.showHidden, m.explore.showUnsupported
	return func() tea.Msg {
		children, err := loadExploreChildren(cfg, n, sortFiles, sortJoplin, showHidden, showUnsupported)
		return exploreChildrenMsg{nodeID: n.id, children: children, err: err}
	}
}

func (m *pagerModel) onExploreChildren(msg exploreChildrenMsg) tea.Cmd {
	n := m.explore.byID[msg.nodeID]
	if n == nil {
		// The tree was rebuilt; find by scanning roots.
		n = findExploreNode(m.explore.roots, msg.nodeID)
	}
	if n == nil {
		return nil
	}
	n.loading = false
	if msg.err != nil {
		n.loadErr = msg.err.Error()
		n.loaded = true
		n.children = []*exploreNode{{
			id: n.id + ":error", provider: n.provider, kind: exploreInfo,
			label: "⚠ " + msg.err.Error(),
		}}
		if n.provider == "joplin" {
			m.explore.joplinStatus = "unreachable"
		}
	} else {
		n.loadErr = ""
		n.loaded = true
		n.children = msg.children
		if n.provider == "joplin" {
			m.explore.joplinStatus = "connected"
		}
	}
	m.rebuildExploreRows()
	return nil
}

func findExploreNode(roots []*exploreNode, id string) *exploreNode {
	for _, r := range roots {
		if r.id == id {
			return r
		}
		if found := findExploreNode(r.children, id); found != nil {
			return found
		}
	}
	return nil
}

// scheduleExplorePreview debounces preview loads while the
// selection moves.
func (m *pagerModel) scheduleExplorePreview() tea.Cmd {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	m.explore.previewGen++
	gen := m.explore.previewGen
	m.explore.previewNodeID = n.id
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return explorePreviewTickMsg{gen: gen}
	})
}

func (m *pagerModel) onExplorePreviewTick(msg explorePreviewTickMsg) tea.Cmd {
	if msg.gen != m.explore.previewGen || m.navTab != navTabExplore {
		return nil
	}
	n := m.explore.byID[m.explore.previewNodeID]
	if n == nil {
		return nil
	}
	if n.documentPath() != "" && n.documentPath() == m.renderedPath && !m.explore.previewActive {
		return nil // already showing it
	}
	cfg := m.common.cfg
	gen := msg.gen
	return func() tea.Msg {
		md, err := loadExplorePreview(cfg, n)
		return explorePreviewMsg{gen: gen, nodeID: n.id, md: md, err: err}
	}
}

func (m *pagerModel) onExplorePreview(msg explorePreviewMsg) tea.Cmd {
	if msg.gen != m.explore.previewGen || m.navTab != navTabExplore {
		return nil
	}
	if msg.err != nil {
		m.explore.status = msg.err.Error()
		return nil
	}
	if msg.md == nil {
		return nil
	}
	if !m.explore.previewActive {
		m.explore.saved = &previewSaved{
			doc: m.currentDocument, hasDoc: m.renderedPath != "", remoteBase: m.remoteBase,
			renderedPath: m.renderedPath, renderedNote: m.renderedNote,
			histIdx: m.histIdx, yoff: m.viewport.YOffset(),
			selIdx: m.selIdx, hoff: m.hoff,
			folds: cloneFoldState(m.foldState), navTab: m.navTab,
		}
		m.explore.previewActive = true
	}
	m.explore.status = ""
	return m.openPreviewDoc(msg.md)
}

func cloneFoldState(in map[string]bool) map[string]bool {
	if in == nil {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// commitExplorePreview turns the preview into a history
// stop and focuses the body. When no preview is showing
// (selection moved faster than the debounce), it loads the
// selected document directly as a commit.
func (m *pagerModel) commitExploreSelection() tea.Cmd {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	switch n.kind {
	case exploreRoot, exploreDir, exploreCollection, exploreNotebook, exploreTag:
		return m.toggleExploreNode(n)
	case exploreInfo:
		return nil
	case exploreAttachment:
		if n.resource != nil && n.resource.isImage() {
			// fall through to document commit
		} else {
			return m.downloadExploreAttachment(n)
		}
	}
	if m.explore.previewActive && m.explore.previewNodeID == n.id {
		m.explore.previewActive = false
		saved := m.explore.saved
		m.explore.saved = nil
		// Record the displaced document as the previous
		// stop, then the preview as the current stop.
		if saved != nil && saved.hasDoc && saved.renderedPath != "" {
			m.fixPreviewHistory(saved, n)
		} else {
			// No displaced document: the preview becomes
			// the first/only stop.
			m.hist = []histEntry{{path: m.renderedPath, note: m.renderedNote,
				title: documentTitle(m.currentDocument), context: n.context}}
			m.histIdx = 0
		}
		m.navFocus = navFocusBody
		m.tocSavedSel = m.selIdx
		cmd := m.syncNotesForDocument()
		m.saveSession()
		return cmd
	}
	// No preview yet: abandon any stale preview state and
	// load as an ordinary navigation.
	m.explore.previewActive = false
	m.explore.saved = nil
	cfg := m.common.cfg
	m.navFocus = navFocusBody
	return func() tea.Msg {
		md, err := loadExplorePreview(cfg, n)
		if err != nil {
			return errMsg{err: err}
		}
		return openDocMsg{md: *md}
	}
}

// fixPreviewHistory rewrites the history stack after a
// preview commit: [.., saved, preview] with the preview
// current. captureHistoryStop has already appended/updated
// a stop for the preview document.
func (m *pagerModel) fixPreviewHistory(saved *previewSaved, n *exploreNode) {
	previewPath := m.renderedPath
	// Remove any stop captureHistoryStop just made for the
	// preview at the saved index, then rebuild the tail.
	if saved.histIdx >= 0 && saved.histIdx < len(m.hist) {
		m.hist = m.hist[:saved.histIdx+1]
		m.hist[saved.histIdx] = histEntry{
			path: saved.renderedPath, note: saved.renderedNote,
			title: documentTitle(saved.doc), yoff: saved.yoff,
			sel: saved.selIdx, hoff: saved.hoff, folds: saved.folds,
		}
		m.histIdx = saved.histIdx
	}
	title := documentTitle(m.currentDocument)
	m.hist = append(m.hist, histEntry{
		path: previewPath, note: m.renderedNote, title: title,
		context: n.context,
	})
	m.histIdx = len(m.hist) - 1
}

// abandonExplorePreview restores the committed document a
// preview displaced.
func (m *pagerModel) abandonExplorePreview() tea.Cmd {
	if !m.explore.previewActive || m.explore.saved == nil {
		m.explore.previewActive = false
		m.explore.saved = nil
		return nil
	}
	saved := m.explore.saved
	m.explore.previewActive = false
	m.explore.saved = nil
	m.explore.previewGen++ // cancel pending preview loads
	if !saved.hasDoc {
		return nil
	}
	m.pendingRestore = &histEntry{
		path: saved.renderedPath, note: saved.renderedNote,
		yoff: saved.yoff, sel: saved.selIdx, hoff: saved.hoff,
		folds: saved.folds,
	}
	m.histIdx = saved.histIdx
	return m.openPreviewDoc(&saved.doc)
}

func (m *pagerModel) toggleExploreNode(n *exploreNode) tea.Cmd {
	if !n.expandable {
		return nil
	}
	n.expanded = !n.expanded
	m.rebuildExploreRows()
	if n.expanded {
		return tea.Batch(m.loadExploreNode(n), m.scheduleExplorePreview())
	}
	return m.scheduleExplorePreview()
}

func (m *pagerModel) moveExploreSelection(delta int) tea.Cmd {
	if len(m.explore.rows) == 0 {
		return nil
	}
	m.tocSel = min(max(0, m.tocSel+delta), len(m.explore.rows)-1)
	m.clampTocOffset()
	return m.scheduleExplorePreview()
}

func (m *pagerModel) pageExploreSelection(delta int) tea.Cmd {
	page := max(1, m.tocVisibleRows())
	return m.moveExploreSelection(delta * page)
}

// refreshExplore reloads the selected node's children (or
// its parent collection) and the current Joplin note.
func (m *pagerModel) refreshExplore() tea.Cmd {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	target := n
	if !n.expandable && n.parent != nil {
		target = n.parent
	}
	target.loaded = false
	target.loading = false
	target.children = nil
	cmd := m.loadExploreNode(target)
	if m.currentDocument.joplinID != "" && !m.explore.previewActive {
		id := m.currentDocument.joplinID
		ctx := m.currentDocument.joplinContext
		cfg := m.common.cfg
		reload := func() tea.Msg {
			md, err := loadJoplinDocument(cfg, id, ctx)
			if err != nil {
				return errMsg{err: err}
			}
			return openDocMsg{md: *md}
		}
		return tea.Batch(cmd, reload)
	}
	return cmd
}

func (m *pagerModel) resortExplore() tea.Cmd {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	if n.provider == "joplin" {
		switch m.explore.sortJoplin {
		case "updated":
			m.explore.sortJoplin = "title"
		case "title":
			m.explore.sortJoplin = "created"
		default:
			m.explore.sortJoplin = "updated"
		}
		m.explore.status = "Joplin sort: " + m.explore.sortJoplin
	} else {
		switch m.explore.sortFiles {
		case "name":
			m.explore.sortFiles = "updated"
		case "updated":
			m.explore.sortFiles = "size"
		default:
			m.explore.sortFiles = "name"
		}
		m.explore.status = "Files sort: " + m.explore.sortFiles
	}
	// Reload loaded collections under the provider root so
	// the new order applies everywhere visible.
	var cmds []tea.Cmd
	for _, root := range m.explore.roots {
		if root.provider != n.provider {
			continue
		}
		var walk func(x *exploreNode)
		walk = func(x *exploreNode) {
			if x.loaded && x.expandable && x.kind != exploreRoot {
				x.loaded = false
				x.children = nil
				if x.expanded {
					cmds = append(cmds, m.loadExploreNode(x))
				}
			}
			for _, c := range x.children {
				walk(c)
			}
		}
		walk(root)
		if root.provider == "files" && root.loaded {
			root.loaded = false
			root.children = nil
			cmds = append(cmds, m.loadExploreNode(root))
		}
	}
	m.rebuildExploreRows()
	return tea.Batch(cmds...)
}

func (m *pagerModel) reloadExploreFiles() tea.Cmd {
	var cmds []tea.Cmd
	for _, root := range m.explore.roots {
		if root.provider != "files" {
			continue
		}
		var walk func(x *exploreNode)
		walk = func(x *exploreNode) {
			if x.loaded && x.expandable {
				x.loaded = false
				x.children = nil
				if x.expanded {
					cmds = append(cmds, m.loadExploreNode(x))
				}
			}
			for _, c := range x.children {
				walk(c)
			}
		}
		walk(root)
	}
	m.rebuildExploreRows()
	return tea.Batch(cmds...)
}

// runExploreSearch executes a filename (Files) or Joplin
// query search and installs the results as a collection.
func (m *pagerModel) runExploreSearch(query string) tea.Cmd {
	n := m.exploreSelected()
	provider := "files"
	rootPath := ""
	if n != nil {
		provider = n.provider
		rootPath = n.rootPath
		if rootPath == "" && n.parent != nil {
			rootPath = n.parent.rootPath
		}
	}
	if provider == "files" && rootPath == "" {
		rootPath = m.explorerStartDir()
	}
	cfg := m.common.cfg
	sortJoplin := m.explore.sortJoplin
	showHidden := m.explore.showHidden
	m.explore.status = "Searching…"
	return func() tea.Msg {
		var children []*exploreNode
		var err error
		if provider == "joplin" {
			children, err = searchJoplinNodes(cfg, query, sortJoplin)
		} else {
			children, err = searchFileNodes(cfg, rootPath, query, showHidden)
		}
		return exploreSearchMsg{provider: provider, query: query, children: children, err: err}
	}
}

func (m *pagerModel) onExploreSearch(msg exploreSearchMsg) tea.Cmd {
	if msg.err != nil {
		m.explore.status = msg.err.Error()
		return nil
	}
	m.explore.status = fmt.Sprintf("%d result(s) for %q", len(msg.children), msg.query)
	// Install/replace the results collection under the
	// provider root.
	for _, root := range m.explore.roots {
		if root.provider != msg.provider {
			continue
		}
		id := root.id + ":results"
		var results *exploreNode
		for _, c := range root.children {
			if c.id == id {
				results = c
			}
		}
		if results == nil {
			results = &exploreNode{
				id: id, provider: msg.provider, kind: exploreCollection,
				parent: root, expandable: true,
			}
			// Results first under Files; after Search in Joplin.
			if msg.provider == "files" {
				root.children = append([]*exploreNode{results}, root.children...)
			} else {
				root.children = append(root.children, results)
			}
		}
		results.label = "Results: " + msg.query
		results.context = root.label + "/Search/" + msg.query
		results.children = msg.children
		results.loaded = true
		results.expanded = true
		root.expanded = true
		m.rebuildExploreRows()
		for i, row := range m.explore.rows {
			if row == results {
				m.tocSel = i
				break
			}
		}
		m.clampTocOffset()
		return m.scheduleExplorePreview()
	}
	return nil
}

// exploreKey handles keys while EXPLORE has focus. It
// reports whether the key was consumed.
func (m *pagerModel) exploreKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.explore.inputMode != exploreInputNone {
		switch msg.String() {
		case keyEsc:
			m.explore.inputMode = exploreInputNone
			m.explore.input = ""
			if m.explore.filter != "" {
				m.explore.filter = ""
				m.rebuildExploreRows()
			}
			return m.scheduleExplorePreview(), true
		case keyEnter:
			mode := m.explore.inputMode
			value := strings.TrimSpace(m.explore.input)
			m.explore.inputMode = exploreInputNone
			m.explore.input = ""
			if mode == exploreInputSearch {
				if value == "" {
					return nil, true
				}
				return m.runExploreSearch(value), true
			}
			m.explore.filter = value
			m.rebuildExploreRows()
			return m.scheduleExplorePreview(), true
		case "backspace":
			runes := []rune(m.explore.input)
			if len(runes) > 0 {
				m.explore.input = string(runes[:len(runes)-1])
			}
			if m.explore.inputMode == exploreInputFilter {
				m.explore.filter = m.explore.input
				m.rebuildExploreRows()
			}
			return nil, true
		default:
			if msg.Text != "" {
				m.explore.input += msg.Text
				if m.explore.inputMode == exploreInputFilter {
					m.explore.filter = m.explore.input
					m.rebuildExploreRows()
				}
				return nil, true
			}
			return nil, true
		}
	}

	switch msg.String() {
	case "j", "down", "ctrl+n":
		return m.moveExploreSelection(1), true
	case "k", "up", "ctrl+p":
		return m.moveExploreSelection(-1), true
	case "pgdown", "ctrl+f", "space":
		return m.pageExploreSelection(1), true
	case "pgup", "ctrl+b":
		return m.pageExploreSelection(-1), true
	case "g", "home":
		m.tocSel = 0
		m.clampTocOffset()
		return m.scheduleExplorePreview(), true
	case "G", "end":
		m.tocSel = max(0, len(m.explore.rows)-1)
		m.clampTocOffset()
		return m.scheduleExplorePreview(), true
	case "l", "right":
		n := m.exploreSelected()
		if n != nil && n.expandable && !n.expanded {
			return m.toggleExploreNode(n), true
		}
		if n != nil && n.expanded && len(n.children) > 0 {
			return m.moveExploreSelection(1), true
		}
		return nil, true
	case "h", "left":
		n := m.exploreSelected()
		if n != nil && n.expandable && n.expanded && n.kind != exploreRoot {
			return m.toggleExploreNode(n), true
		}
		if n != nil && n.parent != nil {
			for i, row := range m.explore.rows {
				if row == n.parent {
					m.tocSel = i
					break
				}
			}
			m.clampTocOffset()
			return m.scheduleExplorePreview(), true
		}
		return nil, true
	case keyEnter:
		return m.commitExploreSelection(), true
	case keyEsc:
		if m.explore.filter != "" {
			m.explore.filter = ""
			m.rebuildExploreRows()
			return m.scheduleExplorePreview(), true
		}
		if m.explore.previewActive {
			return m.abandonExplorePreview(), true
		}
		m.leaveTocPanel()
		return nil, true
	case "/":
		m.explore.inputMode = exploreInputFilter
		m.explore.input = m.explore.filter
		return nil, true
	case "?":
		m.explore.inputMode = exploreInputSearch
		m.explore.input = ""
		return nil, true
	case "s":
		return m.resortExplore(), true
	case ".":
		m.explore.showHidden = !m.explore.showHidden
		m.explore.status = fmt.Sprintf("Hidden files: %v", m.explore.showHidden)
		return m.reloadExploreFiles(), true
	case "u":
		m.explore.showUnsupported = !m.explore.showUnsupported
		m.explore.status = fmt.Sprintf("Unsupported files: %v", m.explore.showUnsupported)
		return m.reloadExploreFiles(), true
	case "r":
		return m.refreshExplore(), true
	case "t", "m", "M":
		return nil, false
	}
	if msg.Text != "" {
		return nil, true
	}
	return nil, false
}

// exploreStatusLine is the status-bar text while EXPLORE
// is showing: input prompt, filter, selection, sync state.
func (m *pagerModel) exploreStatusLine() string {
	switch m.explore.inputMode {
	case exploreInputFilter:
		return "Filter: " + m.explore.input + "▌"
	case exploreInputSearch:
		n := m.exploreSelected()
		if n != nil && n.provider == "joplin" {
			return "Joplin search: " + m.explore.input + "▌"
		}
		return "Find file: " + m.explore.input + "▌"
	}
	parts := []string{}
	if m.explore.filter != "" {
		parts = append(parts, "filter: "+m.explore.filter)
	}
	if m.explore.status != "" {
		parts = append(parts, m.explore.status)
	}
	if m.explore.joplinStatus != "" {
		parts = append(parts, "Joplin "+m.explore.joplinStatus)
	}
	if n := m.exploreSelected(); n != nil && n.context != "" {
		parts = append(parts, n.context)
	}
	return strings.Join(parts, " · ")
}

// openExplorerAtJoplinNotes opens EXPLORE at
// Joplin/Notebooks/Zogg/Notes (the M index when Joplin is
// the notes backend, design B34 item 18).
func (m *pagerModel) openExplorerAtJoplinNotes() tea.Cmd {
	cmd := m.ensureExplorer()
	_ = m.switchNavTab(navTabExplore)
	m.tocOverride = tocOvrOpen
	m.tocFree = false
	m.syncTocPanel()
	m.navFocus = navFocusExplore
	// Expand Joplin > Notebooks and select Zogg/Notes when
	// it appears; the load completion re-selects.
	m.explore.pendingJoplinNotes = true
	for _, root := range m.explore.roots {
		if root.provider != "joplin" {
			continue
		}
		root.expanded = true
		for _, c := range root.children {
			if c.id == "joplin:notebooks" {
				c.expanded = true
				cmd = tea.Batch(cmd, m.loadExploreNode(c))
			}
		}
	}
	m.rebuildExploreRows()
	m.selectJoplinNotesNode()
	return cmd
}

func (m *pagerModel) selectJoplinNotesNode() bool {
	if !m.explore.pendingJoplinNotes {
		return false
	}
	// Find Zogg > Notes in the notebooks tree, expanding
	// along the way.
	notebooks := findExploreNode(m.explore.roots, "joplin:notebooks")
	if notebooks == nil {
		return false
	}
	var zogg, notes *exploreNode
	for _, c := range notebooks.children {
		if c.kind == exploreNotebook && c.label == "Zogg" {
			zogg = c
		}
	}
	if zogg == nil {
		return false
	}
	if !zogg.expanded {
		zogg.expanded = true
		_ = m.loadExploreNode(zogg)
	}
	for _, c := range zogg.children {
		if c.kind == exploreNotebook && c.label == "Notes" {
			notes = c
		}
	}
	if notes == nil {
		m.rebuildExploreRows()
		return false
	}
	notes.expanded = true
	_ = m.loadExploreNode(notes)
	m.rebuildExploreRows()
	for i, row := range m.explore.rows {
		if row == notes {
			m.tocSel = i
			m.clampTocOffset()
			m.explore.pendingJoplinNotes = false
			return true
		}
	}
	return false
}

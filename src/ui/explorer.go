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
// Joplin. Navbar semantics are one for all tabs
// (v2.12.1, superseding the B33 preview-on-selection-move
// model): the cursor walks entries without loading
// anything into the body; Enter on a document loads it
// and focuses the body, Enter on a directory/notebook/
// collection expands or collapses it in place; Right
// leaves the navbar for the body, Left walks toward the
// BACK/FORWARD buttons. l/h keep the tree walk
// (expand/child, collapse/parent).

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

	// Joplin note rows carry the list record so badges
	// need no extra fetch; attachments likewise.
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

	lastClickNode string
	lastClickAt   time.Time

	joplinStatus       string // "", "connected", error text
	pendingJoplinNotes bool
	// pendingReveal: returning from the body, expand
	// the tree until the current document is visible
	// and selected (v2.12.2); async children loads
	// advance it.
	pendingReveal bool
}

type exploreChildrenMsg struct {
	nodeID   string
	children []*exploreNode
	err      error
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
	return m.advanceReveal()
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

// loadExploreSelection is Enter in EXPLORE, with the
// navbar semantics every tab shares (v2.12.1): a
// directory/notebook/collection expands or collapses in
// place, staying in the navbar; a document loads into
// the body as an ordinary history stop and focus moves
// to the body; a non-image attachment downloads.
func (m *pagerModel) loadExploreSelection() tea.Cmd {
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
		if n.resource == nil || !n.resource.isImage() {
			return m.downloadExploreAttachment(n)
		}
	}
	cfg := m.common.cfg
	m.pendingExploreContext = n.context
	m.navSelExplore = n.id
	m.navSelValid[navTabExplore] = true
	m.navFocus = navFocusBody
	m.tocSel = -1
	m.tocSavedSel = -1
	return func() tea.Msg {
		md, err := loadExploreDocument(cfg, n)
		if err != nil {
			return errMsg{err: err}
		}
		return openDocMsg{md: *md}
	}
}

func (m *pagerModel) toggleExploreNode(n *exploreNode) tea.Cmd {
	if !n.expandable {
		return nil
	}
	n.expanded = !n.expanded
	m.rebuildExploreRows()
	if n.expanded {
		return m.loadExploreNode(n)
	}
	return nil
}

func (m *pagerModel) moveExploreSelection(delta int) tea.Cmd {
	if len(m.explore.rows) == 0 {
		return nil
	}
	m.tocSel = min(max(0, m.tocSel+delta), len(m.explore.rows)-1)
	m.clampTocOffset()
	return nil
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
	if m.currentDocument.joplinID != "" {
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
		return nil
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
			return nil, true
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
			return nil, true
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
		return nil, true
	case "G", "end":
		m.tocSel = max(0, len(m.explore.rows)-1)
		m.clampTocOffset()
		return nil, true
	case "l":
		n := m.exploreSelected()
		if n != nil && n.expandable && !n.expanded {
			return m.toggleExploreNode(n), true
		}
		if n != nil && n.expanded && len(n.children) > 0 {
			return m.moveExploreSelection(1), true
		}
		return nil, true
	case "h":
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
			return nil, true
		}
		return nil, true
	case "right":
		// Navbar walk (v2.12.1): no rightward stop
		// inside the tab, so Right leaves for the body,
		// as in TOC/HISTORY. l expands the tree.
		m.leaveTocPanel()
		return nil, true
	case "left":
		// Toward BACK/FORWARD, as in TOC/HISTORY.
		m.moveNavSelection(dirLeft)
		return nil, true
	case keyEnter:
		return m.loadExploreSelection(), true
	case keyEsc:
		if m.explore.filter != "" {
			m.explore.filter = ""
			m.rebuildExploreRows()
			return nil, true
		}
		// Esc ladder (v2.13.1): docnote panel before navbar.
		if m.notes.sidebar.open {
			return m.collapseNotesPanel(), true
		}
		m.collapseTocPanel()
		m.restoreTocSelection()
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
	case "t", "e", "m", "M", "q", "o", "i", "b", "f":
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
	cmd := tea.Batch(m.ensureExplorer(), m.switchNavTab(navTabExplore))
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

// --- reveal current document (v2.12.2) ---

// revealCurrentInExplore expands the tree until the
// current document is visible, selected and scrolled
// into view. Returning to EXPLORE from the body lands
// on the document, not wherever the walk last stood.
// Async children loads advance the reveal via
// advanceReveal from onExploreChildren.
func (m *pagerModel) revealCurrentInExplore() tea.Cmd {
	if m.explore.roots == nil {
		return nil
	}
	if m.explore.filter != "" {
		m.explore.filter = ""
		m.rebuildExploreRows()
	}
	doc := m.renderedPath
	if doc == "" {
		doc = m.currentDocument.localPath
	}
	if doc == "" || isRemoteURL(doc) {
		return nil
	}
	if _, ok := parseJoplinNoteURI(doc); ok {
		m.explore.pendingReveal = true
		return m.advanceReveal()
	}
	if isJoplinURI(doc) {
		return nil // resource document: no tree node
	}
	// Filesystem document: it must live under a Files
	// root. When it does not (loaded via Open/history
	// from elsewhere), the Files root retargets to the
	// document's directory — the root is the top of its
	// tree and there is no going up (v2.12.2).
	if m.filesRootFor(doc) == nil && !m.common.cfg.ShellMode {
		dir := filepath.Dir(doc)
		for _, root := range m.explore.roots {
			if root.provider == "files" && root.label == "Files" {
				root.id = "files:" + dir
				root.detail = dir
				root.path = dir
				root.rootPath = dir
				root.children = nil
				root.loaded = false
				root.loading = false
				root.expanded = true
				break
			}
		}
		m.rebuildExploreRows()
	}
	m.explore.pendingReveal = true
	return m.advanceReveal()
}

func (m *pagerModel) filesRootFor(doc string) *exploreNode {
	var best *exploreNode
	for _, root := range m.explore.roots {
		if root.provider != "files" || root.path == "" {
			continue
		}
		if doc == root.path ||
			strings.HasPrefix(doc, root.path+string(filepath.Separator)) {
			if best == nil || len(root.path) > len(best.path) {
				best = root
			}
		}
	}
	return best
}

// selectExploreNode expands n's ancestors, rebuilds,
// selects n and scrolls it into view.
func (m *pagerModel) selectExploreNode(n *exploreNode) {
	for p := n.parent; p != nil; p = p.parent {
		p.expanded = true
	}
	m.rebuildExploreRows()
	for i, row := range m.explore.rows {
		if row == n {
			m.tocSel = i
			break
		}
	}
	m.navSelExplore = n.id
	m.navSelValid[navTabExplore] = true
	m.clampNavOffset()
}

// advanceReveal takes the reveal one step: select the
// document node when it exists in the tree, else
// expand/load the next node on the path to it. Returns
// the load command, or nil when the reveal is done or
// waiting on a load already in flight.
func (m *pagerModel) advanceReveal() tea.Cmd {
	if !m.explore.pendingReveal {
		return nil
	}
	doc := m.renderedPath
	if doc == "" {
		doc = m.currentDocument.localPath
	}
	if id, ok := parseJoplinNoteURI(doc); ok {
		return m.advanceRevealJoplin(id)
	}
	root := m.filesRootFor(doc)
	if root == nil {
		m.explore.pendingReveal = false
		return nil
	}
	// Already in the tree?
	var found *exploreNode
	var walk func(n *exploreNode)
	walk = func(n *exploreNode) {
		if found != nil {
			return
		}
		if n.kind == exploreFile && n.path == doc {
			found = n
			return
		}
		// Prefer the real tree path over a virtual
		// collection's copy (All Markdown/Results):
		// reveal expands the directory chain.
		if n.kind == exploreCollection {
			return
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(root)
	if found != nil {
		m.explore.pendingReveal = false
		m.selectExploreNode(found)
		return nil
	}
	// Walk down the path components, expanding/loading.
	root.expanded = true
	if !root.loaded {
		return m.loadExploreNode(root)
	}
	rel, err := filepath.Rel(root.path, doc)
	if err != nil {
		m.explore.pendingReveal = false
		return nil
	}
	cur := root
	parts := strings.Split(rel, string(filepath.Separator))
	for i, part := range parts {
		var next *exploreNode
		for _, c := range cur.children {
			if c.label == part &&
				(c.kind == exploreDir || c.kind == exploreFile) {
				next = c
				break
			}
		}
		if next == nil {
			// Hidden/unsupported/withheld: land on the
			// deepest visible ancestor directory.
			m.explore.pendingReveal = false
			m.selectExploreNode(cur)
			return nil
		}
		if i == len(parts)-1 {
			m.explore.pendingReveal = false
			m.selectExploreNode(next)
			return nil
		}
		next.expanded = true
		if !next.loaded {
			m.rebuildExploreRows()
			return m.loadExploreNode(next)
		}
		cur = next
	}
	m.explore.pendingReveal = false
	return nil
}

func (m *pagerModel) advanceRevealJoplin(noteID string) tea.Cmd {
	var joplinRoot, notebooks *exploreNode
	for _, root := range m.explore.roots {
		if root.provider == "joplin" {
			joplinRoot = root
		}
	}
	if joplinRoot == nil {
		m.explore.pendingReveal = false
		return nil
	}
	joplinRoot.expanded = true
	for _, c := range joplinRoot.children {
		if c.id == "joplin:notebooks" {
			notebooks = c
		}
	}
	if notebooks == nil {
		m.explore.pendingReveal = false
		return nil
	}
	notebooks.expanded = true
	if !notebooks.loaded {
		m.rebuildExploreRows()
		return m.loadExploreNode(notebooks)
	}
	// Notebook path of the current note, e.g.
	// PROJECTS/ZOGG; without it there is no path to
	// expand (the note may sit in Recent/Search).
	notebook := m.currentDocument.joplinNotebook
	if notebook == "" {
		m.explore.pendingReveal = false
		m.rebuildExploreRows()
		return nil
	}
	cur := notebooks
	for _, part := range strings.Split(notebook, "/") {
		var next *exploreNode
		for _, c := range cur.children {
			if c.kind == exploreNotebook && c.label == part {
				next = c
				break
			}
		}
		if next == nil {
			m.explore.pendingReveal = false
			m.selectExploreNode(cur)
			return nil
		}
		next.expanded = true
		if !next.loaded {
			m.rebuildExploreRows()
			return m.loadExploreNode(next)
		}
		cur = next
	}
	for _, c := range cur.children {
		if c.kind == exploreNote && c.joplinID == noteID {
			m.explore.pendingReveal = false
			m.selectExploreNode(c)
			return nil
		}
	}
	// Notebook loaded but the note is not in it (moved,
	// trashed): land on the notebook.
	m.explore.pendingReveal = false
	m.selectExploreNode(cur)
	return nil
}

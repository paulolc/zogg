package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// EXPLORE tab (designs B33+B34, v2.12.0; accordion
// B37, v2.14.0): one virtual explorer engine over the
// BOOKMARKS, FILES, NOTES (Joplin) and HISTORY accordion
// sections, one expanded at a time. Navbar semantics are
// one for all tabs (v2.12.1): the cursor walks entries
// without loading anything into the body; Enter on a
// document loads it and focuses the body, Enter on a
// section header/directory/notebook/collection expands
// or collapses it in place; Right leaves the navbar for
// the body, Left walks toward the BACK/FORWARD buttons.
// l/h keep the tree walk (expand/child, collapse/parent).
// `/` finds in the expanded section; `?` is help.

type exploreKind int

const (
	exploreRoot exploreKind = iota
	exploreDir
	exploreFile
	exploreCollection // virtual collection (Recent, Attachments, …)
	exploreNotebook
	exploreTag
	exploreNote
	exploreAttachment
	exploreInfo // non-openable row (counts, errors, empty)
	exploreSection
	exploreBookmarkFolder
	exploreBookmark
	exploreHistory
	exploreAnnLayer   // ANNOTATIONS layer row (B29)
	exploreAnnotation // ANNOTATIONS annotation row (B29)
	exploreParent     // ".." above the main Files root (Consistency I)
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

	// Accordion section (B37): bookmarks|files|notes|history.
	section string
	// dest is a bookmark/history document identity.
	dest string
	// histIdx is a HISTORY row's history index.
	histIdx int
	// bm is a BOOKMARKS row's store item.
	bm *bmItem
	// annLayer/annID identify ANNOTATIONS rows (B29).
	annLayer string
	annID    string

	expandable bool
	expanded   bool
	loaded     bool
	loading    bool
	loadErr    string

	unsupported bool
	report      bool // enabled-with-report (v2.16.5 ruling 6)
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
	// mainRoot marks the one Files root that shows its
	// path as its row, with a ".." line above it;
	// configured extra roots keep their names.
	mainRoot bool
	// hiddenCount/unsupportedCount describe entries the
	// listing withheld, shown as a dimmed count row.
	hiddenCount      int
	unsupportedCount int
}

func (n *exploreNode) isDocument() bool {
	switch n.kind {
	case exploreFile, exploreNote, exploreAttachment,
		exploreBookmark, exploreHistory:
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
	case exploreBookmark, exploreHistory:
		base, _ := splitFragment(n.dest)
		return base
	}
	return ""
}

// exploreFindState is the `/` find input over the
// expanded section (B37): live results replace the
// section's rows; Esc restores the saved walk.
type exploreFindState struct {
	section string
	query   string
	cursor  int // rune cursor in query
	fe      fieldEdit
	gen     int
	// scope is the FILES search root (current directory).
	scope string
	// saved walk, restored on Esc.
	savedSelID string
	savedSel   int
	savedOff   int
	results    []*exploreNode
	searching  bool
}

type explorerState struct {
	roots []*exploreNode
	rows  []*exploreNode
	byID  map[string]*exploreNode

	find *exploreFindState

	// Accordion state (B37): the expanded section (""
	// for none) and the last-used section `e` returns to.
	section     string
	lastSection string
	// pan is the panel's horizontal pan offset in cells.
	pan int

	// annExpanded is the ANNOTATIONS layer whose
	// annotations are listed (B29).
	annExpanded string

	bookmarks          *bookmarkStore
	bmExpanded         map[string]bool
	sortBookmarks      string // manual|title|recent
	lastBookmarkFolder string
	cutBM              *bmItem

	sortFiles  string // name|updated|size
	sortJoplin string // updated|title|created

	showHidden      bool
	showUnsupported bool
	status          string

	joplinStatus       string // "", "connected", error text
	pendingJoplinNotes bool
	// pendingReveal: returning from the body, expand
	// the tree until the current document is visible
	// and selected (v2.12.2); async children loads
	// advance it. Also set by a ".." re-root when the
	// opened file lives under the new root
	// (Consistency I): the chain down to it expands
	// and selection lands on the file itself.
	pendingReveal bool
	// pendingRevealMain constrains a pending reveal to
	// the main Files root (the ".." re-root case), so
	// an extra root that also contains the document
	// does not steal the reveal.
	pendingRevealMain bool
	// pendingSelectPath: after a ".." re-root with no
	// opened file under the new root, select this
	// previous directory once the new root's children
	// land.
	pendingSelectPath string
}

type exploreChildrenMsg struct {
	nodeID   string
	children []*exploreNode
	err      error
}

type exploreSearchMsg struct {
	provider string
	section  string
	query    string
	gen      int
	children []*exploreNode
	err      error
}

type exploreFindTickMsg struct{ gen int }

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
	if abs, err := filepath.Abs(start); err == nil {
		start = abs
	}
	if m.explore.section == "" && m.explore.lastSection == "" {
		m.explore.section = sectionFiles
		m.explore.lastSection = sectionFiles
	}
	files := &exploreNode{
		id: "files:" + start, provider: "files", section: sectionFiles,
		kind:  exploreRoot,
		label: "Files", detail: start, path: start, rootPath: start,
		mainRoot: true, expandable: true, expanded: true,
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
			id: "files:" + path, provider: "files", section: sectionFiles,
			kind:  exploreRoot,
			label: name, detail: path, path: path, rootPath: path,
			expandable: true,
		})
	}

	if joplinConfigured(cfg) {
		joplin := &exploreNode{
			id: "joplin:", provider: "joplin", section: sectionNotes,
			kind:  exploreRoot,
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
				id: c.id, provider: "joplin", section: sectionNotes,
				kind:  exploreCollection,
				label: c.label, context: "Joplin/" + c.label,
				expandable: true, parent: joplin, depth: 0,
			}
			joplin.children = append(joplin.children, child)
		}
		joplin.loaded = true
		m.explore.roots = append(m.explore.roots, joplin)
	}
	m.rebuildExploreRows()
	return m.loadExploreNode(files)
}

// mainFilesRoot is the Files root that carries the
// path line and ".." row, or nil before ensureExplorer.
func (m *pagerModel) mainFilesRoot() *exploreNode {
	for _, root := range m.explore.roots {
		if root.mainRoot {
			return root
		}
	}
	return nil
}

// filesParentNode builds the ".." row above the main
// root (Consistency I): active when a parent directory
// exists the tree may re-root to — never above the
// filesystem root, never above the shell root. At a
// root the row is empty and inert, reserved so the
// layout does not jump.
func (m *pagerModel) filesParentNode(root *exploreNode) *exploreNode {
	n := &exploreNode{
		id: "files:..:" + root.path, provider: "files",
		section: sectionFiles, kind: exploreParent,
		parent: root, rootPath: root.path, context: "Files",
		loaded: true,
	}
	abs, err := filepath.Abs(root.path)
	if err != nil {
		return n
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return n
	}
	if m.common.cfg.ShellMode && !m.common.cfg.servedPath(parent) {
		return n
	}
	n.label = ".."
	n.path = parent
	return n
}

// rerootFilesParent is Enter/click on "..": the main
// Files tree re-roots at the parent directory, rebuilt
// expanded with the previous directory among its
// children. When the opened file lives under the new
// root, the reveal machinery expands the chain down
// to it and the walk lands on the file itself, visible
// (Consistency I; repeated ".." keeps revealing it).
// Otherwise the walk lands on the previous directory
// once the children load (pendingSelectPath), or stays
// on the root line when it is withheld (hidden). A
// withheld link in the reveal chain (hidden or
// unsupported) lands selection on the deepest visible
// ancestor directory, the root line at worst.
func (m *pagerModel) rerootFilesParent(n *exploreNode) tea.Cmd {
	root := m.mainFilesRoot()
	if root == nil || n.path == "" {
		return nil
	}
	prev, err := filepath.Abs(root.path)
	if err != nil {
		prev = filepath.Clean(root.path)
	}
	parent := n.path
	root.id = "files:" + parent
	root.detail = parent
	root.path = parent
	root.rootPath = parent
	root.children = nil
	root.loaded = false
	root.loading = false
	root.loadErr = ""
	root.expanded = true
	root.ancestors = nil
	m.explore.pendingSelectPath = prev
	m.explore.pendingReveal = false
	m.explore.pendingRevealMain = false
	if doc := m.openedLocalFile(); doc != "" &&
		strings.HasPrefix(doc, parent+string(filepath.Separator)) {
		// Reveal the opened file in the re-rooted tree
		// instead of landing on the previous directory.
		m.explore.pendingSelectPath = ""
		m.explore.pendingReveal = true
		m.explore.pendingRevealMain = true
	}
	m.explore.pan = 0
	m.rebuildExploreRows()
	for i, row := range m.explore.rows {
		if row == root {
			m.tocSel = i
			break
		}
	}
	m.clampExploreOffset()
	return m.loadExploreNode(root)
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

// rebuildExploreRows flattens the accordion walk: every
// visible section's header, plus the expanded section's
// rows (or its `/` find results). Headers are walk rows;
// content rows scroll beneath them.
func (m *pagerModel) rebuildExploreRows() {
	if m.explore.section != "" && !m.sectionVisible(m.explore.section) {
		m.explore.section = sectionFiles
	}
	m.explore.byID = map[string]*exploreNode{}
	// Register every tree node for async load completion,
	// expanded or not.
	var register func(n *exploreNode)
	register = func(n *exploreNode) {
		if n.id != "" {
			m.explore.byID[n.id] = n
		}
		for _, c := range n.children {
			register(c)
		}
	}
	for _, r := range m.explore.roots {
		register(r)
	}
	var rows []*exploreNode
	var walk func(n *exploreNode, depth int)
	walk = func(n *exploreNode, depth int) {
		n.depth = depth
		if n.section == "" {
			n.section = m.explore.section
		}
		m.explore.byID[n.id] = n
		rows = append(rows, n)
		if n.expanded {
			for _, c := range n.children {
				c.parent = n
				walk(c, depth+1)
			}
		}
	}
	for _, sec := range m.visibleSections() {
		header := &exploreNode{
			id: "section:" + sec, provider: sec, section: sec,
			kind: exploreSection, label: sectionLabel(sec),
			expandable: true, expanded: m.explore.section == sec,
			loaded: true,
		}
		m.explore.byID[header.id] = header
		rows = append(rows, header)
		if m.explore.section != sec {
			continue
		}
		if f := m.explore.find; f != nil && f.section == sec {
			if len(f.results) == 0 {
				label := "No matches"
				if f.searching {
					label = "Searching…"
				} else if strings.TrimSpace(f.query) == "" {
					label = "Type to find"
				}
				rows = append(rows, &exploreNode{
					id: "find:empty", provider: sec, section: sec,
					kind: exploreInfo, label: label,
				})
			}
			for _, n := range f.results {
				n.depth = 0
				n.section = sec
				m.explore.byID[n.id] = n
				rows = append(rows, n)
			}
			continue
		}
		content := m.sectionContent(sec)
		if sec == sectionFiles {
			// The ".." line stands above the main root's
			// path line (Consistency I): walkable when a
			// parent exists, an empty reserved row at
			// the filesystem/shell root.
			if root := m.mainFilesRoot(); root != nil {
				parent := m.filesParentNode(root)
				m.explore.byID[parent.id] = parent
				rows = append(rows, parent)
			}
		}
		for _, n := range content {
			// The NOTES collections sit directly under the
			// header (root elements leftmost); their parent
			// is the hidden Joplin root.
			walk(n, 0)
		}
	}
	m.explore.rows = rows
	if m.tocSel >= len(rows) {
		m.tocSel = max(0, len(rows)-1)
	}
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	// Info rows are truly inert and walk-skipped
	// (v2.16.5 ruling 6): never leave the walk on one.
	if len(rows) > 0 && !m.exploreWalkable(m.tocSel) {
		if i := m.nearestExploreWalkable(m.tocSel, 1); i >= 0 {
			m.tocSel = i
		}
	}
	m.clampExploreOffset()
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
	if m.explore.pendingSelectPath != "" && n.mainRoot {
		prev := m.explore.pendingSelectPath
		m.explore.pendingSelectPath = ""
		for _, c := range n.children {
			if filepath.Clean(c.path) == prev {
				m.selectExploreNode(c)
				break
			}
		}
	}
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
// navbar semantics every tab shares (v2.12.1): a section
// header expands its section (collapsing the previous; an
// expanded header collapses to none), a directory/
// notebook/collection/folder expands or collapses in
// place, a document loads into the body as an ordinary
// history stop and focus moves to the body; a non-image
// attachment downloads.
func (m *pagerModel) loadExploreSelection() tea.Cmd {
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	switch n.kind {
	case exploreSection:
		if m.explore.section == n.section {
			cmd := m.setExploreSection("")
			m.selectExploreHeader(n.section)
			return cmd
		}
		cmd := m.setExploreSection(n.section)
		m.selectExploreContext(n.section)
		return cmd
	case exploreRoot, exploreDir, exploreCollection, exploreNotebook,
		exploreTag, exploreBookmarkFolder:
		return m.toggleExploreNode(n)
	case exploreInfo:
		return nil
	case exploreParent:
		return m.rerootFilesParent(n)
	case exploreHistory:
		m.markExploreArrival()
		m.finishExploreFind()
		m.navSelExplore = n.id
		m.navSelValid[navTabExplore] = true
		m.navFocus = navFocusBody
		m.tocSel = -1
		m.tocSavedSel = -1
		cmd, _ := m.historyJump(n.histIdx)
		return cmd
	case exploreBookmark:
		return m.openBookmarkNode(n)
	case exploreAnnLayer:
		if m.explore.annExpanded == n.annLayer {
			m.explore.annExpanded = ""
		} else {
			m.explore.annExpanded = n.annLayer
		}
		m.rebuildExploreRows()
		for i, row := range m.explore.rows {
			if row.id == n.id {
				m.tocSel = i
				break
			}
		}
		m.clampExploreOffset()
		return nil
	case exploreAnnotation:
		return m.jumpToAnnotation(n.annID)
	case exploreAttachment:
		if n.resource == nil || !n.resource.isImage() {
			return m.downloadExploreAttachment(n)
		}
	}
	cfg := m.common.cfg
	m.markExploreArrival()
	m.finishExploreFind()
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

// selectExploreHeader lands the walk on a section header.
func (m *pagerModel) selectExploreHeader(section string) {
	for i, row := range m.explore.rows {
		if row.kind == exploreSection && row.section == section {
			m.tocSel = i
			m.clampExploreOffset()
			return
		}
	}
}

// openBookmarkNode loads a bookmark's destination by kind,
// fragment as the pending anchor.
func (m *pagerModel) openBookmarkNode(n *exploreNode) tea.Cmd {
	if n.broken {
		return m.showStatusMessage(pagerStatusMessage{
			"Bookmark is broken: " + n.dest, true})
	}
	m.markExploreArrival()
	m.finishExploreFind()
	m.pendingExploreContext = n.context
	m.navSelExplore = n.id
	m.navSelValid[navTabExplore] = true
	m.navFocus = navFocusBody
	m.tocSel = -1
	m.tocSavedSel = -1
	base, frag := splitFragment(n.dest)
	if frag != "" {
		m.pendingAnchor = frag
		m.pendingAnchorPath = base
	}
	switch {
	case isRemoteURL(base):
		return m.openRemoteCmd(base, false)
	case isJoplinURI(base):
		if id, ok := parseJoplinNoteURI(base); ok {
			return m.openJoplinCmd(id, n.context)
		}
		return m.showStatusMessage(pagerStatusMessage{
			"Cannot open " + n.dest, true})
	default:
		return m.openFileCmd(base, n.label)
	}
}

func (m *pagerModel) toggleExploreNode(n *exploreNode) tea.Cmd {
	if n.kind == exploreAnnLayer {
		if m.explore.annExpanded == n.annLayer {
			m.explore.annExpanded = ""
		} else {
			m.explore.annExpanded = n.annLayer
		}
		m.rebuildExploreRows()
		for i, row := range m.explore.rows {
			if row.id == n.id {
				m.tocSel = i
				break
			}
		}
		m.clampExploreOffset()
		return nil
	}
	if n.kind == exploreBookmarkFolder && n.bm != nil {
		m.ensureBookmarks()
		m.explore.bmExpanded[n.bm.folderPath()] = !n.expanded
		m.rebuildExploreRows()
		// Keep the walk on the folder.
		for i, row := range m.explore.rows {
			if row.id == n.id {
				m.tocSel = i
				break
			}
		}
		m.clampExploreOffset()
		return nil
	}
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

// exploreWalkable reports whether a walk row can hold
// the walk: info rows cannot (v2.16.5 ruling 6), and
// neither can the empty reserved ".." row at a root.
func (m pagerModel) exploreWalkable(i int) bool {
	if i < 0 || i >= len(m.explore.rows) {
		return false
	}
	n := m.explore.rows[i]
	return n.kind != exploreInfo &&
		!(n.kind == exploreParent && n.path == "")
}

// nearestExploreWalkable finds the nearest walkable row
// from `from` in direction dir, then the other way.
func (m pagerModel) nearestExploreWalkable(from, dir int) int {
	if dir == 0 {
		dir = 1
	}
	for i := from; i >= 0 && i < len(m.explore.rows); i += dir {
		if m.exploreWalkable(i) {
			return i
		}
	}
	for i := from; i >= 0 && i < len(m.explore.rows); i -= dir {
		if m.exploreWalkable(i) {
			return i
		}
	}
	return -1
}

func (m *pagerModel) moveExploreSelection(delta int) tea.Cmd {
	if len(m.explore.rows) == 0 || delta == 0 {
		return nil
	}
	target := min(max(0, m.tocSel+delta), len(m.explore.rows)-1)
	dir := 1
	if delta < 0 {
		dir = -1
	}
	// Land on a walkable row: keep going the way the
	// walk moved, else fall back toward where it was.
	land := -1
	for i := target; i >= 0 && i < len(m.explore.rows); i += dir {
		if m.exploreWalkable(i) {
			land = i
			break
		}
	}
	if land < 0 {
		for i := target; i >= 0 && i < len(m.explore.rows); i -= dir {
			if m.exploreWalkable(i) {
				land = i
				break
			}
		}
	}
	if land >= 0 {
		m.tocSel = land
	}
	m.clampExploreOffset()
	return nil
}

func (m *pagerModel) pageExploreSelection(delta int) tea.Cmd {
	page := max(1, m.exploreContentVisibleRows())
	return m.moveExploreSelection(delta * page)
}

// refreshExplore reloads the expanded section: external
// bookmark edits, the selected node's children, history.
func (m *pagerModel) refreshExplore() tea.Cmd {
	switch m.explore.section {
	case sectionBookmarks:
		m.ensureBookmarks().reload()
		m.rebuildExploreRows()
		m.explore.status = "Bookmarks reloaded"
		return nil
	case sectionHistory:
		m.rebuildExploreRows()
		m.selectExploreContext(sectionHistory)
		return nil
	}
	n := m.exploreSelected()
	if n == nil {
		return nil
	}
	target := n
	if target.kind == exploreSection {
		// Reload the section's roots.
		var cmds []tea.Cmd
		for _, root := range m.explore.roots {
			if root.section == target.section {
				root.loaded = false
				root.loading = false
				root.children = nil
				if root.provider == "joplin" {
					// Collections are static; reload each.
					root.loaded = true
					for _, c := range root.children {
						c.loaded = false
						c.children = nil
						if c.expanded {
							cmds = append(cmds, m.loadExploreNode(c))
						}
					}
					continue
				}
				cmds = append(cmds, m.loadExploreNode(root))
			}
		}
		m.rebuildExploreRows()
		return tea.Batch(cmds...)
	}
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
	if m.explore.section == sectionBookmarks {
		switch m.explore.sortBookmarks {
		case "manual":
			m.explore.sortBookmarks = "title"
		case "title":
			m.explore.sortBookmarks = "recent"
		default:
			m.explore.sortBookmarks = "manual"
		}
		m.explore.status = "Bookmarks sort: " + m.explore.sortBookmarks
		m.rebuildExploreRows()
		m.saveSession()
		return nil
	}
	if m.explore.section == sectionHistory {
		m.explore.status = "History is newest first"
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

// onExploreSearch installs async `/` find results when
// they still match the live query.
func (m *pagerModel) onExploreSearch(msg exploreSearchMsg) tea.Cmd {
	f := m.explore.find
	if f == nil || f.gen != msg.gen || f.section != msg.section {
		return nil
	}
	f.searching = false
	if msg.err != nil {
		m.explore.status = msg.err.Error()
		f.results = nil
	} else {
		f.results = msg.children
		m.explore.status = fmt.Sprintf("%d result(s) for %q",
			len(msg.children), msg.query)
	}
	m.rebuildExploreRows()
	m.selectFirstFindResult()
	return nil
}

// exploreKey handles keys while EXPLORE has focus. It
// reports whether the key was consumed. `?` is consumed
// opening help (R9 delegation); only the named
// delegations report unconsumed.
func (m *pagerModel) exploreKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.explore.find != nil {
		return m.exploreFindKey(msg), true
	}
	if m.bookmarkDlg != nil {
		return m.bookmarkDialogKey(msg), true
	}
	if msg.String() == "space" {
		if n := m.exploreSelected(); n != nil && n.kind == exploreAnnLayer {
			m.toggleAnnLayer(n.annLayer)
			for i, row := range m.explore.rows {
				if row.id == n.id {
					m.tocSel = i
					break
				}
			}
			m.clampExploreOffset()
			return nil, true
		}
	}
	switch msg.String() {
	case "j", "down", "ctrl+n":
		return m.moveExploreSelection(1), true
	case "k", "up", "ctrl+p":
		return m.moveExploreSelection(-1), true
	case "pgdown", "space":
		return m.pageExploreSelection(1), true
	case "pgup":
		return m.pageExploreSelection(-1), true
	case "ctrl+d":
		return m.moveExploreSelection(max(1, m.exploreContentVisibleRows()/2)), true
	case "ctrl+u":
		return m.moveExploreSelection(-max(1, m.exploreContentVisibleRows()/2)), true
	case "g", "home":
		if i := m.nearestExploreWalkable(0, 1); i >= 0 {
			m.tocSel = i
		}
		m.clampExploreOffset()
		return nil, true
	case "G", "end":
		if i := m.nearestExploreWalkable(len(m.explore.rows)-1, -1); i >= 0 {
			m.tocSel = i
		}
		m.clampExploreOffset()
		return nil, true
	case "alt+up":
		return m.reorderSelectedBookmark(-1), true
	case "alt+down":
		return m.reorderSelectedBookmark(1), true
	case "ctrl+b":
		return m.bookmarkSelectedEntry(), true
	case "ctrl+x":
		return m.cutSelectedBookmark(), true
	case "ctrl+v":
		return m.pasteBookmark(), true
	case "l":
		n := m.exploreSelected()
		if n != nil && n.kind == exploreSection {
			if m.explore.section != n.section {
				cmd := m.setExploreSection(n.section)
				m.selectExploreContext(n.section)
				return cmd, true
			}
			return m.moveExploreSelection(1), true
		}
		if n != nil && n.expandable && !n.expanded {
			return m.toggleExploreNode(n), true
		}
		if n != nil && n.expanded && len(n.children) > 0 {
			return m.moveExploreSelection(1), true
		}
		return nil, true
	case "h":
		if m.explore.section == sectionHistory {
			// `h` again while focused there collapses (R10).
			m.collapseTocPanel()
			m.restoreTocSelection()
			return nil, true
		}
		n := m.exploreSelected()
		if n != nil && n.kind == exploreSection {
			return nil, true
		}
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
			m.clampExploreOffset()
			return nil, true
		}
		// Root element: land on its section header.
		if n != nil {
			m.selectExploreHeader(n.section)
		}
		return nil, true
	case "right":
		// ANNOTATIONS layer rows expand/collapse on
		// Right as on Enter (v2.15.1).
		if n := m.exploreSelected(); n != nil &&
			n.kind == exploreAnnLayer {
			return m.loadExploreSelection(), true
		}
		m.leaveTocPanel()
		return nil, true
	case "left":
		m.moveNavSelection(dirLeft)
		return nil, true
	case keyEnter:
		return m.loadExploreSelection(), true
	case keyEsc:
		if m.tsel.active {
			m.clearTextSelection()
			return nil, true
		}
		if m.notes.sidebar.open {
			return m.collapseNotesPanel(), true
		}
		m.collapseTocPanel()
		m.restoreTocSelection()
		return nil, true
	case "/":
		return m.startExploreFind(), true
	case "?":
		m.openHelp()
		return nil, true
	case "n":
		if m.explore.section == sectionBookmarks {
			return m.newBookmarkFolder(), true
		}
		return nil, true // inert outside BOOKMARKS (R9)
	case "f2":
		if m.explore.section == sectionBookmarks {
			return m.renameSelectedBookmark(), true
		}
		return nil, true
	case "delete":
		if n := m.exploreSelected(); n != nil &&
			n.kind == exploreAnnLayer {
			// Layer removal (R24): confirm when it
			// has annotations, immediate when empty.
			return m.requestRemoveAnnLayer(n.annLayer), true
		}
		if m.explore.section == sectionBookmarks {
			return m.deleteSelectedBookmark(), true
		}
		return nil, true
	case "s":
		return m.resortExplore(), true
	case ".":
		if m.explore.section != sectionFiles {
			return nil, true
		}
		m.explore.showHidden = !m.explore.showHidden
		m.explore.status = fmt.Sprintf("Hidden files: %v", m.explore.showHidden)
		return m.reloadExploreFiles(), true
	case "u":
		if m.explore.section != sectionFiles {
			return nil, true
		}
		m.explore.showUnsupported = !m.explore.showUnsupported
		m.explore.status = fmt.Sprintf("Unsupported files: %v", m.explore.showUnsupported)
		return m.reloadExploreFiles(), true
	case "r":
		return m.refreshExplore(), true
	case "t", "e", "q", "o", "i", "B", "shift+left", "shift+right", "ctrl+c", "ctrl+z", "tab", "shift+tab", "[", "]":
		return nil, false // R9 delegations only
	}
	// R6: unhandled input is inert in EXPLORE.
	return nil, true
}

// exploreFindKey handles the `/` find input: typing
// updates live results, Up/Down walk them, Enter loads
// the selected result, Esc restores the tree and walk
// (non-modal prompt, never confirms, R16). Editing goes
// through the shared field core (R21): Ctrl+C/X/V/A/Z/Y
// and selection mean their text meanings here.
func (m *pagerModel) exploreFindKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.explore.find
	switch msg.String() {
	case keyEsc:
		m.cancelExploreFind()
		return nil
	case keyEnter:
		n := m.exploreSelected()
		if n == nil || n.kind == exploreSection || n.kind == exploreInfo {
			return nil
		}
		return m.loadExploreSelection()
	case "down", "ctrl+n":
		return m.moveExploreSelection(1)
	case "up", "ctrl+p":
		return m.moveExploreSelection(-1)
	case "pgdown":
		return m.pageExploreSelection(1)
	case "pgup":
		return m.pageExploreSelection(-1)
	}
	before := f.query
	if v, c, handled := f.fe.key(f.query, f.cursor, msg); handled {
		f.query, f.cursor = v, c
		if f.query != before {
			return m.updateExploreFind()
		}
	}
	return nil
}

// panExplorePanel pans the EXPLORE rows horizontally.
func (m *pagerModel) panExplorePanel(delta int) {
	m.explore.pan = max(0, m.explore.pan+delta)
}

// exploreStatusLine is the status-bar text while EXPLORE
// is showing: find prompt, status, sync state, context.
func (m *pagerModel) exploreStatusLine() string {
	if f := m.explore.find; f != nil {
		return gramBoldOn + "Find " + sectionLabel(f.section) +
			":" + gramBoldOff + " " +
			m.promptField(&f.fe, f.query, f.cursor)
	}
	parts := []string{}
	if m.explore.status != "" {
		parts = append(parts, m.explore.status)
	}
	if m.explore.joplinStatus != "" && m.explore.section == sectionNotes {
		parts = append(parts, "Joplin "+m.explore.joplinStatus)
	}
	if n := m.exploreSelected(); n != nil && n.context != "" {
		ctx := n.context
		if rest, ok := strings.CutPrefix(ctx, "Files/"); ok &&
			filepath.IsAbs(rest) {
			ctx = "Files/" + displayPath(rest)
		}
		parts = append(parts, ctx)
	}
	return strings.Join(parts, " · ")
}

// openExplorerAtJoplinNotes opens EXPLORE at
// Joplin/Notebooks/Zogg/Notes (the M index when Joplin is
// the notes backend, design B34 item 18).
func (m *pagerModel) openExplorerAtJoplinNotes() tea.Cmd {
	cmd := tea.Batch(m.ensureExplorer(), m.switchNavTab(navTabExplore),
		m.setExploreSection(sectionNotes))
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

// openedLocalFile is the opened document's absolute
// filesystem path, or "" when the opened document is
// not a local file (web page, Joplin note, none).
func (m *pagerModel) openedLocalFile() string {
	doc := m.renderedPath
	if doc == "" {
		doc = m.currentDocument.localPath
	}
	if doc == "" || isRemoteURL(doc) || isJoplinURI(doc) {
		return ""
	}
	if abs, err := filepath.Abs(doc); err == nil {
		return abs
	}
	return filepath.Clean(doc)
}

// clearPendingReveal ends a pending reveal, main-root
// constraint included.
func (m *pagerModel) clearPendingReveal() {
	m.explore.pendingReveal = false
	m.explore.pendingRevealMain = false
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
	m.explore.find = nil
	m.explore.pendingRevealMain = false
	doc := m.renderedPath
	if doc == "" {
		doc = m.currentDocument.localPath
	}
	if doc == "" || isRemoteURL(doc) {
		return nil
	}
	if _, ok := parseJoplinNoteURI(doc); ok {
		_ = m.setExploreSection(sectionNotes)
		m.explore.pendingReveal = true
		return m.advanceReveal()
	}
	if isJoplinURI(doc) {
		return nil // resource document: no tree node
	}
	_ = m.setExploreSection(sectionFiles)
	// Filesystem document: it must live under a Files
	// root. When it does not (loaded via Open/history
	// from elsewhere), the main Files root retargets to
	// the document's directory.
	if m.filesRootFor(doc) == nil && !m.common.cfg.ShellMode {
		dir := filepath.Dir(doc)
		for _, root := range m.explore.roots {
			if root.mainRoot {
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
	m.clampExploreOffset()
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
	if local := m.openedLocalFile(); local != "" {
		doc = local
	}
	root := m.filesRootFor(doc)
	if m.explore.pendingRevealMain {
		// ".." re-root reveal: stay in the re-rooted
		// main tree even when an extra root also
		// contains the document.
		if main := m.mainFilesRoot(); main != nil &&
			strings.HasPrefix(doc, main.path+string(filepath.Separator)) {
			root = main
		}
	}
	if root == nil {
		m.clearPendingReveal()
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
		// collection's copy (Results/Attachments):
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
		m.clearPendingReveal()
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
		m.clearPendingReveal()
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
			m.clearPendingReveal()
			m.selectExploreNode(cur)
			return nil
		}
		if i == len(parts)-1 {
			m.clearPendingReveal()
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
	m.clearPendingReveal()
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
		m.clearPendingReveal()
		return nil
	}
	joplinRoot.expanded = true
	for _, c := range joplinRoot.children {
		if c.id == "joplin:notebooks" {
			notebooks = c
		}
	}
	if notebooks == nil {
		m.clearPendingReveal()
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
		m.clearPendingReveal()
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
			m.clearPendingReveal()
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
			m.clearPendingReveal()
			m.selectExploreNode(c)
			return nil
		}
	}
	// Notebook loaded but the note is not in it (moved,
	// trashed): land on the notebook.
	m.clearPendingReveal()
	m.selectExploreNode(cur)
	return nil
}

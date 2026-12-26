package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Accordion EXPLORE (design B37, v2.14.0): BOOKMARKS,
// FILES, NOTES and HISTORY as boxed sections in the one
// EXPLORE tab, one expanded at a time, headers pinned
// while the expanded section's rows scroll between rules.

const (
	sectionBookmarks   = "bookmarks"
	sectionFiles       = "files"
	sectionNotes       = "notes"
	sectionAnnotations = "annotations"
	sectionHistory     = "history"
)

var accordionOrder = []struct{ id, label string }{
	{sectionBookmarks, "BOOKMARKS"},
	{sectionFiles, "FILES"},
	{sectionNotes, "NOTES"},
	{sectionAnnotations, "ANNOTATIONS"},
	{sectionHistory, "HISTORY"},
}

func sectionLabel(id string) string {
	for _, s := range accordionOrder {
		if s.id == id {
			return s.label
		}
	}
	return strings.ToUpper(id)
}

// visibleSections is the accordion's section IDs in order:
// BOOKMARKS and NOTES hide in the anonymous shell; NOTES
// also needs Joplin configured.
func (m *pagerModel) visibleSections() []string {
	cfg := m.common.cfg
	var out []string
	for _, s := range accordionOrder {
		switch s.id {
		case sectionBookmarks:
			if !bookmarksEnabled(cfg) {
				continue
			}
		case sectionNotes:
			if !bookmarksEnabled(cfg) || !joplinConfigured(cfg) {
				continue
			}
		case sectionAnnotations:
			if !bookmarksEnabled(cfg) {
				continue
			}
		}
		out = append(out, s.id)
	}
	return out
}

func (m *pagerModel) sectionVisible(id string) bool {
	for _, s := range m.visibleSections() {
		if s == id {
			return true
		}
	}
	return false
}

// ensureBookmarks loads the store on first use.
func (m *pagerModel) ensureBookmarks() *bookmarkStore {
	if m.explore.bookmarks == nil {
		m.explore.bookmarks = loadBookmarkStore(m.common.cfg)
	}
	if m.explore.bmExpanded == nil {
		m.explore.bmExpanded = map[string]bool{}
	}
	if m.explore.sortBookmarks == "" {
		m.explore.sortBookmarks = "manual"
	}
	return m.explore.bookmarks
}

// currentBookmarkDest is the current document's bookmark
// identity and default title: final URL / absolute path /
// Joplin URI, heading-anchor fragment kept.
func (m *pagerModel) currentBookmarkDest() (dest, title string) {
	path := m.renderedPath
	if path == "" {
		path = m.currentDocument.localPath
	}
	if path == "" {
		return "", ""
	}
	dest = path
	if !isRemoteURL(dest) && !isJoplinURI(dest) {
		if abs, err := filepath.Abs(dest); err == nil {
			dest = abs
		}
	}
	title = documentTitle(m.currentDocument)
	if m.histIdx >= 0 && m.histIdx < len(m.hist) {
		e := m.hist[m.histIdx]
		if e.title != "" {
			title = e.title
		}
		if e.anchor && e.anchorSlug != "" {
			base, _ := splitFragment(dest)
			dest = base + "#" + e.anchorSlug
			heading := strings.ReplaceAll(e.anchorSlug, "-", " ")
			if idx := m.tocEntryForLine(m.viewport.YOffset()); idx >= 0 &&
				m.toc[idx].text != "" {
				heading = m.toc[idx].text
			}
			title += " › " + heading
		}
	}
	return dest, title
}

func (m *pagerModel) currentBookmarked() bool {
	if !bookmarksEnabled(m.common.cfg) {
		return false
	}
	dest, _ := m.currentBookmarkDest()
	if dest == "" {
		return false
	}
	return m.ensureBookmarks().isBookmarked(dest)
}

// bookmarkNodes builds the BOOKMARKS section's tree.
func (m *pagerModel) bookmarkNodes() []*exploreNode {
	st := m.ensureBookmarks()
	var build func(folder *bmItem, depth int) []*exploreNode
	build = func(folder *bmItem, depth int) []*exploreNode {
		var out []*exploreNode
		for _, it := range sortedBMChildren(folder, m.explore.sortBookmarks) {
			if it.kind == bmFolder {
				path := it.folderPath()
				expanded, seen := m.explore.bmExpanded[path]
				if !seen {
					expanded = true
				}
				n := &exploreNode{
					id: "bookmarks:folder:" + path, provider: "bookmarks",
					section: sectionBookmarks, kind: exploreBookmarkFolder,
					label: it.name, bm: it, depth: depth,
					expandable: true, expanded: expanded, loaded: true,
					context: "Bookmarks/" + strings.ReplaceAll(path, " › ", "/"),
				}
				if expanded {
					n.children = build(it, depth+1)
					for _, c := range n.children {
						c.parent = n
					}
				}
				out = append(out, n)
				continue
			}
			out = append(out, m.bookmarkNode(it, depth))
		}
		return out
	}
	nodes := build(st.root, 0)
	if len(nodes) == 0 {
		nodes = append(nodes, &exploreNode{
			id: "bookmarks:empty", provider: "bookmarks",
			section: sectionBookmarks, kind: exploreInfo,
			label: "No bookmarks — Ctrl+B adds one",
		})
	}
	return nodes
}

func (m *pagerModel) bookmarkNode(it *bmItem, depth int) *exploreNode {
	n := &exploreNode{
		id:       "bookmarks:" + it.parentFolderPath() + "\x00" + it.dest,
		provider: "bookmarks", section: sectionBookmarks,
		kind: exploreBookmark, label: it.name, dest: it.dest,
		bm: it, depth: depth, loaded: true,
		context: "Bookmarks",
	}
	if fp := it.parentFolderPath(); fp != "" {
		n.context += "/" + strings.ReplaceAll(fp, " › ", "/")
		n.detail = fp
	}
	if broken := bookmarkBroken(m.common.cfg, it.dest); broken != "" {
		n.broken = true
		n.detail = strings.TrimSpace("⚠ " + broken + " " + n.detail)
	}
	if m.explore.cutBM == it {
		n.detail = strings.TrimSpace(n.detail + " (cut)")
	}
	return n
}

// historyNodes builds the HISTORY section's rows, newest
// first, current marked in rendering, forward dimmed.
func (m *pagerModel) historyNodes() []*exploreNode {
	if len(m.hist) == 0 {
		return []*exploreNode{{
			id: "history:empty", provider: "history",
			section: sectionHistory, kind: exploreInfo,
			label: "No history",
		}}
	}
	var out []*exploreNode
	for row := 0; row < len(m.hist); row++ {
		idx := m.histEntryAt(row)
		e := m.hist[idx]
		dest := e.path
		if e.anchor && e.anchorSlug != "" {
			base, _ := splitFragment(dest)
			dest = base + "#" + e.anchorSlug
		}
		out = append(out, &exploreNode{
			id: fmt.Sprintf("history:%d", idx), provider: "history",
			section: sectionHistory, kind: exploreHistory,
			label: m.historyLabel(e), dest: dest, histIdx: idx,
			context: e.context, loaded: true,
		})
	}
	return out
}

// sectionContent is the expanded section's top-level rows.
func (m *pagerModel) sectionContent(section string) []*exploreNode {
	switch section {
	case sectionBookmarks:
		return m.bookmarkNodes()
	case sectionHistory:
		return m.historyNodes()
	case sectionAnnotations:
		return m.annotationNodes()
	case sectionNotes:
		for _, root := range m.explore.roots {
			if root.provider == "joplin" {
				return root.children
			}
		}
		return []*exploreNode{{
			id: "notes:unconfigured", provider: "joplin",
			section: sectionNotes, kind: exploreInfo,
			label: "Joplin is not configured",
		}}
	default: // files
		var out []*exploreNode
		for _, root := range m.explore.roots {
			if root.provider == "files" {
				out = append(out, root)
			}
		}
		return out
	}
}

// exploreContentRows counts the expanded section's rows in
// the flattened walk (headers excluded).
func (m *pagerModel) exploreContentCount() int {
	n := 0
	for _, row := range m.explore.rows {
		if row.kind != exploreSection {
			n++
		}
	}
	return n
}

// exploreContentIndex maps a walk row to its content index,
// or -1 for a header.
func (m *pagerModel) exploreContentIndex(row int) int {
	if row < 0 || row >= len(m.explore.rows) ||
		m.explore.rows[row].kind == exploreSection {
		return -1
	}
	n := 0
	for i, r := range m.explore.rows {
		if r.kind == exploreSection {
			continue
		}
		if i == row {
			return n
		}
		n++
	}
	return -1
}

// exploreContentVisibleRows is the expanded section's
// scrolling window: panel height minus tab rows, bottom
// border and the pinned headers/rules.
func (m *pagerModel) exploreContentVisibleRows() int {
	h := m.panelHeight()
	if m.tocPanelWidth() < 5 {
		return max(1, h)
	}
	fixed := 2 * len(m.visibleSections())
	if m.explore.section == "" {
		fixed--
	}
	return max(0, h-3-1-fixed)
}

// clampExploreOffset keeps the content offset in range and
// the selected content row visible.
func (m *pagerModel) clampExploreOffset() {
	visible := m.exploreContentVisibleRows()
	if visible < 1 {
		visible = 1
	}
	if maxOff := max(0, m.exploreContentCount()-visible); m.tocOffset > maxOff {
		m.tocOffset = maxOff
	}
	if m.tocOffset < 0 {
		m.tocOffset = 0
	}
	if ci := m.exploreContentIndex(m.tocSel); ci >= 0 {
		if ci < m.tocOffset {
			m.tocOffset = ci
		} else if ci >= m.tocOffset+visible {
			m.tocOffset = ci - visible + 1
		}
	}
}

// setExploreSection expands a section ("" collapses all),
// resetting pan and content offset. External bookmark
// edits are picked up when BOOKMARKS expands.
func (m *pagerModel) setExploreSection(section string) tea.Cmd {
	if section != "" && !m.sectionVisible(section) {
		section = sectionFiles
	}
	m.explore.section = section
	if section != "" {
		m.explore.lastSection = section
	}
	m.explore.pan = 0
	m.tocOffset = 0
	var cmd tea.Cmd
	if section == sectionBookmarks {
		m.ensureBookmarks().reload()
	}
	if section == sectionAnnotations {
		cmd = tea.Batch(cmd, m.loadAnnotationsCmd())
	}
	if section == sectionFiles || section == sectionNotes {
		cmd = m.ensureExplorer()
		// Load the section's roots on first expansion.
		for _, root := range m.explore.roots {
			if (section == sectionFiles && root.provider == "files") ||
				(section == sectionNotes && root.provider == "joplin") {
				root.expanded = true
				cmd = tea.Batch(cmd, m.loadExploreNode(root))
			}
		}
	}
	m.rebuildExploreRows()
	return cmd
}

// selectExploreSectionRow lands the walk on a section's
// header or its context row.
func (m *pagerModel) selectExploreContext(section string) {
	m.rebuildExploreRows()
	switch section {
	case sectionHistory:
		for i, row := range m.explore.rows {
			if row.kind == exploreHistory && row.histIdx == m.histIdx {
				m.tocSel = i
				m.clampExploreOffset()
				return
			}
		}
	case sectionBookmarks:
		for i, row := range m.explore.rows {
			if row.kind == exploreBookmark || row.kind == exploreBookmarkFolder {
				m.tocSel = i
				m.clampExploreOffset()
				return
			}
		}
	}
	for i, row := range m.explore.rows {
		if row.kind == exploreSection && row.section == section {
			// Land on the first content row when there is
			// one — the root path line in FILES, not the
			// ".." line above it.
			land := i + 1
			if land < len(m.explore.rows) &&
				m.explore.rows[land].kind == exploreParent {
				land++
			}
			if land < len(m.explore.rows) &&
				m.explore.rows[land].kind != exploreSection &&
				m.exploreWalkable(land) {
				m.tocSel = land
			} else {
				m.tocSel = i
			}
			m.clampExploreOffset()
			return
		}
	}
	if len(m.explore.rows) > 0 {
		m.tocSel = 0
	}
}

// openExploreSection is B/h (and e via lastSection): panel
// open on EXPLORE with the section expanded; again while
// the walk stands in that section, it collapses the panel.
func (m *pagerModel) openExploreSection(section string) tea.Cmd {
	if section == sectionBookmarks && !bookmarksEnabled(m.common.cfg) {
		return m.showStatusMessage(pagerStatusMessage{
			"Bookmarks are disabled in the anonymous shell account", true})
	}
	if m.tocOpen() && m.navTab == navTabExplore &&
		m.navFocus == navFocusExplore && m.explore.section == section {
		m.collapseTocPanel()
		return nil
	}
	fromBody := m.navFocus == navFocusBody
	if fromBody {
		m.tocSavedSel = m.selIdx
	}
	m.selIdx = -1
	cmd := m.switchNavTab(navTabExplore)
	cmd = tea.Batch(cmd, m.setExploreSection(section))
	m.selectExploreContext(section)
	if fromBody && (section == sectionFiles || section == sectionNotes) {
		cmd = tea.Batch(cmd, m.revealCurrentInExplore())
	}
	m.refreshContent()
	return cmd
}

// --- `/` find in the expanded section ---

func (m *pagerModel) startExploreFind() tea.Cmd {
	section := m.explore.section
	if section == "" {
		section = m.explore.lastSection
		if section == "" {
			section = sectionFiles
		}
		cmd := m.setExploreSection(section)
		m.selectExploreContext(section)
		_ = cmd
	}
	savedID := ""
	if n := m.exploreSelected(); n != nil {
		savedID = n.id
	}
	scope := ""
	if section == sectionFiles {
		scope = m.filesFindScope()
	}
	m.explore.find = &exploreFindState{
		section: section, savedSelID: savedID,
		savedSel: m.tocSel, savedOff: m.tocOffset, scope: scope,
	}
	return m.updateExploreFind()
}

// filesFindScope is the current directory `/` searches
// recursively under: the selected directory, a selected
// file's directory, else the Files root.
func (m *pagerModel) filesFindScope() string {
	if n := m.exploreSelected(); n != nil && n.provider == "files" {
		switch n.kind {
		case exploreParent:
			// ".." searches from the current root, not
			// the parent it would re-root to.
			if n.rootPath != "" {
				return n.rootPath
			}
		case exploreRoot, exploreDir:
			if n.path != "" {
				return n.path
			}
		case exploreFile:
			if n.path != "" {
				return filepath.Dir(n.path)
			}
		}
		if n.rootPath != "" {
			return n.rootPath
		}
	}
	for _, root := range m.explore.roots {
		if root.provider == "files" && root.path != "" {
			return root.path
		}
	}
	return m.explorerStartDir()
}

// updateExploreFind refreshes live results for the query.
func (m *pagerModel) updateExploreFind() tea.Cmd {
	f := m.explore.find
	if f == nil {
		return nil
	}
	f.gen++
	switch f.section {
	case sectionBookmarks:
		f.results = nil
		for _, it := range m.ensureBookmarks().searchBookmarks(f.query) {
			n := m.bookmarkNode(it, 0)
			// Breadcrumb result (B37 item 9).
			if fp := it.parentFolderPath(); fp != "" {
				n.label = fp + " › " + it.name
				n.detail = it.dest
			}
			f.results = append(f.results, n)
		}
		f.searching = false
		m.rebuildExploreRows()
		m.selectFirstFindResult()
		return nil
	case sectionHistory:
		f.results = nil
		q := strings.ToLower(strings.TrimSpace(f.query))
		for _, n := range m.historyNodes() {
			if n.kind != exploreHistory {
				continue
			}
			hay := strings.ToLower(n.label + " " + n.dest)
			if q == "" || strings.Contains(hay, q) {
				n.detail = n.dest
				f.results = append(f.results, n)
			}
		}
		f.searching = false
		m.rebuildExploreRows()
		m.selectFirstFindResult()
		return nil
	default:
		// FILES/NOTES search asynchronously, debounced.
		f.searching = true
		gen := f.gen
		m.rebuildExploreRows()
		return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
			return exploreFindTickMsg{gen: gen}
		})
	}
}

func (m *pagerModel) selectFirstFindResult() {
	for i, row := range m.explore.rows {
		if row.kind != exploreSection && row.kind != exploreInfo {
			m.tocSel = i
			m.tocOffset = 0
			m.clampExploreOffset()
			return
		}
	}
	// No result: land on the expanded header.
	for i, row := range m.explore.rows {
		if row.kind == exploreSection && row.section == m.explore.section {
			m.tocSel = i
			m.tocOffset = 0
			return
		}
	}
}

// runExploreFind executes the async FILES/NOTES search.
func (m *pagerModel) runExploreFind(gen int) tea.Cmd {
	f := m.explore.find
	if f == nil || f.gen != gen {
		return nil
	}
	cfg := m.common.cfg
	query, scope, section := f.query, f.scope, f.section
	sortJoplin := m.explore.sortJoplin
	showHidden := m.explore.showHidden
	return func() tea.Msg {
		var children []*exploreNode
		var err error
		if section == sectionNotes {
			children, err = searchJoplinNodes(cfg, query, sortJoplin)
			for _, c := range children {
				c.section = sectionNotes
			}
		} else {
			children, err = searchFileNodes(cfg, scope, query, showHidden)
			for _, c := range children {
				c.section = sectionFiles
			}
		}
		return exploreSearchMsg{section: section, query: query,
			gen: gen, children: children, err: err}
	}
}

func (m *pagerModel) onExploreFindTick(msg exploreFindTickMsg) tea.Cmd {
	return m.runExploreFind(msg.gen)
}

// cancelExploreFind restores the tree and saved walk.
func (m *pagerModel) cancelExploreFind() {
	f := m.explore.find
	if f == nil {
		return
	}
	m.explore.find = nil
	m.rebuildExploreRows()
	m.tocOffset = f.savedOff
	for i, row := range m.explore.rows {
		if row.id == f.savedSelID {
			m.tocSel = i
			m.clampExploreOffset()
			return
		}
	}
	m.tocSel = min(max(0, f.savedSel), max(0, len(m.explore.rows)-1))
	m.clampExploreOffset()
}

// finishExploreFind clears find state before a result loads.
func (m *pagerModel) finishExploreFind() {
	m.explore.find = nil
}

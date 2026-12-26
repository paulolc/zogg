package ui

import (
	"net/url"
	"path"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Navbar tabs and PREVIOUS button (design B30, v2.9.0;
// accordion B37, v2.14.0): the panel carries EXPLORE and
// TOC box tabs — left-aligned square-corner boxes
// attached to the panel's top edge, the showing tab open
// into the panel. EXPLORE is the accordion of BOOKMARKS,
// FILES, NOTES and HISTORY sections (ui/accordion.go);
// TOC is the document's headings. The tabs themselves
// are not walkable (v2.9.3): `e` opens EXPLORE at its
// last-used section, `B` at BOOKMARKS, `h` at HISTORY,
// `t` TOC — each opens and focuses, same key while
// focused collapses (R10); Tab cycles focus regions,
// [ ] switch tabs while the navbar is focused (R12),
// and a click on a tab switches. BACK/FORWARD buttons stand
// on the breadcrumb line at the top-left edge (v2.12.2),
// walkable. Walk order left-to-right: BACK/FORWARD <->
// panel entries <-> document body.

type navTabKind int

const (
	navTabContents navTabKind = iota
	navTabExplore
)

type navFocusKind int

const (
	navFocusBody navFocusKind = iota
	navFocusContents
	navFocusBack
	navFocusForward
	navFocusExplore
	navFocusBreadcrumbs
	navFocusDocnoteTitle
)

// navAvailable reports whether the navbar strip/panel
// shows: headings, history stops, or EXPLORE selected.
// EXPLORE is always reachable by Tab even on a
// headingless document with no history (B33), but the
// collapsed strip does not newly occlude such documents.
func (m *pagerModel) navAvailable() bool {
	return len(m.toc) > 0 || len(m.hist) > 0 || m.navTab == navTabExplore
}

// navEntryCount is the showing tab's entry count.
func (m *pagerModel) navEntryCount() int {
	switch m.navTab {
	case navTabExplore:
		return len(m.explore.rows)
	}
	return len(m.toc)
}

// histEntryAt maps a history-tab row (newest first) to a
// history index.
func (m *pagerModel) histEntryAt(row int) int {
	return len(m.hist) - 1 - row
}

// historyLabel is a history stop's tab label.
func (m *pagerModel) historyLabel(e histEntry) string {
	title := e.title
	if title == "" {
		if isRemoteURL(e.path) {
			if u, err := url.Parse(e.path); err == nil {
				title = path.Base(u.Path)
				if title == "/" || title == "." {
					title = u.Host
				}
			}
		} else {
			title = filepath.Base(e.path)
		}
	}
	if isJoplinURI(e.path) && title == "" {
		title = "Joplin note"
	}
	if e.anchor && e.anchorSlug != "" {
		title += " › " + strings.ReplaceAll(e.anchorSlug, "-", " ")
	}
	return title
}

// openHistoryTab implements `h`: EXPLORE open at its
// HISTORY section, walk on the current stop; `h` again
// while the walk stands there collapses the panel.
func (m *pagerModel) openHistoryTab() tea.Cmd {
	return m.openExploreSection(sectionHistory)
}

// openExploreTab implements `e`: panel open on EXPLORE
// at its last-used section; `e` again while EXPLORE
// shows collapses the panel, as `t` does for TOC.
func (m *pagerModel) openExploreTab() tea.Cmd {
	if m.tocOpen() && m.navTab == navTabExplore &&
		m.navFocus == navFocusExplore {
		m.collapseTocPanel()
		return nil
	}
	section := m.explore.lastSection
	if section == "" {
		section = sectionFiles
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

// saveNavSelection remembers the showing tab's walk
// selection (v2.12.2): switching tabs keeps each tab's
// selection instead of resetting it.
func (m *pagerModel) saveNavSelection() {
	if m.tocSel < 0 {
		return
	}
	switch m.navTab {
	case navTabExplore:
		if n := m.exploreSelected(); n != nil {
			m.navSelExplore = n.id
		} else {
			return
		}
	default:
		m.navSelContents = m.tocSel
	}
	m.navSelValid[m.navTab] = true
}

// restoreNavSelection lands the walk on the tab's
// remembered selection; false when none is remembered
// or it no longer exists.
func (m *pagerModel) restoreNavSelection(tab navTabKind) bool {
	if !m.navSelValid[tab] {
		return false
	}
	switch tab {
	case navTabExplore:
		for i, row := range m.explore.rows {
			if row.id == m.navSelExplore {
				m.tocSel = i
				return true
			}
		}
	default:
		if m.navSelContents >= 0 && m.navSelContents < len(m.toc) {
			m.tocSel = m.navSelContents
			return true
		}
	}
	return false
}

// switchNavTab switches tabs (Tab, [ ], tab clicks),
// landing the walk on the tab's remembered selection,
// or its context entry (current stop/section) when
// none is remembered (v2.12.2). EXPLORE builds its
// roots on first entry, hence the command.
func (m *pagerModel) switchNavTab(tab navTabKind) tea.Cmd {
	// The navbar takes keyboard focus; a mouse tab click
	// while the docnote editor was focused leaves the
	// editor (v2.13.3 focus coherence).
	if m.notes.sidebar.focused {
		m.flushNotes()
		m.notes.sidebar.focused = false
		m.notes.ensureEditor()
		m.notes.editor.Blur()
	}
	m.saveNavSelection()
	m.navTab = tab
	m.tocOverride = tocOvrOpen
	var cmd tea.Cmd
	switch tab {
	case navTabExplore:
		m.navFocus = navFocusExplore
		cmd = m.ensureExplorer()
		if !m.restoreNavSelection(tab) &&
			(m.tocSel < 0 || m.tocSel >= len(m.explore.rows)) {
			m.tocSel = 0
		}
	default:
		m.navFocus = navFocusContents
		if !m.restoreNavSelection(tab) {
			idx := m.tocCursorEntry()
			if idx < 0 {
				idx = 0
			}
			m.tocSel = idx
		}
	}
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	m.clampNavOffset()
	m.refreshContent()
	return cmd
}

// cycleNavTab is Tab / shift+Tab / [ ]: cycle
// EXPLORE -> TOC (B37), skipping TOC on a headingless
// document. Direction +1/-1.
func (m *pagerModel) cycleNavTab(dir int) tea.Cmd {
	order := []navTabKind{navTabExplore, navTabContents}
	cur := 0
	for i, t := range order {
		if t == m.navTab {
			cur = i
		}
	}
	for step := 1; step <= len(order); step++ {
		next := order[(cur+dir*step%len(order)+len(order))%len(order)]
		switch next {
		case navTabContents:
			if len(m.toc) == 0 {
				continue
			}
		}
		if m.selIdx >= 0 {
			m.tocSavedSel = m.selIdx
		}
		m.selIdx = -1
		return m.switchNavTab(next)
	}
	return nil
}

func (m *pagerModel) clampNavOffset() {
	if m.navTab == navTabExplore {
		m.clampExploreOffset()
		return
	}
	rows := m.tocVisibleRows()
	if maxOff := max(0, m.navEntryCount()-rows); m.tocOffset > maxOff {
		m.tocOffset = maxOff
	}
	if m.tocOffset < 0 {
		m.tocOffset = 0
	}
	if m.tocSel >= 0 {
		if m.tocSel < m.tocOffset {
			m.tocOffset = m.tocSel
		} else if m.tocSel >= m.tocOffset+rows {
			m.tocOffset = m.tocSel - rows + 1
		}
	}
}

// moveNavSelection moves the walk while it stands in the
// navbar (PREVIOUS / panel entries), honouring the
// left-to-right order. Always consumes.
func (m *pagerModel) moveNavSelection(dir linkDir) bool {
	switch dir {
	case dirDown, dirUp:
		if m.navFocus == navFocusBack || m.navFocus == navFocusForward {
			return true
		}
		delta := 1
		if dir == dirUp {
			delta = -1
		}
		if m.navTab == navTabExplore && m.navFocus == navFocusExplore {
			m.moveExploreSelection(delta)
			m.tocFree = false
			return true
		}
		m.tocSel += delta
		if m.tocSel < 0 {
			m.tocSel = 0
		}
		if n := m.navEntryCount(); m.tocSel >= n {
			m.tocSel = max(n-1, 0)
		}
		m.tocFree = false
		m.clampNavOffset()
		if m.navTab == navTabContents {
			m.syncTocPanel()
		}
	case dirLeft:
		// The tabs are not walk stops (v2.9.3): Left
		// from either panel's entries goes to the
		// FORWARD/BACK buttons (v2.9.8); Tab switches
		// panels.
		switch m.navFocus {
		case navFocusForward:
			if m.backAvailable() {
				m.navFocus = navFocusBack
			}
		case navFocusBack:
		default:
			if m.forwardAvailable() {
				m.navFocus = navFocusForward
			} else if m.backAvailable() {
				m.navFocus = navFocusBack
			}
		}
	case dirRight:
		switch m.navFocus {
		case navFocusBack:
			if m.forwardAvailable() {
				m.navFocus = navFocusForward
				return true
			}
			fallthrough
		case navFocusForward:
			// Right returns to the showing panel's
			// entries.
			switch m.navTab {
			case navTabExplore:
				m.navFocus = navFocusExplore
			default:
				m.navFocus = navFocusContents
			}
			if !m.tocOpen() {
				m.tocOverride = tocOvrOpen
			}
			m.clampNavOffset()
			m.refreshContent()
		case navFocusContents, navFocusExplore:
			m.leaveTocPanel()
		}
	}
	return true
}

// pageNavSelection pages the walk within the navbar by
// one panel-full of entries (v2.9.9): PgUp/PgDn while
// walking the navbar page its entries, not the body.
// From a BACK/FORWARD button the page lands on the
// showing panel's entries. The selection clamps at the
// ends, as the arrow walk does.
func (m *pagerModel) pageNavSelection(dir int) {
	if m.navFocus == navFocusBack || m.navFocus == navFocusForward {
		switch m.navTab {
		case navTabExplore:
			m.navFocus = navFocusExplore
		default:
			m.navFocus = navFocusContents
		}
	}
	n := m.navEntryCount()
	if n == 0 {
		return
	}
	if m.tocSel < 0 {
		m.tocSel = 0
		if m.navTab == navTabContents {
			if idx := m.tocCursorEntry(); idx >= 0 {
				m.tocSel = idx
			}
		}
	}
	if m.navTab == navTabExplore {
		m.pageExploreSelection(dir)
		m.tocFree = false
		return
	}
	m.tocSel += dir * max(m.tocVisibleRows(), 1)
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	if m.tocSel >= n {
		m.tocSel = n - 1
	}
	m.tocFree = false
	m.clampNavOffset()
	if m.navTab == navTabContents {
		m.syncTocPanel()
	}
}

// pageNavSelectionHalf is Ctrl+D/U in the TOC (R8).
func (m *pagerModel) pageNavSelectionHalf(dir int) {
	n := m.navEntryCount()
	if n == 0 {
		return
	}
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	if m.navTab == navTabExplore {
		m.moveExploreSelection(dir * max(m.exploreContentVisibleRows()/2, 1))
		m.tocFree = false
		return
	}
	m.tocSel += dir * max(m.tocVisibleRows()/2, 1)
	m.tocSel = min(max(m.tocSel, 0), n-1)
	m.tocFree = false
	m.clampNavOffset()
	if m.navTab == navTabContents {
		m.syncTocPanel()
	}
}

// followNavSelection is Enter in the navbar.
func (m *pagerModel) followNavSelection() (tea.Cmd, bool) {
	switch m.navFocus {
	case navFocusBack:
		return m.historyMove(-1)
	case navFocusForward:
		return m.historyMove(1)
	case navFocusContents:
		if m.tocSel >= 0 && m.tocSel < len(m.toc) {
			return m.followTocEntry(m.tocSel)
		}
	case navFocusExplore:
		return m.loadExploreSelection(), true
	}
	return nil, false
}

// historyJump moves to an arbitrary history stop,
// restoring its state exactly as back/forward does.
func (m *pagerModel) historyJump(idx int) (tea.Cmd, bool) {
	if idx < 0 || idx >= len(m.hist) {
		return nil, true
	}
	m.clearTextSelection()
	m.captureCurrentEntry()
	from := m.histIdx
	m.histIdx = idx
	e := m.hist[idx]
	if e.path == m.renderedPath {
		m.foldState = copyFolds(e.folds)
		m.applyFolds()
		m.selIdx = e.sel
		if m.selIdx >= len(m.links) {
			m.selIdx = -1
		}
		m.hoff = e.hoff
		m.clampHoff()
		if e.anchor && m.selIdx < 0 {
			m.selectFirstLinkAt(e.yoff)
		}
		m.refreshContent()
		m.viewport.SetYOffset(e.yoff)
		m.syncTocPanel()
		m.saveSession()
		return nil, true
	}
	restore := e
	m.pendingRestore = &restore
	m.restoreFromIdx = from
	if isRemoteURL(e.path) {
		return m.openRemoteCmd(e.path, false), true
	}
	if id, ok := parseJoplinNoteURI(e.path); ok {
		return m.openJoplinCmd(id, e.context), true
	}
	return m.openFileCmd(e.path, e.note), true
}

// The box tabs (v2.9.3; two tabs since B37): EXPLORE and
// TOC as left-aligned square-corner boxes sharing a
// wall, attached to the panel's top edge — the showing
// tab's bottom is open into the panel, the other tab's
// bottom is the panel's top border. Three rows: tab
// tops, tab labels, and the junction row that is the
// panel's top border.
//
//	┌─────────┬─────┐
//	│ EXPLORE │ TOC │
//	│         └─────┴──┐   EXPLORE showing
//	├─────────┘     └──┐   TOC showing
const (
	navTabExploreWidth = 11 // "│ EXPLORE │"
	navTabTOCWidth     = 7  // "│ TOC │" sharing EXPLORE's right wall: 6 new cells
	navTabsWidth       = navTabExploreWidth + navTabTOCWidth - 1
)

// navTabBoxRow renders one of the three tab rows (0 tops,
// 1 labels, 2 junction/panel top border) at panel width
// pw, exactly pw cells: EXPLORE | TOC box tabs
// sharing walls, the showing tab open into the panel.
// Labels: showing full white (bold while the navbar has
// focus, R13), others dim, shortcut letter underlined.
func (m pagerModel) navTabBoxRow(row, pw int) string {
	label := func(text string, kind navTabKind) string {
		// Grammar (v2.16.5): showing tab fully underlined
		// (current), other plain with its shortcut letter
		// underlined, hover bold, headingless TOC
		// disabled — dimmed, no shortcut underline.
		return gramLabel(text, 0, gramState{
			disabled: kind == navTabContents && len(m.toc) == 0,
			hover:    m.tabHoverPlus-1 == int(kind),
			current:  m.navTab == kind,
		})
	}
	var plain, styled string
	switch row {
	case 0:
		plain = "┌" + strings.Repeat("─", navTabExploreWidth-2) +
			"┬" + strings.Repeat("─", navTabTOCWidth-2) + "┐"
		styled = plain
	case 1:
		plain = "│ EXPLORE │ TOC │"
		styled = "│ " + label("EXPLORE", navTabExplore) +
			" │ " + label("TOC", navTabContents) + " │"
	default:
		// Junction: showing tab open (spaces), closed tabs
		// underlined by the panel top border.
		// Build cell by cell to get shared walls right.
		cells := make([]rune, navTabsWidth)
		for i := range cells {
			cells[i] = '─'
		}
		walls := []int{0, navTabExploreWidth - 1, navTabsWidth - 1}
		kinds := []navTabKind{navTabExplore, navTabContents}
		for t, kind := range kinds {
			if m.navTab == kind {
				for x := walls[t] + 1; x < walls[t+1]; x++ {
					cells[x] = ' '
				}
			}
		}
		for _, w := range walls {
			cells[w] = '┴'
		}
		cells[0] = '├'
		// The rightmost tab's right wall: ┴ while the
		// panel top border runs right from it (the wall
		// ends at the junction; ┤ left a vertical stub
		// below it — Paulo's corner screenshots,
		// v2.12.1/v2.12.2). At exactly tab width the
		// wall is the panel's own right border
		// continuing down, so ┤ stands when TOC is
		// closed; the showing-TOC case overwrites
		// below either way.
		if pw > navTabsWidth {
			cells[navTabsWidth-1] = '┴'
		} else {
			cells[navTabsWidth-1] = '┤'
		}
		for t, kind := range kinds {
			if m.navTab == kind {
				if t == 0 {
					cells[walls[0]] = '│'
				} else {
					cells[walls[t]] = '┘'
				}
				if t == len(kinds)-1 {
					// The showing tab's right wall
					// meets the panel top border
					// running right from it: └
					// (up+right) when the panel is
					// wider than the tabs, │ when
					// the wall is the panel's own
					// right border continuing down.
					// │ beside the rule was the
					// disconnected corner (v2.12.1).
					if pw > navTabsWidth {
						cells[walls[t+1]] = '└'
					} else {
						cells[walls[t+1]] = '│'
					}
				} else {
					cells[walls[t+1]] = '└'
				}
			}
		}
		plain = string(cells)
		styled = plain
	}
	if pw <= navTabsWidth {
		// Panel narrower than the tabs: the tab box is
		// truncated, but its right edge is the panel's
		// right border and must close in an aligned
		// corner on every row (v2.12.1).
		cells := []rune(cellSlice(plain, 0, pw))
		for len(cells) < pw {
			cells = append(cells, ' ')
		}
		if pw > 0 {
			switch row {
			case 0:
				cells[pw-1] = '┐'
			case 1:
				cells[pw-1] = '│'
			default:
				if cells[pw-1] == ' ' {
					cells[pw-1] = '│'
				} else if cells[pw-1] == '─' {
					cells[pw-1] = '┤'
				}
			}
		}
		return string(cells)
	}
	if row == 2 {
		return styled + strings.Repeat("─", pw-navTabsWidth-1) + "┐"
	}
	return styled + strings.Repeat(" ", pw-navTabsWidth)
}

// navTabAtX maps a panel x cell on a tab row to a tab,
// or -1.
func (m *pagerModel) navTabAtX(x, pw int) int {
	switch {
	case x >= 0 && x < navTabExploreWidth:
		return int(navTabExplore)
	case x >= navTabExploreWidth && x < navTabsWidth &&
		len(m.toc) > 0:
		return int(navTabContents)
	}
	return -1
}

// panelPanSlice windows a panel row at the pan offset,
// marking cut ends with … (B37: no scrollbars, no other
// edge indicators). Widths are UI cells: … budgets
// two cells (Windows Terminal) and the single-cell
// medium triangles ⏵/⏷ one, so a row never pushes
// the panel border there.
func panelPanSlice(text string, pan, w int) string {
	if w <= 0 {
		return ""
	}
	full := uiCellWidth(text)
	if pan > 0 {
		text = uiCellSlice(text, pan, pan+w)
		if text != "" {
			// … takes the first two cells.
			text = "…" + uiCellSlice(text, 2, w)
		}
	} else {
		text = uiCellSlice(text, 0, w)
	}
	if full > pan+w && w > 2 {
		text = uiCellSlice(text, 0, w-2) + "…"
	}
	pad := w - uiCellWidth(text)
	if pad > 0 {
		text += strings.Repeat(" ", pad)
	}
	return text
}

// backAvailable / forwardAvailable report whether a
// previous/next history stop exists; without one its
// button stays visible but disabled (v2.16.5).
func (m pagerModel) backAvailable() bool { return m.histIdx > 0 }
func (m pagerModel) forwardAvailable() bool {
	return m.histIdx >= 0 && m.histIdx < len(m.hist)-1
}

// navButtonWidth is the equal footprint of the BACK and
// FORWARD buttons (v2.9.8).
const navButtonWidth = 11

// textColumnWidth is the rendered text column's width in
// cells: the configured glamour width capped by the
// viewport, as applyFolds computes it for the site-search
// panel and fold separators.
func (m pagerModel) textColumnWidth() int {
	textWidth := 0
	if m.common != nil {
		textWidth = int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
	}
	if vw := m.bodyAreaWidth() - textGutter; vw > 0 && textWidth > vw {
		textWidth = vw
	}
	if textWidth < 10 {
		textWidth = 10
	}
	return textWidth
}

// navButtonRects is the BACK/FORWARD geometry (v2.10.0,
// correcting v2.9.9/v2.9.10; on the breadcrumb line
// since v2.12.2): the pair is left-aligned at the
// top-left edge of the screen, BACK first,
// one blank cell, then FORWARD. Only the text inside
// FORWARD is right-aligned within its button; the buttons
// themselves never move right. The slots are stable: a
// hidden button's slot stays empty, so the shown button
// never moves when the other appears.
func (m pagerModel) navButtonRects() (backX, fwdX int) {
	backX = 0
	fwdX = backX + navButtonWidth + 1
	return backX, fwdX
}

// navButtonsRowHeight is the row the BACK/FORWARD pair
// takes at the very top of the frame: always reserved
// when no breadcrumb bar carries them (v2.16.5), absent
// in source view (where the buttons never showed), taken
// from the text viewport like the breadcrumb bar's row.
func (m *pagerModel) navButtonsRowHeight() int {
	if m.sourceView {
		return 0
	}
	// With the breadcrumb bar showing, the buttons
	// stand on its line (v2.12.2) and take no row of
	// their own; without it they keep their row.
	if m.breadcrumbVisible() {
		return 0
	}
	return 1
}

// navButtonsRight is the first cell past the
// BACK/FORWARD pair: the breadcrumb chain starts no
// further left than this.
func (m pagerModel) navButtonsRight() int {
	_, fwdX := m.navButtonRects()
	return fwdX + navButtonWidth
}

// topChromeHeight is every frozen row above the text
// viewport: the BACK/FORWARD row, the breadcrumb bar,
// and its blank row. Screen rows translate into viewport
// rows past it.
func (m *pagerModel) topChromeHeight() int {
	return m.navButtonsRowHeight() + m.breadcrumbHeight() +
		m.crumbBlankHeight()
}

// navButtonsWidth is the pair's total footprint, the
// blank cell between them included: constant, both
// buttons always visible (v2.16.5).
func (m pagerModel) navButtonsWidth() int {
	return 2*navButtonWidth + 1
}

// navButtonAvailable reports whether the button has a
// stop behind it.
func (m pagerModel) navButtonAvailable(focus navFocusKind) bool {
	if focus == navFocusBack {
		return m.backAvailable()
	}
	return m.forwardAvailable()
}

// navButtonHoverAt records the enabled button under a
// no-button mouse motion on the pair's row (v2.16.5);
// hover on a disabled button does nothing.
func (m *pagerModel) navButtonHoverAt(x int) {
	m.navButtonHover = navFocusBody
	backX, fwdX := m.navButtonRects()
	switch {
	case x >= backX && x < backX+navButtonWidth && m.backAvailable():
		m.navButtonHover = navFocusBack
	case x >= fwdX && x < fwdX+navButtonWidth && m.forwardAvailable():
		m.navButtonHover = navFocusForward
	}
}

// navButtonText renders one button (Consistency I,
// Paulo Dec 25, 2026): the pair keeps no remembered
// position, so there is no remembered/current underline.
// Both buttons always carry a background across their
// full width — the field background pair: an unavailable
// button the darkest grey (muted), dimmed, no shortcut
// underline, inert; an actionable button one level
// lighter (input) with its `b`/`f` shortcut letter
// underlined, hover bold on that background. Walk focus
// stays bold inverse, shortcut letter underlined inside
// it. Precedence: disabled, walk, hover, resting.
func (m pagerModel) navButtonText(label string, focus navFocusKind) string {
	pad := strings.Repeat(" ", max(navButtonWidth-len(label), 0))
	plain := label + pad
	if focus == navFocusForward {
		// Only the text inside FORWARD is right-aligned
		// within its button (v2.9.10).
		plain = pad + label
	}
	if !m.navButtonAvailable(focus) {
		return m.inputBgMutedOn() + "\x1b[2m" + plain +
			"\x1b[22m" + inputBgOff
	}
	// Underline the first letter of the word, after
	// any leading "< ".
	i := strings.IndexAny(label, "BF")
	under := label[:i] + "\x1b[4m" + label[i:i+1] + "\x1b[24m" + label[i+1:]
	if focus == navFocusForward {
		under = pad + under
	} else {
		under += pad
	}
	switch {
	case m.navFocus == focus:
		return "\x1b[1;7m" + under + "\x1b[22;27m"
	case m.navButtonHover == focus:
		return m.inputBgOn() + "\x1b[1m" + under +
			"\x1b[22m" + inputBgOff
	}
	return m.inputBgOn() + under + inputBgOff
}

// navButtonsText renders both buttons as one string,
// one blank cell between them (v2.16.5).
func (m pagerModel) navButtonsText() string {
	return m.navButtonText("< BACK", navFocusBack) + " " +
		m.navButtonText("FORWARD >", navFocusForward)
}

// paintNavButtons splices the shown buttons into the
// top row string at their rects (v2.10.0), clearing the
// blank cell between them. The
// line is padded to the buttons' right edge first, so a
// short line cannot shift them left.
func (m pagerModel) paintNavButtons(line string) string {
	backX, fwdX := m.navButtonRects()
	right := fwdX + navButtonWidth
	if w := runewidth.StringWidth(buildPlainMap(line).plain); w < right {
		line += strings.Repeat(" ", right-w)
	}
	line = replaceCells(line, backX+navButtonWidth,
		backX+navButtonWidth+1, " ")
	line = replaceCells(line, backX, backX+navButtonWidth,
		m.navButtonText("< BACK", navFocusBack))
	line = replaceCells(line, fwdX, fwdX+navButtonWidth,
		m.navButtonText("FORWARD >", navFocusForward))
	return line
}

// navButtonAtX maps a top-row x cell to a button
// press index: -2 BACK, -3 FORWARD, -1 neither (the
// blank cell between them is neither, v2.9.9).
func (m pagerModel) navButtonAtX(x int) int {
	backX, fwdX := m.navButtonRects()
	if m.forwardAvailable() && x >= fwdX && x < fwdX+navButtonWidth {
		return -3
	}
	if m.backAvailable() && x >= backX && x < backX+navButtonWidth {
		return -2
	}
	return -1
}

// navEntryText dispatches entry rendering by tab. For
// EXPLORE, erow is the walk row index (the accordion
// paint layout maps screen rows to walk rows); for TOC
// it is the visible entry row.
func (m pagerModel) navEntryText(erow, w int) string {
	if m.navTab == navTabExplore {
		return m.exploreEntryText(erow, w)
	}
	return m.tocEntryText(erow, w)
}

// exploreEntryText renders one EXPLORE walk row: root
// elements leftmost, indent below root, glyphs (⏵/⏷
// folders and sections, · leaf, ● current, ★
// bookmarked, ↗ web, ✎ has-docnote); the main Files
// root shows its path (~/…, middle-truncated) under a
// ".." line, FILES directories rest faint, files plain.
// Long rows pan.
func (m pagerModel) exploreEntryText(row, w int) string {
	if row < 0 || row >= len(m.explore.rows) {
		return strings.Repeat(" ", w)
	}
	n := m.explore.rows[row]
	if n.kind == exploreSection {
		glyph := "⏵ "
		if n.expanded {
			glyph = "⏷ "
		}
		plain := panelPanSlice(glyph+n.label, 0, w)
		// Section header per grammar+glyph (v2.16.5):
		// plain at rest expanded or not, hover bold,
		// walk bold inverse, remembered underlined.
		return gramWrap(plain, m.exploreRowState(row, n))
	}
	if n.kind == exploreParent {
		// ".." above the main root's path line; empty
		// and inert at a root (Consistency I).
		plain := panelPanSlice(n.label, m.explore.pan, w)
		return gramWrap(plain, m.exploreRowState(row, n))
	}
	current := n.documentPath() != "" &&
		n.documentPath() == m.renderedPath
	glyph := "· "
	switch {
	case n.loading:
		glyph = "… "
	case n.expandable && n.expanded:
		glyph = "⏷ "
	case n.expandable:
		glyph = "⏵ "
	case current:
		glyph = "● "
	}
	if n.mainRoot {
		// The root row is its path line: ⏷ ~/dev/docs/,
		// middle-truncated to the panel, rightmost
		// (opened) directory prioritised. It does not
		// pan; truncation already fits it.
		plain := glyph + middleTruncatePath(
			displayDirPath(n.path), max(w-uiCellWidth(glyph), 0))
		if pad := w - uiCellWidth(plain); pad > 0 {
			plain += strings.Repeat(" ", pad)
		}
		return gramWrap(plain, m.exploreRowState(row, n))
	}
	text := strings.Repeat("  ", n.depth) + glyph + n.label
	// ANNOTATIONS rows (v2.15.1 mockup): the checkbox
	// leads, then the expansion glyph; snippets indent
	// under their layer.
	if n.kind == exploreAnnLayer {
		if r := []rune(n.label); len(r) > 4 {
			text = string(r[:4]) + glyph + string(r[4:])
		}
	}
	if n.kind == exploreAnnotation {
		text = "       · " + n.label
	}
	// Marks: ★ bookmarked, ↗ web, ✎ has-docnote (current
	// document only — a per-row store scan is not worth
	// the paint cost).
	dest := n.dest
	if dest == "" {
		dest = n.documentPath()
	}
	if n.kind != exploreBookmark && dest != "" &&
		bookmarksEnabled(m.common.cfg) && m.explore.bookmarks != nil &&
		m.explore.bookmarks.isBookmarked(dest) {
		text += " ★"
	}
	if isRemoteURL(dest) {
		text += " ↗"
	}
	if current && m.notes.doc != nil && m.notes.doc.exists {
		text += " ✎"
	}
	if n.detail != "" {
		detail := n.detail
		if filepath.IsAbs(detail) {
			detail = displayPath(detail)
		}
		text += "  " + detail
	}
	plain := panelPanSlice(text, m.explore.pan, w)
	// Grammar (v2.16.5): info dimmed inert; unsupported/
	// broken/disabled-layer strikethrough+faint report
	// rows; forward history and ignored plain enabled;
	// FILES directories faint at rest (Consistency I);
	// the current document's ● is its mark, no added
	// underline; hover bold unsuppressed; remembered
	// underlined; walk bold inverse.
	return gramWrap(plain, m.exploreRowState(row, n))
}

// exploreRowState is one EXPLORE row's element state.
func (m pagerModel) exploreRowState(row int, n *exploreNode) gramState {
	inert := n.kind == exploreInfo ||
		(n.kind == exploreParent && n.path == "")
	return gramState{
		disabled: inert,
		report:   n.report || n.unsupported || n.broken,
		walk:     m.navFocus == navFocusExplore && row == m.tocSel,
		hover:    row == m.tocHover && !inert,
		current:  row == m.tocSel && m.navFocus != navFocusExplore,
		faint: n.kind == exploreDir &&
			n.section == sectionFiles,
	}
}

// focusGroup is one Tab stop (v2.16.1, corrected
// v2.16.2): Tab moves focus across focusable groups,
// cursor keys walk within a group. The cycle is
// independent of which navbar tab is selected and of the
// navbar being open: BACK/FORWARD, BOOKMARKS, FILES,
// NOTES, ANNOTATIONS, HISTORY, TOC, BREADCRUMBS, MAIN,
// DOCNOTE title. Entering a group opens it — selecting
// its navbar tab where it has one — and lands at its
// last position within it. Only truly absent or disabled
// areas are skipped.
type focusGroup struct {
	kind    string // backforward|section|toc|breadcrumbs|main|docnote
	section string
}

func (m *pagerModel) focusGroups() []focusGroup {
	var groups []focusGroup
	if m.backAvailable() || m.forwardAvailable() {
		groups = append(groups, focusGroup{kind: "backforward"})
	}
	// The five EXPLORE sections and TOC are separate
	// stops whichever navbar tab is showing; entering
	// one selects its tab (v2.16.2).
	for _, sec := range m.visibleSections() {
		groups = append(groups,
			focusGroup{kind: "section", section: sec})
	}
	if len(m.toc) > 0 {
		groups = append(groups, focusGroup{kind: "toc"})
	}
	if m.breadcrumbVisible() {
		groups = append(groups, focusGroup{kind: "breadcrumbs"})
	}
	groups = append(groups, focusGroup{kind: "main"})
	if m.common.cfg.notesEnabled() && m.notes.hasIdentity &&
		!m.sourceView {
		groups = append(groups, focusGroup{kind: "docnote"})
	}
	return groups
}

// currentFocusGroup is the group the walk stands in.
func (m *pagerModel) currentFocusGroup() focusGroup {
	switch {
	case m.notesFocused() || m.navFocus == navFocusDocnoteTitle:
		return focusGroup{kind: "docnote"}
	case m.navFocus == navFocusBreadcrumbs:
		return focusGroup{kind: "breadcrumbs"}
	case m.navFocus == navFocusBack || m.navFocus == navFocusForward:
		return focusGroup{kind: "backforward"}
	case m.navFocus == navFocusExplore && m.tocOpen():
		sec := m.explore.section
		if n := m.exploreSelected(); n != nil && n.section != "" {
			sec = n.section
		}
		if sec == "" {
			sec = m.explore.lastSection
		}
		return focusGroup{kind: "section", section: sec}
	case m.navFocus == navFocusContents && m.tocOpen():
		return focusGroup{kind: "toc"}
	}
	return focusGroup{kind: "main"}
}

// recordGroupPosition remembers the last position within
// the group being left, for the next Tab entry.
func (m *pagerModel) recordGroupPosition() {
	switch m.navFocus {
	case navFocusDocnoteTitle:
		m.notes.titleRemembered = true
	case navFocusExplore:
		if n := m.exploreSelected(); n != nil && n.section != "" {
			if m.sectionSel == nil {
				m.sectionSel = map[string]string{}
			}
			m.sectionSel[n.section] = n.id
		}
	case navFocusBody:
		if !m.notesFocused() {
			m.groupMainSel = m.selIdx
			m.groupMainSelValid = true
		}
	}
}

// enterFocusGroup opens a group and focuses it at its
// last position within it (BACK/FORWARD excepted: no
// remembered position, Consistency I).
func (m *pagerModel) enterFocusGroup(g focusGroup) tea.Cmd {
	// Leaving the editor (only reachable when the cycle
	// is invoked around it; Tab inside the editor is
	// indent, never the cycle).
	if m.notes.sidebar.focused && g.kind != "docnote" {
		m.flushNotes()
		m.notes.sidebar.focused = false
		m.notes.ensureEditor()
		m.notes.editor.Blur()
	}
	switch g.kind {
	case "backforward":
		// No remembered position (Consistency I): Tab
		// into the pair always lands on BACK when
		// available, otherwise FORWARD.
		if m.backAvailable() {
			m.navFocus = navFocusBack
		} else {
			m.navFocus = navFocusForward
		}
	case "section":
		var cmd tea.Cmd
		if m.navTab != navTabExplore {
			cmd = m.switchNavTab(navTabExplore)
		}
		m.tocOverride = tocOvrOpen
		m.navFocus = navFocusExplore
		cmd = tea.Batch(cmd, m.setExploreSection(g.section))
		restored := false
		if id := m.sectionSel[g.section]; id != "" {
			for i, row := range m.explore.rows {
				if row.id == id && row.section == g.section {
					m.tocSel = i
					restored = true
					break
				}
			}
		}
		if !restored {
			m.selectExploreContext(g.section)
		}
		m.clampExploreOffset()
		m.refreshContent()
		return cmd
	case "toc":
		var cmd tea.Cmd
		if m.navTab != navTabContents {
			cmd = m.switchNavTab(navTabContents)
		}
		m.tocOverride = tocOvrOpen
		m.navFocus = navFocusContents
		if !m.restoreNavSelection(navTabContents) &&
			(m.tocSel < 0 || m.tocSel >= len(m.toc)) {
			m.tocSel = max(m.tocCursorEntry(), 0)
		}
		m.clampNavOffset()
		m.refreshContent()
		return cmd
	case "breadcrumbs":
		chain := m.crumbWalkChain()
		found := false
		for _, idx := range chain {
			if idx == m.crumbSel {
				found = true
			}
		}
		if !found && len(chain) > 0 {
			m.crumbSel = chain[0]
		}
		m.navFocus = navFocusBreadcrumbs
		// BREADCRUMBS taking focus closes any panel
		// covering the main text (v2.16.4), as MAIN does.
		m.closeOverlappingPanels()
	case "docnote":
		return m.focusDocnoteTitle()
	default: // main
		cmd := m.focusBody()
		if m.groupMainSelValid &&
			m.groupMainSel >= -1 && m.groupMainSel < len(m.links) {
			m.selIdx = m.groupMainSel
		}
		return cmd
	}
	return nil
}

// cycleFocusRegion is Tab/Shift+Tab (v2.16.1): focus
// moves across focusable groups in order, wrapping;
// entering a group opens it at its last position. The
// DOCNOTE stop is the panel title only — Tab walking
// never enters the editor, so Tab is never grabbed.
func (m *pagerModel) cycleFocusRegion(dir int) tea.Cmd {
	groups := m.focusGroups()
	if len(groups) == 0 {
		return nil
	}
	m.recordGroupPosition()
	cur := m.currentFocusGroup()
	idx := -1
	for i, g := range groups {
		if g == cur {
			idx = i
			break
		}
	}
	if idx < 0 {
		// Current group not in the cycle (e.g. EXPLORE
		// section while TOC shows): enter at the end
		// the direction comes from.
		if dir > 0 {
			idx = -1
		} else {
			idx = 0
		}
	}
	next := groups[(idx+dir+len(groups))%len(groups)]
	return m.enterFocusGroup(next)
}

// breadcrumbKey walks the breadcrumb group: Left/Right
// move between segments, Enter jumps as click does.
// Returns handled=false for keys that fall through to
// the shared document switch (q/o/i, Tab, Esc, ...).
func (m *pagerModel) breadcrumbKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	chain := m.crumbWalkChain()
	pos := -1
	for i, idx := range chain {
		if idx == m.crumbSel {
			pos = i
		}
	}
	switch msg.String() {
	case "left", "right":
		if len(chain) == 0 {
			return nil, true
		}
		if pos < 0 {
			pos = 0
		} else if msg.String() == "right" {
			pos = min(pos+1, len(chain)-1)
		} else {
			pos = max(pos-1, 0)
		}
		m.crumbSel = chain[pos]
		return nil, true
	case "enter":
		if pos < 0 {
			return nil, true
		}
		m.tocSel = -1
		m.clearTextSelection()
		cmd, _ := m.followTocEntry(m.crumbSel)
		return cmd, true
	case "up", "down":
		return nil, true
	}
	return nil, false
}

// docnoteTitleKey walks the DOCNOTE title group: the
// title is the whole group. Enter/Space toggle the Info
// fields (the title's click semantics); Down steps into
// the editor text — the explicit entry Tab never makes.
// Other keys fall through to the shared switch.
func (m *pagerModel) docnoteTitleKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "enter", "space":
		m.notes.infoExpanded = !m.notes.infoExpanded
		m.notes.ensureCursorVisible(m)
		return nil, true
	case "down":
		m.notes.infoSelected = false
		return m.focusNotesEditor(), true
	case "up", "left", "right":
		return nil, true
	}
	return nil, false
}

// focusNavbar moves keyboard focus into the showing navbar
// tab (blank/rule panel click, R26).
func (m *pagerModel) focusNavbar() {
	m.notes.sidebar.focused = false
	if m.navTab == navTabExplore {
		m.navFocus = navFocusExplore
	} else {
		m.navFocus = navFocusContents
		if m.tocSel < 0 && len(m.toc) > 0 {
			m.tocSel = 0
		}
	}
}

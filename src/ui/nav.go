package ui

import (
	"net/url"
	"path"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Navbar history tab and PREVIOUS button (design B30,
// v2.9.0, grill Dec 17, 2026; reworked v2.9.3): the
// panel carries HISTORY and TOC tabs — left-aligned
// square-corner box tabs attached to the panel's top
// edge, the showing tab open into the panel. The tabs
// themselves are not walkable (v2.9.3): `h` opens the
// history panel, Tab toggles between the HISTORY and
// TOC panels ([ ] kept as an alias), and a click on a
// tab switches. History entries are newest first, the
// current stop marked, forward stops dimmed; labels are
// document titles (fallback path/URL basename), anchor
// stops `title › heading`. Enter/click jumps, restoring
// scroll/selection/folds. A PREVIOUS button stands at
// the top-left edge on the breadcrumb line, walkable.
// Walk order left-to-right: PREVIOUS <-> panel entries
// (up/down navigates the showing panel) <-> document
// body. Shell and ephemeral modes show the session
// history.

type navTabKind int

const (
	navTabContents navTabKind = iota
	navTabHistory
)

type navFocusKind int

const (
	navFocusBody navFocusKind = iota
	navFocusContents
	navFocusHistory
	navFocusBack
	navFocusForward
)

// navAvailable reports whether the navbar can show at
// all: headings for CONTENTS, or history stops.
func (m *pagerModel) navAvailable() bool {
	return len(m.toc) > 0 || len(m.hist) > 0
}

// navEntryCount is the showing tab's entry count.
func (m *pagerModel) navEntryCount() int {
	if m.navTab == navTabHistory {
		return len(m.hist)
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
	if e.anchor && e.anchorSlug != "" {
		title += " › " + strings.ReplaceAll(e.anchorSlug, "-", " ")
	}
	return title
}

// openHistoryTab implements `h`: panel open on HISTORY,
// walk on the current stop.
func (m *pagerModel) openHistoryTab() {
	if len(m.hist) == 0 {
		return
	}
	m.tocSavedSel = m.selIdx
	m.selIdx = -1
	m.navTab = navTabHistory
	m.navFocus = navFocusHistory
	m.tocOverride = tocOvrOpen
	m.tocSel = len(m.hist) - 1 - m.histIdx
	m.tocOffset = 0
	m.clampNavOffset()
	m.refreshContent()
}

// switchNavTab switches tabs (Tab, [ ], tab clicks),
// landing the walk on the tab's current entry.
func (m *pagerModel) switchNavTab(tab navTabKind) {
	m.navTab = tab
	m.tocOverride = tocOvrOpen
	m.tocOffset = 0
	if tab == navTabHistory {
		m.navFocus = navFocusHistory
		m.tocSel = len(m.hist) - 1 - m.histIdx
	} else {
		m.navFocus = navFocusContents
		idx := m.tocCursorEntry()
		if idx < 0 {
			idx = 0
		}
		m.tocSel = idx
	}
	if m.tocSel < 0 {
		m.tocSel = 0
	}
	m.clampNavOffset()
	m.refreshContent()
}

// toggleNavTab switches between the HISTORY and TOC
// panels (Tab, and the [ ] alias; v2.9.3): the panel
// opens on the other tab with the walk on its current
// entry. A tab with no entries is not toggled to.
func (m *pagerModel) toggleNavTab() {
	if m.navTab == navTabHistory {
		if len(m.toc) == 0 {
			return
		}
		if m.selIdx >= 0 {
			m.tocSavedSel = m.selIdx
		}
		m.selIdx = -1
		m.switchNavTab(navTabContents)
		return
	}
	if len(m.hist) == 0 {
		return
	}
	m.openHistoryTab()
}

func (m *pagerModel) clampNavOffset() {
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
			if m.navTab == navTabHistory {
				m.navFocus = navFocusHistory
			} else {
				m.navFocus = navFocusContents
			}
			if !m.tocOpen() {
				m.tocOverride = tocOvrOpen
			}
			m.clampNavOffset()
			m.refreshContent()
		case navFocusHistory, navFocusContents:
			m.leaveTocPanel()
		}
	}
	return true
}

// followNavSelection is Enter in the navbar.
func (m *pagerModel) followNavSelection() (tea.Cmd, bool) {
	switch m.navFocus {
	case navFocusBack:
		return m.historyMove(-1)
	case navFocusForward:
		return m.historyMove(1)
	case navFocusHistory:
		idx := m.histEntryAt(m.tocSel)
		if idx < 0 || idx >= len(m.hist) || idx == m.histIdx {
			return nil, true
		}
		return m.historyJump(idx)
	case navFocusContents:
		if m.tocSel >= 0 && m.tocSel < len(m.toc) {
			return m.followTocEntry(m.tocSel)
		}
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
	return m.openFileCmd(e.path, e.note), true
}

// The box tabs (v2.9.3): HISTORY and TOC as left-aligned
// square-corner boxes sharing a wall, attached to the
// panel's top edge — the showing tab's bottom is open
// into the panel, the other tab's bottom is the panel's
// top border. Three rows: tab tops, tab labels, and the
// junction row that is the panel's top border. Entries
// start below it, where they always did.
//
//	┌─────────┬─────┐
//	│ HISTORY │ TOC │
//	│         └─────┴──────┐   HISTORY showing
//	├─────────┘     └──────┐   TOC showing
const (
	navTabHistoryWidth = 11 // "│ HISTORY │"
	navTabTOCWidth     = 7  // "│ TOC │" sharing HISTORY's right wall: 6 new cells
	navTabsWidth       = navTabHistoryWidth + navTabTOCWidth - 1
)

// navTabBoxRow renders one of the three tab rows (0 tops,
// 1 labels, 2 junction/panel top border) at panel width
// pw, exactly pw cells. The showing tab's label is full
// white bold (v2.9.5), the other dim (v2.9.6); each
// label's first letter — the focus key, H or T — is
// underlined (v2.9.6). Neither is inverse: the tabs are
// not walk stops (v2.9.3), only clickable. A panel
// narrower than the tabs clips them at its edge.
func (m pagerModel) navTabBoxRow(row, pw int) string {
	label := func(text string, kind navTabKind) string {
		// First letter underlined, underline reset
		// after it so the rest keeps the tab style.
		under := "\x1b[4m" + text[:1] + "\x1b[24m" + text[1:]
		if m.navTab == kind {
			// Selected tab title full white, bold
			// (v2.9.5; explicit RGB so an amber
			// terminal palette cannot tint it).
			return "\x1b[1;38;2;255;255;255m" + under + tocStyleOff
		}
		// Unselected tab dim (faint, v2.9.6).
		return "\x1b[2m" + under + tocStyleOff
	}
	var plain string
	var styled string
	switch row {
	case 0:
		plain = "┌" + strings.Repeat("─", navTabHistoryWidth-2) +
			"┬" + strings.Repeat("─", navTabTOCWidth-2) + "┐"
		styled = plain
	case 1:
		plain = "│ HISTORY │ TOC │"
		styled = "│ " + label("HISTORY", navTabHistory) +
			" │ " + label("TOC", navTabContents) + " │"
	default:
		if m.navTab == navTabHistory {
			plain = "│" + strings.Repeat(" ", navTabHistoryWidth-2) +
				"└" + strings.Repeat("─", navTabTOCWidth-2) + "┴"
		} else {
			plain = "├" + strings.Repeat("─", navTabHistoryWidth-2) +
				"┘" + strings.Repeat(" ", navTabTOCWidth-2) + "└"
		}
		styled = plain
	}
	if pw <= navTabsWidth {
		// Clip at the panel edge; the label row's styling
		// survives cellSlice's plain mapping only if we
		// slice the plain form, so narrow panels show
		// plain labels.
		return cellSlice(plain, 0, pw) +
			strings.Repeat(" ", max(pw-runewidth.StringWidth(plain), 0))
	}
	if row == 2 {
		// The junction row continues as the panel's top
		// border to its right corner.
		return styled + strings.Repeat("─", pw-navTabsWidth-1) + "┐"
	}
	return styled + strings.Repeat(" ", pw-navTabsWidth)
}

// navTabAtX maps a panel x cell on a tab row to a tab,
// or -1: HISTORY owns its box including the shared wall,
// TOC the cells after it.
func (m *pagerModel) navTabAtX(x, pw int) int {
	switch {
	case x >= 0 && x < navTabHistoryWidth:
		return int(navTabHistory)
	case x >= navTabHistoryWidth && x < navTabsWidth:
		return int(navTabContents)
	}
	return -1
}

// historyEntryText renders one history row: current stop
// marked, forward stops dimmed, walk selection inverse.
func (m pagerModel) historyEntryText(erow, w int) string {
	row := m.tocOffset + erow
	idx := m.histEntryAt(row)
	if idx < 0 || idx >= len(m.hist) {
		return strings.Repeat(" ", w)
	}
	mark := "  "
	if idx == m.histIdx {
		mark = "● "
	}
	text := cellSlice(m.historyLabel(m.hist[idx]), 0, max(w-2, 0))
	pad := w - 2 - runewidth.StringWidth(text)
	if pad < 0 {
		pad = 0
	}
	plain := mark + text + strings.Repeat(" ", pad)
	switch {
	case m.navFocus == navFocusHistory && row == m.tocSel:
		return revVideoOn + plain + revVideoOff
	case idx > m.histIdx:
		return "\x1b[2m" + plain + "\x1b[0m"
	case idx == m.histIdx:
		return mark + tocCurrentStyleOn + text + tocStyleOff + strings.Repeat(" ", pad)
	default:
		return plain
	}
}

// backAvailable / forwardAvailable report whether a
// previous/next history stop exists; without one its
// button is hidden (v2.9.2, v2.9.8).
func (m pagerModel) backAvailable() bool { return m.histIdx > 0 }
func (m pagerModel) forwardAvailable() bool {
	return m.histIdx >= 0 && m.histIdx < len(m.hist)-1
}

// navButtonWidth is the equal footprint of the BACK and
// FORWARD buttons (v2.9.8).
const navButtonWidth = 11

// navButtonsWidth is the shown buttons' total footprint.
func (m pagerModel) navButtonsWidth() int {
	w := 0
	if m.backAvailable() {
		w += navButtonWidth
	}
	if m.forwardAvailable() {
		w += navButtonWidth
	}
	return w
}

// navButtonsText renders `< BACK` and `FORWARD >` at the
// top-left of the breadcrumb line (v2.9.8, replacing
// PREVIOUS and its `(ESC)` hint): equal size, first
// letters — the `b`/`f` keys — underlined, reverse video
// dimmed (faint) when not selected and bold reverse when
// the walk stands on the button. A button with no stop
// behind it is hidden; shown buttons pack left.
func (m pagerModel) navButtonsText() string {
	button := func(label string, focus navFocusKind) string {
		// Underline the first letter of the word, after
		// any leading "< ".
		i := strings.IndexAny(label, "BF")
		under := label[:i] + "\x1b[4m" + label[i:i+1] + "\x1b[24m" + label[i+1:]
		under += strings.Repeat(" ", navButtonWidth-len(label))
		if m.navFocus == focus {
			return "\x1b[1;7m" + under + "\x1b[22;27m"
		}
		return "\x1b[2;7m" + under + "\x1b[22;27m"
	}
	out := ""
	if m.backAvailable() {
		out += button("< BACK", navFocusBack)
	}
	if m.forwardAvailable() {
		out += button("FORWARD >", navFocusForward)
	}
	return out
}

// navButtonAtX maps a breadcrumb-line x cell to a button
// press index: -2 BACK, -3 FORWARD, -1 neither.
func (m pagerModel) navButtonAtX(x int) int {
	if x < 0 {
		return -1
	}
	slot := x / navButtonWidth
	if m.backAvailable() {
		if slot == 0 {
			return -2
		}
		slot--
	}
	if m.forwardAvailable() && slot == 0 {
		return -3
	}
	return -1
}

// navEntryText dispatches entry rendering by tab.
func (m pagerModel) navEntryText(erow, w int) string {
	if m.navTab == navTabHistory {
		return m.historyEntryText(erow, w)
	}
	return m.tocEntryText(erow, w)
}

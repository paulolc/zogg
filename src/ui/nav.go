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
// scroll/selection/folds. BACK/FORWARD buttons stand on
// their own row at the top-left edge, above the navbar
// (v2.10.0, correcting the breadcrumb-line placements of
// v2.9.9/v2.9.10), walkable.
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

// pageNavSelection pages the walk within the navbar by
// one panel-full of entries (v2.9.9): PgUp/PgDn while
// walking the navbar page its entries, not the body.
// From a BACK/FORWARD button the page lands on the
// showing panel's entries. The selection clamps at the
// ends, as the arrow walk does.
func (m *pagerModel) pageNavSelection(dir int) {
	if m.navFocus == navFocusBack || m.navFocus == navFocusForward {
		if m.navTab == navTabHistory {
			m.navFocus = navFocusHistory
		} else {
			m.navFocus = navFocusContents
		}
	}
	n := m.navEntryCount()
	if n == 0 {
		return
	}
	if m.tocSel < 0 {
		m.tocSel = 0
		if m.navTab == navTabHistory {
			m.tocSel = len(m.hist) - 1 - m.histIdx
		} else if idx := m.tocCursorEntry(); idx >= 0 {
			m.tocSel = idx
		}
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

// textColumnWidth is the rendered text column's width in
// cells: the configured glamour width capped by the
// viewport, as applyFolds computes it for the site-search
// panel and fold separators.
func (m pagerModel) textColumnWidth() int {
	textWidth := 0
	if m.common != nil {
		textWidth = int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
	}
	if vw := m.viewport.Width(); vw > 0 && textWidth > vw {
		textWidth = vw
	}
	if textWidth < 10 {
		textWidth = 10
	}
	return textWidth
}

// navButtonRects is the BACK/FORWARD geometry (v2.10.0,
// correcting v2.9.9/v2.9.10): the pair is left-aligned at
// the top-left edge of the screen, on its own row above
// the navbar — never on the breadcrumb bar — BACK first,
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
// takes at the very top of the frame (v2.10.0): present
// exactly when a button shows, absent in source view
// (where the buttons never showed), taken from the text
// viewport like the breadcrumb bar's row.
func (m *pagerModel) navButtonsRowHeight() int {
	if m.sourceView || m.navButtonsWidth() == 0 {
		return 0
	}
	return 1
}

// topChromeHeight is every frozen row above the text
// viewport: the BACK/FORWARD row, the breadcrumb bar,
// and its blank row. Screen rows translate into viewport
// rows past it.
func (m *pagerModel) topChromeHeight() int {
	return m.navButtonsRowHeight() + m.breadcrumbHeight() +
		m.crumbBlankHeight()
}

// navButtonsWidth is the shown buttons' total footprint,
// the blank cell between them included when both show
// (v2.9.9).
func (m pagerModel) navButtonsWidth() int {
	w := 0
	if m.backAvailable() {
		w += navButtonWidth
	}
	if m.forwardAvailable() {
		if w > 0 {
			w++ // the blank cell between the buttons
		}
		w += navButtonWidth
	}
	return w
}

// navButtonText renders one button: its first letter —
// the `b`/`f` key — underlined, reverse video dimmed
// (faint) when not selected and bold reverse when the
// walk stands on it (v2.9.8).
func (m pagerModel) navButtonText(label string, focus navFocusKind) string {
	// Underline the first letter of the word, after
	// any leading "< ".
	i := strings.IndexAny(label, "BF")
	under := label[:i] + "\x1b[4m" + label[i:i+1] + "\x1b[24m" + label[i+1:]
	pad := strings.Repeat(" ", max(navButtonWidth-len(label), 0))
	if focus == navFocusForward {
		// Only the text inside FORWARD is right-aligned
		// within its button (v2.9.10).
		under = pad + under
	} else {
		under += pad
	}
	if m.navFocus == focus {
		return "\x1b[1;7m" + under + "\x1b[22;27m"
	}
	return "\x1b[2;7m" + under + "\x1b[22;27m"
}

// navButtonsText renders the shown buttons as one string,
// one blank cell between them when both show (v2.9.9).
// A button with no stop behind it is hidden.
func (m pagerModel) navButtonsText() string {
	out := ""
	if m.backAvailable() {
		out += m.navButtonText("< BACK", navFocusBack)
	}
	if m.forwardAvailable() {
		if out != "" {
			out += " "
		}
		out += m.navButtonText("FORWARD >", navFocusForward)
	}
	return out
}

// paintNavButtons splices the shown buttons into the
// top row string at their rects (v2.10.0), clearing the
// blank cell between them. The
// line is padded to the buttons' right edge first, so a
// short line cannot shift them left.
func (m pagerModel) paintNavButtons(line string) string {
	if m.navButtonsWidth() == 0 {
		return line
	}
	backX, fwdX := m.navButtonRects()
	right := fwdX + navButtonWidth
	if m.backAvailable() && !m.forwardAvailable() {
		right = backX + navButtonWidth
	}
	if w := runewidth.StringWidth(buildPlainMap(line).plain); w < right {
		line += strings.Repeat(" ", right-w)
	}
	if m.backAvailable() && m.forwardAvailable() {
		line = replaceCells(line, backX+navButtonWidth,
			backX+navButtonWidth+1, " ")
	}
	if m.backAvailable() {
		line = replaceCells(line, backX, backX+navButtonWidth,
			m.navButtonText("< BACK", navFocusBack))
	}
	if m.forwardAvailable() {
		line = replaceCells(line, fwdX, fwdX+navButtonWidth,
			m.navButtonText("FORWARD >", navFocusForward))
	}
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

// navEntryText dispatches entry rendering by tab.
func (m pagerModel) navEntryText(erow, w int) string {
	if m.navTab == navTabHistory {
		return m.historyEntryText(erow, w)
	}
	return m.tocEntryText(erow, w)
}

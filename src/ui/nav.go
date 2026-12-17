package ui

import (
	"net/url"
	"path"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Navbar history tab and BACK button (design B30, v2.9.0,
// grill Dec 17, 2026): the TOC panel gains tabs —
// HISTORY | CONTENTS across its top, walkable links,
// click or [ ] switches, `h` opens history. History
// entries are newest first, the current stop marked,
// forward stops dimmed; labels are document titles
// (fallback path/URL basename), anchor stops
// `title › heading`. Enter/click jumps, restoring
// scroll/selection/folds. A BACK button stands at the
// top-left edge on the breadcrumb line, walkable, left
// of the tabs. Walk order left-to-right: BACK <->
// HISTORY (up/down navigates history) <-> CONTENTS
// (up/down navigates TOC) <-> document body. Shell and
// ephemeral modes show the session history.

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

// switchNavTab switches tabs ([ ] and tab clicks),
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
		idx := m.tocCurrent()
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
// navbar (BACK / HISTORY / CONTENTS), honouring the
// left-to-right order. Always consumes.
func (m *pagerModel) moveNavSelection(dir linkDir) bool {
	switch dir {
	case dirDown, dirUp:
		if m.navFocus == navFocusBack {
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
		switch m.navFocus {
		case navFocusContents:
			m.switchNavTab(navTabHistory)
		case navFocusHistory:
			if m.backAvailable() {
				m.navFocus = navFocusBack
			}
		}
	case dirRight:
		switch m.navFocus {
		case navFocusBack:
			m.switchNavTab(navTabHistory)
		case navFocusHistory:
			m.switchNavTab(navTabContents)
		case navFocusContents:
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

// navTabsText renders the HISTORY | CONTENTS tab row at
// width w; the showing/focused tab is inverse, the other
// underlined — both walkable links.
func (m pagerModel) navTabsText(w int) string {
	tab := func(label string, kind navTabKind) string {
		focused := (kind == navTabHistory && m.navFocus == navFocusHistory) ||
			(kind == navTabContents && m.navFocus == navFocusContents)
		switch {
		case focused:
			return revVideoOn + label + revVideoOff
		case m.navTab == kind:
			return tocTitleStyleOn + label + tocStyleOff
		default:
			return "\x1b[4m" + label + "\x1b[24m"
		}
	}
	text := tab("HISTORY", navTabHistory) + " | " + tab("CONTENTS", navTabContents)
	plain := "HISTORY | CONTENTS"
	if runewidth.StringWidth(plain) > w {
		// Narrow panel: showing tab only.
		if m.navTab == navTabHistory {
			text, plain = tab("HISTORY", navTabHistory), "HISTORY"
		} else {
			text, plain = tab("CONTENTS", navTabContents), "CONTENTS"
		}
	}
	pad := w - runewidth.StringWidth(plain)
	if pad < 0 {
		pad = 0
	}
	left := pad / 2
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", pad-left)
}

// navTabAtX maps a panel x cell on the tab row to a tab,
// or -1. Tab row layout mirrors navTabsText centring.
func (m *pagerModel) navTabAtX(x, pw int) int {
	w := max(pw-4, 0)
	plain := "HISTORY | CONTENTS"
	if runewidth.StringWidth(plain) > w {
		return int(m.navTab)
	}
	left := (w - runewidth.StringWidth(plain)) / 2
	rel := x - 2 - left // border + padding
	switch {
	case rel >= 0 && rel < len("HISTORY"):
		return int(navTabHistory)
	case rel >= len("HISTORY | ") && rel < len(plain):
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

// backAvailable reports whether a previous history stop
// exists; without one the BACK button is hidden (v2.9.2).
func (m pagerModel) backAvailable() bool { return m.histIdx > 0 }

// backButtonText is the BACK button on the breadcrumb
// line (v2.9.2): "< BACK" reverse video normally,
// un-reversed while the walk stands on it, never
// underlined; " ( ESC )" is plain text outside the
// button, not part of the walk/selection.
func (m pagerModel) backButtonText() string {
	if m.navFocus == navFocusBack {
		return "< BACK ( ESC )"
	}
	return revVideoOn + "< BACK" + revVideoOff + " ( ESC )"
}

const backButtonWidth = 14     // "< BACK ( ESC )" footprint
const backButtonClickWidth = 6 // "< BACK" only

// navEntryText dispatches entry rendering by tab.
func (m pagerModel) navEntryText(erow, w int) string {
	if m.navTab == navTabHistory {
		return m.historyEntryText(erow, w)
	}
	return m.tocEntryText(erow, w)
}

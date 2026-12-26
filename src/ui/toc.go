package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Table-of-contents side panel (design B1; B13 merged into it).
//
// The panel lists the document's headings in document order,
// indented by level, every entry a clickable link. The panel
// collapses; the tree never folds — the hierarchy is indentation
// alone. The entry for the section currently visible is
// highlighted: the deepest heading governing the viewport's top
// line, the same heading B12's breadcrumb bar will end at.
//
// The panel lives in the rendered content's left margin when
// the margin is wide enough — at least toc_min_margin columns
// (default 50) — open by default, its width the margin itself,
// the text unmoved. Below that it collapses to a 3-wide box at
// the left edge (v1.9.1: borders included, a lone `>` at its
// middle height), and expanding it opens it over the text
// (overlay mode). `t` toggles it in any state; a manual toggle
// overrides the space rule for the document until it is closed,
// is never stored in history or the session, and a resize does
// not override it. A document without headings (a code document
// included) has no panel and no strip.
//
// The open panel is boxed (v1.9.1): a light single-line border
// on all four sides, full viewport height and the panel's
// width, with entry text padded one cell from the edges inside
// the border.
//
// v1.9.2 refinements: a blank separation column sits between
// the box and the text, taken from the panel's footprint (in
// margin mode the box is the margin minus that column; the
// strip reserves the column beside its box). A resize
// re-evaluates the space rule — expand and collapse — for any
// document the reader has not toggled with `t`; transient
// states (a strip click, a walk entry, an overlay dismissal)
// do not hold against it. The open panel carries a `<`
// collapse handle at the middle row, a non-navigating
// dismissal restoring the entry selection, as Esc-dismiss
// does; a click on the panel's empty area only focuses
// it, never collapses (R26). An entry under the mouse is
// double-underlined.
//
// v2.1.0 refinements (Paulo, Dec 12, 2026): a "Table of
// Contents" title sits in the box's top padding row, entries
// scrolling beneath it; the marks change — hover bolds (the
// double underline goes), the walk entry is inverse video, and
// the current section, when not under the walk, is underlined
// plainly. Inverse wins outright where marks combine; hover
// over the current section is bold plus underline.
//
// v2.1.1 refinements (Paulo, Dec 12, 2026, from his screenshot
// review): the title is centred, white and bold; hover is
// white bold (bold alone on the dim entry colour was barely
// perceptible); the current section's underline spans the
// entry text only, not the whole row. The breadcrumb's blank
// row (design B12) does not affect the panel: it is painted
// one row taller than the text viewport while the bar shows,
// its top one row above the text's.
//
// v1.9.3 refinements: on Left, the horizontal pan has priority
// over entering the panel — the walk enters only at the pan's
// left limit, so a rightward pan can always be undone by
// keyboard (the chain itself lives in moveLink, ui/pager.go).
// The handle chars — the strip's `>` and the panel's `<` — are
// white and bold but not underlined, and the `<` sits one cell
// inside the box, in the right padding column, leaving the
// right border unbroken.
//
// v2.4.5: the title, the hover mark and the handle chars
// render bold in the default terminal colour — no forced
// white foreground. The current section's underline and the
// walk entry's inverse video are unchanged.
//
// The panel is composited at View time, after the pan transform
// (design B9): it occupies the margin/strip columns independently
// of the horizontal offset and stays fixed while the text pans
// beneath it. Its own scroll offset is independent of the
// text's: it follows the highlighted entry and the walk
// selection, and the mouse wheel over the panel scrolls the
// panel alone.

// tocEntry is one document-level heading in rendered
// coordinates: the content line its heading renders on, its
// level, and its text as authored.
type tocEntry struct {
	line  int
	level int
	text  string
	// renderText is the heading as rendered — stylesheet
	// uppercase applied (v2.2.0): the breadcrumb's nearest
	// segment retains the styled CAPS, ancestors stay as
	// authored. Empty falls back to text.
	renderText string
	// endLine is the last rendered line the heading text
	// occupies (a wrapped heading spans several); the
	// breadcrumb takes the heading up only once it has
	// scrolled wholly out of sight (v2.2.0).
	endLine int
	// indent is the heading text's column relative to the
	// text column's left edge — its section indentation as
	// rendered; the breadcrumb's nearest segment carries it
	// (v2.2.0).
	indent int
	// canonLine is the heading's canonical rendered line
	// (design B2); line/endLine are display coordinates,
	// remapped by folding. hidden marks a heading inside a
	// folded section; folded marks its own section folded
	// (the navbar's minus).
	canonLine int
	hidden    bool
	folded    bool
}

// tocOverride is the reader's manual panel choice for the
// current document; while it is tocOvrAuto the space rule
// decides.
type tocOverride int

const (
	tocOvrAuto tocOverride = iota
	tocOvrOpen
	tocOvrClosed
)

// tocPressKind is a mouse press the panel claimed: on the
// collapsed strip, on an entry, on the panel's blank area, or
// on the open panel's `<` collapse handle (v1.9.2). A press
// on the text is never claimed, overlay mode included: it
// acts on the body (R26).
type tocPressKind int

const (
	tocPressNone tocPressKind = iota
	tocPressStrip
	tocPressEntry
	tocPressBlank
	tocPressHandle
	// tocPressTab is a press on a HISTORY/TOC box tab
	// (v2.9.3): claimed; the release switches panels.
	tocPressTab
	// tocPressBorder drags the panel width (B33).
	tocPressBorder
	// tocPressRule is an accordion rule/blank row (B37):
	// claimed; the release focuses the panel (R26).
	tocPressRule
)

// tocMinMargin resolves the panel's default-open threshold:
// the toc_min_margin config value, defaulting to 50.
func (m *pagerModel) tocMinMargin() int {
	if m.common != nil && m.common.cfg.TocMinMargin >= 1 {
		return m.common.cfg.TocMinMargin
	}
	return 50
}

// tocRoomy reports whether the current document's margin can
// hold the panel: the space rule's condition.
func (m *pagerModel) tocRoomy() bool {
	return m.margin >= m.tocMinMargin()
}

// tocOpen reports whether the panel is open — in the margin or
// over the text — rather than collapsed to its strip.
func (m *pagerModel) tocOpen() bool {
	if !m.navAvailable() {
		return false
	}
	switch m.tocOverride {
	case tocOvrOpen:
		return true
	case tocOvrClosed:
		return false
	default:
		// The space rule auto-opens for CONTENTS; a
		// history-only panel opens on `h` (design B30).
		return len(m.toc) > 0 && m.tocRoomy()
	}
}

// tocOverlay reports whether the open panel lies over the text:
// it is open without the margin to hold it.
func (m *pagerModel) tocOverlay() bool {
	return m.tocOpen() && !m.tocRoomy()
}

// tocPanelWidth is the open panel's box width in cells. In the
// margin it is the margin minus one: the last margin column is
// a blank separation between the box and the text (v1.9.2), so
// the text never touches the box and never moves. Over the
// text, the width it would need — the threshold — capped by
// the terminal; there the separation column is simply the text
// showing past the box.
func (m *pagerModel) tocPanelWidth() int {
	if !m.tocOpen() {
		return 0
	}
	if m.navWidth > 0 {
		// Drag-resized width, remembered across tabs
		// (B33); capped so the body keeps a minimum.
		return min(m.navWidth, max(10, m.viewport.Width()-10))
	}
	if m.tocRoomy() {
		return max(0, m.margin-1)
	}
	return min(m.tocMinMargin(), m.viewport.Width())
}

// tocStripWidth is the collapsed panel's footprint in
// cells (v1.9.1): 3 cells reserved, though since v2.9.6
// only a vertical line and the `>` paint in them.
const tocStripWidth = 3

// tocGapWidth is the separation column between the panel and
// the text (v1.9.2): one blank column, taken from the panel's
// own footprint — in margin mode it is carved out of the
// margin (see tocPanelWidth); the collapsed strip reserves it
// alongside its box. Over the text the open panel reserves
// nothing: the text itself shows past the box.
func (m *pagerModel) tocGapWidth() int {
	if len(m.toc) == 0 && !m.tocOpen() {
		return 0
	}
	if m.tocOpen() && m.tocOverlay() {
		return 0
	}
	return 1
}

// tocOcclusion is the width of the left-edge region the panel
// or its strip occupies. Text under it is not visible, so the
// link walk's horizontal window starts past it (design B9/B1).
func (m *pagerModel) tocOcclusion() int {
	if len(m.toc) == 0 && !m.tocOpen() {
		return 0
	}
	if m.tocOpen() {
		return m.tocPanelWidth() + m.tocGapWidth()
	}
	return tocStripWidth + m.tocGapWidth() // the strip's box plus its gap
}

// panelHeight is the panel's height in screen rows: the text
// viewport's height plus the breadcrumb's blank row while the
// bar shows (v2.1.1) — the blank row comes out of the text
// alone, so the panel keeps the height it had in v2.1.0 and
// its top sits one row above the text's.
func (m *pagerModel) panelHeight() int {
	return m.viewport.Height() + m.crumbBlankHeight()
}

// tocVisibleRows is the number of entry rows the open panel
// shows: the panel's height minus the three box-tab rows
// (v2.9.3; top border, title and empty row before), the
// padding row inside the bottom border (v1.9.1) and the
// bottom border. A panel
// too narrow for a box (under 5 cells) shows entries on every
// row instead.
func (m *pagerModel) tocVisibleRows() int {
	if m.navTab == navTabExplore {
		return max(1, m.exploreContentVisibleRows())
	}
	h := m.panelHeight()
	if m.tocOpen() && m.tocPanelWidth() >= 5 {
		h -= 5
	}
	if h < 1 {
		return 1
	}
	return h
}

// tocCurrent is the entry for the section currently visible:
// the deepest heading at or above the viewport's top line, or
// -1 when the top line precedes every heading.
func (m *pagerModel) tocCurrent() int {
	return m.tocEntryForLine(m.viewport.YOffset())
}

// tocCursorEntry is the entry for the section the walk
// cursor stands in (v2.9.4): entering the navbar from the
// body lands on it — a header's fold icon lands on that
// header's entry — not on the viewport top's section.
// The remembered selection counts when the walk already
// left the body (Tab from HISTORY). No cursor: the
// visible section, as before.
func (m *pagerModel) tocCursorEntry() int {
	sel := m.selIdx
	if sel < 0 || sel >= len(m.links) {
		sel = m.tocSavedSel
	}
	if sel >= 0 && sel < len(m.links) {
		if idx := m.tocEntryForLine(m.links[sel].line); idx >= 0 {
			return idx
		}
		return 0
	}
	return m.tocCurrent()
}

// tocEntryForLine is the deepest visible heading entry at
// or above line, or -1 when line precedes every heading.
func (m *pagerModel) tocEntryForLine(top int) int {
	// Binary search (v2.9.0): entry lines are monotonic, and
	// this runs per panel row per frame on book-size
	// documents.
	lo, hi := 0, len(m.toc)
	for lo < hi {
		mid := (lo + hi) / 2
		if m.toc[mid].line <= top {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	for cur := lo - 1; cur >= 0; cur-- {
		if !m.toc[cur].hidden {
			return cur
		}
	}
	return -1
}

// clampTocOffset keeps the panel's scroll offset in range.
func (m *pagerModel) clampTocOffset() {
	if m.navTab == navTabExplore {
		m.clampExploreOffset()
		return
	}
	if m.viewport.Height() <= 0 {
		return
	}
	if maxOff := max(0, m.navEntryCount()-m.tocVisibleRows()); m.tocOffset > maxOff {
		m.tocOffset = maxOff
	}
	if m.tocOffset < 0 {
		m.tocOffset = 0
	}
}

// syncTocPanel re-anchors the panel after the view moved. A
// change of the current section ends a manual panel scroll; the
// offset then follows the walk selection when there is one,
// else the highlighted entry, keeping it visible.
func (m *pagerModel) syncTocPanel() {
	if m.navTab == navTabExplore {
		m.clampTocOffset()
		return
	}
	if len(m.toc) == 0 {
		return
	}
	if cur := m.tocCurrent(); cur != m.tocCur {
		m.tocCur = cur
		m.tocFree = false
	}
	if h := m.tocVisibleRows(); m.viewport.Height() > 0 && !m.tocFree {
		anchor := m.tocCur
		if m.tocSel >= 0 {
			anchor = m.tocSel
		}
		if anchor >= 0 {
			if anchor < m.tocOffset {
				m.tocOffset = anchor
			} else if anchor >= m.tocOffset+h {
				m.tocOffset = anchor - h + 1
			}
		}
	}
	m.clampTocOffset()
}

// syncTocAfterScroll runs after a message the walk did not
// initiate may have scrolled the text: the scroll ends a panel
// selection — the walk is back in the text — and re-anchors the
// panel to the current section.
func (m *pagerModel) syncTocAfterScroll(yBefore int) {
	if m.viewport.YOffset() == yBefore {
		return
	}
	if m.navFocus == navFocusExplore {
		return
	}
	m.tocSel = -1
	m.syncTocPanel()
}

// resetTocPanel returns the panel state to its per-document
// defaults: the space rule decides, nothing is selected, and
// the offset derives from the anchoring rules.
func (m *pagerModel) resetTocPanel() {
	if m.navTab == navTabExplore && m.navFocus == navFocusExplore {
		// Navigation while walking EXPLORE keeps the
		// tab, focus and selection.
		m.tocOverride = tocOvrOpen
		m.tocHover = -1
		m.tocCur = -2
		return
	}
	m.tocSel = -1
	m.tocSavedSel = -1
	m.navSelValid[navTabContents] = false
	m.tocOffset = 0
	m.tocOverride = tocOvrAuto
	m.tocManual = false
	m.tocHover = -1
	m.tocFree = false
	m.tocCur = -2 // no sync has run for this document yet
	m.tocPress = tocPressNone
}

// toggleTocPanel implements the `t` key: the panel opens or
// collapses, and the manual choice overrides the space rule
// for this document. The `t` key is the one deliberate toggle:
// it alone sets tocManual, the flag a resize defers to
// (v1.9.2). The transient states — a strip click, a walk
// entry, an overlay dismissal — set the override without it,
// and the next resize re-evaluates them against the space
// rule.
func (m *pagerModel) toggleTocPanel() {
	if !m.navAvailable() {
		return
	}
	m.tocManual = true
	if m.tocOpen() && m.navTab == navTabContents &&
		m.navFocus == navFocusContents {
		// Same key while focused there collapses (R10).
		m.tocOverride = tocOvrClosed
		m.tocSel = -1
		m.focusBody()
		return
	}
	// `t` opens the navbar on the TOC tab (v2.9.5):
	// closed, or open on EXPLORE, it lands on TOC
	// (headingless documents keep EXPLORE).
	if len(m.toc) > 0 {
		m.saveNavSelection()
		m.navTab = navTabContents
		// `t` opens and focuses TOC (R10, Paulo): why open
		// it if not to walk it to jump sections?
		m.notes.sidebar.focused = false
		m.navFocus = navFocusContents
		if !m.restoreNavSelection(navTabContents) {
			idx := m.tocCursorEntry()
			if idx < 0 {
				idx = 0
			}
			m.tocSel = idx
		}
	}
	m.tocOverride = tocOvrOpen
	m.tocFree = false
	m.syncTocPanel()
	m.refreshContent()
}

// tocResizeFollowsRule runs on a terminal resize (v1.9.2):
// unless the reader toggled the panel with `t` for this
// document, the override falls back to the space rule, which
// the re-render's fresh margin then decides — the panel
// expands when the margin reaches the threshold and collapses
// when it falls below, and a panel open as an overlay docks
// into the margin when space appears. A walk selection inside
// the panel is untouched and survives the transition.
func (m *pagerModel) tocResizeFollowsRule() {
	if m.tocManual {
		return
	}
	if m.navTab == navTabExplore {
		// The space rule is TOC's; EXPLORE opened
		// deliberately (e, startup) stays open across
		// resizes, overlaying when narrow (v2.12.1).
		return
	}
	m.tocOverride = tocOvrAuto
}

// collapseTocPanel closes the panel from overlay mode — an
// entry followed, Esc, the walk leaving —
// back to its strip. Focus lands on the main text
// (v2.13.3), never in the docnote editor.
func (m *pagerModel) collapseTocPanel() {
	if m.navFocus != navFocusBody {
		// Closing the panel from inside it lands in
		// committed body: Left then enters the TOC,
		// it does not undo the close (v2.15.1).
		m.commitBodyWalk()
	}
	m.saveNavSelection()
	m.tocOverride = tocOvrClosed
	m.tocSel = -1
	m.focusBody()
}

// scrollTocPanel scrolls the panel by delta entries (the mouse
// wheel over the panel): a manual scroll, which holds until the
// current section changes or the walk enters the panel.
func (m *pagerModel) scrollTocPanel(delta int) {
	m.tocOffset += delta
	m.tocFree = true
	m.clampTocOffset()
}

// panNavPanel pans the showing navbar panel horizontally
// (B37): EXPLORE or TOC, per panel, no scrollbars.
func (m *pagerModel) panNavPanel(delta int) {
	if m.navTab == navTabExplore {
		m.panExplorePanel(delta)
		return
	}
	m.tocPan = max(0, m.tocPan+delta)
}

// markExploreArrival records an uncommitted arrival in
// the body from EXPLORE (v2.15.1): Right out of the
// panel, or a document Enter/click just loaded. Left
// before any body-walk step returns to this section
// and row; commitBodyWalk ends the distinction.
func (m *pagerModel) markExploreArrival() {
	section := m.explore.section
	if section == "" {
		section = m.explore.lastSection
	}
	if section == "" {
		section = sectionFiles
	}
	m.exploreReturnSection = section
	m.exploreReturnSel = ""
	if n := m.exploreSelected(); n != nil {
		m.exploreReturnSel = n.id
	}
}

// commitBodyWalk is the first body-walk step after an
// EXPLORE arrival (v2.15.1): thereafter Left beyond
// the leftmost selectable link enters the TOC,
// whatever tab showed before.
func (m *pagerModel) commitBodyWalk() {
	m.exploreReturnSection = ""
	m.exploreReturnSel = ""
}

// leaveTocPanel returns the walk to the text, restoring the
// selection that was current when the panel was entered —
// exactly, including there having been none (v1.9.1). Leaving
// in overlay mode collapses the panel — a settled trigger.
// Leaving EXPLORE is an uncommitted arrival (v2.15.1);
// leaving the TOC is committed body.
func (m *pagerModel) leaveTocPanel() {
	overlay := m.tocOverlay()
	if m.navTab == navTabExplore {
		m.markExploreArrival()
	} else {
		m.commitBodyWalk()
	}
	m.saveNavSelection()
	m.tocSel = -1
	m.focusBody()
	if overlay {
		m.tocOverride = tocOvrClosed
	}
	m.restoreTocSelection()
}

// restoreTocSelection puts back the text selection remembered
// when the walk entered the panel (design B1, v1.9.1): the
// exits that restore are Right and Esc-dismiss in overlay
// mode. The text cannot scroll or pan while the walk is in
// the panel, so the remembered link is exactly where it was.
func (m *pagerModel) restoreTocSelection() {
	if m.selIdx >= 0 {
		// Entry via `t`/`e` focus keys retains the body
		// selection in place, dimmed (R13); there is
		// nothing to restore over it.
		m.ensureSelectionVisibleX()
		m.refreshContent()
		return
	}
	m.selIdx = m.tocSavedSel
	if m.selIdx >= len(m.links) {
		m.selIdx = -1
	}
	if m.selIdx >= 0 {
		m.ensureSelectionVisibleX()
	}
	m.refreshContent()
}

// enterTocPanel moves the walk into the panel from the
// body on Left beyond the leftmost selectable link,
// remembering the text selection current at this
// moment for the restoring exits (v1.9.1). Committed
// body always enters the TOC (v2.15.1), opening the
// navbar panel if closed, whatever tab showed before;
// a headingless document has no TOC, so EXPLORE is
// the only panel it can enter. The one distinction:
// arriving in the body from EXPLORE and pressing Left
// before walking the text returns to the EXPLORE
// section (and row) it came from. The Left key
// reaches entry only at the pan's left limit: panning
// has priority (v1.9.3).
func (m *pagerModel) enterTocPanel() {
	if m.exploreReturnSection != "" {
		section, sel := m.exploreReturnSection, m.exploreReturnSel
		m.commitBodyWalk()
		m.tocSavedSel = m.selIdx
		m.selIdx = -1
		cmd := m.switchNavTab(navTabExplore)
		cmd = tea.Batch(cmd, m.setExploreSection(section))
		restored := false
		if sel != "" {
			for i, row := range m.explore.rows {
				if row.id == sel {
					m.tocSel = i
					m.clampExploreOffset()
					restored = true
					break
				}
			}
		}
		if !restored {
			m.selectExploreContext(section)
			if section == sectionFiles || section == sectionNotes {
				cmd = tea.Batch(cmd, m.revealCurrentInExplore())
			}
		}
		m.navCmd = cmd
		return
	}
	if len(m.toc) == 0 {
		m.tocSavedSel = m.selIdx
		m.selIdx = -1
		cmd := m.switchNavTab(navTabExplore)
		cmd = tea.Batch(cmd, m.setExploreSection(sectionFiles),
			m.revealCurrentInExplore())
		m.navCmd = cmd
		return
	}
	m.saveNavSelection()
	m.navTab = navTabContents
	m.navFocus = navFocusContents
	m.tocSavedSel = m.selIdx
	m.tocOverride = tocOvrOpen
	idx := m.tocCursorEntry()
	m.selIdx = -1
	if idx < 0 {
		idx = 0
	}
	m.tocSel = idx
	m.navSelContents = idx
	m.navSelValid[navTabContents] = true
	m.tocFree = false
	m.syncTocPanel()
	m.refreshContent()
}

// followTocEntry follows the panel entry at idx: an anchor jump
// to its heading's line, by line rather than slug, so duplicate
// headings land on their own instance (design B6 stop
// semantics). Following in overlay mode collapses the panel.
// Selecting a section moves the focus to the document body in
// that section (v2.9.7): the walk leaves the navbar and the
// cursor lands on the section's first visible stop, as on an
// anchor arrival.
func (m *pagerModel) followTocEntry(idx int) (tea.Cmd, bool) {
	if idx < 0 || idx >= len(m.toc) {
		return nil, false
	}
	// Navigation into folded content reveals it (B2/Q7).
	m.revealCanonLine(m.toc[idx].canonLine)
	line := m.toc[idx].line
	m.navSelContents = idx
	m.navSelValid[navTabContents] = true
	if m.tocOverlay() {
		m.tocOverride = tocOvrClosed
	}
	m.tocSel = -1
	m.tocSavedSel = -1
	m.commitBodyWalk()
	fit := m.focusBody()
	m.selIdx = -1
	cmd, ok := m.jumpToLine(line, m.slugForLine(line))
	cmd = tea.Batch(fit, cmd)
	// jumpToLine is a no-op when the heading already tops
	// the page; the body focus and cursor land either way.
	m.selectFirstLinkAt(line)
	m.refreshContent()
	return cmd, ok
}

// tocHandleAt reports whether screen cell (x, y) is the open
// panel's `<` collapse handle: the cell one inside the right
// border — the right padding column — on the vertically middle
// row (v1.9.2; moved inside the box in v1.9.3, so the border
// stays unbroken), the counterpart of the strip's `>`. It
// exists only where the box is drawn (the panel at least 5
// cells wide) and never on a border row. The handle cell is
// tested before the entry rows in tocPressAt, so on a middle
// row that carries an entry the handle still wins: a click
// there collapses, never follows.
func (m *pagerModel) tocHandleAt(x, y int) bool {
	if !m.tocOpen() {
		return false
	}
	h := m.panelHeight()
	pw := m.tocPanelWidth()
	return pw >= 5 && x == pw-2 && y == h/2 && y > 2 && y != h-1
}

// dismissTocPanel collapses the panel as a non-navigating
// dismissal (v1.9.2): the `<` handle, and a click on the
// panel's empty area. When the walk is in the panel, the text
// selection remembered at entry is restored, as on Esc-dismiss
// (v1.9.1).
func (m *pagerModel) dismissTocPanel() {
	inPanel := m.navFocus != navFocusBody
	m.collapseTocPanel()
	if inPanel {
		m.restoreTocSelection()
	}
}

// navLayoutRow is one painted row of the EXPLORE
// accordion between the tab junction and the bottom
// border: a rule, a section header, a content row, or
// blank fill inside the expanded section.
type navLayoutRow struct {
	kind string // rule|header|content|blank
	row  int    // walk row index, header/content only
}

// exploreLayout maps the accordion's paint rows: headers
// and rules pinned, the expanded section's content
// scrolling in its window (B37). No top line over
// BOOKMARKS — the tab junction is that line; a rule
// stands before each later section title and after the
// expanded title.
func (m pagerModel) exploreLayout() []navLayoutRow {
	area := max(0, m.panelHeight()-4)
	var layout []navLayoutRow
	sections := m.visibleSections()
	// Walk rows by section.
	headers := map[string]int{}
	var content []int
	for i, row := range m.explore.rows {
		if row.kind == exploreSection {
			headers[row.section] = i
		} else {
			content = append(content, i)
		}
	}
	visible := m.exploreContentVisibleRows()
	for i, sec := range sections {
		if i > 0 {
			layout = append(layout, navLayoutRow{kind: "rule", row: -1})
		}
		layout = append(layout, navLayoutRow{
			kind: "header", row: headers[sec]})
		if m.explore.section != sec {
			continue
		}
		layout = append(layout, navLayoutRow{kind: "rule", row: -1})
		shown := 0
		for ci := m.tocOffset; ci < len(content) && shown < visible; ci++ {
			layout = append(layout, navLayoutRow{
				kind: "content", row: content[ci]})
			shown++
		}
		for ; shown < visible; shown++ {
			layout = append(layout, navLayoutRow{kind: "blank", row: -1})
		}
	}
	for len(layout) < area {
		layout = append(layout, navLayoutRow{kind: "blank", row: -1})
	}
	if len(layout) > area {
		layout = layout[:area]
	}
	return layout
}

// tocEntryAtRow maps a screen row to the panel entry shown
// on it, or -1: border/rule/blank rows carry no entry.
func (m *pagerModel) tocEntryAtRow(y int) int {
	if m.navTab == navTabExplore && m.tocPanelWidth() >= 5 {
		layout := m.exploreLayout()
		if y-3 < 0 || y-3 >= len(layout) {
			return -1
		}
		lr := layout[y-3]
		if lr.kind == "header" || lr.kind == "content" {
			return lr.row
		}
		return -1
	}
	erow := y
	if m.tocPanelWidth() >= 5 {
		erow = y - 3 // the three box-tab rows (v2.9.3)
	}
	if erow < 0 || erow >= m.tocVisibleRows() {
		return -1
	}
	if idx := m.tocOffset + erow; idx >= 0 && idx < m.navEntryCount() {
		return idx
	}
	return -1
}

// tocPressAt records a left-button press that landed on the
// panel or its strip, and reports whether the press was
// claimed. A claimed press never starts a text selection; a
// press on the text, overlay mode included, is not claimed
// and acts on the body (R26).
func (m *pagerModel) tocPressAt(x, y int) bool {
	if !m.navAvailable() || y < 0 || y >= m.panelHeight() {
		return false
	}
	switch {
	case m.tocOpen() && x < m.tocPanelWidth():
		m.tocPressRow = y
		switch {
		case m.tocHandleAt(x, y):
			m.tocPress = tocPressHandle
		case m.tocPanelWidth() >= 5 && y <= 1 && m.navTabAtX(x, m.tocPanelWidth()) >= 0:
			// A box tab (v2.9.3): claimed; release switches.
			m.tocPress = tocPressTab
		case m.tocPanelWidth() >= 5 && x == m.tocPanelWidth()-1 && y > 2:
			m.tocPress = tocPressBorder
		case m.tocPanelWidth() >= 5 && (x == 0 || x == m.tocPanelWidth()-1):
			// The box's border columns are empty area even
			// on an entry's row (v1.9.2); the entry's row
			// inside the border is the entry.
			m.tocPress = tocPressBlank
		case m.tocEntryAtRow(y) >= 0:
			m.tocPress = tocPressEntry
		case m.navTab == navTabExplore:
			m.tocPress = tocPressRule
		default:
			m.tocPress = tocPressBlank
		}
		return true
	case !m.tocOpen() && x < tocStripWidth:
		m.tocPress = tocPressStrip
		m.tocPressRow = y
		return true
	}
	return false
}

// tocReleaseAt completes a press claimed by tocPressAt: a strip
// click expands the panel, an entry click follows the entry,
// a blank click focuses the panel. The press is
// consumed either way; the second result reports that.
func (m *pagerModel) tocReleaseAt(x, y int) (tea.Cmd, bool) {
	kind, row := m.tocPress, m.tocPressRow
	m.tocPress = tocPressNone
	switch kind {
	case tocPressStrip:
		if x < tocStripWidth {
			m.tocOverride = tocOvrOpen
			m.tocFree = false
			m.syncTocPanel()
		}
		return nil, true
	case tocPressEntry:
		if y == row && x < m.tocPanelWidth() {
			if idx := m.tocEntryAtRow(row); idx >= 0 {
				if m.navTab == navTabExplore {
					node := m.explore.rows[idx]
					if node.kind == exploreInfo ||
						(node.kind == exploreParent &&
							node.path == "") {
						// Truly inert (v2.16.5 ruling
						// 6): no focus or selection move.
						return nil, true
					}
					m.navFocus = navFocusExplore
					m.tocSel = idx
					m.clampExploreOffset()
					// Single click opens (v2.15.1):
					// exactly Enter's semantics — a
					// leaf loads and focuses the
					// body, a directory/folder/
					// collection/section header
					// expands or collapses — in
					// every section and in `/`
					// find results. The keyboard
					// walk is unchanged: j/k only
					// select, Enter commits.
					// ANNOTATIONS rows single-click
					// too: a layer row expands or
					// collapses, its checkbox
					// toggles the layer, a snippet
					// jumps to its occurrence.
					if node.kind == exploreAnnLayer && x <= 4 {
						m.toggleAnnLayer(node.annLayer)
						return nil, true
					}
					if node.kind == exploreSection &&
						m.explore.find != nil {
						// A header click leaves
						// find results for the
						// section it expands.
						m.finishExploreFind()
					}
					return m.loadExploreSelection(), true
				}
				return m.followTocEntry(idx)
			}
		}
		return nil, true
	case tocPressRule:
		m.focusNavbar()
		return nil, true
	case tocPressHandle:
		// The `<` handle collapses the panel (v1.9.2), a
		// non-navigating dismissal.
		if y == row && m.tocHandleAt(x, y) {
			m.dismissTocPanel()
		}
		return nil, true
	case tocPressBlank:
		// Blank panel click focuses the panel, never
		// collapses it (R26).
		if x < m.tocPanelWidth() {
			m.focusNavbar()
		}
		return nil, true
	case tocPressTab:
		// A box tab (design B30): a click switches panel.
		if tab := m.navTabAtX(x, m.tocPanelWidth()); tab >= 0 {
			m.tocSavedSel = m.selIdx
			m.selIdx = -1
			return m.switchNavTab(navTabKind(tab)), true
		}
		return nil, true
	case tocPressBorder:
		// Double-click resets to the margin rule (R26);
		// a plain release keeps the live-dragged width.
		now := time.Now()
		if now.Sub(m.tocBorderClick) < 400*time.Millisecond {
			m.navWidth = 0
			m.tocBorderClick = time.Time{}
		} else {
			m.tocBorderClick = now
			m.navWidth = min(max(x+1, 20), max(20, m.viewport.Width()-10))
		}
		m.refreshContent()
		m.saveSession()
		return nil, true
	}
	return nil, false
}

// The entry marks (v2.1.0, replacing v1.9.1's white-bold-
// underline current section and v1.9.2's double-underline
// hover): the walk entry is inverse video; the current
// section, when not under the walk, is underlined plainly; a
// hovered entry is bold. Inverse wins outright where marks
// combine — a walked entry that is also current or hovered
// shows inverse only — and hover over the current section is
// bold plus underline.
//
// The collapse/expand handle chars — the strip's `>` and the
// open panel's `<` — are bold in the default terminal colour
// (v2.4.5; white before) but NOT underlined
// (v1.9.3): they are controls, not links, and lose the
// underline the link style gave them in v1.9.1/v1.9.2.
const (
	tocCurrentStyleOn = "\x1b[4m"
	// Hover is bold in the default terminal colour
	// (v2.4.5; white bold v2.1.1–v2.4.4): no foreground
	// colour SGR, so the terminal's own foreground shows.
	tocHoverStyleOn   = "\x1b[1m"
	tocCurrentHoverOn = "\x1b[1m\x1b[4m"
	tocStyleOff       = "\x1b[0m"
)

// tocHoverAt records the entry under a no-button mouse motion
// (v1.9.2; the mark is bold since v2.1.0): hover is a
// mouse-only visual — it never moves the
// walk selection — and it clears when the pointer leaves the
// entry, the panel, or the panel closes.
func (m *pagerModel) tocHoverAt(x, y int) {
	m.tocHover = -1
	m.tabHoverPlus = 0
	m.handleHover = false
	if x < 0 || y < 0 || y >= m.panelHeight() {
		return
	}
	if !m.tocOpen() {
		// Collapsed strip: its `>` handle bolds on hover
		// (v2.16.5 ruling 7).
		if x < tocStripWidth && y == m.panelHeight()/2 &&
			len(m.toc) > 0 {
			m.handleHover = true
		}
		return
	}
	if x >= m.tocPanelWidth() {
		return
	}
	if y <= 1 && m.tocPanelWidth() >= 5 {
		if tab := m.navTabAtX(x, m.tocPanelWidth()); tab >= 0 {
			m.tabHoverPlus = tab + 1
		}
		return
	}
	if m.tocHandleAt(x, y) {
		m.handleHover = true
		return
	}
	if m.navTab == navTabContents || m.navTab == navTabExplore {
		idx := m.tocEntryAtRow(y)
		// Info rows and the empty reserved ".." row
		// are hover-inert (ruling 6).
		if m.navTab == navTabExplore && idx >= 0 &&
			idx < len(m.explore.rows) {
			n := m.explore.rows[idx]
			if n.kind == exploreInfo ||
				(n.kind == exploreParent && n.path == "") {
				idx = -1
			}
		}
		m.tocHover = idx
	}
}

// paintTocPanel composites the panel — or, collapsed, its
// strip — into the viewport's painted lines. It runs at View
// time, on the pan transform's output, so the panel stays fixed
// while the text pans beneath it, and in margin mode it
// occupies exactly the margin the content was rendered with:
// the text layout is identical whether the panel is open or
// closed.
func (m pagerModel) paintTocPanel(view string) string {
	// Headingless with the panel closed: no strip, even
	// though HISTORY/EXPLORE are reachable by Tab (B33).
	if (len(m.toc) == 0 && !m.tocOpen()) || m.sourceView {
		// The panel describes the rendering; it is hidden
		// while the source shows (design B19).
		return view
	}
	h := m.panelHeight()
	if h <= 0 {
		return view
	}
	lines := strings.Split(view, "\n")
	if m.crumbBlankHeight() > 0 {
		// The blank row under the breadcrumb (v2.1.1): the
		// panel paints over its left end, the text starts
		// one row below the panel's top.
		lines = append([]string{strings.Repeat(" ", m.viewport.Width())}, lines...)
	}
	if m.tocOpen() {
		pw := m.tocPanelWidth()
		if pw <= 0 {
			return view
		}
		for r := 0; r < h && r < len(lines); r++ {
			lines[r] = replaceCells(lines[r], 0, pw, m.tocBoxRow(r, h, pw))
		}
		return strings.Join(lines, "\n")
	}
	// Collapsed: the strip's vertical line down the left
	// edge (no box since v2.9.6), with its separation
	// column blanked beside it (v1.9.2).
	for r := 0; r < h && r < len(lines); r++ {
		lines[r] = replaceCells(lines[r], 0, tocStripWidth, m.tocStripRow(r, h))
		lines[r] = replaceCells(lines[r], tocStripWidth, tocStripWidth+1, " ")
	}
	return strings.Join(lines, "\n")
}

// tocHandleCell renders the cell one inside the open panel's
// right border — the right padding column — on a box row: the
// `<` collapse handle on the vertically middle row (v1.9.2;
// inside the box since v1.9.3, so the border is unbroken), a
// blank anywhere else. Panels too narrow for a box have no
// handle.
func (m pagerModel) tocHandleCell(row, h, pw int) string {
	if pw >= 5 && row == h/2 && row != 0 && row != h-1 {
		if m.handleHover {
			return gramBoldOn + "<" + gramBoldOff
		}
		return "<"
	}
	return " "
}

// tocBoxRow renders one row of the open panel's box: the
// tab rows, then entries root-leftmost inside the borders
// (B37 — no padding column), the accordion's pinned
// headers/rules in EXPLORE, and the bottom border. The
// `<` collapse handle rides the middle row's last inner
// cell.
func (m pagerModel) tocBoxRow(row, h, pw int) string {
	if pw < 5 {
		return "\x1b[0m" + m.navEntryText(row, pw) + "\x1b[0m"
	}
	inner := max(0, pw-2)
	switch {
	case row <= 2 && row < h-1:
		return "\x1b[0m" + m.navTabBoxRow(row, pw) + "\x1b[0m"
	case row == h-1:
		return "\x1b[0m└" + strings.Repeat("─", inner) + "┘\x1b[0m"
	}
	entryRow := func(text string) string {
		if row == h/2 {
			// Handle in the last inner cell.
			text = cellSlice(text, 0, max(0, inner-1))
			pad := max(0, inner-1-uiCellWidth(
				buildPlainMap(text).plain))
			return "\x1b[0m│" + text + strings.Repeat(" ", pad) +
				m.tocHandleCell(row, h, pw) + "│\x1b[0m"
		}
		return "\x1b[0m│" + text + "│\x1b[0m"
	}
	if m.navTab == navTabExplore {
		layout := m.exploreLayout()
		if row-3 < 0 || row-3 >= len(layout) {
			return entryRow(strings.Repeat(" ", inner))
		}
		lr := layout[row-3]
		switch lr.kind {
		case "rule":
			return "\x1b[0m├" + strings.Repeat("─", inner) + "┤\x1b[0m"
		case "header", "content":
			return entryRow(m.exploreEntryText(lr.row, inner))
		default:
			return entryRow(strings.Repeat(" ", inner))
		}
	}
	if row == h-2 {
		return entryRow(strings.Repeat(" ", inner))
	}
	return entryRow(m.tocEntryText(row-3, inner))
}

// tocEntryText renders one TOC entry row: root headings
// leftmost, indented by level below root, folded sections
// marked `-`, long rows truncating and panning (B37).
// Walk inverse over the row; current underlined and hover
// bold over the heading text only.
func (m pagerModel) tocEntryText(erow, w int) string {
	idx := m.tocOffset + erow
	if idx < 0 || idx >= len(m.toc) {
		return strings.Repeat(" ", w)
	}
	e := m.toc[idx]
	indent := min((e.level-1)*2, w)
	mark := ""
	if e.folded {
		mark = "- "
	}
	prefix := strings.Repeat(" ", indent) + mark
	full := prefix + e.text
	plain := panelPanSlice(full, m.tocPan, w)
	hovered := idx == m.tocHover
	// Grammar (v2.16.5): walk bold inverse over the row;
	// remembered underlined only; current underlined,
	// hover bold, hover+current/remembered bold+underline
	// over the heading text.
	if idx == m.tocSel && m.navFocus == navFocusContents {
		return gramWalkOn + plain + gramWalkOff
	}
	style := ""
	switch {
	case idx == m.tocSel && hovered:
		return gramHoverCur + plain + "\x1b[24;22m"
	case idx == m.tocSel:
		return gramUnderOn + plain + gramUnderOff
	case idx == m.tocCurrent() && hovered:
		style = tocCurrentHoverOn
	case idx == m.tocCurrent():
		style = tocCurrentStyleOn
	case hovered:
		style = tocHoverStyleOn
	default:
		return plain
	}
	if m.tocPan > 0 {
		return style + plain + tocStyleOff
	}
	text := cellSlice(e.text, 0, max(0, w-runewidth.StringWidth(prefix)))
	pad := max(0, w-runewidth.StringWidth(prefix)-runewidth.StringWidth(text))
	return prefix + style + text + tocStyleOff +
		strings.Repeat(" ", pad)
}

// tocStripRow renders one row of the collapsed panel
// (v1.9.1; box removed v2.9.6): only a vertical line,
// full height, with a single `>` beside it — bold in
// the default terminal colour (v2.4.5), not underlined
// (v1.9.3) — on the vertically middle row. The 3-cell
// footprint and click area are unchanged.
func (m pagerModel) tocStripRow(row, h int) string {
	if row == h/2 {
		if m.handleHover {
			return "\x1b[0m│" + gramBoldOn + ">" + gramBoldOff + " \x1b[0m"
		}
		return "\x1b[0m│> \x1b[0m"
	}
	return "\x1b[0m│  \x1b[0m"
}

// tocStripRow is the collapsed strip row with no hover.
func tocStripRow(row, h int) string {
	return pagerModel{}.tocStripRow(row, h)
}

package ui

import (
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

// In-page search (design B15, settled Dec 9 and Dec 12, 2026):
// `/` opens a bottom input line; typing highlights occurrences
// incrementally over the rendered text (code blocks included,
// hidden link destinations excluded — the plain map is exactly
// what is on the page), Enter confirms and moves to the
// nearest occurrence at or after the current view, Esc from
// the input cancels and restores the pre-search state. While a
// search is active `n`/`N` step through occurrences with
// wrap-around and a status notice; the status bar shows the
// position and the string. Case is smart-case. Highlights are
// per-document: leaving the document clears the active search,
// only the string is remembered for the session and pre-fills
// the next `/`. Search jumps are not history stops. Search
// also works in source view, over the source text as shown;
// toggling between views clears it, the texts differ.

const (
	// Occurrence styling, distinct from links (underline) and
	// the text selection (reverse video): a yellow ground for
	// occurrences, green bold for the current one. The off
	// sequences restore the default ground and weight; the
	// fragment machinery re-asserts them across glamour's own
	// resets.
	searchOccOn  = "\x1b[43;30m"
	searchOccOff = "\x1b[49;39m"
	searchCurOn  = "\x1b[42;30;1m"
	searchCurOff = "\x1b[49;39;22m"
)

// searchOcc is one occurrence: its rendered (or source) line
// and cell span, plus the plain-text byte span the fragment
// styler addresses through the plain map.
type searchOcc struct {
	line         int
	cstart, cend int
	bstart, bend int
}

type searchState struct {
	input   textinput.Model
	editing bool
	query   string
	occ     []searchOcc
	cur     int  // current occurrence index; -1 when none
	source  bool // searching the source view's text
	// Pre-search position, restored when Esc cancels the input.
	preYoff, preHoff int
}

// smartCaseFold reports whether query matches case-insensitively:
// smart-case is insensitive unless the string contains an
// uppercase letter.
func smartCaseFold(query string) bool {
	for _, r := range query {
		if unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

// findOccurrences locates every non-overlapping occurrence of
// query in plain (the plain map's text), in document order.
func findOccurrences(plain, query string) []searchOcc {
	if query == "" {
		return nil
	}
	hay, needle := plain, query
	if smartCaseFold(query) {
		hay = strings.ToLower(plain)
		needle = strings.ToLower(query)
	}
	lines := strings.Split(plain, "\n")
	lineStart := make([]int, len(lines))
	off := 0
	for i, ln := range lines {
		lineStart[i] = off
		off += len(ln) + 1
	}
	var occ []searchOcc
	for from := 0; ; {
		i := strings.Index(hay[from:], needle)
		if i < 0 {
			break
		}
		start := from + i
		end := start + len(needle)
		from = end
		// The line containing start; an occurrence never spans
		// lines (the input is one line and the needle has no
		// newline), but a match could in principle start in
		// the joining newline's neighbourhood — skip those.
		line := 0
		for line+1 < len(lines) && lineStart[line+1] <= start {
			line++
		}
		if end > lineStart[line]+len(lines[line]) {
			continue
		}
		occ = append(occ, searchOcc{
			line:   line,
			cstart: cellColumn(lines[line], start-lineStart[line]),
			cend:   cellColumn(lines[line], end-lineStart[line]),
			bstart: start,
			bend:   end,
		})
	}
	return occ
}

// cellColumn returns the cell column of byte offset b in a
// plain line.
func cellColumn(line string, b int) int {
	col := 0
	for i, r := range line {
		if i >= b {
			break
		}
		col += runeCellWidth(r)
	}
	return col
}

func runeCellWidth(r rune) int {
	if r == '\t' {
		return 4
	}
	return runewidth.RuneWidth(r)
}

// searchPlainText is the text search runs over: the source
// view's verbatim text, or the rendered document's plain map.
func (m *pagerModel) searchPlainText() string {
	if m.sourceView {
		return m.sourceContent
	}
	return buildPlainMap(m.cleanContent).plain
}

// recomputeSearch refreshes the occurrence list for the live
// query, keeping the current index where it still fits and
// otherwise taking the nearest occurrence at or after the
// current view.
func (m *pagerModel) recomputeSearch() {
	st := m.search
	if st == nil {
		return
	}
	st.occ = findOccurrences(m.searchPlainText(), st.query)
	if len(st.occ) == 0 {
		st.cur = -1
		return
	}
	if st.cur < 0 || st.cur >= len(st.occ) {
		st.cur = m.nearestOccurrence()
	}
}

// nearestOccurrence is the first occurrence at or after the
// top visible line, wrapping to the first.
func (m *pagerModel) nearestOccurrence() int {
	st := m.search
	if st == nil || len(st.occ) == 0 {
		return -1
	}
	top := m.viewport.YOffset()
	for i, o := range st.occ {
		if o.line >= top {
			return i
		}
	}
	return 0
}

// openSearch opens the bottom input line, pre-filled with the
// session's remembered string. Starting a search clears any
// text selection (the standing rule for keys other than `y`).
func (m *pagerModel) openSearch() {
	m.clearTextSelection()
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	ti.SetValue(m.searchQuery)
	ti.CursorEnd()
	ti.Focus()
	m.search = &searchState{
		input:   ti,
		editing: true,
		query:   m.searchQuery,
		cur:     -1,
		source:  m.sourceView,
		preYoff: m.viewport.YOffset(),
		preHoff: m.hoff,
	}
	m.recomputeSearch()
	m.refreshContent()
}

// searchKey handles one key while the search input is open:
// typing edits and re-highlights incrementally, Enter
// confirms, Esc cancels restoring the pre-search state.
func (m *pagerModel) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.search
	if st == nil {
		return nil
	}
	switch msg.String() {
	case keyEsc:
		yoff, hoff := st.preYoff, st.preHoff
		m.search = nil
		m.hoff = hoff
		m.clampHoff()
		m.refreshContent()
		m.viewport.SetYOffset(yoff)
		m.syncTocPanel()
		return nil
	case "enter":
		return m.confirmSearch()
	}
	var cmd tea.Cmd
	st.input, cmd = st.input.Update(msg)
	if st.input.Value() != st.query {
		st.query = st.input.Value()
		st.cur = -1
		m.recomputeSearch()
		m.refreshContent()
	}
	return cmd
}

// searchPaste inserts bracketed-paste text at the cursor
// (v2.4.6), flattened to one line, re-highlighting
// incrementally as typing does.
func (m *pagerModel) searchPaste(msg tea.PasteMsg) tea.Cmd {
	st := m.search
	if st == nil {
		return nil
	}
	var cmd tea.Cmd
	st.input, cmd = st.input.Update(
		tea.PasteMsg{Content: sanitizePaste(msg.Content)})
	if st.input.Value() != st.query {
		st.query = st.input.Value()
		st.cur = -1
		m.recomputeSearch()
		m.refreshContent()
	}
	return cmd
}

// confirmSearch closes the input and moves to the nearest
// occurrence at or after the current view. No occurrences: a
// status message, and nothing else changes.
func (m *pagerModel) confirmSearch() tea.Cmd {
	st := m.search
	st.editing = false
	m.searchQuery = st.query
	m.recomputeSearch()
	if len(st.occ) == 0 {
		q := st.query
		m.search = nil
		m.refreshContent()
		return m.showStatusMessage(pagerStatusMessage{
			fmt.Sprintf("No occurrences of %q", q), true})
	}
	st.cur = m.nearestOccurrence()
	wrapped := st.occ[st.cur].line < m.viewport.YOffset()
	m.gotoOccurrence()
	if wrapped {
		return m.showStatusMessage(pagerStatusMessage{"Search wrapped", false})
	}
	return nil
}

// stepSearch moves the current occurrence by dir (+1/-1),
// wrapping with a status notice.
func (m *pagerModel) stepSearch(dir int) tea.Cmd {
	st := m.search
	if st == nil || st.editing || len(st.occ) == 0 {
		return nil
	}
	next := st.cur + dir
	wrapped := false
	if next >= len(st.occ) {
		next = 0
		wrapped = true
	} else if next < 0 {
		next = len(st.occ) - 1
		wrapped = true
	}
	st.cur = next
	m.gotoOccurrence()
	if wrapped {
		return m.showStatusMessage(pagerStatusMessage{"Search wrapped", false})
	}
	return nil
}

// gotoOccurrence scrolls the current occurrence into view and
// pans minimally when it sits off-window horizontally, as an
// off-window link selection does (design B9).
func (m *pagerModel) gotoOccurrence() {
	st := m.search
	if st == nil || st.cur < 0 || st.cur >= len(st.occ) {
		return
	}
	o := st.occ[st.cur]
	top := m.viewport.YOffset()
	h := m.viewport.Height()
	if h > 0 && (o.line < top || o.line >= top+h) {
		// Land the occurrence a couple of lines below the top
		// for context, clamped by the viewport itself.
		m.viewport.SetYOffset(max(0, o.line-2))
	}
	vw := m.viewport.Width()
	if vw > 0 {
		left := m.hoff + m.tocOcclusion()
		switch {
		case o.cstart < left:
			m.hoff = max(0, o.cstart-m.tocOcclusion())
		case o.cend > m.hoff+vw:
			m.hoff = o.cend - vw
		}
		m.clampHoff()
	}
	m.refreshContent()
	m.syncTocPanel()
}

// clearSearch drops the active search (highlights and n/N);
// the string stays remembered for the session.
func (m *pagerModel) clearSearch() {
	if m.search == nil {
		return
	}
	m.search = nil
	m.refreshContent()
}

// searchFragStyles returns the occurrence highlights for the
// styling pass. The text selection is appended after these in
// refreshContent, so it wins visually where they overlap.
func (m *pagerModel) searchFragStyles(pm plainMap) []fragStyle {
	st := m.search
	if st == nil || st.source != m.sourceView || len(st.occ) == 0 {
		return nil
	}
	styled := make([]fragStyle, 0, len(st.occ))
	for i, o := range st.occ {
		if o.bend > len(pm.rawOfPlain) || o.bstart >= len(pm.rawOfPlain) {
			continue
		}
		on, off := searchOccOn, searchOccOff
		if i == st.cur {
			on, off = searchCurOn, searchCurOff
		}
		styled = append(styled, fragStyle{
			frag: spanFrag{
				line:   o.line,
				start:  pm.rawOfPlain[o.bstart],
				end:    pm.rawOfPlain[o.bend],
				cstart: o.cstart,
				cend:   o.cend,
			},
			on: on, off: off,
		})
	}
	return styled
}

// searchNote is the status-bar note while a search is active:
// position and string, e.g. `3/17  /query`.
func (m pagerModel) searchNote() string {
	st := m.search
	if st == nil || st.editing {
		return ""
	}
	return fmt.Sprintf("%d/%d  /%s", st.cur+1, len(st.occ), st.query)
}

// searchView renders the search input as the bottom line,
// replacing the status bar while it is open, with the live
// occurrence count.
func (m pagerModel) searchView() string {
	st := m.search
	count := "no occurrences"
	if len(st.occ) > 0 {
		count = fmt.Sprintf("%d/%d", st.cur+1, len(st.occ))
	}
	line := fmt.Sprintf(" /%s  %s  [enter: confirm, esc: cancel]",
		st.input.View(), count)
	line = truncate.StringWithTail(line, uint(max(0, m.common.width)), ellipsis) //nolint:gosec
	if pad := m.common.width - ansi.PrintableRuneWidth(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return m.common.styles.statusBarNoteStyle(line)
}

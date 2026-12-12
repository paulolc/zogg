package ui

import (
	"fmt"
	"sort"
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
	// suggestions are the autocomplete dropdown's rows
	// (v2.4.1), refreshed as the query changes while
	// editing; Tab completes to the first.
	suggestions []searchSuggestion
	// Pre-search position, restored when Esc cancels the input.
	preYoff, preHoff int
}

// searchSuggestion is one autocomplete row: a distinct word
// of the document containing the typed string, and how many
// times that word occurs.
type searchSuggestion struct {
	word  string
	count int
}

// searchSuggestionRows bounds the dropdown (Paulo: up to 5
// or 6 best occurrences).
const searchSuggestionRows = 6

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
	plain := m.searchPlainText()
	st.occ = findOccurrences(plain, st.query)
	if st.editing {
		st.suggestions = searchSuggestions(plain, st.query)
	} else {
		st.suggestions = nil
	}
	if len(st.occ) == 0 {
		st.cur = -1
		return
	}
	if st.cur < 0 || st.cur >= len(st.occ) {
		st.cur = m.nearestOccurrence()
	}
}

// searchSuggestions computes the autocomplete dropdown
// (v2.4.1): the distinct words of the text containing the
// query (smart-case, as the search itself), ranked by
// occurrence count then first appearance, at most
// searchSuggestionRows. A word equal to the query is left
// out — completing to it would change nothing. Words are
// runs of letters, digits and underscore, with an internal
// hyphen or apostrophe kept when it sits between word
// characters.
func searchSuggestions(plain, query string) []searchSuggestion {
	if query == "" {
		return nil
	}
	fold := smartCaseFold(query)
	needle := query
	if fold {
		needle = strings.ToLower(query)
	}
	type agg struct {
		word  string
		count int
		first int
	}
	byKey := map[string]*agg{}
	var order []*agg
	pos := 0
	for _, word := range searchWords(plain) {
		key := word
		if fold {
			key = strings.ToLower(word)
		}
		a := byKey[key]
		if a == nil {
			a = &agg{word: word, first: pos}
			byKey[key] = a
			order = append(order, a)
		}
		a.count++
		pos++
	}
	var out []searchSuggestion
	for _, a := range order {
		key := a.word
		if fold {
			key = strings.ToLower(key)
		}
		if key == needle || !strings.Contains(key, needle) {
			continue
		}
		out = append(out, searchSuggestion{word: a.word, count: a.count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].count > out[j].count
	})
	if len(out) > searchSuggestionRows {
		out = out[:searchSuggestionRows]
	}
	return out
}

// searchWords splits plain into its words, in order.
func searchWords(plain string) []string {
	runes := []rune(plain)
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
	}
	var words []string
	for i := 0; i < len(runes); {
		if !isWord(runes[i]) {
			i++
			continue
		}
		start := i
		for i < len(runes) {
			if isWord(runes[i]) {
				i++
				continue
			}
			// An internal hyphen or apostrophe joins.
			if (runes[i] == '-' || runes[i] == '\'') &&
				i+1 < len(runes) && isWord(runes[i+1]) {
				i++
				continue
			}
			break
		}
		words = append(words, string(runes[start:i]))
	}
	return words
}

// completeSearchTo completes the search input to the
// suggestion at idx (Tab takes the first, a click takes the
// row clicked), re-highlighting as typing would. Completion
// happens only on that explicit act, never automatically
// (v2.4.1).
func (m *pagerModel) completeSearchTo(idx int) {
	st := m.search
	if st == nil || !st.editing || idx < 0 || idx >= len(st.suggestions) {
		return
	}
	word := st.suggestions[idx].word
	st.input.SetValue(word)
	st.input.CursorEnd()
	st.query = word
	st.cur = -1
	m.recomputeSearch()
	m.refreshContent()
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
	case "tab":
		// Complete to the best suggestion (v2.4.1) —
		// only on Tab, never automatically. Esc is
		// unchanged: it cancels the search outright,
		// dropdown and all.
		m.completeSearchTo(0)
		return nil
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
	line := fmt.Sprintf(" /%s  %s  [tab: complete, enter: confirm, esc: cancel]",
		st.input.View(), count)
	line = truncate.StringWithTail(line, uint(max(0, m.common.width)), ellipsis) //nolint:gosec
	if pad := m.common.width - ansi.PrintableRuneWidth(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return m.common.styles.statusBarNoteStyle(line)
}

// searchDropdownRows renders the autocomplete dropdown
// (v2.4.1) as styled rows of equal width: the word and its
// occurrence count, the first (Tab's target) highlighted.
// It returns nil when there is nothing to suggest. The
// panel is always searchSuggestionRows tall, blank rows
// under the suggestions: a dropdown that grows and shrinks
// as the query narrows makes the renderer's scroll-region
// optimisation shift rows and leave stale suggestions on
// screen (found by PTY, Dec 12, 2026).
func (m pagerModel) searchDropdownRows() []string {
	st := m.search
	if st == nil || !st.editing || len(st.suggestions) == 0 {
		return nil
	}
	texts := make([]string, len(st.suggestions))
	width := 0
	for i, s := range st.suggestions {
		texts[i] = fmt.Sprintf(" %s  %d ", s.word, s.count)
		width = max(width, runewidth.StringWidth(texts[i]))
	}
	styles := m.common.styles
	rows := make([]string, 0, searchSuggestionRows)
	for i, text := range texts {
		pad := width - runewidth.StringWidth(text)
		style := styles.modalOn
		if i == 0 {
			style = styles.modalButtonSelOn
		}
		rows = append(rows, "\x1b[0m"+style+text+
			style+strings.Repeat(" ", pad)+"\x1b[0m")
	}
	for len(rows) < searchSuggestionRows {
		rows = append(rows, "\x1b[0m"+styles.modalOn+
			strings.Repeat(" ", width)+"\x1b[0m")
	}
	return rows
}

// searchDropdownOrigin is where the dropdown's top-left
// corner sits: just above the bottom search bar, aligned
// with the input. ok is false when no dropdown shows.
func (m pagerModel) searchDropdownOrigin() (x, y, w, n int, ok bool) {
	rows := m.searchDropdownRows()
	if len(rows) == 0 || m.common.height <= len(rows) {
		return 0, 0, 0, 0, false
	}
	// n is the suggestion count, not the panel height:
	// blank filler rows are not clickable.
	return 1, m.common.height - 1 - len(rows),
		ansi.PrintableRuneWidth(rows[0]), len(m.search.suggestions), true
}

// overlaySearchDropdown composites the dropdown over the
// painted frame, above the search bar.
func (m pagerModel) overlaySearchDropdown(content string) string {
	rows := m.searchDropdownRows()
	x, y, w, _, ok := m.searchDropdownOrigin()
	if !ok {
		return content
	}
	lines := strings.Split(content, "\n")
	for len(lines) < y+len(rows) {
		lines = append(lines, "")
	}
	for i, row := range rows {
		lines[y+i] = spliceCells(lines[y+i], x, x+w, row)
	}
	return strings.Join(lines, "\n")
}

// searchDropdownAt returns the suggestion index at screen
// position (x, y), or -1.
func (m pagerModel) searchDropdownAt(x, y int) int {
	ox, oy, w, n, ok := m.searchDropdownOrigin()
	if !ok || x < ox || x >= ox+w || y < oy || y >= oy+n {
		return -1
	}
	return y - oy
}

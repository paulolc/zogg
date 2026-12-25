package ui

import (
	"net/url"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
	"golang.org/x/net/html"
)

// Site search (design B32, v2.9.0): a page's own search box,
// used from zogg. Conversion detects a search form in the
// fetched HTML — a GET form with a text/search input,
// role=search preferred, else an action or input name
// containing search/query. `S` opens a dialog; submitting
// loads the results URL as a history stop, and the query
// is remembered per site and prefilled next time. The Open
// dialog also accepts search templates (`w: term`
// Wikipedia, `r: term` Rosetta Code by default,
// configurable). A POST-only search form is reported as
// unsupported in the dialog. Independent of B7 widgets:
// no general form runtime, one special case.

type siteSearchForm struct {
	Action string            `json:"action"` // absolute URL the form submits to
	Param  string            `json:"param"`  // query parameter name
	Host   string            `json:"host"`
	Post   bool              `json:"post"` // POST-only: unsupported
	Hidden map[string]string `json:"hidden,omitempty"`
	// None marks a cached negative: detection ran and
	// found no form, so a missing sidecar (page cached
	// before B32) can trigger one refetch (v2.9.5).
	None bool `json:"none,omitempty"`
}

type siteSearchDialog struct {
	input textinput.Model
	fe    fieldEdit
	form  *siteSearchForm
	// focus: 0 query field, 1 buttons (button 0 SEARCH,
	// 1 CANCEL). histIdx/saved walk the per-host query
	// history.
	focus          int
	button         int
	err            string
	histIdx        int
	saved          string
	buttonsFocused bool
}

var siteSearchButtons = [2]dialogButton{{label: "SEARCH"}, {label: "CANCEL"}}

// siteQueryHistory is the per-host remembered queries
// (R20), most recent first, in memory for the session.
var siteQueryHistory = map[string][]string{}

func recordSiteQuery(host, query string) {
	hist := []string{query}
	for _, q := range siteQueryHistory[host] {
		if q != query && len(hist) < 20 {
			hist = append(hist, q)
		}
	}
	siteQueryHistory[host] = hist
}

// detectSiteSearch finds the page's search form in its
// HTML, resolving the action against the page URL.
func detectSiteSearch(pageHTML []byte, pageURL string) *siteSearchForm {
	doc, err := html.Parse(strings.NewReader(string(pageHTML)))
	if err != nil {
		return nil
	}
	base, _ := url.Parse(pageURL)
	var best *siteSearchForm
	bestScore := -1
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" {
			if form, score := scoreSearchForm(n, base); form != nil && score > bestScore {
				best, bestScore = form, score
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return best
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

// searchWords are the tokens that mark a form, input or
// button as search, in any of the attributes sites use:
// name, id, class, placeholder, aria-label, title, value.
var searchWords = []string{
	"search", "query", "keyword", "keywords", "find",
	"lookup", "look-up", "seek",
}

func containsSearchWord(s string) bool {
	s = strings.ToLower(s)
	for _, w := range searchWords {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// scoreSearchForm rates one form as a search form, or
// returns nil when it is not one. Detection is
// deliberately general (v2.9.5, after gutenberg.org's
// Quick search went undetected from a pre-B32 cache):
// role=search, search words in the form's or input's
// name/id/class/placeholder/aria-label/title, a
// type=search input, a query-ish parameter name, a
// search-ish action path, or a Search/Go/Find submit
// button all count, cumulatively. Forms carrying a
// password or email field, or pointing at
// login/signup/subscribe endpoints, are rejected
// outright — a lone text input is not a search box.
func scoreSearchForm(form *html.Node, base *url.URL) (*siteSearchForm, int) {
	method := strings.ToLower(attr(form, "method"))
	if method != "" && method != "get" && method != "post" {
		return nil, 0
	}
	action := attr(form, "action")
	lowerAction := strings.ToLower(action)
	for _, bad := range []string{
		"login", "signin", "sign-in", "signup", "sign-up",
		"register", "subscribe", "newsletter", "checkout",
		"password", "account",
	} {
		if strings.Contains(lowerAction, bad) {
			return nil, 0
		}
	}
	score := 0
	if strings.EqualFold(attr(form, "role"), "search") {
		score += 4
	}
	for _, key := range []string{"id", "class", "name", "aria-label", "title"} {
		if containsSearchWord(attr(form, key)) {
			score += 2
			break
		}
	}
	if containsSearchWord(lowerAction) ||
		strings.Contains(lowerAction, "/results") {
		score += 2
	}
	var param string
	paramScore := -1
	hidden := map[string]string{}
	reject := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "input":
				typ := strings.ToLower(attr(n, "type"))
				name := attr(n, "name")
				switch typ {
				case "password", "email":
					reject = true
				case "hidden":
					if name != "" {
						hidden[name] = attr(n, "value")
					}
				case "submit", "image":
					if containsSearchWord(attr(n, "value")) ||
						containsSearchWord(attr(n, "alt")) {
						score += 2
					} else if strings.EqualFold(strings.TrimSpace(attr(n, "value")), "go") {
						score++
					}
				case "", "text", "search":
					if name != "" {
						s := 0
						if typ == "search" {
							s += 3
						}
						lname := strings.ToLower(name)
						switch lname {
						case "q", "s", "p", "query", "search",
							"keyword", "keywords", "term",
							"text", "find", "lookup", "seek",
							"searchterm", "search_term",
							"searchquery", "search_query",
							"querystring", "wd", "k":
							s += 2
						default:
							if containsSearchWord(lname) {
								s += 2
							}
						}
						for _, key := range []string{
							"id", "class", "placeholder",
							"aria-label", "title",
						} {
							if containsSearchWord(attr(n, key)) {
								s += 2
								break
							}
						}
						if s > paramScore {
							param, paramScore = name, s
						}
					}
				}
			case "button":
				if containsSearchWord(nodeTextOf(n)) {
					score += 2
				} else if t := strings.TrimSpace(nodeTextOf(n)); strings.EqualFold(t, "go") || strings.EqualFold(t, "go!") {
					score++
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(form)
	if reject || param == "" {
		return nil, 0
	}
	score += paramScore
	if score < 2 {
		return nil, 0 // a text input alone is not a search box
	}
	abs := action
	if base != nil {
		if ref, err := url.Parse(action); err == nil {
			abs = base.ResolveReference(ref).String()
		}
	}
	host := ""
	if u, err := url.Parse(abs); err == nil {
		host = u.Host
	}
	f := &siteSearchForm{
		Action: abs, Param: param, Host: host,
		Post: method == "post",
	}
	if len(hidden) > 0 {
		f.Hidden = hidden
	}
	return f, score
}

// searchURL builds the results URL for a query, preserving
// any fixed parameters the form action already carries.
func (f *siteSearchForm) searchURL(query string) string {
	u, err := url.Parse(f.Action)
	if err != nil {
		return f.Action
	}
	q := u.Query()
	for k, v := range f.Hidden {
		q.Set(k, v)
	}
	q.Set(f.Param, query)
	u.RawQuery = q.Encode()
	return u.String()
}

// siteSearchPanelLines renders the in-page site-search
// panel (v2.9.8): chrome at the top of the page, above
// the top header, inside the text body, scrolling with
// the page — a pill search box showing the host (or the
// last query) and the `S` message, replacing the
// breadcrumb message. The box is a walk stop: Enter or
// click focuses it for inline typing (v2.9.9, below),
// `S` still opens the dialog from anywhere. GET forms
// only; POST-only keeps the dialog's unsupported note
// and no panel. Returns the lines and the box stop's
// line/columns within them, or nil.
func (m pagerModel) siteSearchPanelLines(textWidth int) ([]string, int, int, int) {
	f := m.siteSearch
	if f == nil || f.Post || f.None || textWidth < 24 {
		return nil, -1, 0, 0
	}
	indent := strings.Repeat(" ", m.textColumnLeft())
	inner := textWidth - 2 // between the panel borders
	pillW := inner - 2
	text := f.Host
	if q := m.siteQueries[f.Host]; q != "" {
		text = q
	}
	text = cellSlice(text, 0, pillW-4)
	text += strings.Repeat(" ", max(pillW-4-runewidth.StringWidth(text), 0))
	title := "─ Site search "
	lines := []string{
		indent + "╭" + title + strings.Repeat("─", max(inner-runewidth.StringWidth(title), 0)) + "╮",
		indent + "│ ╭" + strings.Repeat("─", pillW-2) + "╮ │",
		indent + "│ │ " + m.inputBgOn() + text + inputBgOff + " │ │",
		indent + "│ ╰" + strings.Repeat("─", pillW-2) + "╯ │",
		indent + "╰" + strings.Repeat("─", inner) + "╯",
		"",
	}
	return lines, 2, m.textColumnLeft() + 2, m.textColumnLeft() + 2 + pillW
}

// Inline panel typing (v2.9.9): Enter or click on the
// panel box focuses it — shortcuts mute, letters type
// into the box, Enter submits the search, Esc leaves
// focus (the typed text is discarded;
// the box shows the last submitted query again). The
// `S` dialog is unchanged. While editing, the input
// paints as a View overlay over the panel's pill
// (paintSitePanelEdit), so keystrokes never rebuild the
// display content; the panel lines stay chrome, excluded
// from search/copy/source exactly as before.
type sitePanelEditState struct {
	input   textinput.Model
	fe      fieldEdit
	histIdx int
	saved   string
}

// enterSitePanelEdit focuses the panel box, prefilled
// with the site's last query, cursor at the end.
func (m *pagerModel) enterSitePanelEdit() tea.Cmd {
	if m.siteSearch == nil || m.siteSearch.Post || m.siteSearch.None {
		return m.openSiteSearch()
	}
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	if m.siteQueries != nil {
		ti.SetValue(m.siteQueries[m.siteSearch.Host])
		ti.CursorEnd()
	}
	ti.Focus()
	m.sitePanelEdit = &sitePanelEditState{input: ti, histIdx: -1}
	return nil
}

// sitePanelKey claims every key while the panel box is
// focused: Enter submits the same search as the dialog,
// Esc discards the draft (non-modal prompt, never
// confirms, R16), Up/Down walk the per-host history,
// everything else edits through the shared field core
// (R21) — letters included, so no shortcut fires. An
// empty query stays editing rather than submitting.
func (m *pagerModel) sitePanelKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.sitePanelEdit
	switch msg.String() {
	case "esc":
		m.sitePanelEdit = nil
		return nil
	case "enter":
		query := strings.TrimSpace(st.input.Value())
		form := m.siteSearch
		if query == "" || form == nil {
			return nil
		}
		m.sitePanelEdit = nil
		if m.siteQueries == nil {
			m.siteQueries = map[string]string{}
		}
		m.siteQueries[form.Host] = query
		recordSiteQuery(form.Host, query)
		cmd, _ := m.followWebLink(form.searchURL(query))
		return cmd
	case "up", "down":
		if m.siteSearch != nil {
			siteHistoryWalk(&st.input, &st.fe,
				siteQueryHistory[m.siteSearch.Host],
				&st.histIdx, &st.saved, msg.String() == "up")
		}
		return nil
	}
	before := st.input.Value()
	st.fe.keyInput(&st.input, msg)
	if st.input.Value() != before {
		st.histIdx = -1
	}
	return nil
}

// siteHistoryWalk walks remembered queries: Up older,
// Down newer, past the newest restoring the typed text.
func siteHistoryWalk(ti *textinput.Model, fe *fieldEdit,
	history []string, histIdx *int, saved *string, up bool) {
	if len(history) == 0 {
		return
	}
	if up {
		if *histIdx < 0 {
			*saved = ti.Value()
			*histIdx = 0
		} else if *histIdx < len(history)-1 {
			*histIdx++
		}
	} else {
		if *histIdx < 0 {
			return
		}
		*histIdx--
	}
	fe.ghost = ""
	if *histIdx < 0 {
		fe.setInputValue(ti, *saved, false)
	} else {
		fe.setInputValue(ti, history[*histIdx], false)
	}
}

func (m *pagerModel) sitePanelPaste(msg tea.PasteMsg) tea.Cmd {
	if m.sitePanelEdit == nil {
		return nil
	}
	st := m.sitePanelEdit
	st.fe.pasteInput(&st.input, msg.Content)
	st.histIdx = -1
	return nil
}

// sitePanelStop returns the panel box's walk stop, or nil.
func (m pagerModel) sitePanelStop() *docLink {
	for i := range m.links {
		if m.links[i].kind == kindSiteSearch {
			return &m.links[i]
		}
	}
	return nil
}

// paintSitePanelEdit overlays the editing input on the
// panel pill in the painted View (v2.9.9): the field
// area in reverse video (as at rest), the cursor cell
// un-reversed, the value windowed so the cursor shows.
// The overlay clips to the visible text area — the
// navbar's occlusion and the viewport edges — so a
// panned or overlay-covered panel never paints over the
// panel chrome.
func (m pagerModel) paintSitePanelEdit(content string) string {
	if m.sitePanelEdit == nil || m.sourceView {
		return content
	}
	stop := m.sitePanelStop()
	if stop == nil || len(stop.frags) == 0 {
		return content
	}
	f := stop.frags[0]
	top := m.viewport.YOffset()
	if f.line < top || f.line >= top+m.viewport.Height() {
		return content
	}
	row := m.topChromeHeight() + f.line - top
	// The pill's text area: two cells inside the box stop
	// on each side (siteSearchPanelLines).
	x0 := f.cstart + 2 - m.hoff
	width := f.cend - f.cstart - 4
	if width < 1 {
		return content
	}
	value := m.sitePanelEdit.input.Value()
	// Position() counts runes; convert through the rune
	// slice so a multi-byte value cannot split.
	runes := []rune(value)
	pos := min(max(m.sitePanelEdit.input.Position(), 0), len(runes))
	cursorCell := runewidth.StringWidth(string(runes[:pos]))
	start := 0
	if cursorCell >= width {
		start = cursorCell - width + 1
	}
	field := cellSlice(value, start, start+width)
	field += strings.Repeat(" ", max(width-runewidth.StringWidth(field), 0))
	cursorX := cursorCell - start
	clipL := max(0, m.tocOcclusion()-x0, -x0)
	clipR := min(width, m.viewport.Width()-x0)
	if clipR <= clipL {
		return content
	}
	plain := cellSlice(field, clipL, clipR)
	// Rune index at each value cell, for selection
	// marking (R22).
	fe := &m.sitePanelEdit.fe
	selA, selB := -1, -1
	if fe.sel {
		selA, selB = fe.selRange(pos)
	}
	runeAtCell := map[int]int{}
	cell := 0
	for i, r := range runes {
		runeAtCell[cell] = i
		cell += max(runewidth.RuneWidth(r), 1)
	}
	var b strings.Builder
	col := clipL
	for _, r := range plain {
		w := runewidth.RuneWidth(r)
		idx, known := runeAtCell[start+col]
		// Field rendering (v2.16.5 ruling 2/5): input
		// background, cursor/selection inverse blocks.
		switch {
		case col == cursorX:
			b.WriteString(revVideoOn + string(r) + revVideoOff)
		case known && fe.sel && idx >= selA && idx < selB:
			b.WriteString(revVideoOn + string(r) + revVideoOff)
		default:
			b.WriteString(m.inputBgOn() + string(r) + inputBgOff)
		}
		col += max(w, 1)
	}
	lines := strings.Split(content, "\n")
	if row < 0 || row >= len(lines) {
		return content
	}
	lines[row] = replaceCells(lines[row], x0+clipL, x0+clipR, b.String())
	return strings.Join(lines, "\n")
}

// openSiteSearch opens the `S` dialog when the current
// page has a detected search form, prefilled with the
// site's last query.
func (m *pagerModel) openSiteSearch() tea.Cmd {
	if m.siteSearch == nil {
		return m.showStatusMessage(pagerStatusMessage{
			"No search form on this page", true})
	}
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	if m.siteQueries != nil {
		ti.SetValue(m.siteQueries[m.siteSearch.Host])
		ti.CursorEnd()
	}
	if dc := m.common.dialogCache(); dc.siteCached {
		ti.SetValue(dc.siteSearch)
		ti.CursorEnd()
	}
	ti.Focus()
	m.siteSearchDlg = &siteSearchDialog{input: ti,
		form: m.siteSearch, histIdx: -1}
	return nil
}

func (d *siteSearchDialog) setFocus(f int) {
	d.focus = f
	d.buttonsFocused = f == 1
	if f == 0 {
		d.input.Focus()
	} else {
		d.input.Blur()
	}
}

// siteSearchCancel is Esc/CANCEL (v2.16.3): closes
// immediately, caching the query for the next open.
func (m *pagerModel) siteSearchCancel() tea.Cmd {
	d := m.siteSearchDlg
	dc := m.common.dialogCache()
	dc.siteSearch = d.input.Value()
	dc.siteCached = true
	if q := d.input.Value(); q != "" {
		recordSiteQuery(d.form.Host, q)
	}
	m.siteSearchDlg = nil
	return nil
}

// siteSearchSubmit validates and searches: an empty
// query or a POST form stays in the dialog with an
// inline error and focus on the field (R18/R20), never
// closing or loading.
func (m *pagerModel) siteSearchSubmit() tea.Cmd {
	d := m.siteSearchDlg
	query := strings.TrimSpace(d.input.Value())
	if d.form.Post {
		d.err = "This site's search uses POST; unsupported."
		d.setFocus(0)
		return nil
	}
	if query == "" {
		d.err = "enter a search query"
		d.setFocus(0)
		return nil
	}
	form := d.form
	dc := m.common.dialogCache()
	dc.siteSearch, dc.siteCached = "", false
	m.siteSearchDlg = nil
	if m.siteQueries == nil {
		m.siteQueries = map[string]string{}
	}
	m.siteQueries[form.Host] = query
	recordSiteQuery(form.Host, query)
	cmd, _ := m.followWebLink(form.searchURL(query))
	return cmd
}

func (m *pagerModel) siteSearchActivate(i int) tea.Cmd {
	if i == 1 {
		return m.siteSearchCancel()
	}
	return m.siteSearchSubmit()
}

// siteSearchKey is a real R18 dialog (R20): Tab ring
// field -> SEARCH -> CANCEL, Enter searches, Space
// types in the field and activates buttons, Alt+S/Alt+C
// from anywhere, plain S/C with buttons focused, Up/Down
// history in the field (Down past the newest to the
// buttons), Esc cancels and caches (v2.16.3).
func (m *pagerModel) siteSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.siteSearchDlg
	if d == nil {
		return nil
	}
	if i := altShortcut(msg, siteSearchButtons[:], d.focus == 0); i >= 0 {
		return m.siteSearchActivate(i)
	}
	if msg.String() == keyEsc {
		return m.siteSearchCancel()
	}
	if msg.String() == "tab" || msg.String() == "shift+tab" {
		dir := 1
		if msg.String() == "shift+tab" {
			dir = -1
		}
		pos := d.focus
		if d.focus == 1 {
			pos = 1 + d.button
		}
		pos = ((pos+dir)%3 + 3) % 3
		if pos == 0 {
			d.setFocus(0)
		} else {
			d.button = pos - 1
			d.setFocus(1)
		}
		return nil
	}
	if d.focus == 1 {
		switch msg.String() {
		case "left", "right":
			d.button = 1 - d.button
		case "up":
			d.setFocus(0)
		case "down":
			d.setFocus(0)
		case keyEnter, "space":
			return m.siteSearchActivate(d.button)
		default:
			if i := plainShortcut(msg, siteSearchButtons[:]); i >= 0 {
				return m.siteSearchActivate(i)
			}
			// Ctrl+C inert, no text field focused.
		}
		return nil
	}
	switch msg.String() {
	case keyEnter:
		return m.siteSearchSubmit()
	case "up":
		siteHistoryWalk(&d.input, &d.fe,
			siteQueryHistory[d.form.Host],
			&d.histIdx, &d.saved, true)
		return nil
	case "down":
		if d.histIdx >= 0 {
			siteHistoryWalk(&d.input, &d.fe,
				siteQueryHistory[d.form.Host],
				&d.histIdx, &d.saved, false)
		} else {
			d.button = 0
			d.setFocus(1)
		}
		return nil
	}
	before := d.input.Value()
	d.fe.keyInput(&d.input, msg)
	if d.input.Value() != before {
		d.histIdx = -1
		d.err = ""
	}
	return nil
}

// siteSearchPaste inserts bracketed paste flattened
// (R23) into the query field — also with the buttons
// focused, routing to the first text field.
func (m *pagerModel) siteSearchPaste(msg tea.PasteMsg) tea.Cmd {
	d := m.siteSearchDlg
	if d == nil {
		return nil
	}
	d.fe.pasteInput(&d.input, msg.Content)
	d.histIdx = -1
	d.err = ""
	return nil
}

// siteSearchClick: SEARCH/CANCEL activate, the query
// pill focuses placing the cursor and arming a drag
// (R18/R22). Body rows: host, optional POST note, pill
// (3), optional error — mirroring siteSearchModal.
func (m *pagerModel) siteSearchClick(x, y int) tea.Cmd {
	d := m.siteSearchDlg
	if d == nil {
		return nil
	}
	box := m.siteSearchModal()
	if i := dialogButtonAt(box, m.common.width, m.common.height, x, y); i >= 0 {
		d.button = i
		d.setFocus(1)
		return m.siteSearchActivate(i)
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	boxW := 0
	if len(box) > 0 {
		boxW = len([]rune(buildPlainMap(box[0]).plain))
	}
	inner := boxW - 4
	pillRow := 1
	if d.form.Post {
		pillRow++
	}
	row := y - boxY - 2
	if row >= pillRow && row <= pillRow+2 &&
		x > boxX && x < boxX+boxW {
		d.setFocus(0)
		cur := armFieldDrag(&d.fe, d.input.Value(), 0, y,
			boxX+4, max(inner-4, 1), x, y)
		d.input.SetCursor(cur)
	}
	return nil
}

func (m pagerModel) siteSearchModal() []string {
	d := m.siteSearchDlg
	inner := modalInnerWidth(m.common.width, 52, "SITE SEARCH")
	body := []modalRow{modalRow(d.form.Host)}
	if d.form.Post {
		body = append(body,
			modalRow("This site's search uses POST; unsupported."))
	}
	body = append(body, m.pillRows(&d.input, &d.fe, inner,
		d.focus == 0, "field:0")...)
	if d.err != "" {
		body = append(body, modalRow("⚠ "+fitModalText(d.err, max(inner-2, 1))))
	}
	walk, def := d.button, -1
	if d.focus == 0 {
		walk, def = -1, 0 // SEARCH is the Enter default
	}
	buttons := siteSearchButtons
	if d.form.Post {
		// Enabled-with-report (v2.16.5 ruling 6):
		// SEARCH stays walkable/clickable and reports
		// the POST refusal.
		buttons[0].report = true
	}
	return modalBoxButtonsState(inner, "SITE SEARCH", body,
		buttons[:], m.buttonState(walk, def))
}

// defaultSearchTemplates are the Open-dialog search
// templates (design B32): prefix -> URL with %s for the
// query. Config search_templates overrides/adds.
var defaultSearchTemplates = map[string]string{
	"w": "https://en.wikipedia.org/w/index.php?search=%s",
	"r": "https://rosettacode.org/w/index.php?search=%s",
}

// expandSearchTemplate expands `w: term` style Open-dialog
// input to a search URL, or returns "" when the prefix is
// not a configured template.
func expandSearchTemplate(cfg Config, input string) string {
	i := strings.Index(input, ":")
	if i <= 0 || i > 8 {
		return ""
	}
	prefix := strings.ToLower(strings.TrimSpace(input[:i]))
	term := strings.TrimSpace(input[i+1:])
	if term == "" || strings.Contains(prefix, " ") || strings.Contains(prefix, "/") {
		return ""
	}
	tmpl := ""
	if cfg.SearchTemplates != nil {
		tmpl = cfg.SearchTemplates[prefix]
	}
	if tmpl == "" {
		tmpl = defaultSearchTemplates[prefix]
	}
	if tmpl == "" {
		return ""
	}
	return strings.Replace(tmpl, "%s", url.QueryEscape(term), 1)
}

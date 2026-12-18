package ui

import (
	"net/url"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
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
	Action string `json:"action"` // absolute URL the form submits to
	Param  string `json:"param"`  // query parameter name
	Host   string `json:"host"`
	Post   bool   `json:"post"` // POST-only: unsupported
}

type siteSearchDialog struct {
	input textinput.Model
	form  *siteSearchForm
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

// scoreSearchForm rates one form as a search form, or
// returns nil when it has no text/search input.
func scoreSearchForm(form *html.Node, base *url.URL) (*siteSearchForm, int) {
	method := strings.ToLower(attr(form, "method"))
	action := attr(form, "action")
	score := 0
	if strings.EqualFold(attr(form, "role"), "search") {
		score += 4
	}
	if strings.Contains(strings.ToLower(action), "search") {
		score += 2
	}
	var param string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "input" {
			typ := strings.ToLower(attr(n, "type"))
			name := attr(n, "name")
			if name != "" && (typ == "" || typ == "text" || typ == "search") {
				s := 0
				if typ == "search" {
					s += 3
				}
				lname := strings.ToLower(name)
				if strings.Contains(lname, "search") || strings.Contains(lname, "query") ||
					lname == "q" || lname == "s" {
					s += 2
				}
				if param == "" || s > 0 {
					if param == "" || s >= 2 {
						param = name
						score += s
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(form)
	if param == "" {
		return nil, 0
	}
	if score == 0 {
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
	return &siteSearchForm{
		Action: abs, Param: param, Host: host,
		Post: method == "post",
	}, score
}

// searchURL builds the results URL for a query, preserving
// any fixed parameters the form action already carries.
func (f *siteSearchForm) searchURL(query string) string {
	u, err := url.Parse(f.Action)
	if err != nil {
		return f.Action
	}
	q := u.Query()
	q.Set(f.Param, query)
	u.RawQuery = q.Encode()
	return u.String()
}

// openSiteSearch opens the `S` dialog when the current
// page has a detected search form.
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
	ti.Focus()
	m.siteSearchDlg = &siteSearchDialog{input: ti, form: m.siteSearch}
	return nil
}

func (m *pagerModel) siteSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	dlg := m.siteSearchDlg
	switch msg.String() {
	case "esc":
		m.siteSearchDlg = nil
		return nil
	case "enter":
		query := strings.TrimSpace(dlg.input.Value())
		form := dlg.form
		m.siteSearchDlg = nil
		if form.Post {
			return m.showStatusMessage(pagerStatusMessage{
				"Site search on " + form.Host + " uses POST; unsupported", true})
		}
		if query == "" {
			return nil
		}
		if m.siteQueries == nil {
			m.siteQueries = map[string]string{}
		}
		m.siteQueries[form.Host] = query
		cmd, _ := m.followWebLink(form.searchURL(query))
		return cmd
	}
	var cmd tea.Cmd
	dlg.input, cmd = dlg.input.Update(msg)
	return cmd
}

func (m pagerModel) siteSearchModal() []string {
	dlg := m.siteSearchDlg
	inner := modalInnerWidth(m.common.width, 52, "SITE SEARCH")
	body := []modalRow{modalRow(dlg.form.Host)}
	if dlg.form.Post {
		body = append(body,
			modalRow("This site's search uses POST; unsupported."))
	}
	// Pill frame, horizontally scrollable, reverse-video
	// input area — as the Open dialog (v2.9.4).
	body = append(body, inputPillRows(&dlg.input, inner)...)
	return modalBox(inner, "SITE SEARCH", body,
		[2]dialogButton{{"SEARCH"}, {"CANCEL"}}, 0)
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

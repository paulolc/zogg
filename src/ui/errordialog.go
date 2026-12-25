package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Load-failure error dialog (v2.16.3): a page that
// cannot be loaded — fetch failure, HTTP error, or a
// detected bot-challenge shell — presents a modal error
// dialog with OK to acknowledge, instead of an empty
// document or a transient status line. Enter, Esc, Space,
// O, Alt+O or clicking OK dismisses it; focus returns to
// where it was, history untouched. Hints live in the
// status bar only, as every dialog.

type errorDialog struct {
	message string
}

var errorButtons = []dialogButton{{label: "OK"}}

// showErrorDialog presents message modally.
func (m *pagerModel) showErrorDialog(message string) tea.Cmd {
	m.errDlg = &errorDialog{message: message}
	return tea.ClearScreen
}

func (m *pagerModel) errorDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case keyEsc, keyEnter, "space", "o", "O", "alt+o":
		m.errDlg = nil
		return tea.ClearScreen
	}
	return nil // modal: everything else inert
}

func (m *pagerModel) errorDialogClick(x, y int) tea.Cmd {
	box := m.errorModal()
	if i := dialogButtonAtN(box, m.common.width,
		m.common.height, x, y, 1); i >= 0 {
		m.errDlg = nil
		return tea.ClearScreen
	}
	return nil
}

func (m pagerModel) errorModal() []string {
	inner := modalInnerWidth(m.common.width, 64, "ERROR")
	var body []modalRow
	for _, ln := range wrapPlainText(m.errDlg.message, inner) {
		body = append(body, modalRow(ln))
	}
	if len(body) == 0 {
		body = append(body, modalRow(""))
	}
	// Cap the body so the box fits small terminals; the
	// message head (what happened, which URL) leads.
	maxBody := max(m.common.height-8, 1)
	if len(body) > maxBody {
		body = body[:maxBody]
	}
	return modalBoxButtonsState(inner, "ERROR", body,
		errorButtons, m.buttonState(0, -1))
}

// botChallenge reports whether fetched HTML is a
// bot-challenge shell rather than a page: strong
// challenge markers in a near-empty document. The proven
// instance is reddit.com, which returns 200 with an
// 8.4 KB JavaScript shell whose script computes a
// "solution" form value and auto-submits it; the HTML
// carries no subreddit content. Legitimately small pages
// are not flagged: markers are required, and a page with
// real visible text is never a challenge shell.
func botChallenge(data []byte) bool {
	html := strings.ToLower(string(data))
	strong := strings.Contains(html, "cf-chl") ||
		strings.Contains(html, "challenge-platform") ||
		(strings.Contains(html, "solution") &&
			strings.Contains(html, "requestsubmit")) ||
		(strings.Contains(html, "just a moment") &&
			strings.Contains(html, "cloudflare"))
	markers := 0
	for _, marker := range []string{
		"verify you are human", "are you a robot",
		"bot challenge", "checking your browser",
		"enable javascript and cookies",
		"captcha", "cloudflare",
	} {
		if strings.Contains(html, marker) {
			markers++
		}
	}
	words := visibleWordCount(html)
	if strong {
		return words < 80
	}
	// Weak markers (a page merely mentioning captcha and
	// cloudflare) need a truly near-empty shell.
	return markers >= 2 && words < 40
}

// visibleWordCount counts words outside tags, scripts
// and styles, roughly: enough to tell a shell from a page.
func visibleWordCount(html string) int {
	var b strings.Builder
	rest := html
	for len(rest) > 0 {
		i := strings.Index(rest, "<")
		if i < 0 {
			b.WriteString(rest)
			break
		}
		b.WriteString(rest[:i])
		b.WriteByte(' ')
		rest = rest[i:]
		// Skip script/style bodies whole.
		skipped := false
		for _, tag := range []string{"script", "style"} {
			if strings.HasPrefix(rest, "<"+tag) {
				end := strings.Index(rest, "</"+tag+">")
				if end < 0 {
					rest = ""
				} else {
					rest = rest[end+len(tag)+3:]
				}
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		j := strings.Index(rest, ">")
		if j < 0 {
			break
		}
		rest = rest[j+1:]
	}
	return len(strings.Fields(b.String()))
}

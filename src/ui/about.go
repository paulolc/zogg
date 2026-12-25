package ui

import (
	tea "charm.land/bubbletea/v2"
)

// About dialog (v2.16.5): i on the help screen stacks it
// over help; Esc, i, Enter/Space on OK, Alt+O or clicking
// OK returns to the same help page at the same scroll.
// Shared dialog grammar; hints in the status bar only.

type aboutDialog struct{}

var aboutButtons = []dialogButton{{label: "OK"}}

func (m *pagerModel) aboutDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case keyEsc, keyEnter, "space", "i", "o", "O", "alt+o":
		m.aboutDlg = nil
		return tea.ClearScreen
	}
	return nil // modal: everything else inert
}

func (m *pagerModel) aboutDialogClick(x, y int) tea.Cmd {
	box := m.aboutModal()
	if i := dialogButtonAtN(box, m.common.width,
		m.common.height, x, y, 1); i >= 0 {
		m.aboutDlg = nil
		return tea.ClearScreen
	}
	return nil
}

func (m pagerModel) aboutModal() []string {
	inner := modalInnerWidth(m.common.width, 52, "ABOUT")
	version := m.common.cfg.Version
	if version == "" {
		version = "unknown (built from source)"
	}
	head := "zogg v" + version
	if version[0] < '0' || version[0] > '9' {
		head = "zogg " + version
	}
	var body []modalRow
	body = append(body, modalRow(head), modalRow(""))
	for _, ln := range wrapPlainText(
		"Terminal Markdown browser: read documents as a "+
			"centred column, walk every link, keep a "+
			"back/forward history that survives restarts.", inner) {
		body = append(body, modalRow(ln))
	}
	body = append(body, modalRow(""))
	for _, ln := range wrapPlainText(
		"Named for ZOG, Carnegie Mellon's 1972 frame-based "+
			"hypertext system.", inner) {
		body = append(body, modalRow(ln))
	}
	body = append(body, modalRow(""),
		modalRow("github.com/paulolc/zogg"))
	return modalBoxButtonsState(inner, "ABOUT", body, aboutButtons, m.buttonState(0, -1))
}

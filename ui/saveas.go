package ui

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
)

// Save As (design B16, settled Dec 12, 2026): `s` opens a
// one-step dialog — a bottom input line as built, a centred
// modal since v2.3.3 — that writes the current document
// to a named file, as source Markdown or as rendered text.
// Tab toggles the form — the pre-filled name's extension
// follows — Enter writes, Esc cancels, and an existing target
// confirms overwrite in the dialog. The rendered form strips
// colour/style escapes only: every textual element remains as
// rendered, table frames, box-drawing lines, section
// indentation, uppercase headings and diagram art included
// (Paulo: "stripping only colored styling, everything textual
// should remain as is including lines and caps"). The source
// form is view-source's definition (design B19). Available in
// the document view and the source view (defaulting to source
// there), never in the file browser.

type saveAsState struct {
	input     textinput.Model
	rendered  bool // armed form: rendered text; false is source
	overwrite bool // the overwrite confirmation is showing
	// sourceExt is the extension the source form's default
	// name carries, restored when Tab toggles back.
	sourceExt string
}

// openSaveAs arms the dialog with the settled defaults: the
// document's own directory and file name (working directory
// for piped and remote documents; a remote name from the
// URL's last path segment), rendered form in the document
// view, source form in the source view.
func (m *pagerModel) openSaveAs() {
	dir, stem, ext := m.saveAsDefaultName()
	rendered := !m.sourceView
	name := stem + ext
	if rendered {
		name = stem + ".txt"
	}
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	ti.SetValue(filepath.Join(dir, name))
	ti.CursorEnd()
	ti.Focus()
	m.saveAs = &saveAsState{input: ti, rendered: rendered, sourceExt: ext}
}

// saveAsDefaultName derives the default directory, file stem
// and source extension for the current document.
func (m *pagerModel) saveAsDefaultName() (dir, stem, ext string) {
	cwd := m.common.cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if m.remoteBase != "" {
		// A remote document saves into the working directory
		// under a name from the URL's last path segment; the
		// source form is Markdown whatever the segment said.
		seg := ""
		if u, err := url.Parse(m.remoteBase); err == nil {
			seg = path.Base(u.Path)
		}
		if seg == "" || seg == "/" || seg == "." {
			seg = "index"
		}
		ext = path.Ext(seg)
		stem = strings.TrimSuffix(seg, ext)
		if stem == "" {
			stem = "index"
		}
		return cwd, stem, ".md"
	}
	if m.currentDocument.localPath == "" {
		// Piped input has no name of its own.
		return cwd, "zogg", ".md"
	}
	base := filepath.Base(m.currentDocument.localPath)
	ext = filepath.Ext(base)
	stem = strings.TrimSuffix(base, ext)
	if ext == "" {
		ext = ".md"
	}
	return filepath.Dir(m.currentDocument.localPath), stem, ext
}

// saveAsKey handles one key press while the dialog is open.
// The dialog is modal: keys edit the path, Tab toggles the
// form, Enter writes (confirming overwrite first when the
// target exists), Esc cancels.
func (m *pagerModel) saveAsKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.saveAs
	if st == nil {
		return nil
	}
	if st.overwrite {
		switch msg.String() {
		case "y", "Y":
			return m.saveAsWrite()
		case keyEsc:
			m.saveAs = nil
		default:
			// Any other key — `n`, Enter (the default) —
			// returns to editing the path.
			st.overwrite = false
		}
		return nil
	}
	switch msg.String() {
	case keyEsc:
		m.saveAs = nil
		return nil
	case "tab", "shift+tab":
		st.rendered = !st.rendered
		st.input.SetValue(swapSaveExt(st.input.Value(), st.rendered, st.sourceExt))
		st.input.CursorEnd()
		return nil
	case "enter":
		target := expandSavePath(strings.TrimSpace(st.input.Value()))
		if target == "" {
			return nil
		}
		if _, err := os.Stat(target); err == nil {
			st.overwrite = true
			return nil
		}
		return m.saveAsWrite()
	}
	var cmd tea.Cmd
	st.input, cmd = st.input.Update(msg)
	return cmd
}

// swapSaveExt changes a target path's extension to the armed
// form's: .txt for rendered, the source extension otherwise.
func swapSaveExt(p string, rendered bool, sourceExt string) string {
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	if rendered {
		return stem + ".txt"
	}
	return stem + sourceExt
}

// expandSavePath expands a leading ~/ in a typed target.
func expandSavePath(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

// saveAsWrite performs the write and closes the dialog either
// way: success confirms in the status bar naming the path, a
// failure shows the error there.
func (m *pagerModel) saveAsWrite() tea.Cmd {
	st := m.saveAs
	m.saveAs = nil
	target := expandSavePath(strings.TrimSpace(st.input.Value()))
	var content string
	if st.rendered {
		content = m.renderedText()
	} else {
		content = m.documentSource()
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			fmt.Sprintf("Cannot save %s: %v", target, err), true})
	}
	return m.showStatusMessage(pagerStatusMessage{"Saved " + target, false})
}

// renderedText is the document as rendered, for the rendered
// form: the whole document at the render width in effect,
// colour/style escapes stripped and every textual element
// preserved, the centring margin removed, trailing padding
// trimmed per line, full unclipped lines — never the panned
// window, never breadcrumb/navbar/status chrome. The clean
// content carries none of the chrome and none of the link or
// selection styling, which are display-time fragments.
func (m *pagerModel) renderedText() string {
	plain := buildPlainMap(m.cleanContent).plain
	lines := strings.Split(plain, "\n")
	for i, ln := range lines {
		// Remove the centring margin: up to margin leading
		// spaces, exactly what the render prefixed.
		trim := 0
		for trim < m.margin && trim < len(ln) && ln[trim] == ' ' {
			trim++
		}
		lines[i] = strings.TrimRight(ln[trim:], " \t")
	}
	// No trailing blank lines; one final newline.
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n") + "\n"
}

// saveAsModal renders the dialog as a centred modal box
// (v2.3.3): the title names the armed form, the body is the
// path being edited with its cursor, < SAVE > < CANCEL >
// buttons (v2.4.1; mouse-clickable, keyboard focus stays in
// the input where Tab toggles the form), the hint names the
// keys. The overwrite confirmation shows inside the same
// modal with < OVERWRITE > < CANCEL > — CANCEL selected, as
// Enter's default is back to editing, which is also what
// clicking it (or n) does; Esc cancels the dialog. The
// target is left-truncated so its tail — the informative
// part — survives. The box is sized to the path, capped so
// a long path scrolls in the input instead of widening the
// dialog across the screen. It returns the box with its
// inner width and buttons, for button hit-testing.
func (m pagerModel) saveAsModal() ([]string, int, []modalButton) {
	st := m.saveAs
	form := "source"
	if st.rendered {
		form = "rendered"
	}
	title := "Save " + form
	if st.overwrite {
		const hint = "y: overwrite · n/enter: back · esc: cancel"
		buttons := []modalButton{
			{label: "OVERWRITE"},
			{label: "CANCEL", selected: true},
		}
		target := strings.TrimSpace(st.input.Value())
		inner := modalInnerWidth(m.common.width,
			max(min(runewidth.StringWidth(target)+len(" exists"), 64),
				modalButtonsWidth(buttons)),
			title, hint)
		shown := target
		if runewidth.StringWidth(shown)+len(" exists") > inner {
			shown = ellipsis + tailToWidth(shown,
				max(inner-len(" exists")-1, 0))
		}
		return modalBoxButtons(m.common.styles, inner, title, []modalRow{
			modalRow(shown + " exists"),
			"overwrite? y/N",
		}, buttons, hint), inner, buttons
	}
	const hint = "tab: form · enter: save · esc: cancel"
	buttons := []modalButton{
		{label: "SAVE", selected: true},
		{label: "CANCEL"},
	}
	inner := modalInnerWidth(m.common.width,
		max(min(runewidth.StringWidth(st.input.Value())+1, 64),
			modalButtonsWidth(buttons)),
		title, hint)
	// The input scrolls within the box: its display width is
	// the box's inner width, whatever the path's length. One
	// cell is reserved for the cursor at the value's end,
	// which the input renders past its set width.
	st.input.SetWidth(max(inner-1, 1))
	return modalBoxButtons(m.common.styles, inner, title,
		[]modalRow{modalRow(st.input.View())}, buttons, hint), inner, buttons
}

// saveAsButton activates a clicked dialog button (v2.4.1),
// with exactly the keyboard semantics: SAVE is Enter,
// OVERWRITE is y, CANCEL is Esc — except in the overwrite
// state, where it is n (back to editing).
func (m *pagerModel) saveAsButton(idx int) tea.Cmd {
	st := m.saveAs
	if st == nil {
		return nil
	}
	if st.overwrite {
		if idx == 0 {
			return m.saveAsWrite()
		}
		st.overwrite = false
		return nil
	}
	if idx == 1 {
		m.saveAs = nil
		return nil
	}
	return m.saveAsKey(tea.KeyPressMsg{Code: tea.KeyEnter})
}

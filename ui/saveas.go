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
	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

// Save As (design B16, settled Dec 12, 2026): `s` opens a
// one-step bottom input line that writes the current document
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

// saveAsView renders the dialog as the bottom line, replacing
// the status bar while it is open: the armed form, the path
// being edited, and the keys. The overwrite confirmation
// replaces the editing line.
func (m pagerModel) saveAsView() string {
	st := m.saveAs
	styles := m.common.styles
	var line string
	if st.overwrite {
		line = fmt.Sprintf(" %s exists — overwrite? y/N ", strings.TrimSpace(st.input.Value()))
	} else {
		form := "source"
		if st.rendered {
			form = "rendered"
		}
		line = fmt.Sprintf(" Save %s: %s  [tab: form, enter: save, esc: cancel]",
			form, st.input.View())
	}
	line = truncate.StringWithTail(line, uint(max(0, m.common.width)), ellipsis) //nolint:gosec
	if pad := m.common.width - ansi.PrintableRuneWidth(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return styles.statusBarNoteStyle(line)
}

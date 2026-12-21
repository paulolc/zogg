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
	"github.com/muesli/reflow/ansi"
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
	// buttonsFocused is the focus (v2.4.5): the input by
	// default, the buttons after Down (Up returns). button
	// is the focused/default button in reverse video —
	// 0 SAVE (OVERWRITE in the overwrite state), 1 CANCEL;
	// CANCEL is the overwrite state's default.
	buttonsFocused bool
	button         int
}

// saveAsButtons are the dialog's buttons in its two states
// (v2.4.5).
func (st *saveAsState) buttons() [2]dialogButton {
	if st.overwrite {
		return [2]dialogButton{{"OVERWRITE"}, {"CANCEL"}}
	}
	return [2]dialogButton{{"SAVE"}, {"CANCEL"}}
}

// focusButtons moves focus from the input to the buttons,
// blurring the input so its cursor leaves.
func (st *saveAsState) focusButtons() {
	st.buttonsFocused = true
	st.input.Blur()
}

// focusInput returns focus to the path input.
func (st *saveAsState) focusInput() {
	st.buttonsFocused = false
	st.input.Focus()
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
// The dialog is modal (v2.4.5 dialog design): the input has
// focus by default — keys edit the path, Tab toggles the
// form, Enter saves (confirming overwrite first when the
// target exists), Esc cancels, Down focuses the buttons.
// With the buttons focused Left/Right and Tab/Shift+Tab
// move, Enter activates, the shortcut letters (S/C, O/C in
// the overwrite state) activate directly, and Up returns to
// the input. The overwrite state defaults to CANCEL with
// the buttons focused, so Enter there returns to editing
// the path rather than overwriting; Esc closes the dialog.
func (m *pagerModel) saveAsKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.saveAs
	if st == nil {
		return nil
	}
	if msg.String() == keyEsc {
		m.saveAs = nil
		return nil
	}
	if st.buttonsFocused {
		switch msg.String() {
		case "up":
			if !st.overwrite {
				st.focusInput()
			}
		case "left", "right", "tab", "shift+tab":
			st.button = 1 - st.button
		case keyEnter:
			return m.saveAsActivate(st.button)
		default:
			// Shortcut letters activate their button.
			for i, b := range st.buttons() {
				if strings.ToLower(msg.String()) == b.shortcut() {
					return m.saveAsActivate(i)
				}
			}
		}
		return nil
	}
	switch msg.String() {
	case "down":
		st.focusButtons()
		return nil
	case "tab", "shift+tab":
		st.rendered = !st.rendered
		st.input.SetValue(swapSaveExt(st.input.Value(), st.rendered, st.sourceExt))
		st.input.CursorEnd()
		return nil
	case keyEnter:
		return m.saveAsActivate(0)
	}
	var cmd tea.Cmd
	st.input, cmd = st.input.Update(msg)
	return cmd
}

// saveAsPaste inserts bracketed-paste text at the cursor
// (v2.4.6), flattened to one line; ignored while the
// buttons are focused, as typing is.
func (m *pagerModel) saveAsPaste(msg tea.PasteMsg) tea.Cmd {
	st := m.saveAs
	if st == nil || st.buttonsFocused {
		return nil
	}
	var cmd tea.Cmd
	st.input, cmd = st.input.Update(
		tea.PasteMsg{Content: sanitizePaste(msg.Content)})
	return cmd
}

// saveAsActivate presses button i: SAVE writes (entering
// the overwrite state first when the target exists),
// OVERWRITE writes, CANCEL closes the dialog — or, in the
// overwrite state, returns to editing the path.
func (m *pagerModel) saveAsActivate(i int) tea.Cmd {
	st := m.saveAs
	if i == 1 {
		if st.overwrite {
			st.overwrite = false
			st.button = 0
			st.focusInput()
			return nil
		}
		m.saveAs = nil
		return nil
	}
	if st.overwrite {
		return m.saveAsWrite()
	}
	target := expandSavePath(strings.TrimSpace(st.input.Value()))
	if target == "" {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		// The overwrite state: CANCEL the default, buttons
		// focused, so a stray Enter cannot overwrite.
		st.overwrite = true
		st.button = 1
		st.focusButtons()
		return nil
	}
	return m.saveAsWrite()
}

// saveAsClick activates the button under a mouse click, or
// refocuses the input when its row is clicked (v2.4.5). The
// geometry mirrors overlayModal's centring of saveAsModal.
func (m *pagerModel) saveAsClick(x, y int) tea.Cmd {
	st := m.saveAs
	if st == nil {
		return nil
	}
	box := m.saveAsModal()
	if i := dialogButtonAt(box, m.common.width, m.common.height, x, y); i >= 0 {
		st.button = i
		return m.saveAsActivate(i)
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	// The input row: top border, blank, then the body.
	if !st.overwrite && y == boxY+2 &&
		x > boxX && x < boxX+ansi.PrintableRuneWidth(box[0]) {
		st.focusInput()
	}
	return nil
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
	plain := buildPlainMap(m.canonContent).plain // the whole document, folds expanded (B2)
	lines := strings.Split(plain, "\n")
	for i, ln := range lines {
		// Remove the centring margin: up to margin leading
		// spaces, exactly what the render prefixed.
		trim := 0
		for trim < m.textColumnLeft() && trim < len(ln) && ln[trim] == ' ' {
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

// saveAsModal renders the dialog in the v2.4.5 design: the
// title SAVE RENDERED / SAVE SOURCE centred in CAPS in the
// top border, the path input in the frame, SAVE/CANCEL
// buttons, no help text. The overwrite state keeps the
// title, shows the target (left-truncated so its tail — the
// informative part — survives) and OVERWRITE/CANCEL buttons
// with CANCEL the default. The box is sized to the path,
// capped so a long path scrolls in the input instead of
// widening the dialog across the screen.
func (m pagerModel) saveAsModal() []string {
	st := m.saveAs
	title := "SAVE SOURCE"
	if st.rendered {
		title = "SAVE RENDERED"
	}
	if st.overwrite {
		target := strings.TrimSpace(st.input.Value())
		inner := modalInnerWidth(m.common.width,
			max(min(runewidth.StringWidth(target)+len(" exists"), 64), 38),
			title)
		shown := target
		if runewidth.StringWidth(shown)+len(" exists") > inner {
			shown = ellipsis + tailToWidth(shown,
				max(inner-len(" exists")-1, 0))
		}
		return modalBox(inner, title, []modalRow{
			modalRow(shown + " exists"),
		}, st.buttons(), st.button)
	}
	inner := modalInnerWidth(m.common.width,
		max(min(runewidth.StringWidth(st.input.Value())+1, 64), 38),
		title)
	// The input scrolls within the box: its display width is
	// the box's inner width, whatever the path's length. One
	// cell is reserved for the cursor at the value's end,
	// which the input renders past its set width.
	st.input.SetWidth(max(inner-1, 1))
	return modalBox(inner, title,
		[]modalRow{modalRow(st.input.View())}, st.buttons(), st.button)
}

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
// The form is a focusable radio control (R18, v2.16.0:
// Tab moves focus, Left/Right/Space/click toggles, the
// pre-filled name's extension follows), Enter writes,
// Esc cancels, caching the contents (v2.16.3), and an existing
// target confirms overwrite in the dialog. The rendered form strips
// colour/style escapes only: every textual element remains as
// rendered, table frames, box-drawing lines, section
// indentation, uppercase headings and diagram art included
// (Paulo: "stripping only colored styling, everything textual
// should remain as is including lines and caps"). The source
// form is view-source's definition (design B19). Available in
// the document view and the source view (defaulting to source
// there), never in the file browser.

// Focus stops in the Save As dialog (R18 ring order).
const (
	saveFocusInput = iota
	saveFocusForm
	saveFocusButtons
)

type saveAsState struct {
	input     textinput.Model
	fe        fieldEdit
	rendered  bool // armed form: rendered text; false is source
	overwrite bool // the overwrite confirmation is showing
	// sourceExt is the extension the source form's default
	// name carries, restored when the form toggles back.
	sourceExt string
	// focus is the R18 focus stop; buttonsFocused mirrors
	// focus == saveFocusButtons. button is the focused
	// button — 0 SAVE (OVERWRITE in the overwrite state),
	// 1 CANCEL; CANCEL is the overwrite state's default.
	focus          int
	buttonsFocused bool
	button         int
	// err is the inline validation/write error (R18):
	// the dialog stays open with the reason.
	err string
	// sugg is the filename suggestion state (R19).
	sugg suggState
	// histIdx/saved walk the path field history
	// (v2.16.3).
	histIdx int
	saved   string
}

// saveAsButtons are the dialog's buttons in its two states
// (v2.4.5).
func (st *saveAsState) buttons() [2]dialogButton {
	if st.overwrite {
		return [2]dialogButton{{label: "OVERWRITE"}, {label: "CANCEL"}}
	}
	return [2]dialogButton{{label: "SAVE"}, {label: "CANCEL"}}
}

func (st *saveAsState) setFocus(f int) {
	st.focus = f
	st.buttonsFocused = f == saveFocusButtons
	if f == saveFocusInput {
		st.input.Focus()
	} else {
		st.restoreTyped()
		st.input.Blur()
	}
}

// focusButtons moves focus to the buttons.
func (st *saveAsState) focusButtons() { st.setFocus(saveFocusButtons) }

// focusInput returns focus to the path input.
func (st *saveAsState) focusInput() { st.setFocus(saveFocusInput) }

// baseValue is the typed path, not a suggestion preview.
func (st *saveAsState) baseValue() string {
	if st.sugg.sel >= 0 {
		return st.sugg.typed
	}
	return st.input.Value()
}

func (st *saveAsState) restoreTyped() {
	if st.sugg.sel >= 0 {
		st.fe.setInputValue(&st.input, st.sugg.typed, false)
	}
	st.sugg.sel = -1
}

// suggestions are the filename completions of the typed
// path (R19), from the filesystem.
func (m *pagerModel) saveSuggestions() []string {
	st := m.saveAs
	if st.sugg.dismissed {
		return nil
	}
	base := st.baseValue()
	if base == "" {
		return nil
	}
	cwd := m.common.cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	matches := openPathMatches(m.common.cfg, cwd, expandSavePath(base))
	// Display in the form typed: expandSavePath only
	// rewrites a leading ~/, whose matches come back
	// expanded; keep those, they name the same file.
	var out []string
	for _, match := range matches {
		if match != base && len(out) < openCandidateRows {
			out = append(out, match)
		}
	}
	return out
}

func (m *pagerModel) saveRefreshGhost() {
	st := m.saveAs
	st.fe.ghost = ""
	if st.focus != saveFocusInput || st.sugg.sel >= 0 ||
		st.sugg.dismissed {
		return
	}
	if st.input.Position() != len([]rune(st.input.Value())) {
		return
	}
	st.fe.ghost = ghostSuffix(st.input.Value(), m.saveSuggestions())
}

// toggleSaveForm flips rendered/source; the name's
// extension follows.
func (m *pagerModel) toggleSaveForm() {
	st := m.saveAs
	st.restoreTyped()
	st.rendered = !st.rendered
	st.fe.setInputValue(&st.input,
		swapSaveExt(st.input.Value(), st.rendered, st.sourceExt), true)
	st.err = ""
	m.saveRefreshGhost()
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
	if dc := m.common.dialogCache(); dc.saveAs != nil {
		ti.SetValue(dc.saveAs.value)
		ti.CursorEnd()
		rendered = dc.saveAs.rendered
		ext = dc.saveAs.sourceExt
	}
	m.saveAs = &saveAsState{input: ti, rendered: rendered,
		sourceExt: ext, sugg: suggState{sel: -1}, histIdx: -1}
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

// saveAsKey handles one key press under the one dialog
// grammar (R18/R19): Tab/Shift+Tab ring input -> form ->
// SAVE -> CANCEL; Down/Up move between fields, claiming
// the suggestion list first while it shows (previewing,
// past the last on to the form); Enter saves — the
// highlighted filename directly, a directory filling and
// keeping suggesting — Space toggles the form or
// activates a button and types in the field; Alt+S/Alt+C
// activate from anywhere (neither is a word-edit letter),
// plain S/C with the form or buttons focused; Esc
// dismisses suggestions, leaves the overwrite state back
// to editing with the filename intact (R17), else
// cancels and caches (v2.16.3). Ctrl+S saves,
// beside the visible SAVE button. The overwrite state
// defaults to CANCEL with the buttons focused.
func (m *pagerModel) saveAsKey(msg tea.KeyPressMsg) tea.Cmd {
	st := m.saveAs
	if st == nil {
		return nil
	}
	buttons := st.buttons()
	if i := altShortcut(msg, buttons[:], st.focus == saveFocusInput); i >= 0 {
		return m.saveAsActivate(i)
	}
	if msg.String() == "ctrl+s" && !st.overwrite {
		st.restoreTyped()
		return m.saveAsActivate(0)
	}
	if msg.String() == keyEsc {
		switch {
		case st.overwrite:
			// Back to editing, filename intact (R17).
			st.overwrite = false
			st.button = 0
			st.focusInput()
			m.saveRefreshGhost()
		case st.focus == saveFocusInput &&
			(st.sugg.sel >= 0 || st.fe.ghost != ""):
			st.restoreTyped()
			st.sugg.dismissed = true
			st.fe.ghost = ""
		default:
			return m.saveAsCancel()
		}
		return nil
	}
	// Tab ring: input, form, then each button.
	if msg.String() == "tab" || msg.String() == "shift+tab" {
		if st.overwrite {
			st.button = 1 - st.button
			return nil
		}
		dir := 1
		if msg.String() == "shift+tab" {
			dir = -1
		}
		// Ring positions: 0 input, 1 form, 2 SAVE, 3 CANCEL.
		pos := st.focus
		if st.focus == saveFocusButtons {
			pos = 2 + st.button
		}
		pos = (pos + dir + 4) % 4
		switch pos {
		case 0:
			st.focusInput()
		case 1:
			st.setFocus(saveFocusForm)
		default:
			st.button = pos - 2
			st.focusButtons()
		}
		m.saveRefreshGhost()
		return nil
	}
	switch st.focus {
	case saveFocusButtons:
		switch msg.String() {
		case "left", "right":
			st.button = 1 - st.button
		case "up":
			if st.overwrite {
				return nil
			}
			st.setFocus(saveFocusForm)
		case "down":
			if st.overwrite {
				return nil
			}
			st.focusInput()
			m.saveRefreshGhost()
		case keyEnter, "space":
			return m.saveAsActivate(st.button)
		default:
			if i := plainShortcut(msg, buttons[:]); i >= 0 {
				return m.saveAsActivate(i)
			}
			// Ctrl+C inert: no text field focused (R21).
		}
		return nil
	case saveFocusForm:
		switch msg.String() {
		case "left", "right", "space":
			m.toggleSaveForm()
		case "up":
			st.focusInput()
			m.saveRefreshGhost()
		case "down":
			st.button = 0
			st.focusButtons()
		case keyEnter:
			return m.saveAsActivate(0)
		default:
			if i := plainShortcut(msg, buttons[:]); i >= 0 {
				return m.saveAsActivate(i)
			}
		}
		return nil
	}
	// Input focused.
	switch msg.String() {
	case keyEnter:
		if st.sugg.sel >= 0 {
			sugg := m.saveSuggestions()
			if st.sugg.sel < len(sugg) {
				entry := sugg[st.sugg.sel]
				st.sugg.sel = -1
				st.fe.setInputValue(&st.input, entry, false)
				if strings.HasSuffix(entry, "/") {
					st.sugg.dismissed = false
					m.saveRefreshGhost()
					return nil
				}
			}
		}
		return m.saveAsActivate(0)
	case "down", "up":
		return m.saveAsUpDown(msg.String() == "down")
	case "right", "end":
		if st.fe.ghost != "" &&
			st.input.Position() == len([]rune(st.input.Value())) {
			st.fe.setInputValue(&st.input,
				st.input.Value()+st.fe.ghost, true)
			st.err = ""
			m.saveRefreshGhost()
			return nil
		}
	}
	before := st.input.Value()
	if st.fe.keyInput(&st.input, msg) {
		if st.input.Value() != before {
			st.histIdx = -1
			st.sugg.reset()
			st.err = ""
		}
		m.saveRefreshGhost()
	}
	return nil
}

// saveAsUpDown navigates the suggestion list previewing
// (R19), past the last down to the form control; Up at
// the first restores the typed text.
func (m *pagerModel) saveAsUpDown(down bool) tea.Cmd {
	st := m.saveAs
	sugg := m.saveSuggestions()
	if st.sugg.sel < 0 {
		// No suggestion highlighted: Up recalls the
		// path history, Down walks it newer before
		// moving to the form (v2.16.3).
		if !down && fieldHistoryWalk(&st.input, &st.fe,
			m.common.fieldHistory("saveas"),
			&st.histIdx, &st.saved, true) {
			st.sugg.reset()
			st.err = ""
			m.saveRefreshGhost()
			return nil
		}
		if down && st.histIdx >= 0 {
			fieldHistoryWalk(&st.input, &st.fe,
				m.common.fieldHistory("saveas"),
				&st.histIdx, &st.saved, false)
			st.sugg.reset()
			st.err = ""
			m.saveRefreshGhost()
			return nil
		}
	}
	preview := func(idx int) {
		if st.sugg.sel < 0 {
			st.sugg.typed = st.input.Value()
		}
		st.sugg.sel = idx
		st.fe.ghost = ""
		st.fe.setInputValue(&st.input, sugg[idx], false)
	}
	if down {
		switch {
		case st.sugg.sel >= 0 && st.sugg.sel < len(sugg)-1:
			preview(st.sugg.sel + 1)
		case st.sugg.sel >= 0:
			st.setFocus(saveFocusForm)
		case len(sugg) > 0:
			preview(0)
		default:
			st.setFocus(saveFocusForm)
		}
		return nil
	}
	switch {
	case st.sugg.sel > 0:
		preview(st.sugg.sel - 1)
	case st.sugg.sel == 0:
		st.restoreTyped()
		m.saveRefreshGhost()
	}
	return nil
}

// saveAsCancel is Esc/CANCEL (v2.16.3): closes
// immediately, caching the contents for the next open.
func (m *pagerModel) saveAsCancel() tea.Cmd {
	st := m.saveAs
	st.restoreTyped()
	m.common.dialogCache().saveAs = &saveAsDraft{
		value: st.input.Value(), rendered: st.rendered,
		sourceExt: st.sourceExt}
	m.common.recordFieldHistory("saveas", st.input.Value())
	m.saveAs = nil
	return nil
}

// saveAsPaste inserts bracketed paste flattened (R23),
// replacing the selection; with the form/buttons focused
// it routes to the path field, the first text field;
// during the discard confirmation or overwrite state it
// is inert.
func (m *pagerModel) saveAsPaste(msg tea.PasteMsg) tea.Cmd {
	st := m.saveAs
	if st == nil || st.overwrite {
		return nil
	}
	st.restoreTyped()
	st.fe.pasteInput(&st.input, msg.Content)
	st.histIdx = -1
	st.sugg.reset()
	st.err = ""
	m.saveRefreshGhost()
	return nil
}

// saveAsActivate presses button i: SAVE validates, then
// writes (entering the overwrite state first when the
// target exists), OVERWRITE writes, CANCEL cancels and
// caches the contents — or, in the overwrite state, returns
// to editing the path. Validation and write errors stay
// in the dialog inline with focus on the field (R18).
func (m *pagerModel) saveAsActivate(i int) tea.Cmd {
	st := m.saveAs
	if i == 1 {
		if st.overwrite {
			st.overwrite = false
			st.button = 0
			st.focusInput()
			m.saveRefreshGhost()
			return nil
		}
		return m.saveAsCancel()
	}
	st.restoreTyped()
	if st.overwrite {
		return m.saveAsWrite()
	}
	target := expandSavePath(strings.TrimSpace(st.input.Value()))
	fail := func(format string, args ...any) tea.Cmd {
		st.err = fmt.Sprintf(format, args...)
		st.focusInput()
		return nil
	}
	if target == "" {
		return fail("enter a file name")
	}
	if info, err := os.Stat(target); err == nil {
		if info.IsDir() {
			return fail("%s is a directory", target)
		}
		// The overwrite state: CANCEL the default,
		// buttons focused, so a stray Enter cannot
		// overwrite.
		st.overwrite = true
		st.button = 1
		st.focusButtons()
		return nil
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fail("no such directory: %s", dir)
		}
	}
	return m.saveAsWrite()
}

// saveAsClick activates the button under a click, toggles
// the form control, picks a suggestion, or focuses the
// input placing the cursor and arming a drag (R18/R22).
// Geometry mirrors saveAsModal's body rows: pill (3),
// form row, optional error, suggestion rows.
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
	if st.overwrite {
		return nil
	}
	boxX, boxY := dialogOrigin(box, m.common.width, m.common.height)
	boxW := ansi.PrintableRuneWidth(box[0])
	inner := boxW - 4
	row := y - boxY - 2 // body row
	if x < boxX+2 || x >= boxX+boxW-2 {
		return nil
	}
	switch {
	case row == 1: // pill text row
		st.focusInput()
		st.restoreTyped()
		cur := armFieldDrag(&st.fe, st.input.Value(), 0, y,
			boxX+4, max(inner-4, 1), x, y)
		st.input.SetCursor(cur)
	case row == 3: // form radio row
		st.setFocus(saveFocusForm)
		// Left half rendered, right half source; a
		// click on the armed half keeps it.
		wantRendered := x-boxX-2 < inner/2
		if wantRendered != st.rendered {
			m.toggleSaveForm()
			st.setFocus(saveFocusForm)
		}
	default:
		// Suggestion rows follow pill, form, error.
		first := 4
		if st.err != "" {
			first++
		}
		sugg := m.saveSuggestions()
		idx := row - first
		if idx < 0 || idx >= len(sugg) {
			return nil
		}
		st.focusInput()
		entry := sugg[idx]
		st.sugg.sel = -1
		st.fe.setInputValue(&st.input, entry, true)
		if strings.HasSuffix(entry, "/") {
			m.saveRefreshGhost()
			return nil
		}
		return m.saveAsActivate(0)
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

// saveAsWrite performs the write: success closes the
// dialog and confirms in the status bar naming the path;
// a failure stays in the dialog with the inline error
// and focus on the field (R18), nothing half-closed.
func (m *pagerModel) saveAsWrite() tea.Cmd {
	st := m.saveAs
	target := expandSavePath(strings.TrimSpace(st.input.Value()))
	var content string
	if st.rendered {
		content = m.renderedText()
	} else {
		content = m.documentSource()
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		st.overwrite = false
		st.err = fmt.Sprintf("cannot save %s: %v", target, err)
		st.focusInput()
		return nil
	}
	m.common.dialogCache().saveAs = nil
	m.common.recordFieldHistory("saveas", st.input.Value())
	m.saveAs = nil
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

// saveAsModal renders the dialog: the title SAVE RENDERED
// / SAVE SOURCE centred in CAPS in the top border, the
// path pill, the form radio row (reversed while focused),
// the inline error, filename suggestions with the
// highlighted entry reversed, and SAVE/CANCEL buttons —
// SAVE reversed only while focused or as the Enter
// default from the field/form (R13). The overwrite state
// keeps the title, states what overwriting discards
// (R17/R24), and shows OVERWRITE/CANCEL with CANCEL the
// focused default.
func (m pagerModel) saveAsModal() []string {
	st := m.saveAs
	title := "SAVE SOURCE"
	if st.rendered {
		title = "SAVE RENDERED"
	}
	if st.overwrite {
		target := strings.TrimSpace(st.input.Value())
		inner := modalInnerWidth(m.common.width,
			max(min(runewidth.StringWidth(target)+len(" exists"), 64), 44),
			title)
		shown := target
		if runewidth.StringWidth(shown)+len(" exists") > inner {
			shown = ellipsis + tailToWidth(shown,
				max(inner-len(" exists")-1, 0))
		}
		b := st.buttons()
		return modalBoxButtonsState(inner, title, []modalRow{
			modalRow(shown + " exists"),
			modalRow("Overwriting discards its current contents."),
		}, b[:], m.buttonState(st.button, -1))
	}
	inner := modalInnerWidth(m.common.width,
		max(min(runewidth.StringWidth(st.input.Value())+1, 64), 44),
		title)
	body := m.pillRows(&st.input, &st.fe, inner,
		st.focus == saveFocusInput, "field:0")
	chosen := 1
	if st.rendered {
		chosen = 0
	}
	hover := -1
	if m.dlgOptHover == "form:0" {
		hover = 0
	} else if m.dlgOptHover == "form:1" {
		hover = 1
	}
	form := radioRowText([]string{"Rendered text", "Source Markdown"},
		chosen, st.focus == saveFocusForm, hover)
	body = append(body, modalRow(form))
	if st.err != "" {
		body = append(body, modalRow("⚠ "+fitModalText(st.err, max(inner-2, 1))))
	}
	if sugg := m.saveSuggestions(); len(sugg) > 0 &&
		st.focus == saveFocusInput {
		for i, entry := range sugg {
			text := fitModalText(entry, max(inner-2, 1))
			mark := "  "
			if i == st.sugg.sel {
				mark = "› "
			}
			row := mark + text
			if i == st.sugg.sel {
				row += strings.Repeat(" ",
					max(inner-2-runewidth.StringWidth(text), 0))
			}
			body = append(body, modalRow(gramWrap(row, gramState{
				walk:  i == st.sugg.sel,
				hover: m.dlgOptHover == suggHoverKey(i),
			})))
		}
	}
	walk, def := st.button, -1
	if st.focus != saveFocusButtons {
		walk, def = -1, 0 // SAVE is the Enter default
	}
	b := st.buttons()
	return modalBoxButtonsState(inner, title, body, b[:],
		m.buttonState(walk, def))
}

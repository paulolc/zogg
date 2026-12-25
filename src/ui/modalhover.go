package ui

import "github.com/muesli/reflow/ansi"

// Dialog hover tracking (v2.16.5 ruling 7): mouse motion
// over a modal records the button/option/field under the
// pointer for hover-bold rendering, and clears every
// background hover so nothing stale paints behind the
// modal. Hover moves neither focus nor selection.

// modalHoverAt records pager-dialog hover at (x, y).
func (m *pagerModel) modalHoverAt(x, y int) {
	m.clearBackgroundHover()
	m.clearDialogHover()
	if m.help != nil || m.overlayImage >= 0 {
		return
	}
	var box []string
	var nButtons int
	opt := func(bodyRow, col, inner int) string { return "" }
	switch {
	case m.aboutDlg != nil:
		box, nButtons = m.aboutModal(), len(aboutButtons)
	case m.errDlg != nil:
		box, nButtons = m.errorModal(), len(errorButtons)
	case m.deleteNoteDlg != nil:
		box, nButtons = m.deleteNoteModal(), 2
	case m.notes.conflict != nil:
		box, nButtons = m.conflictModal(), 3
	case m.notes.reattach != nil:
		box, nButtons = m.reattachModal(), 2
	case m.annDlg != nil:
		d := m.annDlg
		box, nButtons = m.annotationModal(), len(d.buttons())
		if d.confirmDelete {
			nButtons = len(d.confirmButtons())
			break
		}
		inner := m.annDialogInner()
		lay := m.annDialogBody(inner)
		opt = func(bodyRow, col, _ int) string {
			switch {
			case bodyRow >= lay.editorFirst-2 &&
				bodyRow <= lay.editorFirst+lay.editorRows:
				return "field:expl"
			case bodyRow >= lay.hyperlinkRow &&
				bodyRow <= lay.hyperlinkRow+2:
				return "field:link"
			case lay.listFirst >= 0 &&
				bodyRow >= lay.listFirst &&
				bodyRow < lay.listFirst+lay.listCount:
				return suggHoverKey(lay.listOffset + bodyRow - lay.listFirst)
			case bodyRow >= lay.layerFirst &&
				bodyRow <= lay.layerFirst+2:
				return "field:layer"
			case bodyRow == lay.scopeRow:
				if col < inner/2 {
					return "scope:0"
				}
				return "scope:1"
			}
			return ""
		}
	case m.bookmarkDlg != nil:
		d := m.bookmarkDlg
		box, nButtons = m.bookmarkModal(), len(d.buttons())
		if d.confirmRemove {
			break
		}
		sugg := 0
		if d.mode == bmDlgAdd && d.focus == 1 {
			sugg = len(m.folderSuggestions())
		}
		opt = func(bodyRow, col, inner int) string {
			switch d.mode {
			case bmDlgNewFolder:
				if bodyRow <= 3 {
					return "field:0"
				}
			case bmDlgRename:
				if bodyRow <= 3 {
					return "field:0"
				}
				if bodyRow >= 4 && bodyRow <= 7 {
					return "field:1"
				}
			case bmDlgAdd:
				switch {
				case bodyRow <= 3:
					return "field:0"
				case bodyRow >= 4 && bodyRow <= 7:
					return "field:1"
				case sugg > 0 && bodyRow >= 8 &&
					bodyRow < 8+sugg:
					return suggHoverKey(bodyRow - 8)
				}
			}
			return ""
		}
	case m.siteSearchDlg != nil:
		d := m.siteSearchDlg
		box, nButtons = m.siteSearchModal(), 2
		pillRow := 1
		if d.form.Post {
			pillRow++
		}
		opt = func(bodyRow, col, inner int) string {
			if bodyRow >= pillRow && bodyRow <= pillRow+2 {
				return "field:0"
			}
			return ""
		}
	case m.saveAs != nil:
		st := m.saveAs
		box, nButtons = m.saveAsModal(), 2
		if st.overwrite {
			break
		}
		suggFirst := 4
		if st.err != "" {
			suggFirst++
		}
		sugg := 0
		if st.focus == saveFocusInput {
			sugg = len(m.saveSuggestions())
		}
		opt = func(bodyRow, col, inner int) string {
			switch {
			case bodyRow <= 2:
				return "field:0"
			case bodyRow == 3:
				if col < 20 {
					return "form:0"
				}
				return "form:1"
			case sugg > 0 && bodyRow >= suggFirst &&
				bodyRow < suggFirst+sugg:
				return suggHoverKey(bodyRow - suggFirst)
			}
			return ""
		}
	default:
		return
	}
	m.recordDialogHover(box, nButtons, x, y, opt)
}

// rootModalHoverAt records root-dialog (Exit/Open/Page
// Info) hover at (x, y).
func (m *model) rootModalHoverAt(x, y int) {
	m.pager.clearBackgroundHover()
	m.pager.clearDialogHover()
	var box []string
	var nButtons int
	opt := func(bodyRow, col, inner int) string { return "" }
	switch {
	case m.exitDlg:
		box = exitModal(m.common.width, m.exitButton,
			m.common.cfg.ShellMode)
		nButtons = len(exitButtonsFor(m.common.cfg.ShellMode))
	case m.openDlg != nil:
		st := m.openDlg
		box, nButtons = m.openDialogModal(), 2
		suggFirst := 3
		if st.err != "" {
			suggFirst++
		}
		sugg := 0
		if !st.dismissed {
			sugg = len(openSuggestions(m.common.cfg,
				st.baseDir, st.baseValue(),
				m.common.openHistory))
			if sugg > openCandidateRows {
				sugg = openCandidateRows
			}
		}
		opt = func(bodyRow, col, inner int) string {
			switch {
			case bodyRow <= 2:
				return "field:0"
			case sugg > 0 && bodyRow >= suggFirst &&
				bodyRow < suggFirst+sugg:
				return suggHoverKey(bodyRow - suggFirst)
			}
			return ""
		}
	case m.infoDlg != nil:
		st := m.infoDlg
		box, nButtons = m.pageInfoModal(), 1
		opt = func(bodyRow, col, inner int) string {
			if bodyRow == st.copyRow && st.copyValue != "" {
				return "copy"
			}
			return ""
		}
	default:
		return
	}
	m.pager.recordDialogHover(box, nButtons, x, y, opt)
}

// recordDialogHover maps a screen point to the dialog's
// button or option hover.
func (m *pagerModel) recordDialogHover(box []string, nButtons, x, y int,
	opt func(bodyRow, col, inner int) string) {
	if len(box) == 0 || m.common == nil {
		return
	}
	if i := dialogButtonAtN(box, m.common.width,
		m.common.height, x, y, nButtons); i >= 0 {
		m.dlgHoverPlus = i + 1
		return
	}
	ox, oy := dialogOrigin(box, m.common.width, m.common.height)
	inner := ansi.PrintableRuneWidth(box[0]) - 4
	bodyRow := y - oy - 2
	col := x - ox - 2
	if bodyRow < 0 || col < 0 || col >= inner {
		return
	}
	m.dlgOptHover = opt(bodyRow, col, inner)
}

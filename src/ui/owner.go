package ui

// Input ownership (v2.16.0, R1-R7): exactly one context owns
// input at any moment — the topmost on the explicit owner
// stack derived here from the model state. Routing consults
// the stack; a key the owner does not claim and has not
// delegated is inert. The binding table (bindings.go) is the
// single source for help and status hints.

type ownerKind int

const (
	ownerBody ownerKind = iota
	ownerBackForward
	ownerBreadcrumbs
	ownerDocnoteTitle
	ownerTOC
	ownerExplore
	ownerExploreFind
	ownerEditor
	ownerEditorPrompt
	ownerSearchInput
	ownerSitePanel
	ownerTooltip
	ownerImage
	ownerHelp
	ownerSaveAs
	ownerSiteSearchDlg
	ownerBookmarkDlg
	ownerAnnotationDlg
	ownerReattach
	ownerConflict
	ownerDeleteNote // Ctrl+Alt+D confirmation (R24)
	ownerOpen
	ownerPageInfo
	ownerExit
	ownerError
	ownerAbout
)

// modal reports whether the owner claims keyboard, mouse,
// wheel and paste, with everything behind it inert (R4).
func (o ownerKind) modal() bool {
	switch o {
	case ownerSaveAs, ownerSiteSearchDlg, ownerBookmarkDlg,
		ownerAnnotationDlg, ownerReattach, ownerConflict,
		ownerDeleteNote, ownerOpen, ownerPageInfo, ownerExit,
		ownerError, ownerAbout:
		return true
	}
	return false
}

// overlay reports a transient overlay owner (R4): claims
// keyboard/mouse/wheel while shown; q delegates to Exit.
func (o ownerKind) overlay() bool {
	return o == ownerImage || o == ownerTooltip || o == ownerHelp
}

// textOwner reports whether paste and printable keys belong
// to the owner as text (R1/R23).
func (o ownerKind) textOwner() bool {
	switch o {
	case ownerEditor, ownerEditorPrompt, ownerExploreFind,
		ownerSearchInput, ownerSitePanel, ownerSaveAs,
		ownerSiteSearchDlg, ownerBookmarkDlg,
		ownerAnnotationDlg, ownerOpen:
		return true
	}
	return false
}

// name is the status-bar owner name (R25).
func (o ownerKind) name() string {
	switch o {
	case ownerBody:
		return "BODY"
	case ownerBackForward:
		return "BACK/FORWARD"
	case ownerBreadcrumbs:
		return "BREADCRUMBS"
	case ownerDocnoteTitle:
		return "DOCNOTE"
	case ownerTOC:
		return "TOC"
	case ownerExplore, ownerExploreFind:
		return "EXPLORE"
	case ownerEditor, ownerEditorPrompt:
		return "EDITOR"
	case ownerSearchInput:
		return "SEARCH"
	case ownerSitePanel, ownerSiteSearchDlg:
		return "SITE SEARCH"
	case ownerTooltip:
		return "ANNOTATION"
	case ownerImage:
		return "IMAGE"
	case ownerHelp:
		return "HELP"
	case ownerSaveAs:
		return "SAVE AS"
	case ownerBookmarkDlg:
		return "BOOKMARK"
	case ownerAnnotationDlg:
		return "ANNOTATE"
	case ownerReattach:
		return "REATTACH"
	case ownerConflict:
		return "CONFLICT"
	case ownerDeleteNote:
		return "DELETE NOTE"
	case ownerOpen:
		return "OPEN"
	case ownerPageInfo:
		return "INFO"
	case ownerExit:
		return "EXIT"
	case ownerError:
		return "ERROR"
	case ownerAbout:
		return "ABOUT"
	}
	return "BODY"
}

// owners returns the input-owner stack, base first, topmost
// last, derived from the pager state (R1). Root dialogs
// (Exit/Open/Page Info) stack above this in model.owners.
func (m *pagerModel) owners() []ownerKind {
	base := ownerBody
	switch {
	case m.notesFocused():
		if m.notes.promptKind != notesPromptNone {
			base = ownerEditorPrompt
		} else {
			base = ownerEditor
		}
	case m.explore.find != nil:
		base = ownerExploreFind
	case m.search != nil && m.search.editing:
		base = ownerSearchInput
	case m.sitePanelEdit != nil:
		base = ownerSitePanel
	case m.navFocus == navFocusDocnoteTitle && m.notes.sidebar.open:
		base = ownerDocnoteTitle
	case m.navFocus == navFocusBreadcrumbs:
		base = ownerBreadcrumbs
	case m.navFocus == navFocusBack || m.navFocus == navFocusForward:
		base = ownerBackForward
	case m.navFocus == navFocusExplore && m.tocOpen():
		base = ownerExplore
	case (m.navFocus == navFocusContents) && m.tocOpen():
		base = ownerTOC
	}
	stack := []ownerKind{base}
	// Transient overlays above the document context.
	if m.ann.tipFocus != annCtlNone || m.ann.tipListOpen {
		stack = append(stack, ownerTooltip)
	}
	if m.overlayImage >= 0 {
		stack = append(stack, ownerImage)
	}
	if m.help != nil {
		stack = append(stack, ownerHelp)
	}
	// Modal dialogs, innermost last.
	if m.saveAs != nil {
		stack = append(stack, ownerSaveAs)
	}
	if m.siteSearchDlg != nil {
		stack = append(stack, ownerSiteSearchDlg)
	}
	if m.bookmarkDlg != nil {
		stack = append(stack, ownerBookmarkDlg)
	}
	if m.annDlg != nil {
		stack = append(stack, ownerAnnotationDlg)
	}
	if m.notes.reattach != nil {
		stack = append(stack, ownerReattach)
	}
	if m.notes.conflict != nil {
		stack = append(stack, ownerConflict)
	}
	if m.deleteNoteDlg != nil {
		stack = append(stack, ownerDeleteNote)
	}
	if m.errDlg != nil {
		stack = append(stack, ownerError)
	}
	if m.aboutDlg != nil {
		stack = append(stack, ownerAbout)
	}
	return stack
}

// owner is the topmost input owner of the pager.
func (m *pagerModel) owner() ownerKind {
	s := m.owners()
	return s[len(s)-1]
}

// owners returns the full stack including root dialogs.
func (m model) owners() []ownerKind {
	stack := m.pager.owners()
	if m.infoDlg != nil {
		stack = append(stack, ownerPageInfo)
	}
	if m.openDlg != nil {
		stack = append(stack, ownerOpen)
	}
	if m.exitDlg {
		stack = append(stack, ownerExit)
	}
	return stack
}

func (m model) owner() ownerKind {
	s := m.owners()
	return s[len(s)-1]
}

// escAction names what Esc does next in the current state
// (R15/R25), for the status bar.
func (m *pagerModel) escAction() string {
	return m.escActionFor(m.owner())
}

// escActionFor is escAction for an explicit owner: the root
// dialogs (Open/Page Info/Exit) stack above the pager, and
// the status bar must name their Esc, not the pager's.
func (m *pagerModel) escActionFor(owner ownerKind) string {
	switch owner {
	case ownerSaveAs, ownerSiteSearchDlg, ownerBookmarkDlg,
		ownerAnnotationDlg, ownerOpen, ownerPageInfo:
		return "Esc cancel"
	case ownerExit:
		return "Esc stay"
	case ownerReattach:
		return "Esc decline"
	case ownerConflict:
		return "Esc defer"
	case ownerDeleteNote, ownerError, ownerAbout:
		return "Esc close"
	case ownerImage:
		if m.overlayZoom {
			return "Esc frame"
		}
		return "Esc close"
	case ownerHelp, ownerTooltip:
		return "Esc close"
	case ownerExploreFind, ownerSearchInput, ownerSitePanel,
		ownerEditorPrompt:
		return "Esc cancel"
	case ownerEditor:
		if m.notes.vimMode != vimNormal && m.notesVimKeys() {
			return "Esc normal mode"
		}
		return "Esc leave editor to text"
	}
	// Document contexts: peel source, selection, search,
	// panels, Exit. Loading/status take Esc only when
	// nothing above is open (R15) — here the owner is a
	// document context, but a panel/source/search layer
	// still outranks them. A body text selection is the
	// innermost document layer (v2.16.1): Esc clears it
	// before any panel. Source view keeps its own
	// selection and its Esc exits the view first.
	switch {
	case m.sourceView:
		return "Esc rendered view"
	case m.tsel.active:
		return "Esc clear selection"
	case m.search != nil:
		return "Esc clear search"
	case m.notes.sidebar.open:
		return "Esc collapse docnote"
	case m.tocOpen():
		return "Esc collapse navbar"
	case m.loads().current() != nil:
		return "Esc cancel load"
	case m.state == pagerStateStatusMessage:
		return "Esc dismiss"
	}
	return "Esc exit dialog"
}

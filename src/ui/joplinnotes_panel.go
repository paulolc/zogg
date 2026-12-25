package ui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Notes-panel side of the Joplin backend (B34): async
// lookup (Joplin first, existing filesystem note second),
// debounced API autosave with a local outbox, and the
// reload/overwrite/keep-both conflict choice.

type joplinNoteLoadMsg struct {
	identity noteIdentity
	found    *joplinNoteFound
	err      error
}

type joplinNoteSaveMsg struct {
	identity noteIdentity
	saved    *joplinNoteFound
	sentBody string
	err      error
}

type joplinConflictState struct {
	remoteBody    string
	remoteUpdated int64
	remoteMeta    *zoggNoteMeta
	localBody     string
}

func (m *pagerModel) joplinNoteLoadCmd(id noteIdentity) tea.Cmd {
	cfg := m.common.cfg
	selfID := ""
	if m.currentDocument.joplinIsZoggNote {
		selfID = m.currentDocument.joplinID
	}
	return func() tea.Msg {
		client := newJoplinClient(cfg)
		if selfID != "" {
			note, err := client.note(context.Background(), selfID)
			if err != nil {
				return joplinNoteLoadMsg{identity: id, err: err}
			}
			meta, userBody := parseZoggNoteMetadata(note.Body)
			return joplinNoteLoadMsg{identity: id, found: &joplinNoteFound{
				noteID: note.ID, body: userBody, meta: meta,
				updated: note.updated(), exists: true,
			}}
		}
		found, err := findZoggNote(context.Background(), cfg, client, id)
		return joplinNoteLoadMsg{identity: id, found: found, err: err}
	}
}

func (m *pagerModel) onJoplinNoteLoad(msg joplinNoteLoadMsg) tea.Cmd {
	np := &m.notes
	if !np.hasIdentity || np.identity != msg.identity || np.backend != "joplin" {
		return nil
	}
	// A remembered docnote landing open over the text
	// while BREADCRUMBS or MAIN holds focus closes again
	// (v2.16.4); an explicit open while loading stands.
	defer func() {
		if np.explicitOpen {
			return
		}
		if o := m.owner(); o == ownerBody ||
			o == ownerBreadcrumbs {
			m.closeOverlappingPanels()
		}
	}()
	np.loading = false
	if (msg.err != nil || msg.found == nil || !msg.found.exists) &&
		!np.dirty && !m.currentDocument.joplinIsZoggNote {
		// Lookup order (B34): Joplin first, then an existing
		// filesystem note, which still opens/edits locally.
		if nd, err := loadNote(m.common.cfg, msg.identity, np.title); err == nil && nd.exists {
			np.backend = ""
			np.doc = nd
			np.ensureEditor()
			np.setEditorValue(nd.body, len([]rune(nd.body)))
			np.ensureCursorVisible(m)
			np.sidebar.open = np.rememberedOpen || np.explicitOpen
			np.saveState = ""
			np.geometryDirty = true
			if changed, _ := recordSourceVersion(m.common.cfg, nd, np.sourceBody, false); changed {
				_, _ = ensureSnapshot(m.common.cfg, nd, np.sourceBody)
				np.changed = true
				nd.meta.title = np.title
				_ = writeNoteFile(nd)
				_, _ = generateNotesIndex(m.common.cfg)
			}
			return nil
		}
	}
	if msg.err != nil {
		// Unreachable: an outbox draft, if any, is the
		// note; otherwise a new note will queue there.
		np.saveState = "error"
		if out := readJoplinOutbox(m.common.cfg, msg.identity); out != nil {
			np.doc.body = out.Body
			np.doc.exists = out.NoteID != ""
			np.joplinNoteID = out.NoteID
			np.ensureEditor()
			np.setEditorValue(out.Body, len([]rune(out.Body)))
			np.sidebar.open = np.rememberedOpen || np.explicitOpen
		}
		return nil
	}
	found := msg.found
	if found == nil {
		found = &joplinNoteFound{}
	}
	np.joplinNoteID = found.noteID
	np.joplinUpdated = found.updated
	np.joplinMeta = found.meta
	np.doc.exists = found.exists
	np.doc.body = found.body
	if found.meta != nil && found.meta.SourceHash != "" &&
		found.meta.SourceHash != np.docHash {
		np.changed = true
	}
	np.ensureEditor()
	np.setEditorValue(found.body, len([]rune(found.body)))
	np.ensureCursorVisible(m)
	// Back from a reference follow (B41) restores the
	// docnote cursor once its text has loaded.
	m.applyRefReturn()
	if found.exists {
		np.sidebar.open = np.rememberedOpen || np.explicitOpen
	} else if !np.explicitOpen {
		np.sidebar.open = false
		np.sidebar.focused = false
		np.editor.Blur()
	}
	np.geometryDirty = true
	// An outbox draft that differs from Joplin wins
	// locally and retries the save.
	if out := readJoplinOutbox(m.common.cfg, msg.identity); out != nil &&
		out.Body != found.body {
		np.doc.body = out.Body
		np.doc.exists = true
		np.setEditorValue(out.Body, len([]rune(out.Body)))
		np.dirty = true
		return m.flushNotes()
	}
	return nil
}

// flushJoplinNote writes the outbox synchronously, then
// saves through the API asynchronously.
func (m *pagerModel) flushJoplinNote() tea.Cmd {
	np := &m.notes
	body := np.editor.Value()
	if !np.doc.exists && strings.TrimSpace(body) == "" {
		np.dirty = false
		np.saveState = ""
		return nil
	}
	np.doc.body = body
	np.dirty = false
	np.saveState = "saving"
	_ = writeJoplinOutbox(m.common.cfg, joplinOutboxEntry{
		Kind: identityKindName(np.identity.kind), Source: np.identity.source,
		Title: np.title, Body: body, SourceBody: np.sourceBody,
		SourceHash: np.docHash, NoteID: np.joplinNoteID,
	})
	cfg := m.common.cfg
	req := joplinSaveRequest{
		identity: np.identity, title: np.title, userBody: body,
		sourceBody: np.sourceBody, sourceHash: np.docHash,
		noteID: np.joplinNoteID, expectedUpdate: np.joplinUpdated,
		meta: np.joplinMeta,
	}
	return func() tea.Msg {
		saved, err := saveZoggNote(context.Background(), cfg,
			newJoplinClient(cfg), req)
		return joplinNoteSaveMsg{
			identity: req.identity, saved: saved,
			sentBody: body, err: err,
		}
	}
}

func (m *pagerModel) onJoplinNoteSave(msg joplinNoteSaveMsg) tea.Cmd {
	np := &m.notes
	var conflict *joplinConflictError
	if errors.As(msg.err, &conflict) {
		if np.hasIdentity && np.identity == msg.identity {
			np.conflict = &joplinConflictState{
				remoteBody:    conflict.remoteBody,
				remoteUpdated: conflict.remoteUpdated,
				remoteMeta:    conflict.remoteMeta,
				localBody:     msg.sentBody,
			}
			np.conflictFocus = 2 // KEEP BOTH, loses nothing (R24)
			np.saveState = "error"
		}
		return nil
	}
	if msg.err != nil {
		if np.hasIdentity && np.identity == msg.identity {
			np.saveState = "error" // draft stays in the outbox
		}
		return nil
	}
	if !np.hasIdentity || np.identity != msg.identity {
		return nil
	}
	np.joplinNoteID = msg.saved.noteID
	np.joplinUpdated = msg.saved.updated
	np.joplinMeta = msg.saved.meta
	np.doc.exists = true
	np.saveState = "saved"
	if np.editor.Value() != msg.sentBody {
		// Typed during the save: save again.
		np.dirty = true
		return m.scheduleNotesSave()
	}
	return nil
}

func (m *pagerModel) conflictModal() []string {
	inner := modalInnerWidth(m.common.width, 64, "NOTE CONFLICT")
	body := []modalRow{
		modalRow("This zogg note changed in Joplin since it"),
		modalRow("was loaded. Autosave stopped; nothing was"),
		modalRow("overwritten. Your text is in the local outbox."),
		modalRow(""),
		modalRow("RELOAD discards your local text."),
		modalRow("OVERWRITE discards the Joplin change."),
		modalRow("KEEP BOTH keeps both."),
	}
	return modalBoxButtonsState(inner, "Note conflict", body,
		[]dialogButton{{label: "RELOAD"}, {label: "OVERWRITE"}, {label: "KEEP BOTH"}},
		m.buttonState(m.notes.conflictFocus, -1))
}

func (m *pagerModel) conflictKey(msg tea.KeyPressMsg) tea.Cmd {
	np := &m.notes
	switch msg.String() {
	case "left", "shift+tab":
		np.conflictFocus = (np.conflictFocus + 2) % 3
	case "right", "tab":
		np.conflictFocus = (np.conflictFocus + 1) % 3
	case "enter", " ":
		return m.resolveConflict(np.conflictFocus)
	case "r", "alt+r":
		return m.resolveConflict(0)
	case "o", "alt+o":
		return m.resolveConflict(1)
	case "k", "alt+k":
		return m.resolveConflict(2)
	case keyEsc:
		// R24: Esc defers — never RELOAD. Outbox and
		// remote preserved; dialog returns on next save.
		np.conflictDeferred = np.conflict
		np.conflict = nil
		return m.showStatusMessage(pagerStatusMessage{
			"Note conflict pending — dialog returns on next save", true})
	}
	return nil
}

func (m *pagerModel) resolveConflict(choice int) tea.Cmd {
	np := &m.notes
	conflict := np.conflict
	np.conflict = nil
	if conflict == nil {
		return nil
	}
	switch choice {
	case 0: // reload
		clearJoplinOutbox(m.common.cfg, np.identity)
		np.joplinUpdated = conflict.remoteUpdated
		np.joplinMeta = conflict.remoteMeta
		np.doc.body = conflict.remoteBody
		np.doc.exists = true
		np.ensureEditor()
		np.resetEditorState()
		np.setEditorValue(conflict.remoteBody, len([]rune(conflict.remoteBody)))
		np.dirty = false
		np.saveState = "saved"
		return nil
	case 1: // overwrite
		np.joplinUpdated = conflict.remoteUpdated
		np.dirty = true
		return m.flushNotes()
	default: // keep both: local text becomes a copy note,
		// the panel reloads the remote note.
		cfg := m.common.cfg
		identity := np.identity
		title := np.title + " (local copy)"
		localBody := conflict.localBody
		sourceBody, sourceHash := np.sourceBody, np.docHash
		np.joplinUpdated = conflict.remoteUpdated
		np.joplinMeta = conflict.remoteMeta
		np.doc.body = conflict.remoteBody
		np.setEditorValue(conflict.remoteBody, len([]rune(conflict.remoteBody)))
		np.dirty = false
		np.saveState = "saved"
		return func() tea.Msg {
			client := newJoplinClient(cfg)
			folderID, err := ensureZoggNotesFolder(context.Background(), client)
			if err != nil {
				return errMsg{err: err}
			}
			meta := &zoggNoteMeta{
				Version: 1, Kind: identityKindName(identity.kind),
				Source:     identity.source + "#local-copy",
				SourceHash: sourceHash,
			}
			_ = sourceBody
			note, err := client.createNote(context.Background(), title,
				formatZoggNoteBody(localBody, meta), folderID, "")
			if err != nil {
				return errMsg{err: err}
			}
			if tagID, err := ensureZoggTag(context.Background(), client); err == nil {
				_ = client.tagNote(context.Background(), tagID, note.ID)
			}
			clearJoplinOutbox(cfg, identity)
			return nil
		}
	}
}

// deleteNoteDialog is the Ctrl+Alt+D confirmation (R24):
// names the note, CANCEL default, trashes not deletes.
type deleteNoteDialog struct{ focus int } // 0 DELETE, 1 CANCEL

func (m *pagerModel) deleteNoteModal() []string {
	inner := modalInnerWidth(m.common.width, 56, "DELETE NOTE")
	body := []modalRow{
		modalRow("Delete the Joplin zogg note for"),
		modalRow(fitModalText(m.notes.title, inner) + "?"),
		modalRow("It moves to Joplin trash, not permanent deletion."),
	}
	return modalBoxButtonsState(inner, "Delete note", body,
		[]dialogButton{{label: "DELETE"}, {label: "CANCEL"}},
		m.buttonState(m.deleteNoteDlg.focus, -1))
}

func (m *pagerModel) deleteNoteKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.deleteNoteDlg
	switch msg.String() {
	case keyEsc, "c", "alt+c":
		m.deleteNoteDlg = nil
	case "left", "right", "tab", "shift+tab":
		d.focus = 1 - d.focus
	case "d", "alt+d":
		m.deleteNoteDlg = nil
		return m.deleteCurrentJoplinNote()
	case "enter", " ":
		m.deleteNoteDlg = nil
		if d.focus == 0 {
			return m.deleteCurrentJoplinNote()
		}
	}
	return nil
}

func (m *pagerModel) deleteNoteClick(x, y int) tea.Cmd {
	box := m.deleteNoteModal()
	if i := dialogButtonAt(box, m.common.width, m.common.height, x, y); i >= 0 {
		m.deleteNoteDlg = nil
		if i == 0 {
			return m.deleteCurrentJoplinNote()
		}
	}
	return nil
}

// confirmDeleteJoplinNote opens the R24 confirmation.
func (m *pagerModel) confirmDeleteJoplinNote() tea.Cmd {
	if m.notes.backend != "joplin" || m.notes.joplinNoteID == "" {
		return m.showStatusMessage(pagerStatusMessage{
			"No Joplin zogg note to delete", true})
	}
	m.deleteNoteDlg = &deleteNoteDialog{focus: 1}
	return nil
}

// deleteCurrentJoplinNote is the explicit deletion: the
// Joplin note moves to trash; clearing text alone leaves
// an empty note (B34 item 18).
func (m *pagerModel) deleteCurrentJoplinNote() tea.Cmd {
	np := &m.notes
	if np.backend != "joplin" || np.joplinNoteID == "" {
		return m.showStatusMessage(pagerStatusMessage{
			"No Joplin zogg note to delete", true})
	}
	cfg := m.common.cfg
	id := np.joplinNoteID
	identity := np.identity
	np.joplinNoteID = ""
	np.joplinUpdated = 0
	np.joplinMeta = nil
	np.doc.exists = false
	np.doc.body = ""
	np.setEditorValue("", 0)
	np.dirty = false
	np.saveState = ""
	clearJoplinOutbox(cfg, identity)
	cache := loadJoplinCache(cfg)
	delete(cache, identityKey(identity))
	saveJoplinCache(cfg, cache)
	return func() tea.Msg {
		err := newJoplinClient(cfg).trashNote(context.Background(), id)
		if err != nil {
			return errMsg{err: err}
		}
		return nil
	}
}

func (m *pagerModel) conflictClick(x, y int) tea.Cmd {
	box := m.conflictModal()
	if i := dialogButtonAtN(box, m.common.width, m.common.height, x, y, 3); i >= 0 {
		return m.resolveConflict(i)
	}
	return nil
}

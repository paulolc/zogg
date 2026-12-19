package ui

import (
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Atomic passage references and the Info panel in the
// docnote editor (v2.13.1, Paulo's readings Dec 19,
// 2026). A stored reference line is never edited as
// text: it always renders as its ¶ hyperlink label, the
// cursor reaching it selects the whole link, it behaves
// as one character, and only Backspace/Delete remove it.
// The Info panel is a generated, non-editable collapsible
// unit at the beginning of the docnote, not stored in
// the note text. The buffer stays the stored form; this
// file is the display/cursor mapping over it.

// editorAtom is one stored reference line in the buffer:
// raw rune range [start, end) excluding the newline.
type editorAtom struct {
	start, end int
	ref        docRef
}

// editorAtoms parses the buffer's own-line references.
// Hand-typed, malformed or non-own-line forms stay plain
// text: only the exact stored form is an atom.
func editorAtoms(value string) []editorAtom {
	var atoms []editorAtom
	pos := 0
	for _, line := range strings.Split(value, "\n") {
		if ref, ok := parseDocRefLine(line); ok {
			atoms = append(atoms, editorAtom{
				start: pos, end: pos + len([]rune(line)), ref: ref,
			})
		}
		pos += len([]rune(line)) + 1
	}
	return atoms
}

// atomAt returns the atom whose line contains offset
// (start <= offset <= end), if any.
func atomAt(atoms []editorAtom, offset int) (editorAtom, bool) {
	for _, a := range atoms {
		if offset >= a.start && offset <= a.end {
			return a, true
		}
	}
	return editorAtom{}, false
}

// snapAtomCursor keeps the cursor out of an atom's
// interior: landing on an atom from above/left selects
// it (cursor at its start); moving right/down past it
// lands after it. The position after an atom is the
// next line's start.
func snapAtomCursor(value string, to, dir int) int {
	runes := []rune(value)
	to = clampOffset(to, len(runes))
	for _, a := range editorAtoms(value) {
		if to > a.start && to <= a.end {
			if dir > 0 {
				return clampOffset(a.end+1, len(runes))
			}
			return a.start
		}
	}
	return to
}

// expandAtomRange widens a deletion/selection range so
// every atom it touches is included whole, with its
// line's newline where the range covers the line.
func expandAtomRange(value string, start, end int) (int, int) {
	runes := []rune(value)
	start = clampOffset(start, len(runes))
	end = clampOffset(end, len(runes))
	if start > end {
		start, end = end, start
	}
	for _, a := range editorAtoms(value) {
		if end <= a.start || start > a.end {
			continue
		}
		// Touched: include the whole atom. A range that
		// ends exactly at the atom start does not touch
		// it (handled above); a range starting at the
		// atom end (the newline) deletes the atom too,
		// since joining lines would corrupt it.
		start = min(start, a.start)
		end = max(end, a.end)
		if end < len(runes) && runes[end] == '\n' &&
			(start == a.start || end > a.end) {
			end++
		}
	}
	return start, end
}

// atomSelected reports the atom under the cursor in its
// selected state (cursor at its start, no selection).
func (np *notesPanel) atomSelected() (editorAtom, bool) {
	if np.selActive || np.infoSelected {
		return editorAtom{}, false
	}
	for _, a := range editorAtoms(np.editor.Value()) {
		if np.cursor == a.start {
			return a, true
		}
	}
	return editorAtom{}, false
}

// deleteAtom removes one atom's whole line as one undo
// step, cursor landing where the line was.
func (m *pagerModel) deleteAtom(a editorAtom) tea.Cmd {
	np := &m.notes
	runes := np.editorRunes()
	start, end := a.start, a.end
	if end < len(runes) && runes[end] == '\n' {
		end++
	} else if start > 0 && runes[start-1] == '\n' {
		start--
	}
	np.selActive = false
	return m.notesMutate(string(runes[:start])+string(runes[end:]),
		start, false, 0)
}

// --- Info panel ---

// docnoteInfo is the generated Info panel content.
type docnoteInfo struct {
	document string
	hash     string
	created  string
	updated  string
	location string
}

func formatInfoTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2006-01-02 15:04")
}

// docnoteInfoFields resolves the five Info fields from
// metadata for both backends.
func (m *pagerModel) docnoteInfoFields() docnoteInfo {
	np := &m.notes
	info := docnoteInfo{document: np.identity.source}
	hash := strings.TrimPrefix(np.docHash, "sha256:")
	if np.backend == "joplin" {
		if np.joplinMeta != nil {
			if np.joplinMeta.SourceHash != "" {
				hash = strings.TrimPrefix(np.joplinMeta.SourceHash, "sha256:")
			}
			info.created = formatInfoTime(parseNoteTime(np.joplinMeta.Created))
			info.updated = formatInfoTime(parseNoteTime(np.joplinMeta.Updated))
		}
		if np.joplinUpdated > 0 {
			info.updated = formatInfoTime(time.UnixMilli(np.joplinUpdated))
		}
		if np.joplinNoteID != "" {
			info.location = "joplin://note/" + np.joplinNoteID
		} else {
			info.location = "Joplin Zogg/Notes (not yet created)"
		}
	} else if np.doc != nil {
		if np.doc.meta.sourceHash != "" {
			hash = strings.TrimPrefix(np.doc.meta.sourceHash, "sha256:")
		}
		info.created = formatInfoTime(np.doc.meta.created)
		info.updated = formatInfoTime(np.doc.meta.updated)
		info.location = np.doc.path
	}
	if info.created == "" {
		info.created = "—"
	}
	if info.updated == "" {
		info.updated = "—"
	}
	info.hash = hash
	return info
}

// infoLines is the Info panel's display lines: the
// collapsible header, plus the five fields expanded.
func (m *pagerModel) infoLines() []string {
	if !m.notes.infoExpanded {
		return []string{"▸ Info"}
	}
	info := m.docnoteInfoFields()
	return []string{
		"▾ Info",
		"  Document: " + info.document,
		"  Hash: " + info.hash,
		"  Created: " + info.created,
		"  Updated: " + info.updated,
		"  Location: " + info.location,
	}
}

// --- display rows ---

// editorRow is one wrapped display row of the panel:
// Info rows, atom label rows, or buffer text rows.
// rawStart maps the row back to the buffer; atomIdx is
// the atom index or -1; info marks Info panel rows.
type editorRow struct {
	text     string
	rawStart int
	atomIdx  int
	info     bool
}

// editorRows builds the panel's display rows at width:
// Info panel first, then the buffer with reference lines
// as their ¶ labels (always, focused or not).
func (m *pagerModel) editorRows(width int) []editorRow {
	np := &m.notes
	var rows []editorRow
	for _, line := range m.infoLines() {
		for _, seg := range wrapDisplayLine(line, width) {
			rows = append(rows, editorRow{text: seg, atomIdx: -1, info: true})
		}
	}
	value := np.editor.Value()
	if value == "" {
		return append(rows, editorRow{text: "Notes…", atomIdx: -1})
	}
	atoms := editorAtoms(value)
	atomByLine := map[int]int{}
	{
		pos := 0
		for i, line := range strings.Split(value, "\n") {
			for ai, a := range atoms {
				if a.start == pos {
					atomByLine[i] = ai
				}
			}
			pos += len([]rune(line)) + 1
		}
	}
	pos := 0
	for li, line := range strings.Split(value, "\n") {
		if ai, ok := atomByLine[li]; ok {
			label := m.docRefLabel(atoms[ai].ref)
			for _, seg := range wrapDisplayLine(label, width) {
				rows = append(rows, editorRow{
					text: seg, rawStart: atoms[ai].start, atomIdx: ai,
				})
			}
		} else {
			runes := []rune(line)
			start := 0
			for {
				seg := notesWrapSegment(runes[start:], width)
				rows = append(rows, editorRow{
					text: string(seg), rawStart: pos + start, atomIdx: -1,
				})
				start += len(seg)
				if start >= len(runes) {
					break
				}
			}
		}
		pos += len([]rune(line)) + 1
	}
	return rows
}

// wrapDisplayLine wraps a generated display line (Info
// field, atom label) at width cells.
func wrapDisplayLine(line string, width int) []string {
	runes := []rune(line)
	var out []string
	start := 0
	for {
		seg := notesWrapSegment(runes[start:], width)
		out = append(out, string(seg))
		start += len(seg)
		if start >= len(runes) {
			break
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// cursorRowCol maps the cursor to its display row/column.
func (np *notesPanel) cursorRowCol(m *pagerModel) (row, col int) {
	inner := max(m.notesPanelWidth()-4, 1)
	rows := m.editorRows(inner)
	if np.infoSelected {
		return 0, 0
	}
	atoms := editorAtoms(np.editor.Value())
	atomIdx := -1
	for i, a := range atoms {
		if np.cursor >= a.start && np.cursor <= a.end {
			atomIdx = i
		}
	}
	for i, r := range rows {
		if r.info {
			continue
		}
		if atomIdx >= 0 {
			if r.atomIdx == atomIdx {
				return i, 0
			}
			continue
		}
		if r.atomIdx >= 0 {
			continue
		}
		end := r.rawStart + len([]rune(r.text))
		if np.cursor < end {
			return i, runewidth.StringWidth(
				string([]rune(r.text)[:clampOffset(np.cursor-r.rawStart, len([]rune(r.text)))]))
		}
		if np.cursor == end {
			// Wrap boundary: next row of the same line,
			// else end of this row.
			if i+1 < len(rows) && !rows[i+1].info &&
				rows[i+1].atomIdx < 0 && rows[i+1].rawStart == end {
				continue
			}
			return i, runewidth.StringWidth(r.text)
		}
	}
	if len(rows) > 0 {
		return len(rows) - 1, 0
	}
	return 0, 0
}

// offsetAtRowCol maps a display row/column to a buffer
// offset; info=true when the row is the Info panel.
func (np *notesPanel) offsetAtRowCol(m *pagerModel, row, col int) (offset int, info bool) {
	inner := max(m.notesPanelWidth()-4, 1)
	rows := m.editorRows(inner)
	if len(rows) == 0 {
		return 0, false
	}
	row = clampOffset(row, len(rows)-1)
	r := rows[row]
	if r.info {
		return 0, true
	}
	if r.atomIdx >= 0 {
		return r.rawStart, false
	}
	off := r.rawStart
	cells := 0
	for _, ch := range r.text {
		if cells >= col {
			break
		}
		cells += max(runewidth.RuneWidth(ch), 1)
		off++
	}
	return off, false
}

// --- insertion above the cursor line ---

// insertRefAboveCursorLine pastes a reference on a new
// line immediately before the cursor's line, as its own
// undo step, ensuring the pinned snapshot. The cursor
// stays with its line, now below the reference.
func (m *pagerModel) insertRefAboveCursorLine(pending *pendingDocRef) tea.Cmd {
	np := &m.notes
	if np.backend != "joplin" && np.doc != nil {
		_, _ = ensureSnapshot(m.common.cfg, np.doc, pending.sourceBody)
	}
	m.seedDocRefSnapshot(pending.ref.hash, pending.sourceBody,
		pending.identity, np.title)
	runes := np.editorRunes()
	lineStart := lineStartOffset(runes, np.cursor)
	insert := pending.ref.raw + "\n"
	np.selActive = false
	np.infoSelected = false
	cmd := m.notesMutate(
		string(runes[:lineStart])+insert+string(runes[lineStart:]),
		np.cursor+len([]rune(insert)), false, 0)
	if np.backend == "joplin" {
		if flush := m.flushNotes(); flush != nil {
			return tea.Batch(cmd, flush)
		}
	}
	return cmd
}

// insertPendingDocRef consumes the pending reference at
// the moment writing first starts (v2.13.1 placement:
// above the cursor line).
func (m *pagerModel) insertPendingDocRef() tea.Cmd {
	np := &m.notes
	pending := np.pendingRef
	if pending == nil {
		return nil
	}
	np.pendingRef = nil
	cmd := m.insertRefAboveCursorLine(pending)
	m.clearTextSelection()
	return cmd
}

// insertSelectedDocRef is Alt+R: insert the currently
// selected passage's reference above the cursor line,
// whenever pressed in the editor — mid-writing, panel
// already open, selection made after opening included.
func (m *pagerModel) insertSelectedDocRef() tea.Cmd {
	np := &m.notes
	if np.pendingRef != nil {
		return m.insertPendingDocRef()
	}
	if !m.setPendingDocRef() {
		return m.showStatusMessage(pagerStatusMessage{
			"No passage selected in the document", true})
	}
	return m.insertPendingDocRef()
}

// armPendingFromSelection arms the pending reference
// from the current body selection if one exists. Called
// on every entry into the editor (m, strip click, click
// straight into the editor) so mid-task sequences work.
func (m *pagerModel) armPendingFromSelection() tea.Cmd {
	if !m.tsel.active || m.notes.pendingRef != nil {
		return nil
	}
	if !m.setPendingDocRef() {
		return m.showStatusMessage(pagerStatusMessage{
			"Selection could not be located in the document text", true})
	}
	return nil
}

// --- atom focus side effect ---

// focusAtomIfSelected scrolls the body passage to the
// middle and highlights it when the cursor has landed on
// an atom; a broken atom shows its reason, no scroll.
// Returns a command only when a status message is needed.
func (m *pagerModel) focusAtomIfSelected() tea.Cmd {
	np := &m.notes
	a, ok := np.atomSelected()
	if !ok || !np.sidebar.focused {
		return nil
	}
	res := m.resolveDocRef(a.ref)
	if res.broken != "" {
		np.editorMsg = "broken: " + res.broken
		return nil
	}
	// Same associated document: highlight in the showing
	// body, finding the passage in its current text.
	if res.entry != nil && res.entry.hasIdentity &&
		np.hasIdentity && res.entry.identity == np.identity {
		plain := extractPlainText(np.sourceBody)
		if start, end, found := findFragment(plain, a.ref); found {
			srcLo, srcHi := plain.srcLineRange(start, end)
			m.applyRefHighlight(refHighlightState{
				hash: a.ref.hash, srcLo: srcLo, srcHi: srcHi,
			})
			return nil
		}
		np.editorMsg = "passage not in current document — Enter opens the snapshot"
		return nil
	}
	np.editorMsg = "¶ " + a.ref.openingWords() + " — Enter follows"
	return nil
}

// docnoteDirPath is the bottom-bar path: the docnote's
// containing directory on filesystem, notebook plus note
// ID on Joplin. No title, no "NOTE".
func (m *pagerModel) docnoteDirPath() string {
	np := &m.notes
	if np.backend == "joplin" {
		if np.joplinNoteID != "" {
			return "Zogg/Notes/" + np.joplinNoteID
		}
		return "Zogg/Notes"
	}
	if np.doc != nil && np.doc.dir != "" {
		return np.doc.dir + string(filepath.Separator)
	}
	return ""
}

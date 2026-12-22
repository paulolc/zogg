package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/paulolc/zogg/src/utils"
)

// Passage references (design B46, v2.15.0): explicit
// creation only. Ctrl+r writes (focus to the note),
// Ctrl+R collects (focus stays/returns to the text).
// Identity is a hypothes.is annotation URL; the inserted
// form is quote + descriptive citation hyperlink, after
// the end of the note cursor's line. Existing B41
// references are untouched: they keep rendering and
// following as before; only their creation machinery
// (pending reference, Alt+R, insert-on-first-write) is
// gone.

// hypDocumentURI is the current document's identity for
// hypothes.is: final URL, absolute file path, or
// joplin://note/<id>. ok=false for piped input.
func (m *pagerModel) hypDocumentURI() (string, bool) {
	if m.currentDocument.joplinID != "" &&
		!strings.HasPrefix(m.currentDocument.localPath, "joplin://resource/") {
		return joplinNoteURI(m.currentDocument.joplinID), true
	}
	if m.remoteBase != "" {
		src, _ := splitFragment(m.remoteBase)
		return src, true
	}
	p := m.currentDocument.localPath
	if p == "" {
		return "", false
	}
	if isRemoteURL(p) {
		src, _ := splitFragment(p)
		return src, true
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	return filepath.Clean(abs), true
}

// hypEnabled reports whether hypothes.is work may run:
// token configured and not the anonymous shell.
func (m *pagerModel) hypEnabled() bool {
	return m.common.cfg.notesEnabled() &&
		newHypClient(m.common.cfg).configured()
}

// selectionCapture is a body selection mapped to the
// document's plain layer: exact quote with context and
// position, the selector material for B46/B29.
type selectionCapture struct {
	quote, prefix, suffix string
	posStart, posEnd      int
}

// captureSelection maps the current text selection to a
// plain range of the current document.
func (m *pagerModel) captureSelection() (selectionCapture, bool) {
	if !m.tsel.active {
		return selectionCapture{}, false
	}
	body := string(utils.RemoveFrontmatter([]byte(m.currentDocument.Body)))
	plain := extractPlainText(body)
	start, end, ok := m.selectionPlainRange(plain)
	if !ok || end <= start {
		return selectionCapture{}, false
	}
	runes := plain.runes
	quote := strings.TrimSpace(string(runes[start:end]))
	if quote == "" {
		return selectionCapture{}, false
	}
	pfxStart := max(start-32, 0)
	sfxEnd := min(end+32, len(runes))
	return selectionCapture{
		quote:    quote,
		prefix:   string(runes[pfxStart:start]),
		suffix:   string(runes[end:sfxEnd]),
		posStart: start, posEnd: end,
	}, true
}

var frontmatterAuthorRe = regexp.MustCompile(
	`(?im)^(author|byline)\s*:\s*["']?([^"'\n]+)["']?\s*$`)

// documentAuthor reads author/byline from frontmatter
// when present; never inferred otherwise (B46).
func (m *pagerModel) documentAuthor() string {
	body := m.currentDocument.Body
	if !strings.HasPrefix(body, "---") {
		return ""
	}
	end := strings.Index(body[3:], "\n---")
	if end < 0 {
		return ""
	}
	if mm := frontmatterAuthorRe.FindStringSubmatch(body[:3+end]); mm != nil {
		return strings.TrimSpace(mm[2])
	}
	return ""
}

// isCollectKey reports Ctrl+R as distinct from Ctrl+r
// when the terminal sends it distinctly: ctrl+shift+r,
// or a ctrl+shift+r modifier combination. Terminals that
// send plain ctrl+r for both get write mode; that arrival
// cannot be verified from here (Paulo's Windows Terminal
// is verification of record).
func isCollectKey(msg tea.KeyPressMsg) bool {
	if msg.String() == "ctrl+shift+r" {
		return true
	}
	return (msg.Code == 'r' || msg.Code == 'R') &&
		msg.Mod&tea.ModCtrl != 0 && msg.Mod&tea.ModShift != 0
}

// refCreatedMsg carries a reference creation's outcome.
type refCreatedMsg struct {
	form    string
	collect bool
	queued  bool
	pending int
	err     error
}

// createReference is Ctrl+r (collect=false, writes) and
// Ctrl+R (collect=true, collects). No selection, no
// token, or the anonymous shell: status, nothing created.
func (m *pagerModel) createReference(collect bool) tea.Cmd {
	if !m.common.cfg.notesEnabled() {
		return m.showStatusMessage(pagerStatusMessage{
			"References are disabled in the anonymous shell account", true})
	}
	if !m.tsel.active {
		return m.showStatusMessage(pagerStatusMessage{
			"Select a passage first — Ctrl+r references the selection", true})
	}
	cfg := m.common.cfg
	client := newHypClient(cfg)
	if !client.configured() {
		return m.showStatusMessage(pagerStatusMessage{
			"No hypothes.is token: set hypothesis_token_file in the config", true})
	}
	if !m.notes.hasIdentity {
		return m.showStatusMessage(pagerStatusMessage{
			"No docnote for this document to insert the reference into", true})
	}
	uri, ok := m.hypDocumentURI()
	if !ok {
		return m.showStatusMessage(pagerStatusMessage{
			"No document identity to reference (piped input)", true})
	}
	cap, ok := m.captureSelection()
	if !ok {
		return m.showStatusMessage(pagerStatusMessage{
			"Selection could not be located in the document text", true})
	}
	title := documentTitle(m.currentDocument)
	author := m.documentAuthor()
	citation := descriptiveCitation(author, title, cap.quote)
	private := cfg.HypothesisForcePrivate || !isRemoteURL(uri)
	return func() tea.Msg {
		ctx := context.Background()
		// Dedup: same document + exact quote + context
		// reuses the existing annotation (B46).
		if existing, err := client.search(ctx, uri, hypTagReference); err == nil {
			for _, a := range existing {
				if q, ok := a.quoteSelector(); ok &&
					q.Exact == cap.quote && q.Prefix == cap.prefix && q.Suffix == cap.suffix {
					return refCreatedMsg{
						form:    referenceForm(cap.quote, citation, a.ID),
						collect: collect, pending: hypPendingCount(cfg)}
				}
			}
		}
		body := citation + "\n\n> " + strings.ReplaceAll(cap.quote, "\n", "\n> ") +
			"\n\n" + uri
		p, err := client.payload(ctx, uri, body, []string{hypTagReference},
			cap.quote, cap.prefix, cap.suffix, cap.posStart, cap.posEnd, private)
		if err != nil {
			return refCreatedMsg{collect: collect, err: err}
		}
		res, err := client.createWithReserve(ctx, cfg, p)
		if err != nil {
			return refCreatedMsg{collect: collect, err: err}
		}
		return refCreatedMsg{
			form:    referenceForm(cap.quote, citation, res.ID),
			collect: collect, queued: res.Queued,
			pending: hypPendingCount(cfg)}
	}
}

// onRefCreated inserts the reference after the end of
// the note cursor's line (line never split) and moves
// focus per write/collect.
func (m *pagerModel) onRefCreated(msg refCreatedMsg) tea.Cmd {
	if msg.err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			"Reference failed: " + msg.err.Error(), true})
	}
	np := &m.notes
	np.ensureEditor()
	runes := np.editorRunes()
	end := lineEndOffset(runes, np.cursor)
	insert := "\n\n" + msg.form + "\n"
	if strings.TrimSpace(string(runes)) == "" {
		insert = msg.form + "\n"
		end = len(runes)
	}
	cursor := end + len([]rune(insert))
	cmd := m.notesMutate(string(runes[:end])+insert+string(runes[end:]),
		cursor, false, 0)
	flush := m.flushNotes()
	status := "Reference inserted in the note"
	if msg.queued {
		status = fmt.Sprintf(
			"Reference inserted (offline reserve; %d PATCH pending)", msg.pending)
	}
	if msg.collect {
		// Focus returns/stays in the text; a closed
		// panel stays closed (B46).
		var fit tea.Cmd
		if np.sidebar.focused {
			fit = m.focusBody()
		}
		return tea.Batch(cmd, flush, fit,
			m.showStatusMessage(pagerStatusMessage{status, false}))
	}
	// Write mode: focus to the note, cursor after the
	// reference; a closed panel opens.
	open := m.openNotesPanel()
	np.cursor = cursor
	np.ensureCursorVisible(m)
	return tea.Batch(cmd, flush, open,
		m.showStatusMessage(pagerStatusMessage{status, false}))
}

// --- following a hypothes.is reference ---

type hypFollowMsg struct {
	id  string
	ann hypAnnotation
	err error
}

// followHypReference fetches the annotation behind a
// hyp.is link and resolves it (B46).
func (m *pagerModel) followHypReference(id string) tea.Cmd {
	cfg := m.common.cfg
	client := newHypClient(cfg)
	if !client.configured() {
		return m.showStatusMessage(pagerStatusMessage{
			"No hypothes.is token: set hypothesis_token_file in the config", true})
	}
	return func() tea.Msg {
		ann, err := client.get(context.Background(), id)
		return hypFollowMsg{id: id, ann: ann, err: err}
	}
}

// onHypFollow opens the annotation's document and
// highlights the passage mid-screen; a vanished target
// opens the citation+quote card instead.
func (m *pagerModel) onHypFollow(msg hypFollowMsg) tea.Cmd {
	if msg.err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			"Reference unavailable: " + msg.err.Error(), true})
	}
	ann := msg.ann
	quote, _ := ann.quoteSelector()
	uri := ann.URI
	// Already in the target document: highlight in place.
	if cur, ok := m.hypDocumentURI(); ok && cur == uri {
		return m.highlightHypQuote(quote)
	}
	hl := refHighlightState{
		passage: normalisePlain(quote.Exact),
		prefix:  quote.Prefix, suffix: quote.Suffix,
	}
	m.pendingRefFollow = &pendingRefFollow{targetPath: uri, highlight: hl}
	switch {
	case isRemoteURL(uri):
		return m.openRemoteCmd(uri, false)
	case isJoplinURI(uri):
		if id, ok := parseJoplinNoteURI(uri); ok {
			return m.openJoplinCmd(id, "")
		}
	default:
		if m.common.cfg.servedPath(uri) {
			return m.openFileCmd(uri, filepath.Base(uri))
		}
	}
	// Moved/vanished: citation+quote card (B46).
	m.pendingRefFollow = nil
	return m.openHypCard(ann)
}

// highlightHypQuote anchors exact quote, then context,
// then position, in the current document; inexact or
// orphaned is stated in the status.
func (m *pagerModel) highlightHypQuote(quote hypSelector) tea.Cmd {
	hl := refHighlightState{
		passage: normalisePlain(quote.Exact),
		prefix:  quote.Prefix, suffix: quote.Suffix,
	}
	hl.spans = m.computeRefSpans(&hl)
	if len(hl.spans) == 0 {
		return m.showStatusMessage(pagerStatusMessage{
			"Reference orphaned: passage not found in this document", true})
	}
	m.applyRefHighlight(hl)
	return m.showStatusMessage(pagerStatusMessage{
		"Reference passage highlighted", false})
}

// openHypCard shows the citation+quote card for a
// reference whose document moved or vanished.
func (m *pagerModel) openHypCard(ann hypAnnotation) tea.Cmd {
	quote, _ := ann.quoteSelector()
	body := "# Reference\n\n" + ann.Text +
		"\n\nOriginal document: " + ann.URI +
		"\n\nPassage: “" + quote.Exact + "”\n"
	md := markdown{Body: body, Note: "reference.md"}
	return func() tea.Msg { return openDocMsg{md: md} }
}

var hypMdLinkRe = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)

// hypLinkAtCursor returns the hypothes.is annotation ID
// when the editor cursor sits inside a Markdown link to
// hyp.is/hypothes.is on its line.
func hypLinkAtCursor(value string, cursor int) (string, bool) {
	runes := []rune(value)
	cursor = clampOffset(cursor, len(runes))
	start := lineStartOffset(runes, cursor)
	end := lineEndOffset(runes, cursor)
	line := string(runes[start:end])
	col := cursor - start
	for _, loc := range hypMdLinkRe.FindAllStringSubmatchIndex(line, -1) {
		ls := len([]rune(line[:loc[0]]))
		le := len([]rune(line[:loc[1]]))
		if col < ls || col > le {
			continue
		}
		dest := line[loc[4]:loc[5]]
		if id, ok := parseHypID(dest); ok {
			return id, true
		}
	}
	return "", false
}

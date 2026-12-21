package ui

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/paulolc/zogg/src/utils"
)

// Following passage references (design B41): resolution
// is against the snapshot; the live document opens only
// when its current hash equals the pinned hash, otherwise
// the marked snapshot view, with the changed-source flag
// and a route to the live document. The passage
// highlights until navigation; back returns to the
// docnote cursor and panel state.

// refHighlightState is the followed passage's highlight:
// source lines in the showing document, plus the exact
// passage and its context, from which the painted span
// is computed against the rendered text (v2.13.3: only
// the passage paints — one word, a few letters, even one
// character — never the whole line or block).
type refHighlightState struct {
	hash        string
	srcLo       int
	srcHi       int
	snapshot    bool // showing the snapshot view
	changedFlag bool
	passage     string // normalised plain passage text
	prefix      string // reference context, for disambiguation
	suffix      string
	spans       []refSpan // canonical rendered spans, computed on apply
}

// refSpan is one canonical-line piece of the exact
// passage highlight, in cell columns.
type refSpan struct {
	canon        int
	cstart, cend int
}

// pendingRefFollow carries a follow across the target
// document's render: the highlight to apply when it lands.
type pendingRefFollow struct {
	targetPath string
	highlight  refHighlightState
}

// refReturnState is the docnote state back returns to.
type refReturnState struct {
	identity    noteIdentity
	hasIdentity bool
	cursor      int
	scroll      int
	open        bool
	focused     bool
}

// docRefDisplayText substitutes compact ¶ labels for
// reference lines (the panel's reading form).
func (m *pagerModel) docRefDisplayText(value string) string {
	if !strings.Contains(value, "#:~:text=") {
		return value
	}
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		if ref, ok := parseDocRefLine(line); ok {
			lines[i] = m.docRefLabel(ref)
		}
	}
	return strings.Join(lines, "\n")
}

// docRefAtPanelRow maps an editor display row to the
// reference atom on it, if any.
func (m *pagerModel) docRefAtPanelRow(row int) (docRef, bool) {
	np := &m.notes
	inner := max(m.notesPanelWidth()-4, 1)
	rows := m.editorRows(inner)
	idx := np.scroll + row
	if idx < 0 || idx >= len(rows) || rows[idx].atomIdx < 0 {
		return docRef{}, false
	}
	atoms := editorAtoms(np.editor.Value())
	return atoms[rows[idx].atomIdx].ref, true
}

// saveRefReturn records the docnote state a follow leaves.
func (m *pagerModel) saveRefReturn() {
	np := &m.notes
	m.refReturn = &refReturnState{
		identity: np.identity, hasIdentity: np.hasIdentity,
		cursor: np.cursor, scroll: np.scroll,
		open: np.sidebar.open, focused: np.sidebar.focused,
	}
}

// applyRefReturn restores the docnote cursor and panel
// state when back lands on the document the follow left.
func (m *pagerModel) applyRefReturn() {
	rr := m.refReturn
	if rr == nil {
		return
	}
	np := &m.notes
	if rr.hasIdentity && (!np.hasIdentity || np.identity != rr.identity) {
		return
	}
	m.refReturn = nil
	np.sidebar.open = rr.open
	np.cursor = clampOffset(rr.cursor, len(np.editorRunes()))
	np.scroll = rr.scroll
	if rr.focused && rr.open {
		// Refocus through the helper so the body place
		// Left returns to is this document's (v2.13.4).
		np.sidebar.focused = false
		_ = m.focusNotesEditor()
	} else {
		np.sidebar.focused = false
		np.editor.Blur()
	}
	np.ensureCursorVisible(m)
}

// followDocRef follows one passage reference.
func (m *pagerModel) followDocRef(ref docRef) tea.Cmd {
	res := m.resolveDocRef(ref)
	if res.broken != "" {
		return m.showStatusMessage(pagerStatusMessage{
			"Broken reference: " + res.broken, true})
	}
	m.saveRefReturn()
	entry := res.entry
	srcLo, srcHi := res.plain.srcLineRange(res.start, res.end)
	highlight := refHighlightState{
		hash: ref.hash, srcLo: srcLo, srcHi: srcHi,
		passage: normalisePlain(string(res.plain.runes[res.start:res.end])),
		prefix:  ref.prefix,
		suffix:  ref.suffix,
	}
	// Already-open document, hash matches: scroll and
	// highlight without reloading.
	if entry.hasIdentity && m.notes.hasIdentity &&
		m.notes.identity == entry.identity &&
		strings.TrimPrefix(m.notes.docHash, "sha256:") == ref.hash {
		// Same document (v2.13.2): scroll and highlight
		// within the current stop — no history entry.
		// Before, every click appended an identical
		// anchor stop at the same address.
		m.applyRefHighlight(highlight)
		m.notes.sidebar.focused = false
		m.notes.editor.Blur()
		m.saveSession()
		return nil
	}
	cfg := m.common.cfg
	cache := m.remoteCache()
	return func() tea.Msg {
		md, hl := loadDocRefTarget(cfg, cache, res, highlight)
		return docRefOpenMsg{md: md, highlight: hl}
	}
}

// histTitle is the current stop's title, for anchor stops.
func (m *pagerModel) histTitle() string {
	if m.histIdx >= 0 && m.histIdx < len(m.hist) {
		return m.hist[m.histIdx].title
	}
	return documentTitle(m.currentDocument)
}

// docRefOpenMsg carries a followed reference's target
// document and the highlight to apply on its render.
type docRefOpenMsg struct {
	md        markdown
	highlight refHighlightState
}

// loadDocRefTarget decides live document vs snapshot
// view: live only when its current hash equals the
// pinned hash; otherwise the marked snapshot, flagged
// changed (or unreachable/missing), with a route to live.
func loadDocRefTarget(cfg Config, cache *webCache, res *docRefResolution, highlight refHighlightState) (markdown, refHighlightState) {
	entry := res.entry
	liveNote := ""
	if entry.hasIdentity {
		switch entry.identity.kind {
		case noteSourceFile:
			if body, err := loadLocalDocumentBody(cfg, entry.identity.source); err == nil {
				liveBody := string(utils.RemoveFrontmatter([]byte(body)))
				if strings.TrimPrefix(sourceContentHash(liveBody), "sha256:") == res.ref.hash {
					return markdown{
						localPath: entry.identity.source,
						Note:      entry.identity.source,
						Body:      body,
					}, highlight
				}
				liveNote = "source changed since this version was pinned"
			} else {
				liveNote = "live document is missing"
			}
		case noteSourceWeb:
			if cfg.webAllowed() {
				out := loadRemoteDocumentCtx(
					context.Background(), cfg, cache,
					entry.identity.source, false)
				if out.err == nil && out.external == "" {
					liveBody := string(utils.RemoveFrontmatter(
						[]byte(out.md.Body)))
					if strings.TrimPrefix(sourceContentHash(liveBody), "sha256:") == res.ref.hash {
						return out.md, highlight
					}
					liveNote = "source changed since this version was pinned"
				} else {
					liveNote = "live document is unreachable"
				}
			} else {
				liveNote = "web fetching is disabled in shell mode"
			}
		case noteSourceJoplin:
			if id, ok := parseJoplinNoteURI(entry.identity.source); ok {
				if md, err := loadJoplinDocument(cfg, id, ""); err == nil {
					liveBody := string(utils.RemoveFrontmatter([]byte(md.Body)))
					if strings.TrimPrefix(sourceContentHash(liveBody), "sha256:") == res.ref.hash {
						return *md, highlight
					}
					liveNote = "source changed since this version was pinned"
				} else {
					liveNote = "live document is unreachable"
				}
			}
		}
	} else {
		liveNote = "owning document unknown"
	}
	// Snapshot view: a banner marks it, flags the change,
	// and routes to the live document.
	highlight.snapshot = true
	highlight.changedFlag = true
	title := entry.title
	if title == "" {
		title = "Snapshot"
	}
	banner := fmt.Sprintf(
		"> **Snapshot** of %s — %s. [Open live document](<zoggref-live:%s>)\n\n",
		entry.identity.source, liveNote,
		url.QueryEscape(identityKindName(entry.identity.kind)+
			"\x00"+entry.identity.source))
	if !entry.hasIdentity {
		banner = fmt.Sprintf(
			"> **Snapshot** — %s.\n\n", liveNote)
	}
	offset := strings.Count(banner, "\n")
	highlight.srcLo += offset
	highlight.srcHi += offset
	path := entry.fsPath
	if path == "" && entry.resourceID != "" {
		path = "joplin://resource/" + entry.resourceID
	}
	if path == "" {
		path = "zoggref-snapshot:" + res.ref.hash
	}
	return markdown{
		localPath: path,
		Note:      title + " (snapshot).md",
		Body:      banner + entry.body,
	}, highlight
}

// followDocRefLive opens the live document from a
// snapshot view's banner route.
func (m *pagerModel) followDocRefLive(dest string) (tea.Cmd, bool) {
	raw, err := url.QueryUnescape(strings.TrimPrefix(dest, "zoggref-live:"))
	if err != nil {
		return nil, false
	}
	kindName, source, ok := strings.Cut(raw, "\x00")
	if !ok || source == "" {
		return nil, false
	}
	m.refHighlight = nil
	switch kindFromName(kindName) {
	case noteSourceWeb:
		if !m.common.cfg.webAllowed() {
			return m.showStatusMessage(pagerStatusMessage{
				"Web fetching is disabled in shell mode", true}), true
		}
		return m.openRemoteCmd(source, false), true
	case noteSourceJoplin:
		if id, ok := parseJoplinNoteURI(source); ok {
			return m.openJoplinCmd(id, ""), true
		}
		return nil, false
	default:
		if _, err := os.Stat(source); err != nil {
			return m.showStatusMessage(pagerStatusMessage{
				"Live document is missing: " + source, true}), true
		}
		return m.openFileCmd(source, source), true
	}
}

// computeRefSpans locates the exact passage in the
// canonical rendered text (v2.13.3): whitespace-flexible
// matching over the lines whose source overlaps the
// passage, the reference's prefix/suffix context scoring
// repeated candidates (a one-word or one-character
// passage repeats often), a case-folded pass for
// uppercased headings. Nil when the passage cannot be
// located in the rendering (table borders or sidenote
// marks inside it, say) — the painter then falls back
// to the pre-v2.13.3 whole-line highlight.
func (m *pagerModel) computeRefSpans(hl *refHighlightState) []refSpan {
	if hl.passage == "" || m.canonContent == "" {
		return nil
	}
	plainLines := strings.Split(buildPlainMap(m.canonContent).plain, "\n")
	lo, hi := -1, -1
	for ln, r := range m.canonSrcMap {
		if r.hi >= hl.srcLo && r.lo <= hl.srcHi && r.lo >= 0 {
			if lo < 0 {
				lo = ln
			}
			hi = ln
		}
	}
	if hl.srcLo == 0 && hl.srcHi == 0 {
		// hypothes.is resolution (B46): no source lines
		// are known; the whole document is the candidate
		// range and context disambiguates.
		lo, hi = 0, len(plainLines)-1
	}
	if lo < 0 {
		return nil
	}
	// Rune stream over the candidate lines plus a little
	// context either side for prefix/suffix scoring.
	var stream []refCell
	for ln := max(lo-4, 0); ln <= min(hi+4, len(plainLines)-1); ln++ {
		col := 0
		for _, r := range plainLines[ln] {
			w := runeCellWidth(r)
			stream = append(stream, refCell{r, ln, col, w})
			col += w
		}
		stream = append(stream, refCell{'\n', ln, col, 0})
	}
	pattern := []rune(hl.passage)
	matchAt := func(from int, fold bool) (int, bool) {
		s, p := from, 0
		for p < len(pattern) {
			if pattern[p] == ' ' {
				if s >= len(stream) || !isSpaceRune(stream[s].r) {
					return 0, false
				}
				for s < len(stream) && isSpaceRune(stream[s].r) {
					s++
				}
				p++
				continue
			}
			if s >= len(stream) || isSpaceRune(stream[s].r) {
				return 0, false
			}
			if fold {
				if !strings.EqualFold(string(stream[s].r), string(pattern[p])) {
					return 0, false
				}
			} else if stream[s].r != pattern[p] {
				return 0, false
			}
			s++
			p++
		}
		return s, true
	}
	contextScore := func(start, end int) int {
		score := 0
		if hl.prefix != "" {
			before := normalisePlain(streamText(stream[max(start-160, 0):start]))
			score += trailingWordMatch(before, normalisePlain(hl.prefix))
		}
		if hl.suffix != "" {
			after := normalisePlain(streamText(stream[end:min(end+160, len(stream))]))
			score += leadingWordMatch(after, normalisePlain(hl.suffix))
		}
		return score
	}
	for _, fold := range []bool{false, true} {
		bestStart, bestEnd, bestScore := -1, -1, -1
		for i := 0; i < len(stream); i++ {
			if isSpaceRune(stream[i].r) {
				continue
			}
			end, ok := matchAt(i, fold)
			if !ok {
				continue
			}
			// The occurrence itself must sit on the
			// passage's source lines, not in the context
			// margin.
			if stream[i].line < lo || stream[i].line > hi {
				continue
			}
			if score := contextScore(i, end); score > bestScore {
				bestStart, bestEnd, bestScore = i, end, score
			}
		}
		if bestStart < 0 {
			continue
		}
		var spans []refSpan
		for i := bestStart; i < bestEnd; i++ {
			c := stream[i]
			if isSpaceRune(c.r) {
				continue
			}
			if n := len(spans); n > 0 && spans[n-1].canon == c.line {
				spans[n-1].cend = c.col + c.width
			} else {
				spans = append(spans, refSpan{
					canon: c.line, cstart: c.col, cend: c.col + c.width})
			}
		}
		if len(spans) > 0 {
			return spans
		}
	}
	return nil
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\n' || r == '\t' || r == '\r'
}

// refCell is one rune of the rendered text with its
// canonical line and cell column.
type refCell struct {
	r         rune
	line, col int
	width     int
}

func streamText(cells []refCell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(c.r)
	}
	return b.String()
}

// trailingWordMatch counts how many of want's trailing
// words match text's trailing words (context scoring).
func trailingWordMatch(text, want string) int {
	tw, ww := strings.Fields(text), strings.Fields(want)
	n := 0
	for n < len(tw) && n < len(ww) &&
		strings.EqualFold(tw[len(tw)-1-n], ww[len(ww)-1-n]) {
		n++
	}
	// A partial-word prefix (a one-character passage
	// inside a word) matches as a suffix, not a word.
	if n == 0 && want != "" && strings.HasSuffix(text, want) {
		return 1
	}
	return n * 10
}

// leadingWordMatch is trailingWordMatch at the head.
func leadingWordMatch(text, want string) int {
	tw, ww := strings.Fields(text), strings.Fields(want)
	n := 0
	for n < len(tw) && n < len(ww) &&
		strings.EqualFold(tw[n], ww[n]) {
		n++
	}
	if n == 0 && want != "" && strings.HasPrefix(text, want) {
		return 1
	}
	return n * 10
}

// applyRefHighlight installs the highlight and scrolls
// the passage into view, revealing folded content.
func (m *pagerModel) applyRefHighlight(hl refHighlightState) {
	hl.spans = m.computeRefSpans(&hl)
	m.refHighlight = &hl
	// First canonical line mapping into the passage.
	canon := -1
	if len(hl.spans) > 0 {
		canon = hl.spans[0].canon
	} else {
		for ln, r := range m.canonSrcMap {
			if r.hi >= hl.srcLo && r.lo <= hl.srcHi {
				canon = ln
				break
			}
		}
	}
	if canon < 0 {
		m.refreshContent()
		return
	}
	m.revealCanonLine(canon)
	line := 0
	if canon < len(m.canonToDisp) && m.canonToDisp[canon] >= 0 {
		line = m.canonToDisp[canon]
	}
	// Passage start at the vertical middle (v2.13.1),
	// before/after context visible, clamped at the ends.
	maxOff := max(m.viewport.TotalLineCount()-m.viewport.Height(), 0)
	m.viewport.SetYOffset(clampOffset(line-m.viewport.Height()/2, maxOff))
	m.selIdx = -1
	m.refreshContent()
	m.syncTocPanel()
}

// paintRefHighlight overlays the followed passage's
// reverse video on the painted rows, like the text
// selection overlay. Exact spans paint only the passage
// (v2.13.3); the whole-line form below is the fallback
// when the passage could not be located in the
// rendering.
func (m pagerModel) paintRefHighlight(content string) string {
	hl := m.refHighlight
	if hl == nil || m.sourceView {
		return content
	}
	top := m.viewport.YOffset()
	bottom := top + m.viewport.Height()
	rowBase := m.topChromeHeight()
	lines := strings.Split(content, "\n")
	if len(hl.spans) > 0 {
		for _, sp := range hl.spans {
			if sp.canon < 0 || sp.canon >= len(m.canonToDisp) {
				continue
			}
			disp := m.canonToDisp[sp.canon]
			if disp < top || disp >= bottom {
				continue
			}
			row := rowBase + disp - top
			if row < 0 || row >= len(lines) {
				continue
			}
			pl, ok := m.plainLineAt(disp)
			if !ok {
				continue
			}
			shift := m.lineShift[sp.canon]
			x0 := sp.cstart + shift - m.hoff
			x1 := sp.cend + shift - m.hoff
			x0 = max(x0, m.tocOcclusion(), 0)
			x1 = min(x1, m.viewport.Width())
			if x0 >= x1 {
				continue
			}
			text := cellSlice(pl, x0+m.hoff, x1+m.hoff)
			lines[row] = replaceCells(lines[row], x0, x1,
				revVideoOn+text+revVideoOff)
		}
		return strings.Join(lines, "\n")
	}
	for disp := top; disp < bottom && disp < len(m.dispToCanon); disp++ {
		canon := m.dispToCanon[disp]
		if canon < 0 || canon >= len(m.canonSrcMap) {
			continue
		}
		r := m.canonSrcMap[canon]
		if r.hi < hl.srcLo || r.lo > hl.srcHi {
			continue
		}
		row := rowBase + disp - top
		if row < 0 || row >= len(lines) {
			continue
		}
		pl, ok := m.plainLineAt(disp)
		if !ok {
			continue
		}
		first, last, ok := textExtent(pl)
		if !ok {
			continue
		}
		x0, x1 := first-m.hoff, last+1-m.hoff
		x0 = max(x0, m.tocOcclusion(), 0)
		x1 = min(x1, m.viewport.Width())
		if x0 >= x1 {
			continue
		}
		text := cellSlice(pl, x0+m.hoff, x1+m.hoff)
		lines[row] = replaceCells(lines[row], x0, x1,
			revVideoOn+text+revVideoOff)
	}
	return strings.Join(lines, "\n")
}

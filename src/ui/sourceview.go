package ui

import (
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/paulolc/zogg/src/utils"
)

// View source (design B19, v1.10.0): `v` toggles the pager
// between the rendered document and its Markdown text in
// original form — the browser's view-source, basic for now.
// The source is the Markdown the pager rendered: a local file
// as read (frontmatter included), piped input as piped, a
// remote document's fetched or converted Markdown, never the
// original HTML. Mermaid blocks show as authored fences. The
// full document shows as plain verbatim logical lines,
// no line numbers, unwrapped (v2.15.1: long lines pan
// horizontally, so an on-screen break is a real break)
// and landing at
// roughly the rendered view's position; PgUp/PgDn and the
// pager's other plain scroll keys move through it. It is a
// view mode of the current history stop,
// not a stop itself: toggling back — `v` again, or Esc —
// restores the rendered position exactly. The link walk and
// the table-of-contents panel describe the rendering, so both
// are off while the source shows; the status bar says so.

// savedRenderedView is the rendered view's position, held
// while the source shows.
type savedRenderedView struct {
	yoff         int
	selIdx       int
	hoff         int
	maxLineWidth int
	// The rendered view's text selection, held while the
	// source shows its own (v2.4.7): selection coordinates
	// address the text as shown, so the two views cannot
	// share one selection.
	tsel textSel
}

// isCodeDocument reports whether the current document is a
// code file rather than Markdown — the glamourRender
// classification, with piped input (no path) counted as
// Markdown. View source is a no-op on a code document: it
// already shows its source.
func (m *pagerModel) isCodeDocument() bool {
	return m.remoteBase == "" && m.currentDocument.localPath != "" &&
		!utils.IsMarkdownFile(m.currentDocument.Note) &&
		!isHTMLPath(m.currentDocument.Note)
}

// documentSource is the current document's Markdown in
// original form — always Markdown, never the document
// source (v2.9.4: a local HTML/XHTML file shows its
// converted Markdown, as a web page always did). A local
// file is read fresh (and reconverted when HTML), so
// frontmatter the render stripped is present and edits
// since opening show; a file that has vanished, or no
// longer converts, falls back to the body as loaded.
// Piped and remote documents carry their source in the body.
func (m *pagerModel) documentSource() string {
	if m.remoteBase == "" && m.currentDocument.localPath != "" {
		if isHTMLPath(m.currentDocument.localPath) {
			if body, err := loadLocalDocumentBody(
				m.common.cfg, m.currentDocument.localPath); err == nil {
				return body
			}
		} else if data, err := os.ReadFile(
			m.currentDocument.localPath); err == nil {
			return string(data)
		}
	}
	return m.currentDocument.Body
}

// sourceWrapSeg maps one display line back to the
// source line it shows and the cell range [start, end)
// of that line. Since v2.15.1 the display is the
// logical lines themselves — one display line per
// source line, never wrapped — so each segment is the
// identity over its whole line, and a selection or
// search occurrence over the display is exact on the
// logical line. (The name is the v2.4.8 wrap map's.)
type sourceWrapSeg struct {
	src        int
	start, end int
}

// logicalSourceLines is the source display (v2.15.1):
// the lines exactly as they stand — authored hard
// wraps and alignment kept, converted Markdown's
// single logical lines whole — with the identity
// segment map. Long lines pan; nothing wraps.
func logicalSourceLines(lines []string) (string, []sourceWrapSeg) {
	segs := make([]sourceWrapSeg, len(lines))
	for i, line := range lines {
		segs[i] = sourceWrapSeg{src: i, end: runewidthOf(line)}
	}
	return strings.Join(lines, "\n"), segs
}

// sourceDisplayLine is the first display line showing source
// line src, clamped to the display.
func (m *pagerModel) sourceDisplayLine(src int) int {
	for i, seg := range m.sourceViewWrap {
		if seg.src >= src {
			return i
		}
	}
	return max(len(m.sourceViewWrap)-1, 0)
}

// sourceEntryLine is the display line source view lands on:
// the source line the rendered view's top line came from,
// through the source map (design B10), adjusted by delta —
// the frontmatter lines the source shows that the render
// stripped. With no source map it falls back to the same
// proportional position in the document (v2.4.8).
func (m *pagerModel) sourceEntryLine(delta int) int {
	if len(m.sourceViewWrap) == 0 {
		return 0
	}
	top := m.viewport.YOffset()
	if len(m.srcMap) > 0 {
		// The top rendered line's source range; generated
		// lines carry their neighbours' ranges, but scan
		// outward if the top line itself is unmapped.
		for d := 0; d < len(m.srcMap); d++ {
			for _, i := range []int{top + d, top - d} {
				if i >= 0 && i < len(m.srcMap) && m.srcMap[i].lo >= 0 {
					src := min(max(m.srcMap[i].lo+delta, 0),
						max(len(m.sourceViewLines)-1, 0))
					return m.sourceDisplayLine(src)
				}
			}
		}
	}
	// Proportional fallback: the same fraction through the
	// source display as the rendered view sits through the
	// rendered document.
	rendered := strings.Count(m.cleanContent, "\n") + 1
	if rendered <= 1 || top <= 0 {
		return 0
	}
	line := top * (len(m.sourceViewWrap) - 1) / (rendered - 1)
	return min(max(line, 0), len(m.sourceViewWrap)-1)
}

// enterSourceView switches the viewport to the source. The
// rendered position is saved whole; the source shows its
// logical lines unwrapped (v2.15.1) and lands at roughly
// the rendered position. Leaving restores the rendered
// position exactly — no reverse mapping.
func (m *pagerModel) enterSourceView() {
	if m.sourceView || m.isCodeDocument() {
		return
	}
	// The rendered search describes different text (design
	// B15); it does not carry into the source.
	m.search = nil
	m.savedView = &savedRenderedView{
		yoff:         m.viewport.YOffset(),
		selIdx:       m.selIdx,
		hoff:         m.hoff,
		maxLineWidth: m.maxLineWidth,
		tsel:         m.tsel,
	}
	m.tsel = textSel{}
	// Tabs would break cell accounting; expand them to
	// four spaces, as before.
	src := strings.ReplaceAll(m.documentSource(), "\t", "    ")
	// Frontmatter delta: the rendered body is the source
	// minus its frontmatter, so when the source ends with
	// the body, the prefix's lines shift source-map lines
	// to source-view lines. Edits since opening can break
	// the suffix match; then the landing is approximate.
	delta := 0
	if body := m.currentDocument.Body; body != "" && src != body &&
		strings.HasSuffix(src, body) {
		delta = strings.Count(src[:len(src)-len(body)], "\n")
	}
	m.sourceViewLines = strings.Split(src, "\n")
	m.sourceContent, m.sourceViewWrap = logicalSourceLines(
		m.sourceViewLines)
	m.sourceView = true
	// The breadcrumb bar describes the rendering; its row is
	// returned while the source shows (design B12).
	m.applyBreadcrumbSize()
	m.hoff = 0
	m.maxLineWidth = widestLineWidth(m.sourceContent)
	entry := m.sourceEntryLine(delta)
	m.refreshContent()
	m.viewport.SetYOffset(entry)
}

// resizeSourceView follows a terminal resize in source
// view (v2.15.1): logical lines do not rewrap, so the
// top line, selection and search coordinates all
// survive; only the pan clamps to the new width.
func (m *pagerModel) resizeSourceView() {
	if !m.sourceView || len(m.sourceViewLines) == 0 {
		return
	}
	m.clampHoff()
	m.refreshContent()
}

// selectedSourceText is the source selection's copy
// text: the logical source lines the selection covers,
// exactly (v2.15.1) — real newlines only, no wrap
// breaks inserted, trailing spaces kept (a hard break
// is two of them).
func (m *pagerModel) selectedSourceText() string {
	if !m.tsel.active || len(m.sourceViewWrap) == 0 {
		return m.selectedText(buildPlainMap(m.sourceContent))
	}
	start, end := m.tsel.ordered()
	pos := func(p textPoint, inclusive bool) (int, int) {
		line := min(max(p.line, 0), len(m.sourceViewWrap)-1)
		seg := m.sourceViewWrap[line]
		col := p.col
		if inclusive {
			col++
		}
		return seg.src, seg.start + min(max(col, 0), seg.end-seg.start)
	}
	srcLo, cellLo := pos(start, false)
	srcHi, cellHi := pos(end, true)
	var out []string
	for src := srcLo; src <= srcHi && src < len(m.sourceViewLines); src++ {
		line := m.sourceViewLines[src]
		c0, c1 := 0, runewidthOf(line)
		if src == srcLo {
			c0 = cellLo
		}
		if src == srcHi {
			c1 = cellHi
		}
		out = append(out, cellSlice(line, c0, c1))
	}
	return strings.Join(out, "\n")
}

func runewidthOf(s string) int {
	w := 0
	for _, r := range s {
		w += runeCellWidth(r)
	}
	return w
}

// exitSourceView returns to the rendered document, restoring
// its position exactly. It is a no-op outside source view, so
// navigation paths can call it unconditionally.
func (m *pagerModel) exitSourceView() {
	if !m.sourceView {
		return
	}
	// Toggling back clears a source search (design B15).
	m.search = nil
	m.sourceView = false
	m.sourceContent = ""
	m.sourceViewLines = nil
	m.sourceViewWrap = nil
	// The breadcrumb bar returns with the rendering and
	// retakes its row (design B12), before the saved position
	// is restored into the resized viewport.
	m.applyBreadcrumbSize()
	if m.savedView != nil {
		m.tsel = m.savedView.tsel
		m.selIdx = m.savedView.selIdx
		m.hoff = m.savedView.hoff
		m.maxLineWidth = m.savedView.maxLineWidth
		m.clampHoff()
		m.refreshContent()
		m.viewport.SetYOffset(m.savedView.yoff)
		m.savedView = nil
	} else {
		m.tsel = textSel{}
		m.refreshContent()
	}
	m.syncTocPanel()
	// The rendered view returns under BREADCRUMBS or MAIN
	// focus: a panel covering the text closes (v2.16.4).
	// Source view painted no panels, so none closed there.
	if o := m.owner(); o == ownerBody || o == ownerBreadcrumbs {
		m.closeOverlappingPanels()
	}
}

// sourceViewKey handles one key press while the source shows.
// Scrolling, panning and text selection/copy (v2.4.7) work;
// the link walk, the panel and the document actions (edit,
// reload, follow) do not — the source is for reading. History
// keys leave the source first, so the stop they capture is the
// rendered view's.
func (m *pagerModel) sourceViewKey(msg tea.KeyPressMsg) tea.Cmd {
	// As in the rendered view, any key other than the copy
	// keys dismisses a text selection (v2.4.7).
	// Selection persists (R22).
	switch msg.String() {
	case keyEsc:
		// Esc precedence (R15/R17): source mode peels
		// before the clear-search layer beneath it.
		m.exitSourceView()
	case "v":
		m.exitSourceView()
	case "/":
		// Search over the source text as shown (design B15).
		m.openSearch()
	case "n":
		if m.search != nil {
			return m.stepSearch(1)
		}
	case "N":
		if m.search != nil {
			return m.stepSearch(-1)
		}
	case "pgdown", "pgdn", "space":
		m.viewport.PageDown()
	case "pgup":
		m.viewport.PageUp()
	case "ctrl+d":
		m.viewport.HalfPageDown()
	case "ctrl+u":
		m.viewport.HalfPageUp()
	case "b":
		m.exitSourceView()
		if cmd, ok := m.historyMove(-1); ok {
			return cmd
		}
	case "f":
		m.exitSourceView()
		if cmd, ok := m.historyMove(1); ok {
			return cmd
		}
	case "q":
		return func() tea.Msg { return exitDialogMsg{} }
	case "o":
		return func() tea.Msg { return openDialogMsg{} }
	case "i":
		return func() tea.Msg { return pageInfoMsg{imageIdx: -1} }
	case "ctrl+c":
		if m.tsel.active {
			return m.copySelectionSource()
		}
		return func() tea.Msg { return exitDialogMsg{} }
	case "ctrl+z":
		return tea.Suspend
	case "delete", "d", "u", "l":
		// inert (R5/R6)
	case "e":
		m.exitSourceView()
		return m.openExploreTab()
	case "B":
		m.exitSourceView()
		return m.openExploreSection(sectionBookmarks)
	case "h":
		m.exitSourceView()
		return m.openHistoryTab()
	case "t":
		m.exitSourceView()
		m.toggleTocPanel()
	case "m":
		return m.toggleNotesPanel()
	case "tab":
		return m.cycleFocusRegion(1)
	case "shift+tab":
		return m.cycleFocusRegion(-1)
	case "down", "j":
		m.viewport.ScrollDown(1)
	case "up", "k":
		m.viewport.ScrollUp(1)
	case "home", "g":
		m.viewport.GotoTop()
	case "end", "G":
		m.viewport.GotoBottom()
	case "left":
		if m.hoff == 0 && m.navAvailable() {
			m.exitSourceView()
			m.enterTocPanel()
		} else {
			m.panStep(dirLeft)
		}
	case "right":
		m.panStep(dirRight)
	case "y", "Y":
		// Re-copy the source selection; both keys copy
		// the logical source lines as shown (v2.15.1).
		if m.tsel.active {
			return m.copySelection()
		}
	case "c":
		// Copy the document's source contents, as in
		// the rendered view (v2.15.1).
		return m.copyDocumentSource()
	case "s":
		if m.common.cfg.ShellMode {
			return m.showStatusMessage(pagerStatusMessage{"Save As is disabled in shell mode", true})
		}
		// Save As (design B16), defaulting to source form
		// here.
		m.openSaveAs()
	case "?":
		m.openHelp()
	case "shift+left":
		m.exitSourceView()
		if cmd, ok := m.historyMove(-1); ok {
			return cmd
		}
	case "shift+right":
		m.exitSourceView()
		if cmd, ok := m.historyMove(1); ok {
			return cmd
		}
	}
	return nil
}

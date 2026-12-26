package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
)

// Annotations (design B29, v2.15.0; surface patch
// v2.15.1): a brief explanation attached to a text
// snippet, shown where the snippet occurs. A layer is
// just a set of annotations active at a given time;
// each annotation belongs to a single layer (the
// Default layer always exists and is an annotation
// with no layer tag) and is global (every exact
// occurrence in the document) or specific (its
// anchored occurrence). Membership and scope are
// hypothes.is tags; an optional hyperlink rides the
// namespaced zogg_hyperlink extra field. The
// mechanism does not know what a glossary is.

// annDefaultLayer always exists, is listed first, and
// holds every annotation carrying no layer tag.
const annDefaultLayer = "Default"

// annCreateLayer is the layer dropdown's last option.
const annCreateLayer = "create new…"

// layer is the annotation's single layer: its first
// layer tag, or Default when it carries none. Legacy
// multi-tag annotations (v2.15.0's comma field) read
// as their first layer and save back as one.
func (a hypAnnotation) layer() string {
	if layers := a.layers(); len(layers) > 0 {
		return layers[0]
	}
	return annDefaultLayer
}

// hyperlink is the stored optional hyperlink, trimmed.
func (a hypAnnotation) hyperlink() string {
	return strings.TrimSpace(a.Hyperlink)
}

// Tooltip control identities (walkable/clickable).
const (
	annCtlNone = iota
	annCtlLink // ↗ hyperlink tab
	annCtlPrev // ◀ previous page
	annCtlNext // ▶ next page
	annCtlLayer
)

// annState is the current document's annotation state.
type annState struct {
	uri    string
	list   []hypAnnotation
	active map[string]bool // layer name -> enabled
	loaded bool
	// hoverIDs/hoverIdx are the annotation stop under
	// the mouse (hoverIdx -1 when none).
	hoverIDs []string
	hoverIdx int
	// linksHidden is the global `A` toggle state:
	// annotation links hidden at rest, still walkable
	// and hoverable. linksHiddenSet records that it
	// has been resolved from prefs/config.
	linksHidden    bool
	linksHiddenSet bool
	// Tooltip state for the active segment, keyed by
	// tipKey so a new segment starts on its first
	// page and first layer.
	tipKey           string
	tipLayer         string
	tipPage          int
	tipFocus         int // annCtl* the walk is on
	tipListOpen      bool
	tipListIdx       int
	tipHoverCtl      int
	tipListHoverPlus int  // layer-list row under mouse, +1 (v2.16.5)
	tipPress         bool // a press the tooltip claimed
}

type annLoadedMsg struct {
	uri  string
	list []hypAnnotation
	err  error
}

type annSavedMsg struct {
	ann       hypAnnotation
	deletedID string
	queued    bool
	pending   int
	err       error
}

// annLayerPrefs persists active layers per document,
// the last-used set, the last-used layer, and the
// global annotation-link visibility. Version 2 lists
// include Default explicitly when it is enabled;
// version 1 (or absent) lists predate the Default
// layer, whose annotations were always visible.
type annLayerPrefs struct {
	Version     int                 `json:"version,omitempty"`
	PerDoc      map[string][]string `json:"per_doc"`
	Last        []string            `json:"last"`
	LastLayer   string              `json:"last_layer"`
	LinksHidden *bool               `json:"links_hidden,omitempty"`
}

func loadAnnPrefs(cfg Config) annLayerPrefs {
	p := annLayerPrefs{PerDoc: map[string][]string{}}
	b, err := os.ReadFile(filepath.Join(hypStateDir(cfg), "layers.json"))
	if err == nil {
		_ = json.Unmarshal(b, &p)
		if p.PerDoc == nil {
			p.PerDoc = map[string][]string{}
		}
	}
	return p
}

func saveAnnPrefs(cfg Config, p annLayerPrefs) {
	dir := hypStateDir(cfg)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	tmp := filepath.Join(dir, "layers.json.tmp")
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, filepath.Join(dir, "layers.json"))
	}
}

// resolveAnnLinksHidden seeds the `A` toggle from
// prefs, falling back to the annotations_style config
// before its first use.
func (m *pagerModel) resolveAnnLinksHidden() {
	if m.ann.linksHiddenSet {
		return
	}
	m.ann.linksHiddenSet = true
	if prefs := loadAnnPrefs(m.common.cfg); prefs.LinksHidden != nil {
		m.ann.linksHidden = *prefs.LinksHidden
		return
	}
	m.ann.linksHidden = m.common.cfg.AnnotationsStyle == "invisible"
}

// annLinksHidden reports the toggle state for painting
// (value receiver: an unresolved state reads the
// config seed, which resolveAnnLinksHidden would).
func (m pagerModel) annLinksHidden() bool {
	if m.ann.linksHiddenSet {
		return m.ann.linksHidden
	}
	return m.common != nil &&
		m.common.cfg.AnnotationsStyle == "invisible"
}

// toggleAnnLinks is `A`: show/hide annotation links at
// rest, remembered globally across documents and
// sessions; the status line reports the state.
func (m *pagerModel) toggleAnnLinks() tea.Cmd {
	m.resolveAnnLinksHidden()
	m.ann.linksHidden = !m.ann.linksHidden
	prefs := loadAnnPrefs(m.common.cfg)
	hidden := m.ann.linksHidden
	prefs.LinksHidden = &hidden
	saveAnnPrefs(m.common.cfg, prefs)
	m.refreshContent()
	state := "shown"
	if hidden {
		state = "hidden"
	}
	return m.showStatusMessage(pagerStatusMessage{
		"Annotation links " + state, false})
}

// loadAnnotationsCmd fetches the document's annotations.
// Anonymous shell: none shown, none fetched (B29).
func (m *pagerModel) loadAnnotationsCmd() tea.Cmd {
	m.resolveAnnLinksHidden()
	if !m.hypEnabled() {
		keep := m.ann
		m.ann = annState{hoverIdx: -1,
			linksHidden: keep.linksHidden, linksHiddenSet: true}
		return nil
	}
	uri, ok := m.hypDocumentURI()
	if !ok {
		keep := m.ann
		m.ann = annState{hoverIdx: -1,
			linksHidden: keep.linksHidden, linksHiddenSet: true}
		return nil
	}
	if m.ann.uri == uri && m.ann.loaded {
		m.rebuildAnnotationLinks()
		return nil
	}
	cfg := m.common.cfg
	client := newHypClient(cfg)
	return func() tea.Msg {
		list, err := client.search(context.Background(), uri, hypTagAnnotation)
		// Flush offline queue opportunistically.
		_ = client.flushQueue(context.Background(), cfg)
		return annLoadedMsg{uri: uri, list: list, err: err}
	}
}

func (m *pagerModel) onAnnLoaded(msg annLoadedMsg) tea.Cmd {
	if msg.err != nil {
		// Offline or unreachable: annotations simply do
		// not show; reading is never blocked.
		return nil
	}
	uri, ok := m.hypDocumentURI()
	if !ok || uri != msg.uri {
		return nil // stale: document moved on
	}
	m.ann.uri = msg.uri
	m.ann.list = msg.list
	m.ann.loaded = true
	prefs := loadAnnPrefs(m.common.cfg)
	active := prefs.PerDoc[msg.uri]
	if active == nil {
		active = prefs.Last // new document: last-used set
	}
	m.ann.active = map[string]bool{}
	for _, l := range active {
		m.ann.active[l] = true
	}
	// Layers never seen default active only when no
	// preference exists at all (first use shows them).
	if len(active) == 0 && len(prefs.PerDoc) == 0 && len(prefs.Last) == 0 {
		for _, l := range m.annLayers() {
			m.ann.active[l] = true
		}
	}
	// Pre-Default prefs never listed Default; its
	// annotations were always visible, so it starts
	// enabled until a version-2 list says otherwise.
	if prefs.Version < 2 {
		m.ann.active[annDefaultLayer] = true
	}
	m.rebuildAnnotationLinks()
	m.rebuildExploreRows()
	return nil
}

// annLayers is every layer name present in panel
// order: Default first (always), the rest
// alphabetical.
func (m *pagerModel) annLayers() []string {
	seen := map[string]bool{annDefaultLayer: true}
	var rest []string
	for _, a := range m.ann.list {
		if l := a.layer(); !seen[l] {
			seen[l] = true
			rest = append(rest, l)
		}
	}
	sort.Strings(rest)
	return append([]string{annDefaultLayer}, rest...)
}

// annLayerOrder maps layer name to panel position.
func (m *pagerModel) annLayerOrder() map[string]int {
	order := map[string]int{}
	for i, l := range m.annLayers() {
		order[l] = i
	}
	return order
}

func (m *pagerModel) annLayerCount(layer string) int {
	n := 0
	for _, a := range m.ann.list {
		if a.layer() == layer {
			n++
		}
	}
	return n
}

// annLayerEnabled reports a layer's enable state.
// Default is enabled until explicitly disabled (it
// held the always-visible annotations before it had a
// name); other layers need an explicit enable, which
// first use and saving grant.
func (m *pagerModel) annLayerEnabled(layer string) bool {
	if v, ok := m.ann.active[layer]; ok {
		return v
	}
	return layer == annDefaultLayer
}

// annVisible reports whether an annotation's layer is
// enabled.
func (m *pagerModel) annVisible(a hypAnnotation) bool {
	return m.annLayerEnabled(a.layer())
}

func (m *pagerModel) persistAnnPrefs() {
	prefs := loadAnnPrefs(m.common.cfg)
	var active []string
	for _, l := range m.annLayers() {
		if m.annLayerEnabled(l) {
			active = append(active, l)
		}
	}
	if m.ann.uri != "" {
		prefs.PerDoc[m.ann.uri] = active
	}
	prefs.Last = active
	prefs.Version = 2
	saveAnnPrefs(m.common.cfg, prefs)
}

// toggleAnnLayer enables/disables a layer for this
// document and remembers it.
func (m *pagerModel) toggleAnnLayer(layer string) {
	if m.ann.active == nil {
		m.ann.active = map[string]bool{}
	}
	m.ann.active[layer] = !m.annLayerEnabled(layer)
	m.persistAnnPrefs()
	m.rebuildAnnotationLinks()
	m.rebuildExploreRows()
	m.refreshContent()
}

// --- occurrences in the rendered text ---

// annOccurrence is one showing of an annotation.
type annOccurrence struct {
	annID string
	frags []spanFrag
	line  int
	col   int
}

// renderedStream is the display text as a rune stream
// with line/cell mapping, lines joined by a space so a
// snippet wrapped across lines still matches.
type renderedStream struct {
	runes []rune
	line  []int
	col   []int // cell column
	width []int
}

func (m *pagerModel) renderedStream() renderedStream {
	var s renderedStream
	for ln, cl := range m.cleanLines {
		plain := buildPlainMap(cl).plain
		col := 0
		for _, r := range plain {
			w := runewidth.RuneWidth(r)
			s.runes = append(s.runes, r)
			s.line = append(s.line, ln)
			s.col = append(s.col, col)
			s.width = append(s.width, w)
			col += w
		}
		s.runes = append(s.runes, ' ')
		s.line = append(s.line, ln)
		s.col = append(s.col, col)
		s.width = append(s.width, 1)
	}
	return s
}

func (s renderedStream) frags(start, end int) []spanFrag {
	var frags []spanFrag
	for i := start; i < end && i < len(s.runes); i++ {
		if s.runes[i] == ' ' && i > start && s.line[i] != s.line[i-1] {
			continue // the line-join space
		}
		cend := s.col[i] + max(s.width[i], 1)
		if n := len(frags); n > 0 && frags[n-1].line == s.line[i] &&
			frags[n-1].cend == s.col[i] {
			frags[n-1].cend = cend
		} else {
			frags = append(frags, spanFrag{line: s.line[i], cstart: s.col[i], cend: cend})
		}
	}
	return frags
}

// annotationOccurrences computes where visible
// annotations show: global = every exact whole-snippet
// occurrence; specific = the occurrence best matching
// its stored context.
func (m *pagerModel) annotationOccurrences() []annOccurrence {
	if len(m.ann.list) == 0 || len(m.cleanLines) == 0 {
		return nil
	}
	stream := m.renderedStream()
	text := string(stream.runes)
	var out []annOccurrence
	for _, a := range m.ann.list {
		if !m.annVisible(a) {
			continue
		}
		q, ok := a.quoteSelector()
		if !ok || q.Exact == "" {
			continue
		}
		snippet := strings.Join(strings.Fields(q.Exact), " ")
		occs := wholeSnippetOccurrences(text, snippet)
		if len(occs) == 0 {
			continue
		}
		if !a.global() {
			// Specific: best context match wins.
			best, bestScore := occs[0], -1
			for _, o := range occs {
				score := 0
				before := string(stream.runes[max(o[0]-64, 0):o[0]])
				after := string(stream.runes[o[1]:min(o[1]+64, len(stream.runes))])
				score += trailingWordMatch(
					strings.Join(strings.Fields(before), " "),
					strings.Join(strings.Fields(q.Prefix), " "))
				score += leadingWordMatch(
					strings.Join(strings.Fields(after), " "),
					strings.Join(strings.Fields(q.Suffix), " "))
				if score > bestScore {
					best, bestScore = o, score
				}
			}
			occs = [][2]int{best}
		}
		for _, o := range occs {
			frags := stream.frags(o[0], o[1])
			if len(frags) == 0 {
				continue
			}
			out = append(out, annOccurrence{
				annID: a.ID, frags: frags,
				line: frags[0].line, col: frags[0].cstart})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].line != out[j].line {
			return out[i].line < out[j].line
		}
		return out[i].col < out[j].col
	})
	return out
}

// rebuildAnnotationLinks replaces annotation walk stops
// in the link list. Several annotations on one snippet
// merge into one stop carrying all their IDs (stacking).
func (m *pagerModel) rebuildAnnotationLinks() {
	// Remember the selected stop's identity.
	selKey := ""
	if m.selIdx >= 0 && m.selIdx < len(m.links) {
		l := m.links[m.selIdx]
		selKey = fmt.Sprintf("%d|%s|%d|%d", l.kind, l.dest, l.line, l.col)
	}
	var links []docLink
	for _, l := range m.links {
		if l.kind != kindAnnotation {
			links = append(links, l)
		}
	}
	type key struct{ line, col, end int }
	merged := map[key]int{}
	for _, occ := range m.annotationOccurrences() {
		k := key{occ.line, occ.col, occ.frags[len(occ.frags)-1].cend}
		if idx, ok := merged[k]; ok {
			links[idx].annIDs = append(links[idx].annIDs, occ.annID)
			continue
		}
		ann := m.annByID(occ.annID)
		text := ""
		if ann != nil {
			if q, ok := ann.quoteSelector(); ok {
				text = q.Exact
			}
		}
		merged[k] = len(links)
		links = append(links, docLink{
			text: text, kind: kindAnnotation,
			annIDs: []string{occ.annID}, frags: occ.frags,
			line: occ.line, col: occ.col,
		})
	}
	sort.SliceStable(links, func(i, j int) bool {
		if links[i].line != links[j].line {
			return links[i].line < links[j].line
		}
		return links[i].col < links[j].col
	})
	m.links = links
	m.selIdx = -1
	if selKey != "" {
		for i, l := range links {
			if fmt.Sprintf("%d|%s|%d|%d", l.kind, l.dest, l.line, l.col) == selKey {
				m.selIdx = i
				break
			}
		}
	}
	m.refreshContent()
}

func (m *pagerModel) annByID(id string) *hypAnnotation {
	for i := range m.ann.list {
		if m.ann.list[i].ID == id {
			return &m.ann.list[i]
		}
	}
	return nil
}

// activeAnnLink is the annotation stop under walk or
// hover: enabled layers always activate, links shown
// or hidden. The walk wins over hover.
func (m pagerModel) activeAnnLink() (docLink, bool) {
	if m.selIdx >= 0 && m.selIdx < len(m.links) &&
		m.links[m.selIdx].kind == kindAnnotation {
		return m.links[m.selIdx], true
	}
	if m.ann.hoverIdx >= 0 && m.ann.hoverIdx < len(m.links) &&
		m.links[m.ann.hoverIdx].kind == kindAnnotation {
		return m.links[m.ann.hoverIdx], true
	}
	if len(m.ann.hoverIDs) > 0 {
		for _, l := range m.links {
			if l.kind == kindAnnotation && len(l.annIDs) > 0 &&
				l.annIDs[0] == m.ann.hoverIDs[0] {
				return l, true
			}
		}
	}
	return docLink{}, false
}

// activeAnnIDs is the active stop's annotation IDs.
func (m *pagerModel) activeAnnIDs() []string {
	if l, ok := m.activeAnnLink(); ok {
		return l.annIDs
	}
	return nil
}

// annSegmentKey identifies a segment for tooltip state.
func annSegmentKey(l docLink) string {
	return fmt.Sprintf("%d|%d|%s", l.line, l.col,
		strings.Join(l.annIDs, ","))
}

// annSyncTip resets tooltip page/layer/focus when the
// active segment changed.
func (m *pagerModel) annSyncTip() {
	l, ok := m.activeAnnLink()
	if !ok {
		m.ann.tipKey = ""
		m.ann.tipFocus = annCtlNone
		m.ann.tipListOpen = false
		return
	}
	if key := annSegmentKey(l); key != m.ann.tipKey {
		m.ann.tipKey = key
		m.ann.tipLayer = ""
		m.ann.tipPage = 0
		m.ann.tipFocus = annCtlNone
		m.ann.tipListOpen = false
		m.ann.tipListIdx = 0
	}
}

// annCandidate is one enabled layer's annotation on a
// segment: the one shown for that layer.
type annCandidate struct {
	ann   *hypAnnotation
	layer string
}

// annCandidates lists the enabled layers annotating a
// segment, one annotation per layer (specific before
// global within a layer), ordered specific first, then
// panel order — the first is shown first.
func (m pagerModel) annCandidates(ids []string) []annCandidate {
	byLayer := map[string]*hypAnnotation{}
	var layers []string
	for _, id := range ids {
		a := m.annByID(id)
		if a == nil || !m.annVisible(*a) {
			continue
		}
		layer := a.layer()
		if cur, ok := byLayer[layer]; ok {
			if cur.global() && !a.global() {
				byLayer[layer] = a
			}
			continue
		}
		byLayer[layer] = a
		layers = append(layers, layer)
	}
	order := m.annLayerOrder()
	out := make([]annCandidate, 0, len(layers))
	for _, layer := range layers {
		out = append(out, annCandidate{ann: byLayer[layer], layer: layer})
	}
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := out[i].ann.global(), out[j].ann.global()
		if gi != gj {
			return !gi // specific before global
		}
		return order[out[i].layer] < order[out[j].layer]
	})
	return out
}

// annShownCandidate picks the candidate the tooltip
// shows: the cycled-to layer when it still annotates
// the segment, else the first.
func (m pagerModel) annShownCandidate(cands []annCandidate, key string) int {
	if m.ann.tipKey == key && m.ann.tipLayer != "" {
		for i, c := range cands {
			if c.layer == m.ann.tipLayer {
				return i
			}
		}
	}
	return 0
}

// --- tooltip (Paulo's mockups, Dec 21, 2026) ---

// Geometry: 45×9 maximum, shrinking to text and
// terminal. Chrome only when needed: one enabled
// layer, no hyperlink and text fitting one page is
// explanation only, no layer header, no marker. Long
// text pages inside the box (first page is the brief,
// pages overlap one line, last line truncates with …,
// ◀ ▶ bottom right, unavailable arrow dimmed). A
// hyperlink gets a ↗ tab in the top-right corner; the
// layer selector is a tab in the bottom-right corner
// (⏷ <layer>, or the bare label for a single layer),
// its open list unboxed below. Text reflows around
// both tabs. The box hovers above-right of the
// segment, flipping below/left at the edges rather
// than clamping over it; the segment is highlighted
// reverse+underlined on walk/hover, links hidden or
// shown.

const (
	annTipMaxW = 45
	annTipMaxH = 9
)

type annRect struct{ x, y, w, h int }

func (r annRect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// annTipLayout is the computed tooltip: styled rows
// (box plus any open layer list below it), its screen
// origin, and the controls' screen rectangles.
type annTipLayout struct {
	rows       []string
	width      int
	boxH       int
	x, y       int
	shown      *hypAnnotation
	candidates []annCandidate
	shownIdx   int
	page       int
	pages      int
	hyperlink  string
	controls   map[int]annRect
	listRects  []annRect // per candidate, when list open
	segKey     string
}

// annWord is one tooltip word with its paragraph.
type annWord struct {
	text string
	para int
}

// annWords tokenises an annotation body: paragraphs
// split on blank lines, single newlines join as
// spaces. briefWords counts the first paragraph (the
// brief); it equals len(words) with no detail.
func annWords(body string) (words []annWord, briefWords int) {
	body = strings.TrimSpace(body)
	paras := strings.Split(body, "\n\n")
	para := 0
	for _, p := range paras {
		fields := strings.Fields(p)
		if len(fields) == 0 {
			continue
		}
		for _, f := range fields {
			words = append(words, annWord{text: f, para: para})
		}
		if para == 0 {
			briefWords = len(words)
		}
		para++
	}
	if briefWords == 0 {
		briefWords = len(words)
	}
	return words, briefWords
}

// annWrapPage wraps words[start:limit] into at most
// maxRows rows; width(row) is each row's text width
// (tabs and arrows narrow theirs). It returns the
// rows, each row's first word index, and the next
// unconsumed word. A blank row separates paragraphs.
func annWrapPage(words []annWord, start, limit, maxRows int,
	width func(row int) int) (rows []string, rowStarts []int, next int) {
	i := start
	if i >= limit {
		return nil, nil, i
	}
	para := words[i].para
	for len(rows) < maxRows && i < limit {
		if words[i].para != para {
			rows = append(rows, "")
			rowStarts = append(rowStarts, i)
			para = words[i].para
			continue
		}
		w := max(width(len(rows)), 4)
		line := ""
		rowStart := i
		for i < limit && words[i].para == para {
			word := words[i].text
			switch {
			case line == "" && runewidth.StringWidth(word) <= w:
				line = word
				i++
			case line == "":
				// A word longer than the row breaks
				// across rows; the remainder stays as
				// the word for the next row/page.
				chunk, rest := annFitRunes(word, w)
				line = chunk
				words[i].text = rest
				if rest == "" {
					i++
				}
			case runewidth.StringWidth(line)+1+runewidth.StringWidth(word) <= w:
				line += " " + word
				i++
			default:
				goto rowDone
			}
			if line != "" && runewidth.StringWidth(line) >= w {
				break
			}
		}
	rowDone:
		rows = append(rows, line)
		rowStarts = append(rowStarts, rowStart)
	}
	return rows, rowStarts, i
}

// annFitRunes splits s into the longest prefix fitting
// w cells and the remainder.
func annFitRunes(s string, w int) (string, string) {
	cells := 0
	for i, r := range s {
		rw := max(runewidth.RuneWidth(r), 1)
		if cells+rw > w {
			if i == 0 {
				// One rune wider than the row: take it.
				return s[:len(string(r))], s[len(string(r)):]
			}
			return s[:i], s[i:]
		}
		cells += rw
	}
	return s, ""
}

// annTipPages pages the body: the first page stops at
// the brief, later pages overlap the previous page's
// last line. rowWidth(row, rowsInPage) gives a row's
// text width once the page's row count is known;
// pages are wrapped assuming a full page, then
// rewrapped when they come out shorter (the tabs sit
// on the actual first/last rows).
func annTipPages(words []annWord, briefWords, maxRows int,
	rowWidth func(row, rowsInPage int) int) [][]string {
	total := len(words)
	if total == 0 {
		return [][]string{{""}}
	}
	var pages [][]string
	start := 0
	for len(pages) < 500 {
		limit := total
		if len(pages) == 0 && briefWords < total {
			limit = briefWords // first page is the brief
		}
		assumed := maxRows
		var rows []string
		var rowStarts []int
		var next int
		for tries := 0; tries < 4; tries++ {
			// Copy: hard-split words mutate the copy.
			ws := append([]annWord(nil), words...)
			rows, rowStarts, next = annWrapPage(ws, start, limit,
				maxRows, func(row int) int {
					return rowWidth(row, assumed)
				})
			if len(rows) >= assumed || next < limit {
				break
			}
			if len(rows) == assumed {
				break
			}
			assumed = len(rows)
		}
		pages = append(pages, rows)
		if next >= total {
			break
		}
		// Overlap one line: the next page starts at
		// this page's last row. A one-row page (or a
		// brief page ending where it started) advances
		// to the next word instead of looping.
		nextStart := start
		if len(rowStarts) > 0 {
			nextStart = rowStarts[len(rowStarts)-1]
		}
		if nextStart <= start {
			nextStart = next
		}
		start = nextStart
	}
	return pages
}

// annTooltip computes the active segment's tooltip
// layout, or ok=false when there is none to show.
func (m pagerModel) annTooltip() (annTipLayout, bool) {
	var lay annTipLayout
	if m.sourceView || m.annDlg != nil || m.common == nil {
		return lay, false
	}
	link, ok := m.activeAnnLink()
	if !ok || len(link.frags) == 0 {
		return lay, false
	}
	cands := m.annCandidates(link.annIDs)
	if len(cands) == 0 {
		return lay, false
	}
	key := annSegmentKey(link)
	shownIdx := m.annShownCandidate(cands, key)
	shown := cands[shownIdx].ann
	hyperlink := shown.hyperlink()

	termW := max(m.common.width, 10)
	termH := max(m.common.height, 5)
	maxBoxW := min(annTipMaxW, termW)
	maxBoxH := min(annTipMaxH, termH)
	maxRows := max(maxBoxH-2, 1)
	textW := max(maxBoxW-4, 6)

	words, briefWords := annWords(shown.Text)
	multiLayer := len(cands) > 1

	// Chrome flags. The selector shows whenever the
	// tooltip is not the minimal explanation-only
	// case; paging is discovered by a first wrap and
	// then reserved for, so the last line's arrows
	// never cover text the reader cannot reach.
	selector := multiLayer // R29: no selector/indicator for one layer
	paging := false
	var pages [][]string
	for pass := 0; pass < 3; pass++ {
		selW := annSelectorWidth(cands, shownIdx, multiLayer, maxBoxW)
		minRows := annTipMinRows(hyperlink != "", selector)
		rowWidth := func(row, rowsInPage int) int {
			rowsInPage = max(rowsInPage, minRows)
			w := textW
			if hyperlink != "" && row <= 1 {
				w -= 4 // ↗ tab
			}
			if selector && rowsInPage >= 2 {
				if row == rowsInPage-2 {
					w -= selW - 1
				} else if row == rowsInPage-1 {
					w -= selW - 1
					if paging {
						w -= 6 // … ◀ ▶
					}
				}
			} else if paging && row == rowsInPage-1 {
				w -= 6
			}
			return max(w, 6)
		}
		pages = annTipPages(words, briefWords, maxRows, rowWidth)
		nowPaging := len(pages) > 1
		nowSelector := selector // R29: paging alone adds no layer chrome
		if nowPaging == paging && nowSelector == selector {
			break
		}
		paging, selector = nowPaging, nowSelector
	}
	page := 0
	if m.ann.tipKey == key {
		page = min(max(m.ann.tipPage, 0), len(pages)-1)
	}
	rows := pages[page]

	// Minimum rows so the tabs have their two rows
	// each without colliding; a lone selector also
	// leaves the text a full-width row above its tab.
	minRows := annTipMinRows(hyperlink != "", selector)
	displayRows := max(len(rows), minRows)
	displayRows = min(displayRows, maxRows)
	for len(rows) < displayRows {
		rows = append(rows, "")
	}
	rows = rows[:displayRows]

	selW := 0
	if selector {
		selW = annSelectorWidth(cands, shownIdx, multiLayer, maxBoxW)
	}
	// Shrink the box to the text (and tabs) shown.
	boxW := 10
	for i, r := range rows {
		need := runewidth.StringWidth(r) + 4
		if hyperlink != "" && i <= 1 {
			need += 4
		}
		if selector && i >= displayRows-2 {
			need += selW - 1
			if paging && i == displayRows-1 {
				need += 6
			}
		} else if paging && i == displayRows-1 {
			need += 6
		}
		boxW = max(boxW, need)
	}
	if selector {
		boxW = max(boxW, selW+14)
	}
	if hyperlink != "" {
		boxW = max(boxW, 16)
	}
	boxW = min(boxW, maxBoxW)
	boxTextW := boxW - 4
	boxH := displayRows + 2

	listOpen := m.ann.tipKey == key && m.ann.tipListOpen && multiLayer
	listRows := 0
	if listOpen {
		listRows = len(cands)
	}
	totalH := boxH + listRows

	// Placement: above-right of the segment, flipping
	// below/left at the edges.
	segRow := link.frags[0].line - m.viewport.YOffset() + m.topChromeHeight()
	segCol := link.frags[0].cstart - m.hoff
	segEnd := link.frags[len(link.frags)-1].cend - m.hoff
	segLastRow := link.frags[len(link.frags)-1].line -
		m.viewport.YOffset() + m.topChromeHeight()
	x := segCol
	if x+boxW > termW {
		x = segEnd - boxW // flip left
	}
	x = min(max(x, 0), max(termW-boxW, 0))
	y := segRow - totalH
	if y < 0 {
		y = segLastRow + 1 // flip below
		if y+totalH > termH && segRow >= termH-y {
			y = max(segRow-totalH, 0)
		}
	}
	y = min(max(y, 0), max(termH-totalH, 0))

	focus := annCtlNone
	hoverCtl := annCtlNone
	if m.ann.tipKey == key {
		focus = m.ann.tipFocus
		hoverCtl = m.ann.tipHoverCtl
	}
	ctlStyle := func(ctl int, glyph string, available bool) string {
		// Grammar (v2.16.5): unavailable dimmed inert,
		// hover bold, walk bold inverse — never two
		// inverses.
		return gramWrap(glyph, gramState{
			disabled: !available,
			walk:     ctl == focus && available,
			hover:    ctl == hoverCtl && available,
		})
	}

	lay = annTipLayout{
		width: boxW, boxH: boxH, x: x, y: y,
		shown: shown, candidates: cands, shownIdx: shownIdx,
		page: page, pages: len(pages), hyperlink: hyperlink,
		controls: map[int]annRect{}, segKey: key,
	}
	selX := boxW - selW // selector tab's left border column

	// Top border, with the ↗ tab's corner when linked.
	if hyperlink != "" {
		lay.rows = append(lay.rows, "\x1b[0m╭"+
			strings.Repeat("─", max(boxW-6, 0))+"┬───╮\x1b[0m")
		lay.controls[annCtlLink] = annRect{x + boxW - 3, y + 1, 1, 1}
	} else {
		lay.rows = append(lay.rows, "\x1b[0m╭"+
			strings.Repeat("─", max(boxW-2, 0))+"╮\x1b[0m")
	}
	for i, r := range rows {
		rowY := y + 1 + i
		text := r
		// Last row of a non-final page truncates with ….
		if paging && i == displayRows-1 && page < len(pages)-1 &&
			!strings.HasSuffix(text, "…") {
			text += "…"
		}
		var row string
		switch {
		case hyperlink != "" && i == 0:
			area := boxTextW - 4
			row = "│ " + annPad(text, area) + " │ " +
				ctlStyle(annCtlLink, "↗", true) + " │"
		case hyperlink != "" && i == 1:
			area := boxTextW - 4
			row = "│ " + annPad(text, area) + " ╰───┤"
		case selector && i == displayRows-2:
			area := boxTextW - selW + 1
			row = "│ " + annPad(text, area) + " ╭" +
				strings.Repeat("─", max(selW-2, 0)) + "╯"
		case selector && i == displayRows-1:
			area := boxTextW - selW + 1
			label := cands[shownIdx].layer
			if multiLayer {
				label = "⏷ " + label
			}
			label = annTruncate(label, max(selW-2, 1))
			styledLabel := label
			if multiLayer {
				styledLabel = gramWrap(label, gramState{
					walk:  focus == annCtlLayer,
					hover: hoverCtl == annCtlLayer,
				})
			}
			row = "│ " + annArrowsRow(text, area, paging,
				page, len(pages), ctlStyle) + " │ " +
				styledLabel + strings.Repeat(" ",
				max(selW-2-runewidth.StringWidth(label), 0))
			if paging {
				lay.controls[annCtlPrev] = annRect{
					x + 2 + area - 3, rowY, 1, 1}
				lay.controls[annCtlNext] = annRect{
					x + 2 + area - 1, rowY, 1, 1}
			}
			if multiLayer {
				lay.controls[annCtlLayer] = annRect{
					x + selX, rowY, selW, 1}
			}
		default:
			if paging && i == displayRows-1 {
				row = "│ " + annArrowsRow(text, boxTextW, paging,
					page, len(pages), ctlStyle) + " │"
				lay.controls[annCtlPrev] = annRect{
					x + 2 + boxTextW - 3, rowY, 1, 1}
				lay.controls[annCtlNext] = annRect{
					x + 2 + boxTextW - 1, rowY, 1, 1}
			} else {
				row = "│ " + annPad(text, boxTextW) + " │"
			}
		}
		lay.rows = append(lay.rows, "\x1b[0m"+row+"\x1b[0m")
	}
	// Bottom border: shortened under the selector tab.
	if selector {
		lay.rows = append(lay.rows, "\x1b[0m└"+
			strings.Repeat("─", max(selX-2, 0))+"╯"+
			strings.Repeat(" ", selW)+"\x1b[0m")
	} else {
		lay.rows = append(lay.rows, "\x1b[0m╰"+
			strings.Repeat("─", max(boxW-2, 0))+"╯\x1b[0m")
	}
	// Open layer list: unboxed below the selector,
	// enabled layers annotating this segment only.
	if listOpen {
		listIdx := min(max(m.ann.tipListIdx, 0), len(cands)-1)
		for i, c := range cands {
			label := annTruncate(c.layer, max(boxW-selX-4, 4))
			// Shown layer underlined (current, no
			// glyph), list walk bold inverse, hover
			// bold (v2.16.5 ruling 3/7).
			styled := gramWrap(label, gramState{
				walk:    i == listIdx,
				hover:   m.ann.tipListHoverPlus-1 == i,
				current: i == shownIdx,
			})
			row := strings.Repeat(" ", selX+4) + styled
			row += strings.Repeat(" ",
				max(boxW-ansi.PrintableRuneWidth(row), 0))
			lay.rows = append(lay.rows, "\x1b[0m"+row+"\x1b[0m")
			lay.listRects = append(lay.listRects, annRect{
				x + selX + 4, y + boxH + i,
				runewidth.StringWidth(label), 1})
		}
	}
	return lay, true
}

// annTipMinRows is the tooltip's minimum text rows
// for its chrome.
func annTipMinRows(hyperlink, selector bool) int {
	switch {
	case hyperlink && selector:
		return 4
	case selector:
		return 3
	case hyperlink:
		return 2
	default:
		return 1
	}
}

// annSelectorWidth is the selector tab's width: the
// longest candidate label's (so the open list fits
// under it), clamped so text keeps room.
func annSelectorWidth(cands []annCandidate, shownIdx int,
	multi bool, boxW int) int {
	label := cands[shownIdx].layer
	if multi {
		for _, c := range cands {
			if runewidth.StringWidth(c.layer) >
				runewidth.StringWidth(label) {
				label = c.layer
			}
		}
		label = "⏷ " + label
	}
	w := runewidth.StringWidth(label) + 2
	return min(max(w, 12), max(min(22, boxW-14), 8))
}

// annPad pads/truncates plain text to exactly w cells.
func annPad(s string, w int) string {
	if w < 0 {
		w = 0
	}
	if runewidth.StringWidth(s) > w {
		s = annTruncate(s, w)
	}
	return s + strings.Repeat(" ", max(w-runewidth.StringWidth(s), 0))
}

// annTruncate truncates to w cells with a … tail.
func annTruncate(s string, w int) string {
	if runewidth.StringWidth(s) <= w {
		return s
	}
	if w <= 1 {
		return "…"
	}
	head, _ := annFitRunes(s, w-1)
	return head + "…"
}

// annArrowsRow renders a page's last text row: text
// left, ◀ ▶ bottom right, the unavailable arrow
// dimmed. area is the row's text width.
func annArrowsRow(text string, area int, paging bool,
	page, pages int, style func(int, string, bool) string) string {
	if !paging {
		return annPad(text, area)
	}
	textArea := max(area-4, 0) // space ◀ space ▶
	return annPad(text, textArea) + " " +
		style(annCtlPrev, "◀", page > 0) + " " +
		style(annCtlNext, "▶", page < pages-1)
}

// annControlOrder is the walk order through the
// tooltip controls; unavailable arrows are skipped.
func (lay annTipLayout) annControlOrder() []int {
	var out []int
	for _, ctl := range []int{annCtlPrev, annCtlNext, annCtlLink, annCtlLayer} {
		if _, ok := lay.controls[ctl]; ok {
			if ctl == annCtlPrev && lay.page == 0 {
				continue
			}
			if ctl == annCtlNext && lay.page >= lay.pages-1 {
				continue
			}
			out = append(out, ctl)
		}
	}
	return out
}

// paintAnnotations renders annotation links at rest
// (unless hidden), the active segment's highlight,
// and its tooltip.
func (m pagerModel) paintAnnotations(content string) string {
	if m.sourceView || len(m.ann.list) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	top := m.viewport.YOffset()
	rowBase := m.topChromeHeight()
	paintFrag := func(f spanFrag, on, off string) {
		row := rowBase + f.line - top
		if row < 0 || row >= len(lines) ||
			f.line < 0 || f.line >= len(m.cleanLines) {
			return
		}
		x0, x1 := f.cstart-m.hoff, f.cend-m.hoff
		if x1 <= 0 || x0 >= m.viewport.Width() {
			return
		}
		text := cellSlice(buildPlainMap(m.cleanLines[f.line]).plain,
			max(x0+m.hoff, 0), max(x1+m.hoff, 0))
		if x0 < 0 {
			text = cellSlice(text, -x0, runewidth.StringWidth(text))
			x0 = 0
		}
		lines[row] = replaceCells(lines[row], x0, x1, on+text+off)
	}
	if !m.annLinksHidden() {
		for _, l := range m.links {
			if l.kind != kindAnnotation {
				continue
			}
			for _, f := range l.frags {
				// Shown segment at rest: stylesheet
				// link appearance; underline only
				// when the stylesheet allows it
				// (v2.16.5 audit).
				on := m.linkStyleOn
				off := m.linkStyleOff
				if m.linkUnderline {
					on += "\x1b[4m"
					off = "\x1b[24m" + off
				}
				if on != "" {
					paintFrag(f, on, off)
				}
			}
		}
	}
	// Active segment per grammar (v2.16.5): walk bold
	// inverse, hover bold (never inverse), remembered
	// underlined (never inverse), hover+remembered
	// bold+underline — including while a tooltip control
	// is walked (remembered) and when links are globally
	// hidden (invisible at rest, ruling 4).
	if link, ok := m.activeAnnLink(); ok && m.annDlg == nil {
		selAnn := m.selIdx >= 0 && m.selIdx < len(m.links) &&
			m.links[m.selIdx].kind == kindAnnotation &&
			m.links[m.selIdx].line == link.line &&
			m.links[m.selIdx].col == link.col
		hoverAnn := m.ann.hoverIdx >= 0 &&
			m.ann.hoverIdx < len(m.links) &&
			m.links[m.ann.hoverIdx].kind == kindAnnotation &&
			m.links[m.ann.hoverIdx].line == link.line &&
			m.links[m.ann.hoverIdx].col == link.col
		st := gramState{hover: hoverAnn}
		switch {
		case selAnn && m.owner() == ownerBody &&
			m.ann.tipFocus == annCtlNone && !m.ann.tipListOpen:
			st.walk = true
		case selAnn:
			st.current = true
		}
		on, off := gramStyle(st)
		if m.linkUnderline && !st.current {
			on += "\x1b[4m"
			off = "\x1b[24m" + off
		}
		if on != "" {
			for _, f := range link.frags {
				paintFrag(f, on, off)
			}
		}
	}
	// A hovered segment distinct from the remembered
	// one still bolds (hover moves no selection).
	if m.ann.hoverIdx >= 0 && m.ann.hoverIdx < len(m.links) &&
		m.links[m.ann.hoverIdx].kind == kindAnnotation &&
		m.ann.hoverIdx != m.selIdx && m.annDlg == nil {
		on, off := gramStyle(gramState{hover: true})
		if m.linkUnderline {
			on += "\x1b[4m"
			off = "\x1b[24m" + off
		}
		for _, f := range m.links[m.ann.hoverIdx].frags {
			paintFrag(f, on, off)
		}
	}
	if lay, ok := m.annTooltip(); ok {
		for i, row := range lay.rows {
			r := lay.y + i
			if r < 0 || r >= len(lines) {
				continue
			}
			lines[r] = spliceCells(lines[r], lay.x,
				lay.x+lay.width, row)
		}
	}
	return strings.Join(lines, "\n")
}

// annPageBy pages the tooltip by delta (Alt+←/→, ◀ ▶).
func (m *pagerModel) annPageBy(delta int) bool {
	m.annSyncTip()
	lay, ok := m.annTooltip()
	if !ok || lay.pages <= 1 {
		return false
	}
	page := min(max(lay.page+delta, 0), lay.pages-1)
	if page == lay.page {
		return true // consumed; nowhere to page to
	}
	m.ann.tipPage = page
	// A focused arrow that just became unavailable
	// hands focus to the other arrow.
	if m.ann.tipFocus == annCtlPrev && page == 0 {
		m.ann.tipFocus = annCtlNext
	}
	if m.ann.tipFocus == annCtlNext && page >= lay.pages-1 {
		m.ann.tipFocus = annCtlPrev
	}
	return true
}

// annCycleLayer cycles the shown layer (Alt+↑/↓).
func (m *pagerModel) annCycleLayer(delta int) bool {
	m.annSyncTip()
	lay, ok := m.annTooltip()
	if !ok || len(lay.candidates) <= 1 {
		return false
	}
	n := len(lay.candidates)
	idx := (lay.shownIdx + delta%n + n) % n
	m.ann.tipLayer = lay.candidates[idx].layer
	m.ann.tipPage = 0
	m.ann.tipListOpen = false
	return true
}

// annAltKey handles Alt+arrows over an annotation
// tooltip: ←/→ page, ↑/↓ cycle layers. Plain arrows
// keep walking.
func (m *pagerModel) annAltKey(key string) bool {
	if m.navFocus != navFocusBody {
		return false
	}
	switch key {
	case "alt+left":
		return m.annPageBy(-1)
	case "alt+right":
		return m.annPageBy(1)
	case "alt+up":
		if m.ann.tipListOpen {
			m.annListMove(-1)
			return true
		}
		return m.annCycleLayer(-1)
	case "alt+down":
		if m.ann.tipListOpen {
			m.annListMove(1)
			return true
		}
		return m.annCycleLayer(1)
	}
	return false
}

func (m *pagerModel) annListMove(delta int) {
	m.annSyncTip()
	lay, ok := m.annTooltip()
	if !ok || len(lay.candidates) == 0 {
		return
	}
	m.ann.tipListIdx = min(max(m.ann.tipListIdx+delta, 0),
		len(lay.candidates)-1)
}

// annArrowKey walks the tooltip controls. Right from
// the segment enters them (the tooltip hovers
// above-right); Right/Down advance, Left/Up retreat,
// advancing past the last control resumes the link
// walk, retreating past the first returns to the
// segment. The open layer list takes ↑/↓ to choose.
func (m *pagerModel) annArrowKey(dir linkDir) bool {
	if m.navFocus != navFocusBody {
		return false
	}
	m.annSyncTip()
	if m.ann.tipListOpen {
		switch dir {
		case dirUp:
			m.annListMove(-1)
		case dirDown:
			m.annListMove(1)
		}
		return true
	}
	lay, ok := m.annTooltip()
	if !ok {
		return false
	}
	controls := lay.annControlOrder()
	if m.ann.tipFocus == annCtlNone {
		// Only the walked segment enters its controls;
		// hover alone does not steal the walk.
		if dir != dirRight || len(controls) == 0 ||
			m.selIdx < 0 || m.selIdx >= len(m.links) ||
			m.links[m.selIdx].kind != kindAnnotation {
			return false
		}
		m.ann.tipFocus = controls[0]
		return true
	}
	idx := -1
	for i, ctl := range controls {
		if ctl == m.ann.tipFocus {
			idx = i
		}
	}
	if idx < 0 {
		m.ann.tipFocus = annCtlNone
		return true
	}
	switch dir {
	case dirRight, dirDown:
		if idx+1 < len(controls) {
			m.ann.tipFocus = controls[idx+1]
		} else {
			m.ann.tipFocus = annCtlNone
			m.moveLink(dir) // resume walking past it
		}
	case dirLeft, dirUp:
		if idx > 0 {
			m.ann.tipFocus = controls[idx-1]
		} else {
			m.ann.tipFocus = annCtlNone // back to segment
		}
	}
	return true
}

// annEsc closes the layer list, else returns the walk
// from a tooltip control to the segment.
func (m *pagerModel) annEsc() bool {
	m.annSyncTip()
	if m.ann.tipListOpen {
		m.ann.tipListOpen = false
		return true
	}
	if m.ann.tipFocus != annCtlNone {
		m.ann.tipFocus = annCtlNone
		return true
	}
	return false
}

// annActivateControl is Enter/click on a control.
func (m *pagerModel) annActivateControl(ctl int) tea.Cmd {
	m.annSyncTip()
	lay, ok := m.annTooltip()
	if !ok {
		return nil
	}
	switch ctl {
	case annCtlLink:
		if lay.hyperlink != "" {
			return m.annFollowHyperlink(lay.hyperlink)
		}
	case annCtlPrev:
		m.annPageBy(-1)
	case annCtlNext:
		m.annPageBy(1)
	case annCtlLayer:
		m.ann.tipListOpen = !m.ann.tipListOpen
		m.ann.tipListIdx = lay.shownIdx
	}
	return nil
}

// annEnter is Enter on an annotation segment or its
// walked control: a control activates, the segment
// edits the annotation currently shown.
func (m *pagerModel) annEnter() tea.Cmd {
	m.annSyncTip()
	if m.ann.tipListOpen {
		lay, ok := m.annTooltip()
		if ok && m.ann.tipListIdx >= 0 &&
			m.ann.tipListIdx < len(lay.candidates) {
			m.ann.tipLayer = lay.candidates[m.ann.tipListIdx].layer
			m.ann.tipPage = 0
		}
		m.ann.tipListOpen = false
		return nil
	}
	if m.ann.tipFocus != annCtlNone {
		return m.annActivateControl(m.ann.tipFocus)
	}
	if lay, ok := m.annTooltip(); ok && lay.shown != nil {
		return m.openAnnotationEdit([]string{lay.shown.ID})
	}
	return nil
}

// annFollowHyperlink follows an annotation hyperlink
// as an ordinary link destination would.
func (m *pagerModel) annFollowHyperlink(dest string) tea.Cmd {
	if isRemoteURL(dest) {
		cmd, _ := m.followWebLink(dest)
		return cmd
	}
	if strings.HasPrefix(dest, "#") {
		cmd, _ := m.jumpToAnchor(strings.TrimPrefix(dest, "#"))
		return cmd
	}
	if schemeRe.MatchString(dest) {
		if m.common.cfg.ShellMode {
			return m.showStatusMessage(pagerStatusMessage{
				"Cannot open " + dest + " in shell mode", true})
		}
		if err := openExternal(dest); err != nil {
			return m.showStatusMessage(pagerStatusMessage{
				"Cannot open " + dest, true})
		}
		return nil
	}
	pathPart, frag := splitFragment(dest)
	target := pathPart
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(m.currentDocument.localPath), pathPart)
	}
	target = filepath.Clean(target)
	if frag != "" {
		m.pendingAnchor = frag
		m.pendingAnchorPath = target
	}
	return m.openFileCmd(target, stripAbsolutePath(target, m.common.cwd))
}

// annMousePress claims a press on a tooltip control or
// open-list item. The matching release is swallowed
// via tipPress so it cannot follow text underneath.
func (m *pagerModel) annMousePress(x, y int) (tea.Cmd, bool) {
	if m.annDlg != nil {
		return nil, false
	}
	lay, ok := m.annTooltip()
	if !ok {
		return nil, false
	}
	for i, r := range lay.listRects {
		if r.contains(x, y) && i < len(lay.candidates) {
			m.annSyncTip()
			m.ann.tipLayer = lay.candidates[i].layer
			m.ann.tipPage = 0
			m.ann.tipListOpen = false
			m.ann.tipPress = true
			return nil, true
		}
	}
	// A click on the segment itself while a control is
	// walked edits the shown annotation, rather than
	// activating the walked control on release.
	if m.ann.tipFocus != annCtlNone {
		if link, ok := m.activeAnnLink(); ok {
			for _, f := range link.frags {
				row := f.line - m.viewport.YOffset() +
					m.topChromeHeight()
				if y == row && x >= f.cstart-m.hoff &&
					x < f.cend-m.hoff {
					m.ann.tipPress = true
					m.ann.tipFocus = annCtlNone
					return m.openAnnotationEdit(
						[]string{lay.shown.ID}), true
				}
			}
		}
	}
	for ctl, r := range lay.controls {
		if !r.contains(x, y) {
			continue
		}
		// Unavailable arrows are inert and claim the
		// press: no fall-through to the text under
		// them (v2.16.5 audit).
		if ctl == annCtlPrev && lay.page == 0 {
			m.ann.tipPress = true
			return nil, true
		}
		if ctl == annCtlNext && lay.page >= lay.pages-1 {
			m.ann.tipPress = true
			return nil, true
		}
		m.ann.tipPress = true
		return m.annActivateControl(ctl), true
	}
	return nil, false
}

// annMouseHover reports whether (x, y) is over the
// tooltip (keeping hover alive there) and records the
// hovered control.
func (m *pagerModel) annMouseHover(x, y int) bool {
	lay, ok := m.annTooltip()
	if !ok {
		m.ann.tipHoverCtl = annCtlNone
		m.ann.tipListHoverPlus = 0
		return false
	}
	if x < lay.x || x >= lay.x+lay.width ||
		y < lay.y || y >= lay.y+len(lay.rows) {
		m.ann.tipHoverCtl = annCtlNone
		m.ann.tipListHoverPlus = 0
		return false
	}
	m.ann.tipHoverCtl = annCtlNone
	m.ann.tipListHoverPlus = 0
	for i, r := range lay.listRects {
		if r.contains(x, y) {
			m.ann.tipListHoverPlus = i + 1
		}
	}
	for ctl, r := range lay.controls {
		if !r.contains(x, y) {
			continue
		}
		// Unavailable arrows are hover-inert.
		if ctl == annCtlPrev && lay.page == 0 {
			continue
		}
		if ctl == annCtlNext && lay.page >= lay.pages-1 {
			continue
		}
		m.ann.tipHoverCtl = ctl
	}
	return true
}

// --- creation / editing dialog (v2.15.1) ---

// The dialog follows the shared grammar
// (tui_dialog_design): modalBox frame, CAPS title in
// the border, label above pill-framed fields, visible
// radio scope, equal-width SAVE/CANCEL buttons (REMOVE
// when editing) with underlined shortcuts, Tab order
// explanation → hyperlink → layer → scope → buttons,
// Ctrl+S saves from anywhere, Esc closes and caches
// the contents (v2.16.3), errors
// inline as ⚠. The layer is a single-select dropdown;
// Default always exists and is preselected when no
// layer has been created.

const (
	annFocusExplanation = iota
	annFocusHyperlink
	annFocusLayer
	annFocusScope
	annFocusButtons
)

// annEditor is the Explanation field's editor: real
// cursor, selection and undo over a plain value, in
// the notes editor's binding spirit (Shift-selection,
// Ctrl+A/X/C, Ctrl+Z/Y). It is not the notes panel
// editor, which is bound to the docnote's autosave
// and reference atoms.
type annEditor struct {
	value  string
	cursor int // rune offset
	anchor int
	sel    bool
	undo   []annEditState
	redo   []annEditState
	scroll int // first visual row shown
}

type annEditState struct {
	value  string
	cursor int
}

func (e *annEditor) setValue(v string, cursor int) {
	e.value = v
	e.cursor = clampOffset(cursor, len([]rune(v)))
	e.anchor = e.cursor
	e.sel = false
	e.undo, e.redo = nil, nil
	e.scroll = 0
}

func (e *annEditor) selectionRange() (int, int) {
	a, b := e.anchor, e.cursor
	if a > b {
		a, b = b, a
	}
	return a, b
}

func (e *annEditor) selectedText() string {
	if !e.sel {
		return ""
	}
	a, b := e.selectionRange()
	r := []rune(e.value)
	return string(r[a:b])
}

func (e *annEditor) pushUndo() {
	e.undo = append(e.undo, annEditState{e.value, e.cursor})
	if len(e.undo) > 200 {
		e.undo = e.undo[len(e.undo)-200:]
	}
	e.redo = nil
}

// insert replaces the selection with text, one undo
// step.
func (e *annEditor) insert(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text == "" && !e.sel {
		return
	}
	e.pushUndo()
	r := []rune(e.value)
	a, b := e.cursor, e.cursor
	if e.sel {
		a, b = e.selectionRange()
	}
	tr := []rune(text)
	out := make([]rune, 0, len(r)-(b-a)+len(tr))
	out = append(out, r[:a]...)
	out = append(out, tr...)
	out = append(out, r[b:]...)
	e.value = string(out)
	e.cursor = a + len(tr)
	e.anchor = e.cursor
	e.sel = false
}

func (e *annEditor) deleteRange(a, b int) {
	if a >= b {
		return
	}
	e.pushUndo()
	r := []rune(e.value)
	e.value = string(append(r[:a:a], r[b:]...))
	e.cursor = a
	e.anchor = a
	e.sel = false
}

func (e *annEditor) backspace() {
	if e.sel {
		a, b := e.selectionRange()
		e.deleteRange(a, b)
	} else if e.cursor > 0 {
		e.deleteRange(e.cursor-1, e.cursor)
	}
}

func (e *annEditor) deleteForward() {
	if e.sel {
		a, b := e.selectionRange()
		e.deleteRange(a, b)
	} else if e.cursor < len([]rune(e.value)) {
		e.deleteRange(e.cursor, e.cursor+1)
	}
}

func (e *annEditor) move(to int, extend bool) {
	to = clampOffset(to, len([]rune(e.value)))
	if extend {
		if !e.sel {
			e.anchor = e.cursor
			e.sel = true
		}
		e.cursor = to
		e.sel = e.anchor != e.cursor
		return
	}
	e.cursor = to
	e.anchor = to
	e.sel = false
}

func (e *annEditor) undoEdit() {
	if len(e.undo) == 0 {
		return
	}
	e.redo = append(e.redo, annEditState{e.value, e.cursor})
	last := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	e.value, e.cursor = last.value, last.cursor
	e.anchor, e.sel = e.cursor, false
}

func (e *annEditor) redoEdit() {
	if len(e.redo) == 0 {
		return
	}
	e.undo = append(e.undo, annEditState{e.value, e.cursor})
	last := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	e.value, e.cursor = last.value, last.cursor
	e.anchor, e.sel = e.cursor, false
}

// annEditorRow is one visual row of the editor.
type annEditorRow struct {
	text  string
	start int // rune offset of the row's first rune
}

// layout wraps the value to width cells.
func (e *annEditor) layout(width int) []annEditorRow {
	width = max(width, 1)
	var rows []annEditorRow
	offset := 0
	for _, line := range strings.Split(e.value, "\n") {
		runes := []rune(line)
		if len(runes) == 0 {
			rows = append(rows, annEditorRow{"", offset})
		}
		for len(runes) > 0 {
			seg := notesWrapSegment(runes, width)
			if len(seg) == 0 {
				seg = runes[:1]
			}
			rows = append(rows, annEditorRow{string(seg), offset})
			offset += len(seg)
			runes = runes[len(seg):]
		}
		offset++ // the newline
	}
	if len(rows) == 0 {
		rows = []annEditorRow{{"", 0}}
	}
	return rows
}

// cursorRowCol maps the cursor to visual row/cell.
func (e *annEditor) cursorRowCol(rows []annEditorRow) (int, int) {
	for i, r := range rows {
		end := r.start + len([]rune(r.text))
		if e.cursor < end || i == len(rows)-1 ||
			(e.cursor == end && rows[i+1].start > e.cursor) {
			col := runewidth.StringWidth(
				string([]rune(r.text)[:max(e.cursor-r.start, 0)]))
			return i, col
		}
	}
	return len(rows) - 1, 0
}

// key handles one key in the editor; width is the
// field's text width for visual movement. Tab, Esc
// and Ctrl+S belong to the dialog and never arrive.
func (e *annEditor) key(msg tea.KeyPressMsg, width int) {
	key := msg.String()
	runes := []rune(e.value)
	switch key {
	case "ctrl+z":
		e.undoEdit()
	case "ctrl+y", "ctrl+shift+z":
		e.redoEdit()
	case "ctrl+a":
		e.anchor, e.cursor, e.sel = 0, len(runes), len(runes) > 0
	case "ctrl+x":
		if e.sel {
			annCopyText(e.selectedText())
			a, b := e.selectionRange()
			e.deleteRange(a, b)
		}
	case "ctrl+c":
		if e.sel {
			annCopyText(e.selectedText())
		}
	case "ctrl+v":
		// Last-copy register, never the OS clipboard
		// (R23).
		if lastCopy != "" {
			e.insert(lastCopy)
		}
	case "backspace":
		e.backspace()
	case "delete":
		e.deleteForward()
	case "enter":
		e.insert("\n")
	case "left", "shift+left":
		to := e.cursor - 1
		if e.sel && key == "left" {
			to, _ = e.selectionRange()
		}
		e.move(to, key == "shift+left")
	case "right", "shift+right":
		to := e.cursor + 1
		if e.sel && key == "right" {
			_, to = e.selectionRange()
		}
		e.move(to, key == "shift+right")
	case "ctrl+left", "ctrl+shift+left":
		e.move(annWordLeft(runes, e.cursor),
			strings.Contains(key, "shift"))
	case "ctrl+right", "ctrl+shift+right":
		e.move(annWordRight(runes, e.cursor),
			strings.Contains(key, "shift"))
	case "home", "shift+home":
		rows := e.layout(width)
		row, _ := e.cursorRowCol(rows)
		e.move(rows[row].start, key == "shift+home")
	case "end", "shift+end":
		rows := e.layout(width)
		row, _ := e.cursorRowCol(rows)
		e.move(rows[row].start+len([]rune(rows[row].text)),
			key == "shift+end")
	case "up", "down", "shift+up", "shift+down":
		rows := e.layout(width)
		row, col := e.cursorRowCol(rows)
		target := row - 1
		if strings.HasSuffix(key, "down") {
			target = row + 1
		}
		if target < 0 || target >= len(rows) {
			return
		}
		e.move(annRowOffsetAtCol(rows[target], col),
			strings.HasPrefix(key, "shift"))
	default:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			e.insert(msg.Text)
		}
	}
}

func annWordLeft(runes []rune, at int) int {
	i := min(at, len(runes))
	for i > 0 && unicode.IsSpace(runes[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(runes[i-1]) {
		i--
	}
	return i
}

func annWordRight(runes []rune, at int) int {
	i := max(at, 0)
	for i < len(runes) && !unicode.IsSpace(runes[i]) {
		i++
	}
	for i < len(runes) && unicode.IsSpace(runes[i]) {
		i++
	}
	return i
}

// annRowOffsetAtCol is the rune offset nearest cell
// col in a visual row.
func annRowOffsetAtCol(row annEditorRow, col int) int {
	cells := 0
	for i, r := range []rune(row.text) {
		if cells >= col {
			return row.start + i
		}
		cells += max(runewidth.RuneWidth(r), 1)
	}
	return row.start + len([]rune(row.text))
}

// annCopyText copies by both routes and records the
// last-copy register, as elsewhere (R23).
func annCopyText(text string) {
	copyText(text)
}

// annDialog is the create/edit modal.
type annDialog struct {
	editID   string // "" creating
	snippet  string
	quote    string
	prefix   string
	suffix   string
	posStart int
	posEnd   int

	editor    annEditor
	hyperlink textinput.Model
	feLink    fieldEdit
	feLayer   fieldEdit
	// layerSugg is the layer picker's type-to-filter
	// suggestion state (R19).
	layerSugg suggState
	// Explanation drag selection (R26), armed by a
	// press in the editor pill.
	editorDrag   bool
	editorClicks fieldEdit
	editorAnchor int
	editorRect   annRect
	editorInner  int
	layer        string
	options      []string // Default first, then alphabetical
	global       bool

	focus  int // annFocus*
	button int
	err    string

	layerOpen     bool
	layerIdx      int // highlighted option
	layerCreating bool
	layerInput    textinput.Model
	layerPrev     string

	confirmDelete bool
	confirmButton int

	// cacheKey scopes the session contents cache
	// (v2.16.3) to document identity + selection.
	cacheKey string
	// Per-field history walk state (v2.16.3).
	histLink, histLayer   int
	savedLink, savedLayer string
}

func (d *annDialog) buttons() []dialogButton {
	if d.editID != "" {
		return []dialogButton{{label: "SAVE"}, {label: "REMOVE"}, {label: "CANCEL"}}
	}
	return []dialogButton{{label: "SAVE"}, {label: "CANCEL"}}
}

func (d *annDialog) setFocus(i int) {
	d.focus = i
	d.hyperlink.Blur()
	d.layerInput.Blur()
	switch i {
	case annFocusHyperlink:
		d.hyperlink.Focus()
	case annFocusLayer:
		if d.layerCreating {
			d.layerInput.Focus()
		}
	}
}

// dragFE/dragInput expose the single-line field a drag
// press armed, if any.
func (d *annDialog) dragFE() *fieldEdit {
	if d.feLink.dragging {
		return &d.feLink
	}
	if d.feLayer.dragging {
		return &d.feLayer
	}
	return nil
}

func (d *annDialog) dragInput() *textinput.Model {
	if d.feLink.dragging {
		return &d.hyperlink
	}
	return &d.layerInput
}

// annEditorDragMotion extends an Explanation drag,
// clipped to the editor pill rect (R26); release copies
// nothing (R22).
func (m *pagerModel) annEditorDragMotion(msg tea.MouseMotionMsg) tea.Cmd {
	d := m.annDlg
	r := d.editorRect
	x := min(max(msg.X, r.x), r.x+max(r.w-1, 0))
	y := min(max(msg.Y, r.y), r.y+max(r.h-1, 0))
	area := max(d.editorInner-4, 1)
	rows := d.editor.layout(area)
	vis := d.editor.scroll + (y - r.y)
	if vis < 0 || vis >= len(rows) {
		return nil
	}
	off := annRowOffsetAtCol(rows[vis], max(x-r.x, 0))
	d.editor.anchor = d.editorAnchor
	d.editor.cursor = off
	d.editor.sel = d.editorAnchor != off
	return nil
}

// annLayerOptions builds the dropdown options: panel
// order, with the selected layer present even when it
// has no annotation in this document yet.
func (m *pagerModel) annLayerOptions(selected string) []string {
	opts := m.annLayers()
	for _, o := range opts {
		if o == selected {
			return opts
		}
	}
	if selected == "" || selected == annDefaultLayer {
		return opts
	}
	rest := append([]string(nil), opts[1:]...)
	rest = append(rest, selected)
	sort.Strings(rest)
	return append([]string{annDefaultLayer}, rest...)
}

func (m *pagerModel) newAnnDialog() *annDialog {
	d := &annDialog{
		hyperlink:  bmInput(""),
		layerInput: bmInput(""),
	}
	return d
}

// annCacheKey scopes the draft cache to the document
// and the selection (or the annotation being edited).
func (m *pagerModel) annCacheKey(d *annDialog) string {
	doc, _ := m.hypDocumentURI()
	if doc == "" {
		doc = m.currentDocument.localPath
	}
	if d.editID != "" {
		return doc + "\x00edit\x00" + d.editID
	}
	return doc + "\x00" + d.quote + "\x00" + d.prefix +
		"\x00" + d.suffix
}

// snapshot prepares a freshly opened dialog, restoring
// any cached contents for this document+selection over
// the opener's defaults (v2.16.3).
func (m *pagerModel) annSnapshot(d *annDialog) {
	d.histLink, d.histLayer = -1, -1
	d.cacheKey = m.annCacheKey(d)
	draft, ok := m.common.dialogCache().annotation[d.cacheKey]
	if !ok {
		return
	}
	d.editor.setValue(draft.body, len([]rune(draft.body)))
	d.hyperlink.SetValue(draft.hyperlink)
	d.hyperlink.CursorEnd()
	d.layer = draft.layer
	d.options = m.annLayerOptions(d.layer)
	d.global = draft.global
	if draft.layerCreating {
		d.layerCreating = true
		d.layerPrev = draft.layer
		d.layerInput.SetValue(draft.layerInput)
		d.layerInput.CursorEnd()
	}
}

// cacheAnnDraft stores the contents and records field
// history on cancel (v2.16.3).
func (m *pagerModel) cacheAnnDraft(d *annDialog) {
	if d.cacheKey != "" {
		m.common.dialogCache().annotation[d.cacheKey] = annDraft{
			body: d.editor.value, hyperlink: d.hyperlink.Value(),
			layer: d.layer, global: d.global,
			layerCreating: d.layerCreating,
			layerInput:    d.layerInput.Value()}
	}
	m.common.recordFieldHistory("ann-hyperlink", d.hyperlink.Value())
	if d.layerCreating {
		m.common.recordFieldHistory("ann-layer", d.layerInput.Value())
	}
}

// clearAnnDraft drops the cache entry on a successful
// submit and records field history.
func (m *pagerModel) clearAnnDraft(d *annDialog) {
	if d.cacheKey != "" {
		delete(m.common.dialogCache().annotation, d.cacheKey)
	}
	m.common.recordFieldHistory("ann-hyperlink", d.hyperlink.Value())
	m.common.recordFieldHistory("ann-layer", d.layer)
}

// annCancel closes immediately, caching the contents.
func (m *pagerModel) annCancel() {
	m.cacheAnnDraft(m.annDlg)
	m.annDlg = nil
}

// openAnnotationDialog is `a` with a selection: create.
// Defaults: last-used layer (Default when none);
// single-word selection global.
func (m *pagerModel) openAnnotationDialog() tea.Cmd {
	if !m.common.cfg.notesEnabled() {
		return m.showStatusMessage(pagerStatusMessage{
			"Annotations are disabled in the anonymous shell account", true})
	}
	if !newHypClient(m.common.cfg).configured() {
		return m.showStatusMessage(pagerStatusMessage{
			"No hypothes.is token: set hypothesis_token_file in the config", true})
	}
	if !m.tsel.active {
		return m.showStatusMessage(pagerStatusMessage{
			"Select a word or passage first — a annotates the selection", true})
	}
	cap, ok := m.captureSelection()
	if !ok {
		return m.showStatusMessage(pagerStatusMessage{
			"Selection could not be located in the document text", true})
	}
	layer := loadAnnPrefs(m.common.cfg).LastLayer
	if layer == "" {
		layer = annDefaultLayer
	}
	d := m.newAnnDialog()
	d.snippet, d.quote = cap.quote, cap.quote
	d.prefix, d.suffix = cap.prefix, cap.suffix
	d.posStart, d.posEnd = cap.posStart, cap.posEnd
	d.layer = layer
	d.options = m.annLayerOptions(layer)
	d.global = len(strings.Fields(cap.quote)) == 1
	d.editor.setValue("", 0)
	m.annSnapshot(d)
	d.setFocus(annFocusExplanation)
	m.annDlg = d
	return nil
}

// openAnnotationEdit edits one annotation (the one the
// tooltip shows, when several stack on a segment).
func (m *pagerModel) openAnnotationEdit(ids []string) tea.Cmd {
	if len(ids) == 0 {
		return nil
	}
	a := m.annByID(ids[0])
	if a == nil {
		return nil
	}
	q, _ := a.quoteSelector()
	d := m.newAnnDialog()
	d.editID = a.ID
	d.snippet, d.quote = q.Exact, q.Exact
	d.prefix, d.suffix = q.Prefix, q.Suffix
	d.editor.setValue(a.Text, len([]rune(a.Text)))
	d.hyperlink.SetValue(a.hyperlink())
	d.hyperlink.CursorEnd()
	d.layer = a.layer()
	d.options = m.annLayerOptions(d.layer)
	d.global = a.global()
	if s, e, ok := a.positionSelector(); ok {
		d.posStart, d.posEnd = s, e
	}
	m.annSnapshot(d)
	d.setFocus(annFocusExplanation)
	m.annDlg = d
	return nil
}

// annAnnotateKey is `a`: walking an annotation edits
// the one currently shown; otherwise it annotates the
// selection.
func (m *pagerModel) annAnnotateKey() tea.Cmd {
	m.annSyncTip()
	if m.selIdx >= 0 && m.selIdx < len(m.links) &&
		m.links[m.selIdx].kind == kindAnnotation {
		if lay, ok := m.annTooltip(); ok && lay.shown != nil {
			return m.openAnnotationEdit([]string{lay.shown.ID})
		}
		return m.openAnnotationEdit(m.links[m.selIdx].annIDs)
	}
	return m.openAnnotationDialog()
}

// annDialogInner is the dialog's content width.
func (m pagerModel) annDialogInner() int {
	return modalInnerWidth(m.common.width, 64, "ANNOTATION")
}

// annEditorRows is the Explanation field's height.
func (m pagerModel) annEditorRows() int {
	switch {
	case m.common.height >= 36:
		return 5
	case m.common.height >= 30:
		return 4
	case m.common.height >= 26:
		return 3
	default:
		return 2
	}
}

// annotationDialogKey under the one dialog grammar
// (R18): Tab/Shift+Tab ring Explanation -> Hyperlink ->
// Layer -> Scope -> each button; Enter is a newline in
// Explanation, saves from single-line/scope, activates
// the focused button; Ctrl+S saves beside the visible
// SAVE; Space types in text, toggles scope, activates
// buttons; Alt+letter activates from anywhere except
// word-edit letters in a text field; plain shortcut
// letters with a non-text control focused; Up/Down move
// fields except where the field claims them
// (Explanation cursor, layer picker list). Esc peels
// list, layer-creating, then cancels and caches
// the contents (v2.16.3).
func (m *pagerModel) annotationDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.annDlg
	if d == nil {
		return nil
	}
	key := msg.String()

	// REMOVE/CANCEL confirmation (cancel default).
	// Paste and Ctrl+C are inert here.
	if d.confirmDelete {
		switch key {
		case keyEsc:
			d.confirmDelete = false
		case "left", "right", "tab", "shift+tab":
			d.confirmButton = 1 - d.confirmButton
		case keyEnter, "space":
			return m.annConfirmActivate(d.confirmButton)
		default:
			buttons := d.confirmButtons()
			if i := plainShortcut(msg, buttons); i >= 0 {
				return m.annConfirmActivate(i)
			}
			if i := altShortcut(msg, buttons, false); i >= 0 {
				return m.annConfirmActivate(i)
			}
		}
		return nil
	}

	textFocused := d.focus == annFocusExplanation ||
		d.focus == annFocusHyperlink ||
		(d.focus == annFocusLayer && d.layerCreating)
	if i := altShortcut(msg, d.buttons(), textFocused); i >= 0 {
		if d.layerCreating && !m.annConfirmNewLayer() {
			return nil
		}
		d.layerOpen = false
		return m.annDialogActivate(i)
	}
	if key == "ctrl+s" {
		if d.layerCreating && !m.annConfirmNewLayer() {
			return nil
		}
		d.layerOpen = false
		return m.saveAnnotationDialog()
	}
	if key == keyEsc {
		switch {
		case d.layerOpen:
			d.layerOpen = false // closes the list only
		case d.layerCreating && d.layerSugg.sel >= 0:
			d.restoreLayerTyped()
			d.layerSugg.dismissed = true
			d.feLayer.ghost = ""
		case d.layerCreating:
			d.layerCreating = false
			d.layer = d.layerPrev
			d.setFocus(annFocusLayer)
		default:
			m.annCancel()
		}
		return nil
	}
	if key == "tab" || key == "shift+tab" {
		if d.layerOpen {
			m.annSelectLayerOption(d.layerIdx)
			if d.layerCreating {
				return nil // typing the new name now
			}
		} else if d.layerCreating && !m.annConfirmNewLayer() {
			return nil
		}
		// Ring: 4 fields/controls, then each button.
		n := 4 + len(d.buttons())
		pos := d.focus
		if d.focus == annFocusButtons {
			pos = 4 + d.button
		}
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		pos = ((pos+dir)%n + n) % n
		if pos < 4 {
			d.setFocus(pos)
		} else {
			d.button = pos - 4
			d.setFocus(annFocusButtons)
		}
		return nil
	}

	d.err = ""
	switch d.focus {
	case annFocusExplanation:
		d.editor.key(msg, max(m.annDialogInner()-4, 1))
		return nil
	case annFocusHyperlink:
		switch key {
		case keyEnter:
			return m.saveAnnotationDialog()
		case "up":
			if fieldHistoryWalk(&d.hyperlink, &d.feLink,
				m.common.fieldHistory("ann-hyperlink"),
				&d.histLink, &d.savedLink, true) {
				return nil
			}
			d.setFocus(annFocusExplanation)
			return nil
		case "down":
			if d.histLink >= 0 {
				fieldHistoryWalk(&d.hyperlink, &d.feLink,
					m.common.fieldHistory("ann-hyperlink"),
					&d.histLink, &d.savedLink, false)
				return nil
			}
			d.setFocus(annFocusLayer)
			return nil
		}
		before := d.hyperlink.Value()
		d.feLink.keyInput(&d.hyperlink, msg)
		if d.hyperlink.Value() != before {
			d.histLink = -1
		}
		return nil
	case annFocusLayer:
		if !d.layerCreating && !d.layerOpen {
			// Non-text control: plain shortcuts and
			// field movement; typing starts the
			// type-to-filter picker (R19).
			switch key {
			case "up":
				d.setFocus(annFocusHyperlink)
				return nil
			case "down":
				// Down opens the picker list
				// (annLayerFieldKey); Scope is
				// reached by Tab. Plain letters
				// type-to-filter, so no plain
				// shortcuts here; Alt+letter
				// still activates.
			}
		}
		return m.annLayerFieldKey(msg)
	case annFocusScope:
		switch key {
		case "left", "right", "space":
			d.global = !d.global
		case "up":
			d.setFocus(annFocusLayer)
		case "down":
			d.button = 0
			d.setFocus(annFocusButtons)
		case keyEnter:
			return m.saveAnnotationDialog()
		default:
			if i := plainShortcut(msg, d.buttons()); i >= 0 {
				return m.annDialogActivate(i)
			}
		}
		return nil
	case annFocusButtons:
		switch key {
		case "left":
			n := len(d.buttons())
			d.button = (d.button - 1 + n) % n
		case "right":
			d.button = (d.button + 1) % len(d.buttons())
		case "up":
			d.setFocus(annFocusScope)
		case "down":
			d.setFocus(annFocusExplanation)
		case keyEnter, "space":
			return m.annDialogActivate(d.button)
		default:
			if i := plainShortcut(msg, d.buttons()); i >= 0 {
				return m.annDialogActivate(i)
			}
		}
		return nil
	}
	return nil
}

func (d *annDialog) confirmButtons() []dialogButton {
	return []dialogButton{{label: "REMOVE"}, {label: "CANCEL"}}
}

func (m *pagerModel) annConfirmActivate(i int) tea.Cmd {
	d := m.annDlg
	d.confirmDelete = false
	if i == 0 {
		id := d.editID
		m.clearAnnDraft(d)
		m.annDlg = nil
		return m.deleteAnnotation(id)
	}
	return nil
}

// layerSuggestions are the existing layers extending
// the typed filter prefix (R19).
func (m *pagerModel) layerSuggestions() []string {
	d := m.annDlg
	if d.layerSugg.dismissed {
		return nil
	}
	typed := d.layerInput.Value()
	if d.layerSugg.sel >= 0 {
		typed = d.layerSugg.typed
	}
	return filterPrefix(d.options, typed, 6)
}

func (m *pagerModel) annRefreshLayerGhost() {
	d := m.annDlg
	d.feLayer.ghost = ""
	if !d.layerCreating || d.layerSugg.sel >= 0 ||
		d.layerSugg.dismissed {
		return
	}
	if d.layerInput.Position() != len([]rune(d.layerInput.Value())) {
		return
	}
	d.feLayer.ghost = ghostSuffix(d.layerInput.Value(),
		m.layerSuggestions())
}

func (d *annDialog) restoreLayerTyped() {
	if d.layerSugg.sel >= 0 {
		d.feLayer.setInputValue(&d.layerInput, d.layerSugg.typed, false)
	}
	d.layerSugg.sel = -1
}

// annLayerFieldKey handles the layer picker: closed, it
// opens the dropdown on Enter/Down/Space and typing
// starts type-to-filter over existing layers with new
// values allowed (R19); creating, Down/Up navigate the
// filtered list previewing, Enter on a highlighted
// layer selects it, Enter with none confirms the typed
// name as a new layer.
func (m *pagerModel) annLayerFieldKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.annDlg
	key := msg.String()
	if d.layerCreating {
		switch key {
		case keyEnter:
			if d.layerSugg.sel >= 0 {
				sugg := m.layerSuggestions()
				if d.layerSugg.sel < len(sugg) {
					d.layer = sugg[d.layerSugg.sel]
					d.layerSugg.sel = -1
					d.layerCreating = false
					d.setFocus(annFocusLayer)
					return nil
				}
			}
			m.annConfirmNewLayer()
			return nil
		case "down", "up":
			sugg := m.layerSuggestions()
			if len(sugg) == 0 {
				if fieldHistoryWalk(&d.layerInput, &d.feLayer,
					m.common.fieldHistory("ann-layer"),
					&d.histLayer, &d.savedLayer,
					key == "up") {
					d.layerSugg.reset()
					m.annRefreshLayerGhost()
				}
				return nil
			}
			preview := func(idx int) {
				if d.layerSugg.sel < 0 {
					d.layerSugg.typed = d.layerInput.Value()
				}
				d.layerSugg.sel = idx
				d.feLayer.ghost = ""
				d.feLayer.setInputValue(&d.layerInput, sugg[idx], false)
			}
			if key == "down" {
				if d.layerSugg.sel < len(sugg)-1 {
					preview(d.layerSugg.sel + 1)
				}
			} else {
				switch {
				case d.layerSugg.sel > 0:
					preview(d.layerSugg.sel - 1)
				case d.layerSugg.sel == 0:
					d.restoreLayerTyped()
					m.annRefreshLayerGhost()
				}
			}
			return nil
		case "right", "end":
			if d.feLayer.ghost != "" &&
				d.layerInput.Position() == len([]rune(d.layerInput.Value())) {
				d.feLayer.setInputValue(&d.layerInput,
					d.layerInput.Value()+d.feLayer.ghost, true)
				m.annRefreshLayerGhost()
				return nil
			}
		}
		before := d.layerInput.Value()
		d.feLayer.keyInput(&d.layerInput, msg)
		if d.layerInput.Value() != before {
			d.histLayer = -1
			d.layerSugg.reset()
		}
		m.annRefreshLayerGhost()
		return nil
	}
	options := append(append([]string(nil), d.options...), annCreateLayer)
	if d.layerOpen {
		switch key {
		case "down":
			d.layerIdx = (d.layerIdx + 1) % len(options)
		case "up":
			d.layerIdx = (d.layerIdx - 1 + len(options)) % len(options)
		case keyEnter, "space":
			m.annSelectLayerOption(d.layerIdx)
		case "home":
			d.layerIdx = 0
		case "end":
			d.layerIdx = len(options) - 1
		default:
			// Typing closes the list into
			// type-to-filter.
			if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
				d.layerOpen = false
				m.annStartLayerFilter(msg.Text)
			}
		}
		return nil
	}
	switch key {
	case keyEnter, "down", "space":
		d.layerOpen = true
		d.layerIdx = 0
		for i, o := range d.options {
			if o == d.layer {
				d.layerIdx = i
			}
		}
	default:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.annStartLayerFilter(msg.Text)
		}
	}
	return nil
}

// annStartLayerFilter turns the layer field into the
// type-to-filter text pill seeded with text.
func (m *pagerModel) annStartLayerFilter(text string) {
	d := m.annDlg
	d.layerPrev = d.layer
	d.layerCreating = true
	d.layerSugg.reset()
	d.layerInput.SetValue(text)
	d.layerInput.CursorEnd()
	d.feLayer.clearSel(d.layerInput.Position())
	d.layerInput.Focus()
	m.annRefreshLayerGhost()
}

// annSelectLayerOption applies a dropdown choice;
// "create new…" turns the field into a text pill.
func (m *pagerModel) annSelectLayerOption(idx int) {
	d := m.annDlg
	d.layerOpen = false
	if idx >= len(d.options) {
		d.layerPrev = d.layer
		d.layerCreating = true
		d.layerSugg.reset()
		d.layerInput.SetValue("")
		d.layerInput.Focus()
		return
	}
	if idx >= 0 {
		d.layer = d.options[idx]
	}
}

// annConfirmNewLayer accepts the typed layer name as
// the selection. An existing name (any case) selects
// the existing layer; Default selects Default.
func (m *pagerModel) annConfirmNewLayer() bool {
	d := m.annDlg
	name := strings.TrimSpace(d.layerInput.Value())
	if name == "" {
		d.err = "Layer name is empty"
		return false
	}
	if strings.ContainsAny(name, ",\n") {
		d.err = "Layer name cannot contain a comma"
		return false
	}
	for _, o := range d.options {
		if strings.EqualFold(o, name) {
			name = o
			break
		}
	}
	d.layer = name
	d.options = m.annLayerOptions(name)
	d.layerCreating = false
	d.setFocus(annFocusLayer)
	return true
}

func (m *pagerModel) annDialogActivate(i int) tea.Cmd {
	d := m.annDlg
	buttons := d.buttons()
	if i < 0 || i >= len(buttons) {
		return nil
	}
	switch buttons[i].label {
	case "SAVE":
		return m.saveAnnotationDialog()
	case "REMOVE":
		d.confirmDelete = true
		d.confirmButton = 1 // CANCEL
	case "CANCEL":
		m.annCancel()
	}
	return nil
}

// annotationDialogPaste routes bracketed paste to the
// focused text field; with scope/buttons/layer-closed
// focused it goes to the Explanation, the first text
// field (R23). During a confirmation it is inert —
// never editing behind the confirm.
func (m *pagerModel) annotationDialogPaste(content string) {
	d := m.annDlg
	if d == nil || d.confirmDelete {
		return
	}
	switch {
	case d.focus == annFocusHyperlink:
		d.feLink.pasteInput(&d.hyperlink, content)
		d.histLink = -1
	case d.focus == annFocusLayer && d.layerCreating:
		d.restoreLayerTyped()
		d.feLayer.pasteInput(&d.layerInput, content)
		d.histLayer = -1
		d.layerSugg.reset()
		m.annRefreshLayerGhost()
	default:
		text := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\t' {
				return r
			}
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}, content)
		d.editor.insert(strings.ReplaceAll(text, "\t", "  "))
	}
}

// saveAnnotationDialog creates or PATCHes the
// annotation: always private; one layer tag (none for
// Default); the hyperlink extra field always sent, so
// emptying it clears the stored value, including in
// offline queued payloads.
func (m *pagerModel) saveAnnotationDialog() tea.Cmd {
	d := m.annDlg
	body := strings.TrimSpace(d.editor.value)
	if body == "" {
		d.err = "Explanation is empty"
		d.setFocus(annFocusExplanation)
		return nil
	}
	hyperlink := strings.TrimSpace(d.hyperlink.Value())
	if strings.ContainsAny(hyperlink, " \t\n") {
		d.err = "Hyperlink cannot contain spaces"
		d.setFocus(annFocusHyperlink)
		return nil
	}
	uri, ok := m.hypDocumentURI()
	if !ok {
		d.err = "No document identity to annotate (piped input)"
		return nil
	}
	tags := []string{hypTagAnnotation}
	if d.layer != "" && d.layer != annDefaultLayer {
		tags = append(tags, hypTagLayerPfx+d.layer)
	}
	if d.global {
		tags = append(tags, hypTagGlobal)
	}
	cfg := m.common.cfg
	client := newHypClient(cfg)
	editID := d.editID
	layer := d.layer
	m.clearAnnDraft(d)
	m.annDlg = nil
	// Remember the last-used layer; enable it here.
	prefs := loadAnnPrefs(cfg)
	prefs.LastLayer = layer
	saveAnnPrefs(cfg, prefs)
	if m.ann.active == nil {
		m.ann.active = map[string]bool{}
	}
	m.ann.active[layer] = true
	return func() tea.Msg {
		ctx := context.Background()
		p, err := client.payload(ctx, uri, body, tags,
			d.quote, d.prefix, d.suffix, d.posStart, d.posEnd, true)
		if err != nil {
			return annSavedMsg{err: err}
		}
		link := hyperlink
		p.Hyperlink = &link
		local := hypAnnotation{URI: uri, Text: body, Tags: tags,
			Target: p.Target, Hyperlink: hyperlink}
		if editID != "" {
			a, err := client.patch(ctx, editID, p)
			if err != nil {
				// Offline edit: queue the PATCH on the
				// existing ID.
				r := loadHypReserve(cfg)
				r.Queue = append(r.Queue, hypQueuedPatch{ID: editID, Payload: p})
				_ = saveHypReserve(cfg, r)
				local.ID = editID
				return annSavedMsg{ann: local, queued: true,
					pending: hypPendingCount(cfg)}
			}
			a.Hyperlink = hyperlink // what was sent
			return annSavedMsg{ann: a}
		}
		res, err := client.createWithReserve(ctx, cfg, p)
		if err != nil {
			return annSavedMsg{err: err}
		}
		local.ID = res.ID
		return annSavedMsg{ann: local, queued: res.Queued,
			pending: hypPendingCount(cfg)}
	}
}

func (m *pagerModel) deleteAnnotation(id string) tea.Cmd {
	cfg := m.common.cfg
	client := newHypClient(cfg)
	return func() tea.Msg {
		err := client.delete(context.Background(), id)
		return annSavedMsg{deletedID: id, err: err}
	}
}

func (m *pagerModel) onAnnSaved(msg annSavedMsg) tea.Cmd {
	if msg.err != nil {
		return m.showStatusMessage(pagerStatusMessage{
			"Annotation failed: " + msg.err.Error(), true})
	}
	if msg.deletedID != "" {
		var kept []hypAnnotation
		for _, a := range m.ann.list {
			if a.ID != msg.deletedID {
				kept = append(kept, a)
			}
		}
		m.ann.list = kept
		m.ann.tipKey = ""
		m.rebuildAnnotationLinks()
		m.rebuildExploreRows()
		return m.showStatusMessage(pagerStatusMessage{"Annotation deleted", false})
	}
	replaced := false
	for i := range m.ann.list {
		if m.ann.list[i].ID == msg.ann.ID {
			m.ann.list[i] = msg.ann
			replaced = true
		}
	}
	if !replaced {
		m.ann.list = append(m.ann.list, msg.ann)
	}
	if uri, ok := m.hypDocumentURI(); ok {
		m.ann.uri = uri
		m.ann.loaded = true
	}
	m.persistAnnPrefs()
	m.rebuildAnnotationLinks()
	m.rebuildExploreRows()
	status := "Annotation saved"
	if msg.queued {
		status = fmt.Sprintf("Annotation saved (offline; %d PATCH pending)", msg.pending)
	}
	return m.showStatusMessage(pagerStatusMessage{status, false})
}

// annDialogLayout is the dialog body plus the body-row
// ranges of its fields, shared by rendering and mouse.
type annDialogLayout struct {
	body         []modalRow
	editorFirst  int // first editor content row in body
	editorRows   int
	hyperlinkRow int
	layerFirst   int
	listFirst    int // -1 when the dropdown is closed
	listOffset   int // first option shown
	listCount    int
	scopeRow     int
}

// annDialogBody builds the dialog's body rows.
func (m pagerModel) annDialogBody(inner int) annDialogLayout {
	d := m.annDlg
	var lay annDialogLayout
	lay.listFirst = -1
	// Focused label bold only (v2.16.5 audit).
	label := func(text string, focus int, hoverKey string) modalRow {
		return m.fieldLabel(text, d.focus == focus, hoverKey)
	}
	// Snippet shown, wrapped to at most two rows.
	snippet := "“" + strings.Join(strings.Fields(d.snippet), " ") + "”"
	snipRows := wrapDisplayLine(snippet, inner)
	if len(snipRows) > 2 {
		snipRows = snipRows[:2]
		snipRows[1] = annTruncate(snipRows[1], inner)
	}
	for _, r := range snipRows {
		lay.body = append(lay.body, modalRow(r))
	}
	lay.body = append(lay.body, modalRow(""))
	lay.body = append(lay.body, label("Explanation", annFocusExplanation, "field:expl"))
	lay.editorRows = m.annEditorRows()
	lay.editorFirst = len(lay.body) + 1 // past the pill top
	lay.body = append(lay.body, m.annEditorPillRows(inner)...)
	lay.body = append(lay.body, label("Hyperlink", annFocusHyperlink, "field:link"))
	lay.hyperlinkRow = len(lay.body)
	lay.body = append(lay.body, m.pillRows(&d.hyperlink,
		&d.feLink, inner, d.focus == annFocusHyperlink, "field:link")...)
	lay.body = append(lay.body, label("Layer", annFocusLayer, "field:layer"))
	lay.layerFirst = len(lay.body)
	if d.layerCreating {
		lay.body = append(lay.body, m.pillRows(&d.layerInput,
			&d.feLayer, inner, d.focus == annFocusLayer, "field:layer")...)
		if sugg := m.layerSuggestions(); len(sugg) > 0 {
			lay.listFirst = len(lay.body)
			lay.listCount = len(sugg)
			lay.listOffset = 0
			for i, entry := range sugg {
				text := "  " + annTruncate(entry, inner-2)
				if i == d.layerSugg.sel {
					text = annPad(text, inner)
				}
				lay.body = append(lay.body, modalRow(gramWrap(text, gramState{
					walk:  i == d.layerSugg.sel,
					hover: m.dlgOptHover == suggHoverKey(i),
				})))
			}
		}
	} else {
		lay.body = append(lay.body, m.annLayerPillRows(inner)...)
		if d.layerOpen {
			options := append(append([]string(nil), d.options...),
				annCreateLayer)
			lay.listFirst = len(lay.body)
			lay.listCount = min(len(options), 6)
			if m.common.height < 32 {
				lay.listCount = min(lay.listCount, 3)
			}
			lay.listOffset = min(max(d.layerIdx-lay.listCount+1, 0),
				len(options)-lay.listCount)
			for i := lay.listOffset; i < lay.listOffset+lay.listCount; i++ {
				text := "  " + annTruncate(options[i], inner-2)
				if i == d.layerIdx {
					text = annPad(text, inner)
				}
				// Walk bold inverse, chosen layer
				// underlined, hover bold (ruling 3/7).
				lay.body = append(lay.body, modalRow(gramWrap(text, gramState{
					walk:    i == d.layerIdx,
					hover:   m.dlgOptHover == suggHoverKey(i),
					current: options[i] == d.layer,
				})))
			}
		}
	}
	lay.body = append(lay.body, label("Scope", annFocusScope, ""))
	lay.scopeRow = len(lay.body)
	chosen := 1
	if d.global {
		chosen = 0
	}
	hover := -1
	if m.dlgOptHover == "scope:0" {
		hover = 0
	} else if m.dlgOptHover == "scope:1" {
		hover = 1
	}
	scope := radioRowText([]string{"Every occurrence", "This occurrence"},
		chosen, d.focus == annFocusScope, hover)
	lay.body = append(lay.body, modalRow(scope))
	if d.err != "" {
		lay.body = append(lay.body,
			modalRow("⚠ "+annTruncate(d.err, max(inner-2, 1))))
	}
	return lay
}

// annLayerPillRows renders the closed layer dropdown
// as a pill field on the input background (v2.16.5
// ruling 2): selected layer and ⏷, hover bold, the
// focused label above it bold.
func (m pagerModel) annLayerPillRows(inner int) []modalRow {
	d := m.annDlg
	top := "╭" + strings.Repeat("─", max(inner-2, 0)) + "╮"
	bot := "╰" + strings.Repeat("─", max(inner-2, 0)) + "╯"
	area := max(inner-4, 1)
	text := annTruncate(d.layer, max(area-2, 1))
	text = annPad(text, max(area-2, 0)) + " ⏷"
	if runewidth.StringWidth(text) > area {
		text = annTruncate(text, area)
	}
	text = annPad(text, area)
	if m.dlgOptHover == "field:layer" && d.focus != annFocusLayer {
		text = m.inputBgOn() + gramBoldOn + text + gramBoldOff + inputBgOff
	} else {
		text = m.inputBgOn() + text + inputBgOff
	}
	return []modalRow{modalRow(top),
		modalRow("│ " + text + " │"), modalRow(bot)}
}

// annEditorPillRows renders the Explanation editor in
// its pill frame: reverse-video area, selection
// underlined, the cursor a normal-video cell.
func (m pagerModel) annEditorPillRows(inner int) []modalRow {
	d := m.annDlg
	e := &d.editor
	area := max(inner-4, 1)
	rows := e.layout(area)
	curRow, _ := e.cursorRowCol(rows)
	height := m.annEditorRows()
	if curRow < e.scroll {
		e.scroll = curRow
	}
	if curRow >= e.scroll+height {
		e.scroll = curRow - height + 1
	}
	e.scroll = min(max(e.scroll, 0), max(len(rows)-1, 0))
	selA, selB := e.selectionRange()
	focused := d.focus == annFocusExplanation
	out := []modalRow{modalRow("╭" +
		strings.Repeat("─", max(inner-2, 0)) + "╮")}
	for i := 0; i < height; i++ {
		var row annEditorRow
		if e.scroll+i < len(rows) {
			row = rows[e.scroll+i]
		}
		out = append(out, modalRow("│ "+
			m.annEditorRowText(row, area, e, selA, selB, focused)+
			" │"))
	}
	out = append(out, modalRow("╰"+
		strings.Repeat("─", max(inner-2, 0))+"╯"))
	return out
}

// annEditorRowText styles one editor row's area in
// the field grammar (v2.16.5 ruling 2): plain input
// background focused or not, cursor an inverse block
// only while focused, focused selection an inverse
// block without bold, unfocused selection underlined
// on the input background, hover bold.
func (m pagerModel) annEditorRowText(row annEditorRow, area int, e *annEditor,
	selA, selB int, focused bool) string {
	runes := []rune(row.text)
	var b strings.Builder
	base := m.inputBgOn()
	if m.dlgOptHover == "field:expl" && !focused {
		base += gramBoldOn
	}
	cells := 0
	style := "\x00"
	setStyle := func(want string) {
		if want != style {
			b.WriteString("\x1b[0m" + want)
			style = want
		}
	}
	for i := 0; i <= len(runes) && cells < area; i++ {
		offset := row.start + i
		ch := " "
		w := 1
		if i < len(runes) {
			ch = string(runes[i])
			w = max(runewidth.RuneWidth(runes[i]), 1)
		}
		switch {
		case focused && offset == e.cursor:
			setStyle(revVideoOn)
		case e.sel && offset >= selA && offset < selB && focused:
			setStyle(revVideoOn)
		case e.sel && offset >= selA && offset < selB:
			setStyle(base + gramUnderOn)
		default:
			setStyle(base)
		}
		b.WriteString(ch)
		cells += w
		if w == 2 && cells < area {
			b.WriteString(" ")
			cells++
		}
	}
	if cells < area {
		setStyle(base)
		b.WriteString(strings.Repeat(" ", area-cells))
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

// annotationModal renders the create/edit dialog (or
// its REMOVE confirmation) in the shared modal grammar.
func (m pagerModel) annotationModal() []string {
	d := m.annDlg
	if d == nil {
		return nil
	}
	if d.confirmDelete {
		title, body := "REMOVE", "Remove this annotation?"
		inner := modalInnerWidth(m.common.width, 44, title)
		return modalBoxButtonsState(inner, title,
			[]modalRow{modalRow(body)}, d.confirmButtons(),
			m.buttonState(d.confirmButton, -1))
	}
	title := "ANNOTATE"
	if d.editID != "" {
		title = "ANNOTATION"
	}
	inner := m.annDialogInner()
	lay := m.annDialogBody(inner)
	walk, def := d.button, -1
	if d.focus != annFocusButtons {
		walk, def = -1, 0 // SAVE is the Enter default
	}
	return modalBoxButtonsState(inner, title, lay.body,
		d.buttons(), m.buttonState(walk, def))
}

// annotationDialogClick handles mouse in the dialog:
// buttons activate, fields focus, the layer list
// selects, scope toggles, the editor places its
// cursor.
func (m *pagerModel) annotationDialogClick(x, y int) tea.Cmd {
	d := m.annDlg
	if d == nil {
		return nil
	}
	box := m.annotationModal()
	if d.confirmDelete {
		if i := dialogButtonAtN(box, m.common.width, m.common.height,
			x, y, 2); i >= 0 {
			return m.annConfirmActivate(i)
		}
		return nil
	}
	if i := dialogButtonAtN(box, m.common.width, m.common.height,
		x, y, len(d.buttons())); i >= 0 {
		d.setFocus(annFocusButtons)
		d.button = i
		return m.annDialogActivate(i)
	}
	inner := m.annDialogInner()
	lay := m.annDialogBody(inner)
	ox, oy := dialogOrigin(box, m.common.width, m.common.height)
	bodyRow := y - oy - 2 // top border + blank row
	col := x - ox - 2     // inside the frame padding
	if bodyRow < 0 || col < 0 || col >= inner {
		return nil
	}
	switch {
	case bodyRow >= lay.editorFirst &&
		bodyRow < lay.editorFirst+lay.editorRows:
		d.setFocus(annFocusExplanation)
		area := max(inner-4, 1)
		rows := d.editor.layout(area)
		vis := d.editor.scroll + bodyRow - lay.editorFirst
		if vis >= 0 && vis < len(rows) {
			off := annRowOffsetAtCol(rows[vis], max(col-2, 0))
			// Double-click word, triple-click
			// paragraph; drag extends, release
			// copies nothing (R22/R26).
			clicks := d.editorClicks.clickCountAt(x, y)
			switch clicks {
			case 2:
				a, b := wordRangeAt([]rune(d.editor.value), off)
				d.editor.anchor, d.editor.cursor = a, b
				d.editor.sel = a != b
			case 3:
				a, b := paragraphRangeAt(d.editor.value, off)
				d.editor.anchor, d.editor.cursor = a, b
				d.editor.sel = a != b
			default:
				d.editor.move(off, false)
			}
			d.editorDrag = true
			d.editorAnchor = d.editor.anchor
			d.editorInner = inner
			d.editorRect = annRect{x: ox + 4,
				y: oy + 2 + lay.editorFirst,
				w: area, h: lay.editorRows}
		}
	case bodyRow >= lay.hyperlinkRow && bodyRow < lay.hyperlinkRow+3:
		d.setFocus(annFocusHyperlink)
		cur := armFieldDrag(&d.feLink, d.hyperlink.Value(), 0,
			y, ox+4, max(inner-4, 1), x, y)
		d.hyperlink.SetCursor(cur)
	case lay.listFirst >= 0 && bodyRow >= lay.listFirst &&
		bodyRow < lay.listFirst+lay.listCount:
		d.setFocus(annFocusLayer)
		if d.layerCreating {
			sugg := m.layerSuggestions()
			idx := bodyRow - lay.listFirst
			if idx >= 0 && idx < len(sugg) {
				d.layer = sugg[idx]
				d.layerCreating = false
				d.setFocus(annFocusLayer)
			}
		} else {
			m.annSelectLayerOption(
				lay.listOffset + bodyRow - lay.listFirst)
		}
	case bodyRow >= lay.layerFirst && bodyRow < lay.layerFirst+3:
		d.setFocus(annFocusLayer)
		if d.layerCreating {
			d.restoreLayerTyped()
			cur := armFieldDrag(&d.feLayer, d.layerInput.Value(), 1,
				y, ox+4, max(inner-4, 1), x, y)
			d.layerInput.SetCursor(cur)
			m.annRefreshLayerGhost()
		} else if d.layerOpen {
			d.layerOpen = false
		} else {
			m.annLayerFieldKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		}
	case bodyRow == lay.scopeRow:
		d.setFocus(annFocusScope)
		// Left half: every occurrence; right: this one.
		d.global = col < inner/2
	}
	return nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

// --- ANNOTATIONS accordion section ---

// annotationNodes builds the section: Default always
// exists and is first, other layers alphabetical;
// [✓]/[ ] enable checkboxes, ⏵/⏷ expansion (rendered
// in nav.go), counts only when collapsed; the
// expanded layer lists its annotated snippets in
// document order, ↗ beside hyperlinked ones.
func (m *pagerModel) annotationNodes() []*exploreNode {
	if !m.hypEnabled() {
		return []*exploreNode{{
			id: "annotations:unconfigured", provider: "annotations",
			section: sectionAnnotations, kind: exploreInfo,
			label: "Set hypothesis_token_file to annotate",
		}}
	}
	var out []*exploreNode
	for _, layer := range m.annLayers() {
		check := "[ ]"
		if m.annLayerEnabled(layer) {
			check = "[✓]"
		}
		expanded := m.explore.annExpanded == layer
		label := check + " " + layer
		if !expanded {
			label += fmt.Sprintf(" (%d)", m.annLayerCount(layer))
		}
		n := &exploreNode{
			id: "annotations:layer:" + layer, provider: "annotations",
			section: sectionAnnotations, kind: exploreAnnLayer,
			label:    label,
			annLayer: layer, expandable: true, expanded: expanded,
			loaded: true, report: !m.annLayerEnabled(layer),
		}
		if expanded {
			for _, a := range m.annotationsInLayerDocOrder(layer) {
				q, _ := a.quoteSelector()
				snip := strings.Join(strings.Fields(q.Exact), " ")
				label := truncateRunes(snip, 40)
				if a.hyperlink() != "" {
					label += " ↗"
				}
				n.children = append(n.children, &exploreNode{
					id: "annotations:ann:" + a.ID, provider: "annotations",
					section: sectionAnnotations, kind: exploreAnnotation,
					label: label,
					annID: a.ID, parent: n, depth: 1, loaded: true,
					report: !m.annLayerEnabled(layer),
				})
			}
		}
		out = append(out, n)
	}
	return out
}

// annotationsInLayerDocOrder sorts by first occurrence
// line in the rendered document, then quote.
func (m *pagerModel) annotationsInLayerDocOrder(layer string) []hypAnnotation {
	var list []hypAnnotation
	for _, a := range m.ann.list {
		if a.layer() == layer {
			list = append(list, a)
		}
	}
	firstLine := map[string]int{}
	for _, occ := range m.annotationOccurrences() {
		if _, ok := firstLine[occ.annID]; !ok {
			firstLine[occ.annID] = occ.line
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		li, iok := firstLine[list[i].ID]
		lj, jok := firstLine[list[j].ID]
		if iok && jok {
			return li < lj
		}
		if iok != jok {
			return iok
		}
		qi, _ := list[i].quoteSelector()
		qj, _ := list[j].quoteSelector()
		return qi.Exact < qj.Exact
	})
	return list
}

// jumpToAnnotation scrolls to the annotation's first
// occurrence and selects its walk stop.
func (m *pagerModel) jumpToAnnotation(id string) tea.Cmd {
	for i, l := range m.links {
		if l.kind != kindAnnotation {
			continue
		}
		for _, aid := range l.annIDs {
			if aid == id {
				// MAIN gains focus: overlapping panels
				// close (v2.16.4), as on every route.
				fit := m.focusBody()
				m.tocSel = -1
				m.selIdx = i
				m.ann.tipKey = ""
				m.annSyncTip()
				if a := m.annByID(id); a != nil {
					m.ann.tipLayer = a.layer()
				}
				maxOff := max(m.viewport.TotalLineCount()-m.viewport.Height(), 0)
				m.viewport.SetYOffset(clampOffset(
					l.line-m.viewport.Height()/2, maxOff))
				m.refreshContent()
				m.syncTocPanel()
				return fit
			}
		}
	}
	return m.showStatusMessage(pagerStatusMessage{
		"Annotation not located in this document (layer off?)", true})
}

// annInfoKey is tooltip `i` (R20): info dialog about the
// annotation hyperlink where one exists, inert otherwise.
func (m *pagerModel) annInfoKey() (tea.Cmd, bool) {
	lay, ok := m.annTooltip()
	if !ok || lay.hyperlink == "" {
		return nil, false
	}
	link := lay.hyperlink
	return func() tea.Msg {
		return pageInfoMsg{imageIdx: -1,
			rows:    []pageInfoRow{{"Hyperlink", link}},
			copyVal: link}
	}, true
}

// --- layer removal (R24) ---

// requestRemoveAnnLayer is Delete on an ANNOTATIONS
// layer row: a layer with annotations confirms, stating
// they are kept and only membership goes; an empty
// layer removes without confirmation. Default always
// exists, so it cannot be removed.
func (m *pagerModel) requestRemoveAnnLayer(layer string) tea.Cmd {
	if layer == annDefaultLayer {
		return m.showStatusMessage(pagerStatusMessage{
			"The Default layer always exists", true})
	}
	count := m.annLayerCount(layer)
	if count == 0 {
		delete(m.ann.active, layer)
		m.persistAnnPrefs()
		m.rebuildExploreRows()
		return m.showStatusMessage(pagerStatusMessage{
			"Layer removed: " + layer, false})
	}
	d := &bookmarkDialog{
		mode: bmDlgRemoveLayer, layerName: layer,
		layerCount: count, button: 1, // CANCEL default
		title: bmInput(""), second: bmInput(""),
	}
	m.snapshot(d)
	d.focusField(2)
	m.bookmarkDlg = d
	return nil
}

// removeAnnLayer retags every annotation in the layer:
// the layer tag comes off (membership removed, the
// annotation kept in Default), PATCHed through the
// existing update path with the offline queue as
// fallback. Local state updates immediately.
func (m *pagerModel) removeAnnLayer(layer string) tea.Cmd {
	var targets []hypAnnotation
	for i := range m.ann.list {
		a := &m.ann.list[i]
		if a.layer() != layer {
			continue
		}
		var tags []string
		for _, t := range a.Tags {
			if !strings.HasPrefix(t, hypTagLayerPfx) {
				tags = append(tags, t)
			}
		}
		a.Tags = tags
		targets = append(targets, *a)
	}
	delete(m.ann.active, layer)
	m.persistAnnPrefs()
	m.rebuildAnnotationLinks()
	m.rebuildExploreRows()
	m.refreshContent()
	if len(targets) == 0 {
		return nil
	}
	cfg := m.common.cfg
	client := newHypClient(cfg)
	return func() tea.Msg {
		queued := 0
		for _, a := range targets {
			link := a.Hyperlink
			p := hypPayload{
				URI: a.URI, Text: a.Text, Tags: a.Tags,
				Permissions: hypPerms{Read: a.Permissions.Read},
				Target:      a.Target, Hyperlink: &link,
			}
			if _, err := client.patch(context.Background(), a.ID, p); err != nil {
				r := loadHypReserve(cfg)
				r.Queue = append(r.Queue,
					hypQueuedPatch{ID: a.ID, Payload: p})
				_ = saveHypReserve(cfg, r)
				queued++
			}
		}
		if queued > 0 {
			return annSavedMsg{queued: true,
				pending: hypPendingCount(cfg),
				ann:     targets[len(targets)-1]}
		}
		return annSavedMsg{ann: targets[len(targets)-1]}
	}
}

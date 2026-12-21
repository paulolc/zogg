package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Annotations (design B29, v2.15.0): a brief explanation
// attached to a text snippet, shown where the snippet
// occurs. A layer is just a set of annotations active at
// a given time; each annotation is global (every exact
// occurrence in the document) or specific (its anchored
// occurrence). Membership and scope are hypothes.is tags;
// the mechanism does not know what a glossary is.

// annState is the current document's annotation state.
type annState struct {
	uri    string
	list   []hypAnnotation
	active map[string]bool // layer name -> enabled
	loaded bool
	// hoverIDs are the annotations under the mouse.
	hoverIDs []string
}

// annDialog is the create/edit modal.
type annDialog struct {
	editID        string // "" creating
	snippet       string
	quote         string
	prefix        string
	suffix        string
	posStart      int
	posEnd        int
	body          []rune
	cursor        int
	layers        []rune
	layerCursor   int
	global        bool
	field         int // 0 body, 1 layers
	confirmDelete bool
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
// the last-used set, and the last-used layer.
type annLayerPrefs struct {
	PerDoc    map[string][]string `json:"per_doc"`
	Last      []string            `json:"last"`
	LastLayer string              `json:"last_layer"`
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

// loadAnnotationsCmd fetches the document's annotations.
// Anonymous shell: none shown, none fetched (B29).
func (m *pagerModel) loadAnnotationsCmd() tea.Cmd {
	if !m.hypEnabled() {
		m.ann = annState{}
		return nil
	}
	uri, ok := m.hypDocumentURI()
	if !ok {
		m.ann = annState{}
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
	m.rebuildAnnotationLinks()
	m.rebuildExploreRows()
	return nil
}

// annLayers is every layer name present, sorted.
func (m *pagerModel) annLayers() []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range m.ann.list {
		for _, l := range a.layers() {
			if !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (m *pagerModel) annLayerCount(layer string) int {
	n := 0
	for _, a := range m.ann.list {
		for _, l := range a.layers() {
			if l == layer {
				n++
			}
		}
	}
	return n
}

// annVisible reports whether an annotation is in an
// enabled layer. An annotation in no layer is always
// visible (it belongs to no set that could hide it).
func (m *pagerModel) annVisible(a hypAnnotation) bool {
	layers := a.layers()
	if len(layers) == 0 {
		return true
	}
	for _, l := range layers {
		if m.ann.active[l] {
			return true
		}
	}
	return false
}

func (m *pagerModel) persistAnnPrefs() {
	prefs := loadAnnPrefs(m.common.cfg)
	var active []string
	for _, l := range m.annLayers() {
		if m.ann.active[l] {
			active = append(active, l)
		}
	}
	if m.ann.uri != "" {
		prefs.PerDoc[m.ann.uri] = active
	}
	prefs.Last = active
	saveAnnPrefs(m.common.cfg, prefs)
}

// toggleAnnLayer enables/disables a layer for this
// document and remembers it.
func (m *pagerModel) toggleAnnLayer(layer string) {
	if m.ann.active == nil {
		m.ann.active = map[string]bool{}
	}
	m.ann.active[layer] = !m.ann.active[layer]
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

// activeAnnIDs is the annotation stop under walk or
// hover: enabled layers always activate (B29).
func (m *pagerModel) activeAnnIDs() []string {
	if m.selIdx >= 0 && m.selIdx < len(m.links) &&
		m.links[m.selIdx].kind == kindAnnotation {
		return m.links[m.selIdx].annIDs
	}
	return m.ann.hoverIDs
}

// paintAnnotations renders hyperlinked annotation
// snippets (global option) and the brief tooltip.
func (m pagerModel) paintAnnotations(content string) string {
	if m.sourceView || len(m.ann.list) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	if m.common.cfg.AnnotationsStyle != "invisible" {
		top := m.viewport.YOffset()
		rowBase := m.topChromeHeight()
		for _, l := range m.links {
			if l.kind != kindAnnotation {
				continue
			}
			for _, f := range l.frags {
				row := rowBase + f.line - top
				if row < 0 || row >= len(lines) ||
					f.line < 0 || f.line >= len(m.cleanLines) {
					continue
				}
				x0, x1 := f.cstart-m.hoff, f.cend-m.hoff
				if x1 <= 0 || x0 >= m.viewport.Width() {
					continue
				}
				text := cellSlice(buildPlainMap(m.cleanLines[f.line]).plain,
					max(x0+m.hoff, 0), max(x1+m.hoff, 0))
				if x0 < 0 {
					text = cellSlice(text, -x0, runewidth.StringWidth(text))
					x0 = 0
				}
				on := "\x1b[4m"
				if m.linkStyleOn != "" {
					on = m.linkStyleOn + "\x1b[4m"
				}
				off := "\x1b[24m"
				if m.linkStyleOff != "" {
					off += m.linkStyleOff
				}
				lines[row] = replaceCells(lines[row], x0, x1, on+text+off)
			}
		}
	}
	// Tooltip: briefs stacked in layer order.
	ids := m.activeAnnIDs()
	if len(ids) == 0 || m.annDlg != nil {
		return strings.Join(lines, "\n")
	}
	var briefs []string
	for _, id := range ids {
		if a := m.annByID(id); a != nil {
			label := strings.Join(a.layers(), ", ")
			brief := briefOf(a.Text)
			if label != "" {
				brief = "[" + label + "] " + brief
			}
			briefs = append(briefs, brief)
		}
	}
	if len(briefs) == 0 {
		return strings.Join(lines, "\n")
	}
	// Anchor at the stop's first fragment.
	row, col := 0, 0
	found := false
	for _, l := range m.links {
		if l.kind == kindAnnotation && len(l.annIDs) > 0 &&
			l.annIDs[0] == ids[0] && len(l.frags) > 0 {
			row = l.frags[0].line - m.viewport.YOffset() + m.topChromeHeight()
			col = l.frags[0].cstart - m.hoff
			found = true
			break
		}
	}
	if !found {
		return strings.Join(lines, "\n")
	}
	box := annTooltipBox(briefs, m.common.width)
	bw := plainWidth(box[0])
	x := min(max(col, 0), max(m.common.width-bw, 0))
	y := row + 1
	if y+len(box) > len(lines)-1 {
		y = max(row-len(box), 0)
	}
	for i, bl := range box {
		r := y + i
		if r < 0 || r >= len(lines) {
			continue
		}
		w := plainWidth(bl)
		lines[r] = spliceCells(lines[r], x, x+w, bl)
	}
	return strings.Join(lines, "\n")
}

func annTooltipBox(briefs []string, termWidth int) []string {
	w := min(max(termWidth-4, 20), 72)
	var body []string
	for _, b := range briefs {
		for _, seg := range wrapDisplayLine(b, w-4) {
			body = append(body, seg)
		}
	}
	inner := 0
	for _, l := range body {
		inner = max(inner, runewidth.StringWidth(l))
	}
	inner = min(inner, w-4)
	box := []string{"╭" + strings.Repeat("─", inner+2) + "╮"}
	for _, l := range body {
		pad := inner - runewidth.StringWidth(l)
		box = append(box, "│ "+l+strings.Repeat(" ", pad)+" │")
	}
	box = append(box, "╰"+strings.Repeat("─", inner+2)+"╯")
	return box
}

// --- creation / editing dialog ---

// openAnnotationDialog is `a` with a selection: create.
// Defaults: last-used layer; single-word global (B29).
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
	prefs := loadAnnPrefs(m.common.cfg)
	layer := prefs.LastLayer
	if layer == "" && len(m.annLayers()) > 0 {
		layer = m.annLayers()[0]
	}
	m.annDlg = &annDialog{
		snippet: cap.quote, quote: cap.quote,
		prefix: cap.prefix, suffix: cap.suffix,
		posStart: cap.posStart, posEnd: cap.posEnd,
		layers: []rune(layer), layerCursor: len([]rune(layer)),
		global: len(strings.Fields(cap.quote)) == 1,
	}
	return nil
}

// openAnnotationEdit expands an annotation stop: full
// body and edit (Enter/click, B29). Several stacked:
// the first opens; layer field shows its memberships.
func (m *pagerModel) openAnnotationEdit(ids []string) tea.Cmd {
	if len(ids) == 0 {
		return nil
	}
	a := m.annByID(ids[0])
	if a == nil {
		return nil
	}
	q, _ := a.quoteSelector()
	layers := strings.Join(a.layers(), ", ")
	m.annDlg = &annDialog{
		editID: a.ID, snippet: q.Exact, quote: q.Exact,
		prefix: q.Prefix, suffix: q.Suffix,
		body: []rune(a.Text), cursor: len([]rune(a.Text)),
		layers: []rune(layers), layerCursor: len([]rune(layers)),
		global: a.global(),
	}
	if s, e, ok := a.positionSelector(); ok {
		m.annDlg.posStart, m.annDlg.posEnd = s, e
	}
	return nil
}

func (m *pagerModel) annotationDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.annDlg
	key := msg.String()
	if d.confirmDelete {
		switch key {
		case "y":
			m.annDlg = nil
			return m.deleteAnnotation(d.editID)
		default:
			d.confirmDelete = false
			return nil
		}
	}
	switch key {
	case keyEsc:
		m.annDlg = nil
		return nil
	case "tab":
		d.field = 1 - d.field
		return nil
	case "ctrl+g":
		d.global = !d.global
		return nil
	case "ctrl+s":
		return m.saveAnnotationDialog()
	case "ctrl+d":
		if d.editID != "" {
			d.confirmDelete = true
		}
		return nil
	}
	// Text editing in the focused field.
	buf, cur := &d.body, &d.cursor
	if d.field == 1 {
		buf, cur = &d.layers, &d.layerCursor
	}
	switch key {
	case "backspace":
		if *cur > 0 {
			*buf = append((*buf)[:*cur-1], (*buf)[*cur:]...)
			*cur--
		}
	case "delete":
		if *cur < len(*buf) {
			*buf = append((*buf)[:*cur], (*buf)[*cur+1:]...)
		}
	case "left":
		*cur = max(*cur-1, 0)
	case "right":
		*cur = min(*cur+1, len(*buf))
	case "home":
		*cur = 0
	case "end":
		*cur = len(*buf)
	case "enter":
		if d.field == 0 {
			*buf = insertRunes(*buf, *cur, []rune("\n"))
			*cur++
		} else {
			return m.saveAnnotationDialog()
		}
	default:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			r := []rune(msg.Text)
			*buf = insertRunes(*buf, *cur, r)
			*cur += len(r)
		}
	}
	return nil
}

func insertRunes(buf []rune, at int, r []rune) []rune {
	out := make([]rune, 0, len(buf)+len(r))
	out = append(out, buf[:at]...)
	out = append(out, r...)
	out = append(out, buf[at:]...)
	return out
}

func (m *pagerModel) annotationDialogPaste(content string) {
	d := m.annDlg
	r := []rune(sanitizePaste(content))
	if d.field == 1 {
		d.layers = insertRunes(d.layers, d.layerCursor, r)
		d.layerCursor += len(r)
	} else {
		d.body = insertRunes(d.body, d.cursor, r)
		d.cursor += len(r)
	}
}

// saveAnnotationDialog creates or PATCHes the annotation:
// always private (B29); layer tags from the field
// (removing a name removes the membership).
func (m *pagerModel) saveAnnotationDialog() tea.Cmd {
	d := m.annDlg
	body := strings.TrimSpace(string(d.body))
	if body == "" {
		return m.showStatusMessage(pagerStatusMessage{
			"Annotation needs an explanation", true})
	}
	uri, ok := m.hypDocumentURI()
	if !ok {
		return m.showStatusMessage(pagerStatusMessage{
			"No document identity to annotate (piped input)", true})
	}
	var layerNames []string
	for _, name := range strings.Split(string(d.layers), ",") {
		if name = strings.TrimSpace(name); name != "" {
			layerNames = append(layerNames, name)
		}
	}
	tags := []string{hypTagAnnotation}
	for _, l := range layerNames {
		tags = append(tags, hypTagLayerPfx+l)
	}
	if d.global {
		tags = append(tags, hypTagGlobal)
	}
	cfg := m.common.cfg
	client := newHypClient(cfg)
	editID := d.editID
	m.annDlg = nil
	// Remember last-used layer; enable the layer(s) here.
	prefs := loadAnnPrefs(cfg)
	if len(layerNames) > 0 {
		prefs.LastLayer = layerNames[0]
		saveAnnPrefs(cfg, prefs)
	}
	if m.ann.active == nil {
		m.ann.active = map[string]bool{}
	}
	for _, l := range layerNames {
		m.ann.active[l] = true
	}
	return func() tea.Msg {
		ctx := context.Background()
		p, err := client.payload(ctx, uri, body, tags,
			d.quote, d.prefix, d.suffix, d.posStart, d.posEnd, true)
		if err != nil {
			return annSavedMsg{err: err}
		}
		if editID != "" {
			a, err := client.patch(ctx, editID, p)
			if err != nil {
				// Offline edit: queue the PATCH on the
				// existing ID.
				r := loadHypReserve(cfg)
				r.Queue = append(r.Queue, hypQueuedPatch{ID: editID, Payload: p})
				_ = saveHypReserve(cfg, r)
				a = hypAnnotation{ID: editID, URI: uri, Text: body, Tags: tags,
					Target: p.Target}
				return annSavedMsg{ann: a, queued: true,
					pending: hypPendingCount(cfg)}
			}
			return annSavedMsg{ann: a}
		}
		res, err := client.createWithReserve(ctx, cfg, p)
		if err != nil {
			return annSavedMsg{err: err}
		}
		a := hypAnnotation{ID: res.ID, URI: uri, Text: body, Tags: tags,
			Target: p.Target}
		return annSavedMsg{ann: a, queued: res.Queued,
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

// annotationModal renders the create/edit dialog.
func (m pagerModel) annotationModal() []string {
	d := m.annDlg
	w := min(max(m.common.width-8, 40), 76)
	inner := w - 4
	title := "Annotate"
	if d.editID != "" {
		title = "Annotation"
	}
	var lines []string
	lines = append(lines, title+": “"+truncateRunes(d.snippet, inner-14)+"”")
	lines = append(lines, "")
	if d.field == 0 {
		lines = append(lines, "> explanation:")
	} else {
		lines = append(lines, "  explanation:")
	}
	bodyLines := strings.Split(string(d.body), "\n")
	// Show the last 8 body lines with a cursor block.
	start := max(len(bodyLines)-8, 0)
	for _, l := range bodyLines[start:] {
		for _, seg := range wrapDisplayLine(l, inner) {
			lines = append(lines, seg)
		}
	}
	if strings.TrimSpace(string(d.body)) == "" {
		lines = append(lines, "(brief explanation; blank line, then detail)")
	}
	lines = append(lines, "")
	scope := "specific (this occurrence)"
	if d.global {
		scope = "global (every occurrence)"
	}
	layerMark := "  "
	if d.field == 1 {
		layerMark = "> "
	}
	lines = append(lines, layerMark+"Layers: "+string(d.layers))
	lines = append(lines, "Scope: "+scope)
	lines = append(lines, "")
	if d.confirmDelete {
		lines = append(lines, "Delete this annotation? y/n")
	} else {
		hint := "Tab layers · Ctrl+G scope · Ctrl+S save · Esc cancel"
		if d.editID != "" {
			hint += " · Ctrl+D delete"
		}
		lines = append(lines, hint)
	}
	// Cursor marker on the focused field's last line.
	box := []string{"╭" + strings.Repeat("─", w-2) + "╮"}
	for _, l := range lines {
		pad := inner - runewidth.StringWidth(l)
		if pad < 0 {
			l = truncateRunes(l, inner)
			pad = inner - runewidth.StringWidth(l)
		}
		box = append(box, "│ "+l+strings.Repeat(" ", max(pad, 0))+" │")
	}
	box = append(box, "╰"+strings.Repeat("─", w-2)+"╯")
	return box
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

// annotationNodes builds the section: layer rows with
// toggles/counts; the expanded layer's annotations in
// document order beneath it.
func (m *pagerModel) annotationNodes() []*exploreNode {
	if !m.hypEnabled() {
		return []*exploreNode{{
			id: "annotations:unconfigured", provider: "annotations",
			section: sectionAnnotations, kind: exploreInfo,
			label: "Set hypothesis_token_file to annotate",
		}}
	}
	layers := m.annLayers()
	if len(layers) == 0 {
		return []*exploreNode{{
			id: "annotations:empty", provider: "annotations",
			section: sectionAnnotations, kind: exploreInfo,
			label: "No annotations — select text and press a",
		}}
	}
	var out []*exploreNode
	for _, layer := range layers {
		mark := "○"
		if m.ann.active[layer] {
			mark = "●"
		}
		expanded := m.explore.annExpanded == layer
		n := &exploreNode{
			id: "annotations:layer:" + layer, provider: "annotations",
			section: sectionAnnotations, kind: exploreAnnLayer,
			label:    fmt.Sprintf("%s %s (%d)", mark, layer, m.annLayerCount(layer)),
			annLayer: layer, expandable: true, expanded: expanded,
			loaded: true,
		}
		if expanded {
			for _, a := range m.annotationsInLayerDocOrder(layer) {
				q, _ := a.quoteSelector()
				n.children = append(n.children, &exploreNode{
					id: "annotations:ann:" + a.ID, provider: "annotations",
					section: sectionAnnotations, kind: exploreAnnotation,
					label: "“" + truncateRunes(q.Exact, 32) + "” — " +
						truncateRunes(briefOf(a.Text), 40),
					annID: a.ID, parent: n, depth: 1, loaded: true,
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
		for _, l := range a.layers() {
			if l == layer {
				list = append(list, a)
			}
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
				m.navFocus = navFocusBody
				m.tocSel = -1
				m.selIdx = i
				maxOff := max(m.viewport.TotalLineCount()-m.viewport.Height(), 0)
				m.viewport.SetYOffset(clampOffset(
					l.line-m.viewport.Height()/2, maxOff))
				m.refreshContent()
				m.syncTocPanel()
				return nil
			}
		}
	}
	return m.showStatusMessage(pagerStatusMessage{
		"Annotation not located in this document (layer off?)", true})
}

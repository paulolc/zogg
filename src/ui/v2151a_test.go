package ui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/reflow/ansi"
)

// v2.15.1 Part A: annotation surface patch — dialog,
// tooltip, panel, link visibility, hyperlink field.

func mkAnn(id, quote, text string, tags ...string) hypAnnotation {
	return hypAnnotation{ID: id, Text: text, Tags: tags,
		Target: []hypTarget{{Selector: []hypSelector{
			{Type: "TextQuoteSelector", Exact: quote}}}}}
}

func annTestPager(t *testing.T, body string, anns []hypAnnotation,
	active map[string]bool) pagerModel {
	t.Helper()
	m, _ := notesPager(t, body, 120, 40)
	m.common.cfg.HypothesisToken = "x"
	m.common.cfg.HypothesisStateDir = filepath.Join(t.TempDir(), "hyp")
	m.ann.list = anns
	m.ann.active = active
	m.ann.hoverIdx = -1
	m.rebuildAnnotationLinks()
	for i, l := range m.links {
		if l.kind == kindAnnotation {
			m.selIdx = i
			break
		}
	}
	m.annSyncTip()
	return m
}

func annKey(m pagerModel, msg tea.KeyPressMsg) pagerModel {
	m, _ = m.update(msg)
	return m
}

func annType(m pagerModel, s string) pagerModel {
	for _, r := range s {
		m = annKey(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

var (
	keyTabMsg   = tea.KeyPressMsg{Code: tea.KeyTab}
	keyEnterMsg = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEscMsg   = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyRightMsg = tea.KeyPressMsg{Code: tea.KeyRight}
	keyLeftMsg  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyDownMsg  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyUpMsg    = tea.KeyPressMsg{Code: tea.KeyUp}
)

func TestAnnHyperlinkPayload2151(t *testing.T) {
	// Parse: the extra field round-trips.
	var a hypAnnotation
	if err := json.Unmarshal([]byte(
		`{"id":"x","text":"t","zogg_hyperlink":"https://example.com/a"}`),
		&a); err != nil || a.hyperlink() != "https://example.com/a" {
		t.Fatalf("parse hyperlink = %q, %v", a.hyperlink(), err)
	}
	// Send: pointer set, empty clears, nil omits.
	empty := ""
	b, _ := json.Marshal(hypPayload{Hyperlink: &empty})
	if !strings.Contains(string(b), `"zogg_hyperlink":""`) {
		t.Errorf("clearing payload = %s", b)
	}
	b, _ = json.Marshal(hypPayload{})
	if strings.Contains(string(b), "zogg_hyperlink") {
		t.Errorf("nil hyperlink sent: %s", b)
	}

	fake := &fakeHyp{}
	srv := fake.server(t)
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m, _ := notesPager(t, body, 120, 40)
	cfg := hypCfg(t, srv)
	m.common.cfg.HypothesisToken = cfg.HypothesisToken
	m.common.cfg.HypothesisAPIURL = cfg.HypothesisAPIURL
	m.common.cfg.HypothesisStateDir = cfg.HypothesisStateDir
	selectRenderedLine(t, &m, "Narada")
	if cmd := m.openAnnotationDialog(); cmd != nil {
		_ = cmd()
	}
	m.annDlg.editor.setValue("the sage", 0)
	m.annDlg.hyperlink.SetValue("https://example.com/narada")
	m.annDlg.layer = "Glossary"
	cmd := m.saveAnnotationDialog()
	m, _ = m.update(cmd())
	if len(fake.created) == 0 || fake.created[0].Hyperlink == nil ||
		*fake.created[0].Hyperlink != "https://example.com/narada" {
		t.Fatalf("created payload hyperlink = %+v", fake.created)
	}
	if len(m.ann.list) != 1 ||
		m.ann.list[0].hyperlink() != "https://example.com/narada" {
		t.Fatalf("local annotation = %+v", m.ann.list)
	}
	// Clearing on edit sends the empty value.
	if cmd := m.openAnnotationEdit([]string{m.ann.list[0].ID}); cmd != nil {
		_ = cmd()
	}
	m.annDlg.hyperlink.SetValue("")
	cmd = m.saveAnnotationDialog()
	m, _ = m.update(cmd())
	p, ok := fake.patched[m.ann.list[0].ID]
	if !ok || p.Hyperlink == nil || *p.Hyperlink != "" {
		t.Fatalf("clearing PATCH = %+v", fake.patched)
	}
	if m.ann.list[0].hyperlink() != "" {
		t.Errorf("hyperlink not cleared locally")
	}
	// Offline queued payloads carry it too.
	queued := hypPayload{URI: "u", Hyperlink: &empty}
	*queued.Hyperlink = "https://example.com/q"
	if err := saveHypReserve(cfg, hypReserve{
		Queue: []hypQueuedPatch{{ID: "r1", Payload: queued}}}); err != nil {
		t.Fatal(err)
	}
	got := loadHypReserve(cfg)
	if len(got.Queue) != 1 || got.Queue[0].Payload.Hyperlink == nil ||
		*got.Queue[0].Payload.Hyperlink != "https://example.com/q" {
		t.Errorf("queued hyperlink lost: %+v", got.Queue)
	}
}

func TestAnnDialogGrammar2151(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m, _ := notesPager(t, body, 120, 40)
	m.common.cfg.HypothesisToken = "x"
	m.common.cfg.HypothesisStateDir = filepath.Join(t.TempDir(), "hyp")
	// Select the single word Narada: global by default,
	// Default layer preselected (none created yet).
	line := selectRenderedLine(t, &m, "Narada")
	plain := buildPlainMap(m.cleanLines[line]).plain
	col := strings.Index(plain, "Narada")
	m.tsel.anchor = textPoint{line: line, col: col}
	m.tsel.end = textPoint{line: line, col: col + len("Narada") - 1}
	if cmd := m.openAnnotationDialog(); cmd != nil {
		_ = cmd()
	}
	d := m.annDlg
	if d == nil {
		t.Fatal("dialog did not open")
	}
	if d.layer != annDefaultLayer || !d.global {
		t.Errorf("defaults layer=%q global=%v, want Default/true",
			d.layer, d.global)
	}
	if len(d.options) != 1 || d.options[0] != annDefaultLayer {
		t.Errorf("options = %v, want exactly [Default]", d.options)
	}
	plainBox := plainOf(strings.Join(m.annotationModal(), "\n"))
	for _, want := range []string{"ANNOTATE", "Narada", "Explanation",
		"Hyperlink", "Layer", "Default", "Scope",
		"(●) Every occurrence", "(○) This occurrence",
		"SAVE", "CANCEL"} {
		if !strings.Contains(plainBox, want) {
			t.Errorf("dialog missing %q:\n%s", want, plainBox)
		}
	}
	if strings.Contains(plainBox, "REMOVE") {
		t.Error("create dialog shows REMOVE")
	}
	// Tab order (R18): explanation → hyperlink → layer
	// → scope → SAVE → CANCEL → explanation.
	for i, want := range []int{annFocusHyperlink, annFocusLayer,
		annFocusScope, annFocusButtons, annFocusButtons,
		annFocusExplanation} {
		m = annKey(m, keyTabMsg)
		if m.annDlg.focus != want {
			t.Fatalf("tab %d focus = %d, want %d", i, m.annDlg.focus, want)
		}
	}
	// Editor: type, select, undo.
	m = annType(m, "the sage")
	m = annKey(m, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	if m.annDlg.editor.selectedText() != "e" {
		t.Errorf("selection = %q, want e", m.annDlg.editor.selectedText())
	}
	m = annKey(m, tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
	if m.annDlg.editor.value != "the sag" {
		t.Errorf("after undo value = %q", m.annDlg.editor.value)
	}
	// Layer dropdown: Enter opens, Esc closes only.
	m = annKey(m, keyTabMsg) // hyperlink
	m = annKey(m, keyTabMsg) // layer
	m = annKey(m, keyEnterMsg)
	if !m.annDlg.layerOpen {
		t.Fatal("dropdown did not open")
	}
	plainBox = plainOf(strings.Join(m.annotationModal(), "\n"))
	if !strings.Contains(plainBox, annCreateLayer) {
		t.Errorf("dropdown missing create option:\n%s", plainBox)
	}
	m = annKey(m, keyEscMsg)
	if m.annDlg == nil || m.annDlg.layerOpen {
		t.Fatal("Esc did not close list only")
	}
	// Create new layer, then Esc restores previous.
	m = annKey(m, keyEnterMsg)
	m = annKey(m, keyDownMsg) // create new…
	m = annKey(m, keyEnterMsg)
	if !m.annDlg.layerCreating {
		t.Fatal("create-new did not turn into text field")
	}
	m = annType(m, "Glossary")
	m = annKey(m, keyEscMsg)
	if m.annDlg.layer != annDefaultLayer || m.annDlg.layerCreating {
		t.Errorf("Esc restore layer = %q creating=%v",
			m.annDlg.layer, m.annDlg.layerCreating)
	}
	// Create for real: Enter confirms as selected.
	m = annKey(m, keyEnterMsg)
	m = annKey(m, keyDownMsg)
	m = annKey(m, keyEnterMsg)
	m = annType(m, "Glossary")
	m = annKey(m, keyEnterMsg)
	if m.annDlg.layer != "Glossary" || m.annDlg.layerCreating {
		t.Errorf("new layer = %q creating=%v",
			m.annDlg.layer, m.annDlg.layerCreating)
	}
	// Scope toggles with Space and arrows.
	m = annKey(m, keyTabMsg) // scope
	m = annKey(m, tea.KeyPressMsg{Code: ' ', Text: " "})
	if m.annDlg.global {
		t.Error("space did not toggle scope")
	}
	m = annKey(m, keyRightMsg)
	if !m.annDlg.global {
		t.Error("right did not toggle scope back")
	}
	// Esc closes immediately and caches (v2.16.3);
	// reopening the same selection restores the draft.
	m = annKey(m, keyEscMsg)
	if m.annDlg != nil {
		t.Fatal("Esc did not close immediately")
	}
	line = selectRenderedLine(t, &m, "Narada")
	plain = buildPlainMap(m.cleanLines[line]).plain
	col = strings.Index(plain, "Narada")
	m.tsel.anchor = textPoint{line: line, col: col}
	m.tsel.end = textPoint{line: line, col: col + len("Narada") - 1}
	_ = m.openAnnotationDialog()
	if m.annDlg.editor.value != "the sag" ||
		m.annDlg.layer != "Glossary" || !m.annDlg.global {
		t.Errorf("restored draft body=%q layer=%q global=%v",
			m.annDlg.editor.value, m.annDlg.layer, m.annDlg.global)
	}
	m = annKey(m, keyEscMsg)
	if m.annDlg != nil {
		t.Fatal("Esc did not close restored dialog")
	}
	// Empty save errors inline.
	line = selectRenderedLine(t, &m, "Narada")
	plain = buildPlainMap(m.cleanLines[line]).plain
	col = strings.Index(plain, "Narada")
	m.tsel.anchor = textPoint{line: line, col: col}
	m.tsel.end = textPoint{line: line, col: col + len("Narada") - 1}
	_ = m.openAnnotationDialog()
	m.annDlg.editor.setValue("", 0)
	m = annKey(m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.annDlg == nil || m.annDlg.err == "" {
		t.Fatal("empty explanation saved or errored silently")
	}
	if plainBox = plainOf(strings.Join(m.annotationModal(), "\n")); !strings.Contains(plainBox, "⚠") {
		t.Errorf("inline error missing:\n%s", plainBox)
	}
	// Last-used layer is the next dialog's default,
	// present in the options even with no annotation
	// in this document yet.
	m.annDlg = nil
	m.common.dialogCache().annotation = nil // no draft in play
	prefs := loadAnnPrefs(m.common.cfg)
	prefs.LastLayer = "Glossary"
	saveAnnPrefs(m.common.cfg, prefs)
	selectRenderedLine(t, &m, "Narada")
	_ = m.openAnnotationDialog()
	if m.annDlg.layer != "Glossary" {
		t.Errorf("last layer default = %q, want Glossary", m.annDlg.layer)
	}
	found := false
	for _, o := range m.annDlg.options {
		found = found || o == "Glossary"
	}
	if !found || m.annDlg.options[0] != annDefaultLayer {
		t.Errorf("options = %v, want Default first incl. Glossary",
			m.annDlg.options)
	}
}

func TestAnnDialogCtrlSSaves2151(t *testing.T) {
	fake := &fakeHyp{}
	srv := fake.server(t)
	body := "# Purana\n\nNarada sings.\n"
	m, _ := notesPager(t, body, 120, 40)
	cfg := hypCfg(t, srv)
	m.common.cfg.HypothesisToken = cfg.HypothesisToken
	m.common.cfg.HypothesisAPIURL = cfg.HypothesisAPIURL
	m.common.cfg.HypothesisStateDir = cfg.HypothesisStateDir
	selectRenderedLine(t, &m, "Narada")
	_ = m.openAnnotationDialog()
	m = annType(m, "the sage")
	// Ctrl+S from the scope field saves.
	m = annKey(m, keyTabMsg)
	m = annKey(m, keyTabMsg)
	m = annKey(m, keyTabMsg)
	if m.annDlg.focus != annFocusScope {
		t.Fatalf("focus = %d, want scope", m.annDlg.focus)
	}
	var cmd tea.Cmd
	m, cmd = m.update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.annDlg != nil || cmd == nil {
		t.Fatal("Ctrl+S did not save from scope")
	}
	m, _ = m.update(cmd())
	if len(m.ann.list) != 1 || len(fake.created) == 0 {
		t.Fatalf("saved annotations = %d created = %d",
			len(m.ann.list), len(fake.created))
	}
	// Default layer writes no layer tag.
	for _, tag := range fake.created[0].Tags {
		if strings.HasPrefix(tag, hypTagLayerPfx) {
			t.Errorf("Default wrote layer tag %q", tag)
		}
	}
}

func TestAnnTooltipMinimal2151(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage messenger", hypTagAnnotation),
	}, map[string]bool{})
	lay, ok := m.annTooltip()
	if !ok {
		t.Fatal("no tooltip")
	}
	plain := plainOf(strings.Join(lay.rows, "\n"))
	for _, banned := range []string{"▼", "↗", "◀", "▶", "Default", "[",
		"(*)", "( )"} {
		if strings.Contains(plain, banned) {
			t.Errorf("minimal tooltip has chrome %q:\n%s", banned, plain)
		}
	}
	if !strings.Contains(plain, "the sage messenger") {
		t.Errorf("tooltip text missing:\n%s", plain)
	}
	if lay.width > annTipMaxW || lay.boxH > annTipMaxH {
		t.Errorf("geometry %dx%d over max", lay.width, lay.boxH)
	}
	for i, r := range lay.rows {
		if w := ansi.PrintableRuneWidth(r); w != lay.width {
			t.Errorf("row %d width %d, want %d: %q", i, w,
				lay.width, plainOf(r))
		}
	}
	// Segment highlighted reverse+underlined.
	view := m.View()
	if !strings.Contains(view, gramWalkOn+"\x1b[4m"+"Narada") {
		t.Error("active segment not bold-inverse+underlined")
	}
}

func TestAnnTooltipPaging2151(t *testing.T) {
	brief := "In the opening chapters Maitreya bows to Parashara " +
		"and asks a series of foundational cosmological and " +
		"theological questions about creation preservation and " +
		"dissolution the ages of the world and the genealogies " +
		"of sages and kings and the duties of every order"
	detail := "The detail continues at length with more names " +
		"and places and lineages until the final marker ZZZEND."
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", brief+"\n\n"+detail, hypTagAnnotation),
	}, map[string]bool{})
	lay, ok := m.annTooltip()
	if !ok || lay.pages <= 1 {
		t.Fatalf("pages = %d, want paging", lay.pages)
	}
	if lay.width > annTipMaxW || lay.boxH > annTipMaxH {
		t.Errorf("geometry %dx%d over max", lay.width, lay.boxH)
	}
	plain := plainOf(strings.Join(lay.rows, "\n"))
	if strings.Contains(plain, "ZZZEND") {
		t.Error("first page reaches detail end")
	}
	if !strings.Contains(strings.Join(lay.rows, "\n"), "\x1b[2m◀") {
		t.Error("unavailable ◀ not dimmed on first page")
	}
	if !strings.Contains(plain, "…") || !strings.Contains(plain, "◀ ▶") {
		t.Errorf("paging chrome missing:\n%s", plain)
	}
	// R29: one annotation from one layer — no layer
	// selector or indicator at all, paging included.
	if strings.Contains(plain, "▼") || strings.Contains(plain, "Default") {
		t.Errorf("single layer shows layer chrome while paging:\n%s", plain)
	}
	firstLast := plainOf(lay.rows[lay.boxH-2])
	// Alt+Right pages; overlap: next page starts at the
	// word that began this page's last line.
	m = annKey(m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt})
	lay2, _ := m.annTooltip()
	if lay2.page != 1 {
		t.Fatalf("page = %d, want 1", lay2.page)
	}
	firstWord := strings.Fields(strings.Trim(firstLast, "│ "))[0]
	secondFirst := plainOf(lay2.rows[1])
	if !strings.Contains(secondFirst, firstWord) {
		t.Errorf("no one-line overlap: last %q next first %q",
			firstLast, secondFirst)
	}
	// Page to the end: detail reached, ▶ dimmed.
	for i := 0; i < 20; i++ {
		m = annKey(m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt})
	}
	lay3, _ := m.annTooltip()
	plain3 := plainOf(strings.Join(lay3.rows, "\n"))
	if !strings.Contains(plain3, "ZZZEND") {
		t.Errorf("last page missing detail end:\n%s", plain3)
	}
	if !strings.Contains(strings.Join(lay3.rows, "\n"), "\x1b[2m▶") {
		t.Error("unavailable ▶ not dimmed on last page")
	}
	// Alt+Left pages back; plain Right walks controls.
	m = annKey(m, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt})
	if lay4, _ := m.annTooltip(); lay4.page != lay3.page-1 {
		t.Errorf("alt+left page = %d, want %d", lay4.page, lay3.page-1)
	}
}

func TestAnnTooltipLayersHyperlink2151(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	gloss := mkAnn("g1", "Narada", "glossary sense",
		hypTagAnnotation, hypTagLayerPfx+"Glossary")
	gloss.Hyperlink = "https://example.com/narada"
	def := mkAnn("d1", "Narada", "default sense",
		hypTagAnnotation, hypTagGlobal)
	m := annTestPager(t, body, []hypAnnotation{def, gloss},
		map[string]bool{"Glossary": true})
	lay, ok := m.annTooltip()
	if !ok {
		t.Fatal("no tooltip")
	}
	// Specific before global: Glossary shown first.
	if lay.shown.ID != "g1" {
		t.Fatalf("shown = %s, want specific Glossary first", lay.shown.ID)
	}
	plain := plainOf(strings.Join(lay.rows, "\n"))
	if !strings.Contains(plain, "↗") || !strings.Contains(plain, "▼ Glossary") {
		t.Errorf("hyperlink tab / selector missing:\n%s", plain)
	}
	for i, r := range lay.rows {
		if w := ansi.PrintableRuneWidth(r); w != lay.width {
			t.Errorf("row %d width %d want %d: %q", i, w, lay.width,
				plainOf(r))
		}
	}
	// ↗ is a click target following the hyperlink.
	rect := lay.controls[annCtlLink]
	cmd, claimed := m.annMousePress(rect.x, rect.y)
	if !claimed || cmd == nil {
		t.Fatal("↗ click not claimed / no follow command")
	}
	m.ann.tipPress = false
	m.loadState = &loadTracker{} // the click began a load; Esc would cancel it first
	// Alt+Down cycles layers.
	m = annKey(m, tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModAlt})
	lay, _ = m.annTooltip()
	if lay.shown.ID != "d1" {
		t.Fatalf("after cycle shown = %s, want Default", lay.shown.ID)
	}
	if plain = plainOf(strings.Join(lay.rows, "\n")); !strings.Contains(plain, "▼ Default") {
		t.Errorf("selector label after cycle:\n%s", plain)
	}
	// Walk Right into controls, to the layer selector,
	// Enter opens the unboxed list, Down+Enter chooses.
	m = annKey(m, keyRightMsg)
	if m.ann.tipFocus == annCtlNone {
		t.Fatal("Right did not enter tooltip controls")
	}
	for i := 0; i < 6 && m.ann.tipFocus != annCtlLayer; i++ {
		m = annKey(m, keyRightMsg)
	}
	if m.ann.tipFocus != annCtlLayer {
		t.Fatalf("walk did not reach selector, focus=%d", m.ann.tipFocus)
	}
	m = annKey(m, keyEnterMsg)
	if !m.ann.tipListOpen {
		t.Fatal("selector Enter did not open list")
	}
	lay, _ = m.annTooltip()
	plain = plainOf(strings.Join(lay.rows, "\n"))
	if !strings.Contains(plain, "Glossary") || !strings.Contains(plain, "Default") {
		t.Errorf("layer list missing entries:\n%s", plain)
	}
	m = annKey(m, keyUpMsg)
	m = annKey(m, keyEnterMsg)
	if m.ann.tipListOpen {
		t.Fatal("list Enter did not close")
	}
	if lay, _ = m.annTooltip(); lay.shown.ID != "g1" {
		t.Errorf("list choice shown = %s, want Glossary", lay.shown.ID)
	}
	// Esc returns from control to segment.
	m = annKey(m, keyEscMsg)
	if m.ann.tipFocus != annCtlNone {
		t.Error("Esc did not return to segment")
	}
	// `a` edits the annotation currently shown.
	m = annKey(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.annDlg == nil || m.annDlg.editID != "g1" {
		t.Fatalf("a edited %+v, want g1", m.annDlg)
	}
	if m.annDlg.hyperlink.Value() != "https://example.com/narada" ||
		m.annDlg.layer != "Glossary" {
		t.Errorf("edit fields link=%q layer=%q",
			m.annDlg.hyperlink.Value(), m.annDlg.layer)
	}
	// R29: single layer with hyperlink — ↗ stays, but no
	// layer selector or indicator.
	m2 := annTestPager(t, body, []hypAnnotation{gloss},
		map[string]bool{"Glossary": true})
	lay2, _ := m2.annTooltip()
	plain2 := plainOf(strings.Join(lay2.rows, "\n"))
	if strings.Contains(plain2, "▼") || strings.Contains(plain2, "Glossary") {
		t.Errorf("single-layer layer chrome shown:\n%s", plain2)
	}
	if !strings.Contains(plain2, "↗") {
		t.Errorf("single-layer hyperlink tab missing:\n%s", plain2)
	}
}

func TestAnnLinksToggle2151(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage", hypTagAnnotation),
	}, map[string]bool{})
	m.selIdx = -1
	m.annSyncTip()
	if view := m.View(); !strings.Contains(view, "Narada\x1b[24m") &&
		!strings.Contains(view, "\x1b[4mNarada") {
		t.Error("links not hyperlinked at rest when shown")
	}
	m = annKey(m, tea.KeyPressMsg{Code: 'A', Text: "A"})
	if !m.ann.linksHidden {
		t.Fatal("A did not hide links")
	}
	if !strings.Contains(m.statusMessage, "hidden") {
		t.Errorf("status = %q, want hidden report", m.statusMessage)
	}
	if prefs := loadAnnPrefs(m.common.cfg); prefs.LinksHidden == nil ||
		!*prefs.LinksHidden {
		t.Error("hidden state not remembered")
	}
	if view := m.View(); strings.Contains(view, "\x1b[4mNarada") {
		t.Error("hidden links still hyperlinked at rest")
	}
	// Still walkable/hoverable with tooltip + highlight.
	for i, l := range m.links {
		if l.kind == kindAnnotation {
			m.selIdx = i
		}
	}
	m.annSyncTip()
	if view := m.View(); !strings.Contains(view,
		gramWalkOn+"\x1b[4m"+"Narada") {
		t.Error("hidden link not highlighted on walk")
	}
	if _, ok := m.annTooltip(); !ok {
		t.Error("hidden link has no tooltip on walk")
	}
	m = annKey(m, tea.KeyPressMsg{Code: 'A', Text: "A"})
	if m.ann.linksHidden || !strings.Contains(m.statusMessage, "shown") {
		t.Errorf("A did not show again: %q", m.statusMessage)
	}
	// Config seeds before first use.
	m2, _ := notesPager(t, body, 120, 40)
	m2.common.cfg.HypothesisStateDir = filepath.Join(t.TempDir(), "hyp")
	m2.common.cfg.AnnotationsStyle = "invisible"
	m2.ann.linksHiddenSet = false // config precedes first render in life
	m2.resolveAnnLinksHidden()
	if !m2.ann.linksHidden {
		t.Error("annotations_style invisible did not seed hidden")
	}
}

func TestAnnPanelNodes2151(t *testing.T) {
	body := "# Purana\n\nNarada sings. Vishnu rests. Brahma creates.\n"
	gloss := mkAnn("g1", "Vishnu", "preserver",
		hypTagAnnotation, hypTagLayerPfx+"Glossary", hypTagGlobal)
	gloss.Hyperlink = "https://example.com/vishnu"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("d1", "Narada", "sage", hypTagAnnotation),
		gloss,
		mkAnn("t1", "Brahma", "creator",
			hypTagAnnotation, hypTagLayerPfx+"Tradition"),
	}, map[string]bool{"Glossary": true})
	nodes := m.annotationNodes()
	if len(nodes) != 3 || nodes[0].annLayer != "Default" ||
		nodes[1].annLayer != "Glossary" || nodes[2].annLayer != "Tradition" {
		t.Fatalf("panel order = %+v", nodes)
	}
	if nodes[0].label != "[✓] Default (1)" ||
		nodes[1].label != "[✓] Glossary (1)" ||
		nodes[2].label != "[ ] Tradition (1)" {
		t.Errorf("labels = %q %q %q", nodes[0].label,
			nodes[1].label, nodes[2].label)
	}
	// Expanded: count gone, snippets listed with ↗.
	m.explore.annExpanded = "Glossary"
	nodes = m.annotationNodes()
	if nodes[1].label != "[✓] Glossary" {
		t.Errorf("expanded label keeps count: %q", nodes[1].label)
	}
	if len(nodes[1].children) != 1 ||
		nodes[1].children[0].label != "Vishnu ↗" {
		t.Errorf("expanded children = %+v", nodes[1].children)
	}
	// Right expands/collapses a layer row in EXPLORE.
	m.explore.section = sectionAnnotations
	m.rebuildExploreRows()
	for i, row := range m.explore.rows {
		if row.kind == exploreAnnLayer && row.annLayer == "Default" {
			m.tocSel = i
		}
	}
	if _, ok := m.exploreKey(keyRightMsg); !ok ||
		m.explore.annExpanded != "Default" {
		t.Errorf("Right did not expand Default (expanded=%q)",
			m.explore.annExpanded)
	}
	// Space toggles enable.
	for i, row := range m.explore.rows {
		if row.kind == exploreAnnLayer && row.annLayer == "Default" {
			m.tocSel = i
		}
	}
	m.exploreKey(tea.KeyPressMsg{Code: ' ', Text: " "})
	if m.annLayerEnabled("Default") {
		t.Error("Space did not disable Default")
	}
}

func TestAnnEditRemove2151(t *testing.T) {
	fake := &fakeHyp{}
	srv := fake.server(t)
	body := "# Purana\n\nNarada sings.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage", hypTagAnnotation),
	}, map[string]bool{})
	cfg := hypCfg(t, srv)
	m.common.cfg.HypothesisAPIURL = cfg.HypothesisAPIURL
	m.common.cfg.HypothesisStateDir = cfg.HypothesisStateDir
	m = annKey(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.annDlg == nil || m.annDlg.editID != "a1" {
		t.Fatal("edit did not open")
	}
	plain := plainOf(strings.Join(m.annotationModal(), "\n"))
	for _, want := range []string{"ANNOTATION", "SAVE", "REMOVE", "CANCEL"} {
		if !strings.Contains(plain, want) {
			t.Errorf("edit dialog missing %q", want)
		}
	}
	for i := 0; i < 4; i++ {
		m = annKey(m, keyTabMsg)
	}
	m = annKey(m, keyRightMsg) // REMOVE
	m = annKey(m, keyEnterMsg)
	if m.annDlg == nil || !m.annDlg.confirmDelete ||
		m.annDlg.confirmButton != 1 {
		t.Fatal("REMOVE did not confirm with cancel default")
	}
	m = annKey(m, keyEscMsg) // back to editing
	if m.annDlg == nil || m.annDlg.confirmDelete {
		t.Fatal("Esc did not leave remove confirm")
	}
	m = annKey(m, keyEnterMsg) // buttons focus kept, REMOVE
	m = annKey(m, keyLeftMsg)  // REMOVE in confirm
	var cmd tea.Cmd
	m, cmd = m.update(keyEnterMsg)
	if m.annDlg != nil || cmd == nil {
		t.Fatal("confirmed remove did not delete")
	}
	m, _ = m.update(cmd())
	if len(m.ann.list) != 0 {
		t.Errorf("annotations after delete = %d", len(m.ann.list))
	}
}

func TestAnnTooltipPlacement2151(t *testing.T) {
	body := "# Purana\n\nNarada sings to Vishnu.\n"
	m := annTestPager(t, body, []hypAnnotation{
		mkAnn("a1", "Narada", "the sage messenger of the gods",
			hypTagAnnotation),
	}, map[string]bool{})
	lay, ok := m.annTooltip()
	if !ok {
		t.Fatal("no tooltip")
	}
	// Segment near the top: flips below, never clamped
	// over it, and stays in frame.
	link, _ := m.activeAnnLink()
	segRow := link.frags[0].line - m.viewport.YOffset() +
		m.topChromeHeight()
	if lay.y < 0 || lay.y+len(lay.rows) > m.common.height {
		t.Errorf("tooltip out of frame y=%d h=%d", lay.y, len(lay.rows))
	}
	if segRow < lay.boxH && lay.y <= segRow {
		t.Errorf("tooltip not flipped below top segment: y=%d seg=%d",
			lay.y, segRow)
	}
	// Segment at the right edge: flips left.
	for i := range m.links {
		if m.links[i].kind == kindAnnotation {
			m.links[i].frags[0].cstart = 112
			m.links[i].frags[0].cend = 118
			m.links[i].col = 112
			m.selIdx = i
		}
	}
	m.ann.tipKey = ""
	m.annSyncTip()
	lay, ok = m.annTooltip()
	if !ok || lay.x+lay.width > m.common.width || lay.x >= 112 {
		t.Errorf("right-edge flip x=%d w=%d", lay.x, lay.width)
	}
	// Narrow terminal shrinks the box.
	m.common.width = 34
	lay, _ = m.annTooltip()
	if lay.width > 34 {
		t.Errorf("narrow width = %d", lay.width)
	}
	for i, r := range lay.rows {
		if w := ansi.PrintableRuneWidth(r); w != lay.width {
			t.Errorf("narrow row %d width %d want %d: %q",
				i, w, lay.width, plainOf(r))
		}
	}
}

package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for v2.4.1 (Paulo, Dec 12, 2026): breadcrumb
// separator not underlined, search autocomplete dropdown,
// proper dialog buttons with a quit dialog on every quit
// path.

func TestBreadcrumbSeparatorNotUnderlined(t *testing.T) {
	body := "# Alpha\n\nintro\n\n## Beta\n\n" +
		strings.Repeat("filler line\n\n", 30) +
		"### Gamma\n\n" + strings.Repeat("more filler\n\n", 30)
	m := renderCrumbPager(t, body, 120, 24)
	// Scroll so Gamma has left the screen: nearest Gamma,
	// ancestors Beta and Alpha with separators between.
	m.viewport.SetYOffset(m.toc[2].endLine + 5)
	bar, spans := m.breadcrumbView()
	if len(spans) < 3 {
		t.Fatalf("spans = %d, want nearest + 2 ancestors; bar %q",
			len(spans), plainOf(bar))
	}
	if !strings.Contains(bar, crumbSepStyleOn+crumbSep+crumbStyleOff) {
		t.Errorf("separator not dim-only: %q", bar)
	}
	if strings.Contains(bar, crumbAncestorStyleOn+crumbSep) ||
		strings.Contains(bar, crumbHoverStyleOn+crumbSep) {
		t.Errorf("separator underlined: %q", bar)
	}
	// Ancestor text itself stays underlined; hover too.
	if !strings.Contains(bar, crumbAncestorStyleOn+"Beta"+crumbStyleOff) {
		t.Errorf("ancestor text not underlined: %q", bar)
	}
	m.crumbHover = spans[1].idx
	bar, _ = m.breadcrumbView()
	if !strings.Contains(bar, crumbHoverStyleOn+"Beta"+crumbStyleOff) {
		t.Errorf("hover text not white-bold-underlined: %q", bar)
	}
	if strings.Contains(bar, crumbHoverStyleOn+crumbSep) {
		t.Errorf("hover leaked underline onto separator: %q", bar)
	}
}

func TestSearchSuggestionsRanking(t *testing.T) {
	plain := "apple apples apple application banana apple " +
		"apples apply banana applied"
	got := searchSuggestions(plain, "appl")
	// apple(3) first; apples(2); then count-1 words in
	// first-appearance order: application, apply, applied.
	want := []searchSuggestion{
		{"apple", 3}, {"apples", 2}, {"application", 1},
		{"apply", 1}, {"applied", 1},
	}
	if len(got) != len(want) {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("suggestion %d = %v, want %v", i, got[i], want[i])
		}
	}
	// A word equal to the query is not suggested.
	if got := searchSuggestions("apple apples", "apple"); len(got) != 1 ||
		got[0].word != "apples" {
		t.Errorf("exact-word suggestions = %v, want [apples]", got)
	}
	// Smart-case: uppercase query is case-sensitive.
	if got := searchSuggestions("Apple apple", "App"); len(got) != 1 ||
		got[0].word != "Apple" {
		t.Errorf("smart-case suggestions = %v, want [Apple]", got)
	}
	// At most six rows.
	many := "aa1 aa2 aa3 aa4 aa5 aa6 aa7 aa8"
	if got := searchSuggestions(many, "aa"); len(got) != 6 {
		t.Errorf("suggestions = %d, want cap 6", len(got))
	}
	if got := searchSuggestions(plain, ""); got != nil {
		t.Errorf("empty query suggestions = %v, want nil", got)
	}
}

func TestSearchDropdownTabAndClick(t *testing.T) {
	body := "# Doc\n\napple apples apple application banana\n"
	m := renderCrumbPager(t, body, 100, 24)
	m, _ = m.update(key('/'))
	m = typeKeys(m, "appl")
	if m.search.query != "appl" {
		t.Fatalf("query = %q, want appl (no auto-completion)", m.search.query)
	}
	view := plainOf(m.View())
	for _, want := range []string{"apple  2", "apples  1", "application  1"} {
		if !strings.Contains(view, want) {
			t.Errorf("dropdown missing %q:\n%s", want, view)
		}
	}
	// Tab completes to the first suggestion only.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.search.query != "apple" {
		t.Errorf("after Tab query = %q, want apple", m.search.query)
	}
	// Esc still cancels outright, dropdown and all.
	m, _ = m.update(kEsc)
	if m.search != nil {
		t.Error("Esc did not cancel search")
	}
	// Clicking a suggestion completes to that row.
	m, _ = m.update(key('/'))
	m.search.input.SetValue("appl")
	m.search.query = "appl"
	m.recomputeSearch()
	ox, oy, _, n, ok := m.searchDropdownOrigin()
	if !ok || n < 2 {
		t.Fatalf("dropdown origin ok=%v n=%d", ok, n)
	}
	m, _ = m.update(tea.MouseClickMsg{X: ox + 1, Y: oy + 1, Button: tea.MouseLeft})
	if m.search == nil || m.search.query != "apples" {
		t.Errorf("click completion query = %v, want apples", m.search)
	}
}

func quitTestModel(t *testing.T, shell bool) model {
	t.Helper()
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Resume: false}
	if shell {
		root, _ := shellFixture(t)
		cfg.ShellMode = true
		cfg.ShellRoot = root
	}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.stash.setSize(120, 36)
	m.pager.setSize(120, 36)
	return m
}

func TestQuitDialogDefaultsAndKeys(t *testing.T) {
	m := quitTestModel(t, false)
	// Esc from the listing opens it (new in v2.4.1).
	m2, _ := m.Update(kEsc)
	m = m2.(model)
	if m.quitDlg == nil {
		t.Fatal("Esc in listing did not open quit dialog")
	}
	view := plainOf(m.View().Content)
	if !strings.Contains(view, "Quit?") ||
		strings.Contains(view, "Log Off") ||
		!strings.Contains(view, "< QUIT >") ||
		!strings.Contains(view, "< STAY >") {
		t.Errorf("quit dialog wrong outside shell mode:\n%s", view)
	}
	// STAY selected by default: Enter stays.
	if m.quitDlg.selected != 1 {
		t.Errorf("selected = %d, want 1 (STAY)", m.quitDlg.selected)
	}
	m2, cmd := m.Update(kEnter)
	m = m2.(model)
	if cmd != nil || m.quitDlg != nil {
		t.Error("Enter on default STAY did not stay")
	}
	// q opens; Left moves to QUIT; Enter quits.
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	m2, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = m2.(model)
	if m.quitDlg.selected != 0 {
		t.Errorf("selected = %d after Left, want 0 (QUIT)", m.quitDlg.selected)
	}
	_, cmd = m.Update(kEnter)
	if cmd == nil {
		t.Error("Enter on QUIT did not quit")
	}
	// Ctrl+C opens; Esc stays; y quits.
	m2, _ = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = m2.(model)
	if m.quitDlg == nil {
		t.Fatal("Ctrl+C did not open quit dialog")
	}
	m2, _ = m.Update(kEsc)
	m = m2.(model)
	if m.quitDlg != nil {
		t.Error("Esc in quit dialog did not stay")
	}
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	_, cmd = m.Update(key('y'))
	if cmd == nil {
		t.Error("y shortcut did not quit")
	}
}

func TestQuitDialogShellTitleAndButtonClick(t *testing.T) {
	m := quitTestModel(t, true)
	m2, _ := m.Update(key('q'))
	m = m2.(model)
	if view := plainOf(m.View().Content); !strings.Contains(view, "Quit (Log Off)?") {
		t.Errorf("shell quit title missing:\n%s", view)
	}
	// Click STAY: stays.
	box, inner := quitModal(m.common.styles, 120, true, m.quitDlg)
	ox, oy := modalOrigin(120, 36, box)
	_, spans := modalButtonsRow(m.common.styles, inner, m.quitDlg.buttons())
	btnY := oy + len(box) - 4
	m2, cmd := m.Update(tea.MouseClickMsg{
		X: ox + 2 + spans[1][0] + 1, Y: btnY, Button: tea.MouseLeft})
	m = m2.(model)
	if cmd != nil || m.quitDlg != nil {
		t.Error("clicking STAY did not stay")
	}
	// Click QUIT: quits.
	m2, _ = m.Update(key('q'))
	m = m2.(model)
	box, inner = quitModal(m.common.styles, 120, true, m.quitDlg)
	ox, oy = modalOrigin(120, 36, box)
	_, spans = modalButtonsRow(m.common.styles, inner, m.quitDlg.buttons())
	btnY = oy + len(box) - 4
	_, cmd = m.Update(tea.MouseClickMsg{
		X: ox + 2 + spans[0][0] + 1, Y: btnY, Button: tea.MouseLeft})
	if cmd == nil {
		t.Error("clicking QUIT did not quit")
	}
}

func TestEscInListingFilterFirst(t *testing.T) {
	m := quitTestModel(t, false)
	// Filtering: Esc is the stash's, no quit dialog.
	m.stash.filterState = filtering
	m2, _ := m.Update(kEsc)
	m = m2.(model)
	if m.quitDlg != nil {
		t.Error("Esc while filtering opened quit dialog")
	}
	// Filter applied: Esc clears it, still no dialog.
	m.stash.filterState = filterApplied
	m2, _ = m.Update(kEsc)
	m = m2.(model)
	if m.quitDlg != nil {
		t.Error("Esc with filter applied opened quit dialog")
	}
	if m.stash.filterState != unfiltered {
		t.Error("Esc did not clear applied filter")
	}
}

func TestSaveAndOpenButtons(t *testing.T) {
	m := renderCrumbPager(t, saveBody, 120, 36)
	m, _ = m.update(key('s'))
	view := plainOf(m.View())
	if !strings.Contains(view, "< SAVE >") || !strings.Contains(view, "< CANCEL >") {
		t.Errorf("Save As buttons missing:\n%s", view)
	}
	// Click CANCEL closes the dialog.
	box, inner, buttons := m.saveAsModal()
	ox, oy := modalOrigin(120, 36, box)
	_, spans := modalButtonsRow(m.common.styles, inner, buttons)
	m, _ = m.update(tea.MouseClickMsg{
		X: ox + 2 + spans[1][0] + 1, Y: oy + len(box) - 4,
		Button: tea.MouseLeft})
	if m.saveAs != nil {
		t.Error("clicking CANCEL did not close Save As")
	}

	// Open dialog buttons.
	mm := quitTestModel(t, false)
	m2, _ := mm.Update(key('o'))
	mm = m2.(model)
	if mm.openDlg == nil {
		t.Fatal("o did not open the Open dialog")
	}
	view = plainOf(mm.View().Content)
	if !strings.Contains(view, "< OPEN >") || !strings.Contains(view, "< CANCEL >") {
		t.Errorf("Open buttons missing:\n%s", view)
	}
	box, inner, buttons = mm.openDialogModal()
	ox, oy = modalOrigin(120, 36, box)
	_, spans = modalButtonsRow(mm.common.styles, inner, buttons)
	m2, _ = mm.Update(tea.MouseClickMsg{
		X: ox + 2 + spans[1][0] + 1, Y: oy + len(box) - 4,
		Button: tea.MouseLeft})
	mm = m2.(model)
	if mm.openDlg != nil {
		t.Error("clicking CANCEL did not close Open dialog")
	}
}

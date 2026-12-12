package ui

import (
	"fmt"
	"strings"
	"testing"

)

// Tests for design B15 (in-page search), settled Dec 9 and
// Dec 12, 2026.

func searchBody() string {
	var b strings.Builder
	b.WriteString("# Search Doc\n\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "Filler paragraph %d with plain words.\n\n", i)
		if i%10 == 0 {
			b.WriteString("A needle hides here.\n\n")
		}
	}
	b.WriteString("Final Needle capitalised.\n")
	return b.String()
}

func typeKeys(m pagerModel, s string) pagerModel {
	for _, r := range s {
		m, _ = m.update(key(r))
	}
	return m
}

func TestSearchIncrementalSmartCaseAndStep(t *testing.T) {
	m := renderCrumbPager(t, searchBody(), 100, 24)

	m, _ = m.update(key('/'))
	if m.search == nil || !m.search.editing {
		t.Fatal("/ did not open the search input")
	}
	// Incremental: highlights appear as the string is typed.
	m = typeKeys(m, "needle")
	if got := len(m.search.occ); got != 4 {
		t.Fatalf("occurrences = %d, want 4 (smart-case: 3 lower + 1 capital)", got)
	}
	if view := m.View(); !strings.Contains(view, searchCurOn) {
		t.Error("occurrence highlight missing while typing")
	}
	if view := plainOf(m.View()); !strings.Contains(view, "/needle") {
		t.Errorf("search input line missing: %q", view)
	}

	// Enter confirms to the nearest occurrence at/after view.
	m, _ = m.update(kEnter)
	if m.search == nil || m.search.editing {
		t.Fatal("Enter did not confirm the search")
	}
	if m.search.cur != 0 {
		t.Errorf("cur = %d, want 0", m.search.cur)
	}
	if note := m.searchNote(); note != "1/4  /needle" {
		t.Errorf("searchNote = %q", note)
	}
	if m.searchQuery != "needle" {
		t.Errorf("remembered query = %q", m.searchQuery)
	}

	// n/N step; wrapping reports.
	m, _ = m.update(key('n'))
	m, _ = m.update(key('n'))
	m, _ = m.update(key('n'))
	if m.search.cur != 3 {
		t.Fatalf("cur after 3n = %d, want 3", m.search.cur)
	}
	m, cmd := m.update(key('n'))
	if m.search.cur != 0 {
		t.Errorf("cur after wrap = %d, want 0", m.search.cur)
	}
	if cmd == nil || !strings.Contains(m.statusMessage, "wrapped") {
		t.Errorf("wrap notice missing (status %q)", m.statusMessage)
	}
	// The wrap status message dismisses first; then N wraps back.
	m, _ = m.update(kEsc)
	if m.search == nil {
		t.Fatal("Esc dismissed the search instead of the status message")
	}
	m, _ = m.update(key('N'))
	if m.search.cur != 3 {
		t.Errorf("cur after N wrap = %d, want 3", m.search.cur)
	}

	// Esc clears the active search before history Previous.
	m, _ = m.update(kEsc) // dismiss wrap notice if present
	if m.search != nil {
		m, _ = m.update(kEsc)
	}
	if m.search != nil {
		t.Error("Esc did not clear the active search")
	}
	// The string is remembered and pre-fills the next `/`.
	m, _ = m.update(key('/'))
	if m.search == nil || m.search.input.Value() != "needle" {
		t.Errorf("pre-fill = %v, want needle", m.search)
	}
}

func TestSearchSmartCaseSensitive(t *testing.T) {
	occ := findOccurrences("Needle needle NEEDLE\n", "Needle")
	if len(occ) != 1 {
		t.Errorf("case-sensitive occurrences = %d, want 1", len(occ))
	}
	occ = findOccurrences("Needle needle NEEDLE\n", "needle")
	if len(occ) != 3 {
		t.Errorf("smart-case occurrences = %d, want 3", len(occ))
	}
}

func TestSearchEscCancelsInputRestoring(t *testing.T) {
	m := renderCrumbPager(t, searchBody(), 100, 24)
	m.viewport.SetYOffset(10)
	m, _ = m.update(key('/'))
	m = typeKeys(m, "needle")
	m, _ = m.update(kEsc)
	if m.search != nil {
		t.Error("Esc did not cancel the search input")
	}
	if m.viewport.YOffset() != 10 {
		t.Errorf("YOffset = %d, want restored 10", m.viewport.YOffset())
	}
}

func TestSearchNoOccurrences(t *testing.T) {
	m := renderCrumbPager(t, searchBody(), 100, 24)
	m, _ = m.update(key('/'))
	m = typeKeys(m, "zzzz")
	m, _ = m.update(kEnter)
	if m.search != nil {
		t.Error("search stayed active with no occurrences")
	}
	if !strings.Contains(m.statusMessage, "No occurrences") {
		t.Errorf("status = %q, want no-occurrences message", m.statusMessage)
	}
}

func TestSearchInSourceView(t *testing.T) {
	m := renderCrumbPager(t, searchBody(), 100, 24)
	m.enterSourceView()
	m, _ = m.update(key('/'))
	m = typeKeys(m, "needle")
	if m.search == nil || len(m.search.occ) != 4 {
		t.Fatalf("source search occ = %v", m.search)
	}
	m, _ = m.update(kEnter)
	m, _ = m.update(key('n'))
	if m.search.cur != 1 {
		t.Errorf("source cur = %d, want 1", m.search.cur)
	}
	// Esc clears the search before exiting source view.
	m, _ = m.update(kEsc)
	if !m.sourceView {
		t.Error("Esc exited source view instead of clearing search")
	}
	if m.search != nil {
		t.Error("Esc did not clear source search")
	}
	// Toggling back also clears.
	m, _ = m.update(key('/'))
	m = typeKeys(m, "needle")
	m, _ = m.update(kEnter)
	m.exitSourceView()
	if m.search != nil {
		t.Error("toggling back did not clear the search")
	}
}

func TestSearchClearsTextSelection(t *testing.T) {
	m := renderCrumbPager(t, searchBody(), 100, 24)
	m.tsel.active = true
	m.openSearch()
	if m.tsel.active {
		t.Error("starting a search kept the text selection")
	}
}


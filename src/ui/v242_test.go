package ui

import (
	"strings"
	"testing"
)

// Tests for v2.4.2 (Paulo, Dec 12, 2026): v2.4.1 was not
// accepted — the search autocomplete dropdown and the dialog
// buttons/quit dialog are reverted, the breadcrumb separator
// underline fix is kept, and the autocomplete dropdown lands
// where it was meant: the Open dialog (tests in
// opendialog_test.go).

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
	if strings.Contains(bar, gramUnderOn+crumbSep) ||
		strings.Contains(bar, gramBoldOn+crumbSep) {
		t.Errorf("separator styled: %q", bar)
	}
	// Grammar (v2.16.5): nearest underlined, ancestor
	// plain, hover bold — separator untouched.
	if !strings.Contains(bar, gramUnderOn+"Gamma"+gramUnderOff) {
		t.Errorf("nearest text not underlined: %q", bar)
	}
	if strings.Contains(bar, gramUnderOn+"Beta") {
		t.Errorf("ancestor text underlined: %q", bar)
	}
	m.crumbHover = spans[1].idx
	bar, _ = m.breadcrumbView()
	if !strings.Contains(bar, gramBoldOn+"Beta"+gramBoldOff) {
		t.Errorf("hover text not bold: %q", bar)
	}
	if strings.Contains(bar, gramBoldOn+crumbSep) {
		t.Errorf("hover leaked onto separator: %q", bar)
	}
}

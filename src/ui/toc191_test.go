package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Tests for the v1.9.1 navbar refinements to design B1:
// the Left chain into the panel, entry landing on the current
// section, the bold-default-colour-underline current-section style, the
// boxed panel and strip, title-first jumps, and selection
// restore on exit.

var (
	kLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	kRight = tea.KeyPressMsg{Code: tea.KeyRight}
	kDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	kEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	kEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
)

// --- change 1: the Left chain ---

func TestToc191LeftNoSelectionEntersPanel(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	if m.selIdx != -1 || m.tocSel != -1 {
		t.Fatalf("precondition: selIdx=%d tocSel=%d, want no selection anywhere", m.selIdx, m.tocSel)
	}
	m, _ = m.update(kLeft)
	if m.tocSel < 0 {
		t.Error("left with no selection did not enter the panel")
	}
	if m.hoff != 0 {
		t.Errorf("left panned (hoff=%d) instead of entering the panel", m.hoff)
	}
}

func TestToc191LeftEntersPanelWithNoLinksAtAll(t *testing.T) {
	body := "# Title\n\n## Alpha\n\nAlpha body.\n\n## Beta\n\nBeta body.\n"
	m := renderTocPager(t, body, 300, 24)
	for _, l := range m.links {
		if l.kind != kindFold {
			t.Fatalf("fixture has link %v, want none (fold stops aside)", l)
		}
	}
	m, _ = m.update(kLeft)
	if m.tocSel < 0 {
		t.Error("left in a link-less document did not enter the panel")
	}
}

func TestToc191LeftOnStripExpandsAndEnters(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	if m.tocOpen() {
		t.Fatal("a narrow terminal starts open")
	}
	m, _ = m.update(kLeft)
	if !m.tocOpen() || !m.tocOverlay() {
		t.Error("left on the strip did not expand it as an overlay")
	}
	if m.tocSel < 0 {
		t.Error("left on the strip did not enter the panel")
	}
}

func TestToc191LeftPansInHeadinglessDocument(t *testing.T) {
	body := "Some prose, no headings.\n\n```\n" + strings.Repeat("x", 400) + "\n```\n"
	m := renderTocPager(t, body, 100, 24)
	if len(m.toc) != 0 {
		t.Fatalf("fixture has %d toc entries, want none", len(m.toc))
	}
	m, _ = m.update(kRight)
	if m.hoff <= 0 {
		t.Fatalf("right did not pan a heading-less document (hoff=%d)", m.hoff)
	}
	hoff := m.hoff
	m, _ = m.update(kLeft)
	if m.tocSel != -1 {
		t.Error("left entered a panel in a document without headings")
	}
	if m.hoff >= hoff {
		t.Errorf("left did not pan back: hoff %d -> %d", hoff, m.hoff)
	}
}

func TestToc191RightStillPansWithHeadingsPresent(t *testing.T) {
	body := "# Title\n\nIntro.\n\n```\n" + strings.Repeat("x", 400) + "\n```\n\n## Later\n\nEnd.\n"
	m := renderTocPager(t, body, 300, 24)
	m, _ = m.update(kRight)
	if m.tocSel != -1 {
		t.Error("right entered the panel; it must keep its pan fall-through")
	}
	if m.hoff <= 0 {
		t.Errorf("right did not pan (hoff=%d)", m.hoff)
	}
}

// --- change 2: entry lands on the current section ---

func TestToc191EntryLandsOnCurrentSection(t *testing.T) {
	m := renderTocPager(t, tocLongBody(12), 300, 14)
	for i := 0; i < 3; i++ {
		m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	cur := m.tocCurrent()
	if cur <= 0 {
		t.Fatalf("fixture: current section = %d after scrolling, want a later section", cur)
	}
	m, _ = m.update(kLeft)
	if m.tocSel != cur {
		t.Errorf("entered at entry %d, want the current section %d", m.tocSel, cur)
	}
	// The entered entry's row shows the selection style, and
	// the current-section style is covered by it.
	row := m.tocSel - m.tocOffset + 3 // border, title, empty row (v2.4.6)
	line := strings.Split(m.View(), "\n")[row]
	if !strings.Contains(line, "\x1b[7m") {
		t.Errorf("entered row lacks the reverse-video selection: %q", line)
	}
	if strings.Contains(line, "\x1b[38;5;255m") {
		t.Errorf("entered row shows the current-section style under the selection: %q", line)
	}
	// Moving the selection off the current entry uncovers the
	// underlined mark on it (v2.1.0: plain underline, no
	// longer bold in the default terminal colour).
	m, _ = m.update(kDown)
	if m.tocSel != cur+1 {
		t.Fatalf("down in the panel: tocSel = %d, want %d", m.tocSel, cur+1)
	}
	line = strings.Split(m.View(), "\n")[row]
	if !strings.Contains(line, "\x1b[4m") {
		t.Errorf("current row lacks the underline after the selection moved off: %q", line)
	}
	if strings.Contains(line, "\x1b[7m") {
		t.Errorf("current row still reverse-video after the selection moved off: %q", line)
	}
}

// --- change 3: title-first jumps ---

const toc191MentionBody = `# Title

Jump to [Installation](#installation) now.

## Getting Started

This section exists for tests. The names Installation and
Configuration should be mentioned here in prose first.

### Installation

The real installation section body.

### Configuration

The real configuration section body.

Trailing filler one.

Trailing filler two.

Trailing filler three.

Trailing filler four.
`

func TestToc191HeadingLinesAreTheTitles(t *testing.T) {
	m := renderTocPager(t, toc191MentionBody, 300, 10)
	plain := strings.Split(plainOf(m.cleanContent), "\n")
	if len(m.toc) != 4 {
		t.Fatalf("toc = %+v, want Title/Getting Started/Installation/Configuration", m.toc)
	}
	for _, e := range m.toc {
		got := strings.TrimSpace(plain[e.line])
		if e.level > 1 {
			if want := strings.Repeat("#", e.level) + " " + e.text; got != want {
				t.Errorf("entry %q resolved to line %d (%q), want its heading line %q", e.text, e.line, got, want)
			}
		} else if !strings.EqualFold(got, e.text) {
			// The H1 renders uppercased.
			t.Errorf("entry %q resolved to line %d (%q), not its heading line", e.text, e.line, got)
		}
	}
	inst := m.toc[2]
	if got := strings.TrimSpace(plain[inst.line]); got != "### Installation" {
		t.Errorf("Installation's line = %q, want its heading line", got)
	}
	if anchor := m.anchors["installation"]; anchor != inst.line {
		t.Errorf("anchor #installation = %d, want the heading line %d", anchor, inst.line)
	}
}

func TestToc191NavbarFollowLandsTitleFirst(t *testing.T) {
	m := renderTocPager(t, toc191MentionBody, 300, 10)
	inst := m.toc[2]
	if _, ok := m.followTocEntry(2); !ok {
		t.Fatal("following the Installation entry failed")
	}
	if got := m.viewport.YOffset(); got != inst.line {
		t.Fatalf("top line after follow = %d, want the title line %d", got, inst.line)
	}
	// The heading is the first text line on screen (past
	// the buttons row, breadcrumb and panel).
	first := plainOf(strings.Split(m.View(), "\n")[m.topChromeHeight()])
	if !strings.Contains(first, "Installation") || strings.Contains(first, "mentioned") {
		t.Errorf("first screen line = %q, want the Installation title", first)
	}
	// Following again to the same title is the B6 no-op: no
	// new history stop.
	histBefore := len(m.hist)
	if _, ok := m.followTocEntry(2); !ok {
		t.Fatal("the repeated follow failed")
	}
	if len(m.hist) != histBefore {
		t.Error("a jump to the title already at the top created a history stop")
	}
}

func TestToc191AnchorFollowLandsTitleFirst(t *testing.T) {
	m := renderTocPager(t, toc191MentionBody, 300, 10)
	// Select the [Installation](#installation) link and follow
	// it: the shared jump machinery must land on the title,
	// not on the prose mention in Getting Started.
	// Down onto the paragraph fold stop, Right to the link
	// on its line (paragraph stops, v2.5.1).
	for i := 0; i < 10 && (m.selIdx < 0 || m.links[m.selIdx].dest != "#installation"); i++ {
		m, _ = m.update(kDown)
		if m.selIdx >= 0 && strings.HasPrefix(m.links[m.selIdx].foldKey, "p:") {
			m, _ = m.update(kRight)
		}
	}
	if m.selIdx < 0 || m.links[m.selIdx].dest != "#installation" {
		t.Fatalf("selected link = %v, want the #installation anchor link", m.links)
	}
	m, _ = m.update(kEnter)
	inst := m.toc[2]
	if got := m.viewport.YOffset(); got != inst.line {
		t.Errorf("top line after the anchor follow = %d, want the title line %d", got, inst.line)
	}
}

// --- changes 4 and 5: the boxes ---

func TestToc191OverlayBoxAndPadding(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m.hist = append([]histEntry{{path: "/tmp/prev.md"}}, m.hist...)
	m.histIdx = 1
	m, _ = m.update(key('t'))
	if !m.tocOverlay() {
		t.Fatal("the panel did not open as an overlay")
	}
	view := strings.Split(m.View(), "\n")
	// Row 0 is the BACK/FORWARD row (v2.10.0), row 1 the
	// breadcrumb, the panel box starts at row 2.
	if got := plainOf(view[0]); !strings.HasPrefix(got, "< BACK") {
		t.Errorf("overlay line 0 = %q, want BACK at the top-left edge", got)
	}
	if got := plainOf(view[1]); !strings.HasPrefix(got, "┌─────────┬─────────┬─────┐") {
		t.Errorf("overlay line 1 = %q, want tab tops below the buttons row", got)
	}
	if got := plainOf(view[len(view)-2]); !strings.HasPrefix(got, "└─") || !strings.Contains(got, "┘") {
		t.Errorf("overlay last panel line = %q, want the box's bottom border", got)
	}
	if got := plainOf(view[2]); !strings.HasPrefix(got, "│ HISTORY │ EXPLORE │ TOC │") {
		t.Errorf("overlay line 2 = %q, want the box-tab labels", got)
	}
	if got := plainOf(view[3]); !strings.HasPrefix(got, "├─────────┴─────────┘     └") || !strings.Contains(got, "┐") {
		t.Errorf("overlay line 3 = %q, want the tab junction / panel top border (v2.9.3)", got)
	}
	// The first entry sits two cells in: border + padding.
	if got := plainOf(view[4]); !strings.HasPrefix(got, "│   Title") {
		t.Errorf("overlay line 4 = %q, want the Title entry inside the box", got)
	}
}

func TestToc191StripArrowStyledAsLink(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	h := m.viewport.Height()
	line := strings.Split(m.View(), "\n")[h/2]
	if !strings.Contains(line, ">") {
		t.Fatalf("strip middle row has no `>`: %q", line)
	}
	// The style contract: v1.9.3 removed the underline,
	// v2.4.5 the forced white — the handle chars are bold in
	// the default terminal colour, no fg colour SGR, NOT
	// underlined. (Asserted on the strip row itself — the
	// painted line's text half legitimately carries
	// underlines of its own.)
	row := tocStripRow(h/2, h)
	if !strings.Contains(row, "\x1b[1m") {
		t.Errorf("strip `>` lacks bold: %q", row)
	}
	if strings.Contains(row, "38;") {
		t.Errorf("strip `>` carries a fg colour: %q", row)
	}
	if strings.Contains(row, "\x1b[4m") {
		t.Errorf("strip `>` is underlined; v1.9.3 removed the underline: %q", row)
	}
}

// --- change 6: selection restore on exit ---

func TestToc191RightRestoresEntrySelection(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kDown) // select the first text link
	link := m.selIdx
	if link < 0 {
		t.Fatal("down selected no text link")
	}
	m, _ = m.update(kLeft) // into the panel
	if m.tocSel < 0 || m.selIdx != -1 {
		t.Fatalf("not in the panel: tocSel=%d selIdx=%d", m.tocSel, m.selIdx)
	}
	m, _ = m.update(kRight) // back to the text
	if m.tocSel != -1 {
		t.Error("right did not leave the panel")
	}
	if m.selIdx != link {
		t.Errorf("restored selection = %d, want the entry selection %d", m.selIdx, link)
	}
	if !m.tocOpen() {
		t.Error("leaving the panel in margin mode collapsed it")
	}
}

func TestToc191RightRestoresNoSelection(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kLeft) // enter with nothing selected
	if m.tocSel < 0 {
		t.Fatal("left did not enter the panel")
	}
	m, _ = m.update(kRight)
	if m.selIdx != -1 {
		t.Errorf("selection after exit = %d, want none (none was current at entry)", m.selIdx)
	}
}

func TestToc191EscDismissRestoresInOverlay(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m, _ = m.update(kDown) // select the first text link
	link := m.selIdx
	if link < 0 {
		t.Fatal("down selected no text link")
	}
	m, _ = m.update(kLeft) // the strip expands and the walk enters
	if m.tocSel < 0 || !m.tocOverlay() {
		t.Fatalf("not in the overlay panel: tocSel=%d overlay=%v", m.tocSel, m.tocOverlay())
	}
	m, _ = m.update(kEsc)
	if m.tocOpen() {
		t.Error("Esc did not collapse the overlay")
	}
	if m.selIdx != link {
		t.Errorf("selection after Esc-dismiss = %d, want the restored %d", m.selIdx, link)
	}
}

func TestToc191EscInOverlayWithWalkInTextKeepsSelection(t *testing.T) {
	m := renderTocPager(t, tocBody, 100, 24)
	m, _ = m.update(key('t')) // open the overlay; the walk stays in the text
	m, _ = m.update(kDown)    // select a text link
	link := m.selIdx
	if link < 0 {
		t.Fatal("down selected no text link")
	}
	m, _ = m.update(kEsc) // collapses the overlay; nothing was saved
	if m.tocOpen() {
		t.Error("Esc did not collapse the overlay")
	}
	if m.selIdx != link {
		t.Errorf("selection = %d, want it untouched at %d (no panel entry happened)", m.selIdx, link)
	}
}

func TestToc191FollowDoesNotRestore(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kDown) // select the first text link
	link := m.selIdx
	m, _ = m.update(kLeft) // into the panel
	m, _ = m.update(kDown) // another entry
	entry := m.tocSel
	m, _ = m.update(kEnter) // follow it: a navigation
	if got := m.viewport.YOffset(); got != m.toc[entry].line {
		t.Errorf("top line after follow = %d, want the entry's line %d", got, m.toc[entry].line)
	}
	if m.selIdx == link && entry != 0 {
		t.Error("following restored the entry selection instead of navigating")
	}
	if m.tocSel != -1 {
		t.Error("the walk stayed in the panel after following")
	}
}

func TestToc191MarginEscInPanelOpensExit(t *testing.T) {
	m := renderTocPager(t, tocBody, 300, 24)
	m, _ = m.update(kLeft) // into the panel, margin mode
	if m.tocSel < 0 {
		t.Fatal("left did not enter the panel")
	}
	// Esc ladder (v2.13.1): first Esc closes the navbar,
	// the next opens the Exit dialog.
	m, _ = m.update(kEsc)
	if m.tocOpen() {
		t.Fatal("first Esc did not close the navbar")
	}
	_, cmd := m.update(kEsc)
	if cmd == nil {
		t.Fatal("second Esc produced no command")
	}
	if _, ok := cmd().(exitDialogMsg); !ok {
		t.Errorf("second Esc produced %T, want exitDialogMsg", cmd())
	}
}

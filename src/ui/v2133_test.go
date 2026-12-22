package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// v2.13.3: Info collapses from the frame title, Down
// exits a wrapped reference, editor status-bar hints,
// unselected reference as a resting hyperlink, exact
// passage highlight, sidepanel exit focuses the body.

func TestInfoFrameTitle2133(t *testing.T) {
	m, _ := notesPager(t, "# The Republic\n\nText here.\n", 200, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "a thought")
	view := plainOf(m.View())
	if !strings.Contains(view, "╭─ ▸ DOCNOTE: The Republic") {
		t.Errorf("collapsed frame title wrong:\n%s", view)
	}
	if strings.Contains(view, "DOCNOTE Info:") ||
		strings.Contains(view, "Document:") {
		t.Errorf("collapsed Info still shows:\n%s", view)
	}
	// Note text is the first editor row: no separator.
	rows := m.editorRows(60)
	if len(rows) == 0 || rows[0].info ||
		!strings.Contains(rows[0].text, "a thought") {
		t.Errorf("first row = %+v, want note text", rows)
	}
	// Keyboard: Up from the first note line selects the
	// frame title, Space expands, Down returns to note.
	m.notes.cursor = 2
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyUp})
	if !m.notes.infoSelected {
		t.Fatal("Up from first line did not select frame title")
	}
	if !strings.Contains(m.View(), revVideoOn+"─ ▸ DOCNOTE:") {
		t.Error("selected frame title not reverse video")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if !m.notes.infoExpanded {
		t.Fatal("Space did not expand Info")
	}
	view = plainOf(m.View())
	if !strings.Contains(view, "╭─ ▾ DOCNOTE: The Republic") ||
		!strings.Contains(view, "Document:") ||
		!strings.Contains(view, "Location:") {
		t.Errorf("expanded Info wrong:\n%s", view)
	}
	// Separator below fields, above note.
	rows = m.editorRows(60)
	sep := -1
	for i, r := range rows {
		if r.info && strings.HasPrefix(r.text, "─") {
			sep = i
		}
	}
	if sep < 0 || rows[sep+1].info {
		t.Errorf("separator misplaced at %d: %+v", sep, rows)
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.notes.infoSelected {
		t.Fatal("Down did not return from frame title to note")
	}
	// Clicking the frame title toggles; clicking the
	// fields does not.
	x0, y0, _, _ := m.notesPanelRect()
	m.notesMouseClick(x0+4, y0)
	if m.notes.infoExpanded {
		t.Error("frame title click did not collapse Info")
	}
	m.notesMouseClick(x0+4, y0)
	if !m.notes.infoExpanded {
		t.Error("frame title click did not expand Info")
	}
	m.notesMouseClick(x0+5, y0+2) // a field row
	if !m.notes.infoExpanded {
		t.Error("field click toggled Info")
	}
	if !m.notes.infoSelected {
		t.Error("field click did not select frame title unit")
	}
	// Enter toggles too.
	m, _ = m.update(kEnter)
	if m.notes.infoExpanded {
		t.Error("Enter did not collapse Info")
	}
}

func TestDownExitsWrappedAtom2133(t *testing.T) {
	m := seedAtomDocnote(t)
	// Narrow panel: the ¶ label wraps over several rows.
	m.notes.sidebar.manualWidth = true
	m.notes.sidebar.width = 28
	m.setSize(160, 40)
	inner := max(m.notesPanelWidth()-4, 1)
	atomRows := 0
	for _, r := range m.editorRows(inner) {
		if r.atomIdx >= 0 {
			atomRows++
		}
	}
	if atomRows < 2 {
		t.Fatalf("atom label rows = %d, want wrapped", atomRows)
	}
	// Enter the atom from above at column 3, Down exits
	// to the line below at column 3, deselecting and
	// clearing the body highlight.
	m.notes.cursor = 3 // "above line"
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	atoms := editorAtoms(m.notes.editor.Value())
	if _, ok := m.notes.atomSelected(); !ok {
		t.Fatalf("Down did not select atom, cursor=%d", m.notes.cursor)
	}
	m.refHighlight = &refHighlightState{hash: atoms[0].ref.hash}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if _, ok := m.notes.atomSelected(); ok {
		t.Fatal("Down did not exit wrapped atom")
	}
	if got := m.notes.editor.Value()[m.notes.cursor:]; !strings.HasPrefix(got, "ow line") {
		t.Errorf("Down landed at %q, want below line col 3", got)
	}
	if m.refHighlight != nil {
		t.Error("Down exit did not clear highlight")
	}
	// Up reselects; Up again exits above; Right/Left step.
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyUp})
	if _, ok := m.notes.atomSelected(); !ok {
		t.Fatal("Up did not reselect atom")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyUp})
	if _, ok := m.notes.atomSelected(); ok ||
		!strings.HasPrefix(m.notes.editor.Value()[m.notes.cursor:], "bove") &&
			m.notes.cursor > len("above line") {
		t.Errorf("Up did not exit atom upward, cursor=%d", m.notes.cursor)
	}
	// Reference on the last line: Down stays, no text made.
	m.notes.setEditorValue("above line\n"+atoms[0].ref.raw, 0)
	before := m.notes.editor.Value()
	m.notes.cursor = editorAtoms(before)[0].start
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if _, ok := m.notes.atomSelected(); !ok {
		t.Error("Down on last-line atom deselected it")
	}
	if m.notes.editor.Value() != before {
		t.Error("Down on last-line atom created text")
	}
	// Vim j exits the wrapped atom the same way.
	m.notes.setEditorValue("above line\n"+atoms[0].ref.raw+"\nbelow line", 0)
	m.common.cfg.NotesEditorKeys = "vim"
	m.notes.vimMode = vimNormal
	m.notes.atomGoalCol = 0
	m.notes.cursor = editorAtoms(m.notes.editor.Value())[0].start
	m = typeNotesKeys(m, "j")
	if _, ok := m.notes.atomSelected(); ok {
		t.Error("vim j did not exit wrapped atom")
	}
	if !strings.HasPrefix(m.notes.editor.Value()[m.notes.cursor:], "below") {
		t.Errorf("vim j landed at %d, want below line", m.notes.cursor)
	}
	m = typeNotesKeys(m, "k")
	if _, ok := m.notes.atomSelected(); !ok {
		t.Error("vim k did not reselect atom")
	}
}

func TestEditorStatusHints2133(t *testing.T) {
	m, _ := notesPager(t, "# Book\n\nText.\n", 200, 40)
	m = typeNotesKeys(m, "m")
	// R25: owner name + Esc-next + true hints only.
	view := plainOf(m.View())
	if !strings.Contains(view, "EDITOR · Esc leave editor to text") {
		t.Errorf("editor hint missing:\n%s", view)
	}
	if strings.Contains(view, "b Back") ||
		strings.Contains(view, "? Help") {
		t.Errorf("body hints shown while editing:\n%s", view)
	}
	// Vim insert: Esc is normal mode; normal: leave.
	m.common.cfg.NotesEditorKeys = "vim"
	m.notes.vimMode = vimInsert
	view = plainOf(m.View())
	if !strings.Contains(view, "EDITOR · Esc normal mode") {
		t.Errorf("vim insert hint wrong:\n%s", view)
	}
	m.notes.vimMode = vimNormal
	view = plainOf(m.View())
	if !strings.Contains(view, "EDITOR · Esc leave editor to text") {
		t.Errorf("vim normal hint wrong:\n%s", view)
	}
	// Prompt: Esc cancels.
	m.notes.promptKind = notesPromptFind
	view = plainOf(m.View())
	if !strings.Contains(view, "EDITOR · Esc cancel") {
		t.Errorf("prompt hint wrong:\n%s", view)
	}
	m.notes.promptKind = notesPromptNone
	// Body focus: b/f and ? Help return, editor hint goes;
	// Esc next collapses the still-open docnote panel.
	m, _ = m.update(kEsc)
	view = plainOf(m.View())
	if !strings.Contains(view, "BODY · Esc collapse docnote · b Back · f Forward") ||
		!strings.Contains(view, "? Help") {
		t.Errorf("body hints missing after Esc:\n%s", view)
	}
	if strings.Contains(view, "Esc leave editor") {
		t.Errorf("editor hint shown on body:\n%s", view)
	}
}

func TestReferenceRestingLinkStyle2133(t *testing.T) {
	body := "# Book\n\nA [body link](https://example.com) and " +
		"The quoted passage stands here today.\n"
	m, _ := notesPager(t, body, 200, 40)
	if m.linkStyleOn == "" {
		t.Fatal("no link style resolved from dark stylesheet")
	}
	// The body link itself carries that SGR in the
	// rendering.
	if !strings.Contains(m.cleanContent, m.linkStyleOn) {
		t.Errorf("body link lacks %q:\n%q", m.linkStyleOn, m.cleanContent)
	}
	m = typeNotesKeys(m, "m")
	seedExistingDocRef(t, &m,
		"The quoted passage stands here today.", "thought")
	m.notes.cursor = len([]rune(m.notes.editor.Value()))
	joined := strings.Join(m.notes.renderEditorLines(&m), "\n")
	if !strings.Contains(joined, m.linkStyleOn) ||
		!strings.Contains(joined, "¶ ") {
		t.Errorf("unselected reference not a resting link:\n%q", joined)
	}
	// Selected: reverse video distinct over the link style.
	atoms := editorAtoms(m.notes.editor.Value())
	m.notes.cursor = atoms[0].start
	joined = strings.Join(m.notes.renderEditorLines(&m), "\n")
	if !strings.Contains(joined, revVideoOn) ||
		!strings.Contains(joined, m.linkStyleOn) {
		t.Errorf("selected reference not distinct:\n%q", joined)
	}
}

// selectRenderedSpan selects the occurrence-th (0-based)
// occurrence of needle in the rendered text, exactly.
func selectRenderedSpan(t *testing.T, m *pagerModel, needle string, occurrence int) {
	t.Helper()
	plain := buildPlainMap(m.cleanContent).plain
	seen := 0
	for i, ln := range strings.Split(plain, "\n") {
		for from := 0; ; {
			j := strings.Index(ln[from:], needle)
			if j < 0 {
				break
			}
			byteCol := from + j
			if seen == occurrence {
				col := runewidth.StringWidth(ln[:byteCol])
				m.tsel = textSel{
					anchor: textPoint{line: i, col: col},
					end: textPoint{line: i,
						col: col + runewidth.StringWidth(needle) - 1},
					active: true,
				}
				return
			}
			seen++
			from = byteCol + len(needle)
		}
	}
	t.Fatalf("occurrence %d of %q not rendered", occurrence, needle)
}

func TestExactPassageHighlight2133(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		needle     string
		occurrence int
	}{
		{"one word, second occurrence",
			"# Book\n\nAlpha beta gamma beta delta epsilon.\n",
			"beta", 1},
		{"few letters inside a word",
			"# Book\n\nAlpha gamma delta epsilon zeta.\n",
			"amm", 0},
		{"one symbol, second occurrence",
			"# Book\n\nHello § world, hello § again today.\n",
			"§", 1},
		{"one character inside a word",
			"# Book\n\nAlpha xray xeno xylophone today.\n",
			"x", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := notesPager(t, tc.body, 200, 40)
			m = typeNotesKeys(m, "m")
			// Seed an existing B41 reference to the
			// needle's occurrence (creation is B46 now;
			// exact highlight of existing refs stays).
			plain := extractPlainText(m.notes.sourceBody)
			text := string(plain.runes)
			idx := -1
			for n := 0; n <= tc.occurrence; n++ {
				k := strings.Index(text[idx+1:], tc.needle)
				if k < 0 {
					t.Fatalf("occurrence %d of %q not in plain text", tc.occurrence, tc.needle)
				}
				idx = idx + 1 + k
			}
			start := len([]rune(text[:idx]))
			hash := strings.TrimPrefix(m.notes.docHash, "sha256:")
			ref := makeDocRef(hash, plain, start, start+len([]rune(tc.needle)))
			if m.notes.doc != nil {
				_, _ = ensureSnapshot(m.common.cfg, m.notes.doc, m.notes.sourceBody)
			}
			m.seedDocRefSnapshot(hash, m.notes.sourceBody, m.notes.identity, m.notes.title)
			m.notes.setEditorValue(ref.raw+"\nthought", 0)
			atoms := editorAtoms(m.notes.editor.Value())
			if len(atoms) != 1 {
				t.Fatalf("atoms = %d, want 1", len(atoms))
			}
			m.notes.cursor = atoms[0].start
			m, _ = m.update(kEnter)
			if m.refHighlight == nil {
				t.Fatal("Enter set no highlight")
			}
			spans := m.refHighlight.spans
			if len(spans) != 1 {
				t.Fatalf("spans = %+v, want exactly one", spans)
			}
			if w := spans[0].cend - spans[0].cstart; w != runewidth.StringWidth(tc.needle) {
				t.Errorf("highlight width = %d, want %d (%q)",
					w, runewidth.StringWidth(tc.needle), tc.needle)
			}
			// The painted view reverses exactly the passage.
			view := m.View()
			if !strings.Contains(view, revVideoOn+tc.needle+revVideoOff) {
				t.Errorf("painted highlight not exact %q:\n%q",
					tc.needle, view)
			}
			// And the reference resolves back to the same
			// occurrence: span text is the needle at the
			// selected column.
			disp := m.canonToDisp[spans[0].canon]
			pl, ok := m.plainLineAt(disp)
			if !ok {
				t.Fatal("no plain line for span")
			}
			got := cellSlice(pl,
				spans[0].cstart+m.lineShift[spans[0].canon],
				spans[0].cend+m.lineShift[spans[0].canon])
			if got != tc.needle {
				t.Errorf("span text = %q, want %q", got, tc.needle)
			}
		})
	}
}

func TestSidepanelExitFocusBody2133(t *testing.T) {
	m, _ := notesPager(t, longDocBody(), 200, 40)
	m = typeNotesKeys(m, "m")
	m = typeNotesKeys(m, "note")
	// Esc from the editor: body focus even with the
	// navbar walk last in a panel; panel stays open.
	m.navFocus = navFocusContents
	m, _ = m.update(kEsc)
	if m.notesFocused() || m.navFocus != navFocusBody {
		t.Fatal("editor Esc did not focus body")
	}
	if !m.notes.sidebar.open {
		t.Fatal("editor Esc closed the panel")
	}
	// Body keys live immediately: ? toggles help.
	m, _ = m.update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if m.help == nil {
		t.Error("body key ? dead after editor exit")
	}
	m, _ = m.update(tea.KeyPressMsg{Code: '?', Text: "?"})
	// Esc closes the docnote panel, focus body.
	m.navFocus = navFocusExplore
	m, _ = m.update(kEsc)
	if m.notes.sidebar.open || m.navFocus != navFocusBody {
		t.Fatal("docnote Esc close did not focus body")
	}
	// m closes an open unfocused docnote, focus body.
	m = typeNotesKeys(m, "m") // open + focus
	m, _ = m.update(kEsc)     // body, panel open
	m.navFocus = navFocusContents
	m = typeNotesKeys(m, "m") // collapse
	if m.notes.sidebar.open || m.navFocus != navFocusBody {
		t.Fatal("m close did not focus body")
	}
	// Navbar: t closes TOC, focus body, editor unfocused.
	m.tocOverride = tocOvrClosed
	m = typeNotesKeys(m, "t")
	if !m.tocOpen() {
		t.Fatal("t did not open navbar")
	}
	m.notes.sidebar.open = true
	m.notes.sidebar.focused = true
	m.toggleTocPanel()
	if m.tocOpen() || m.navFocus != navFocusBody || m.notesFocused() {
		t.Fatal("t close did not focus body / unfocus editor")
	}
	// h closes HISTORY when the walk is in it; docnote
	// stays open, focus body not editor.
	m.notes.sidebar.open = true
	m.notes.sidebar.focused = false
	m = typeNotesKeys(m, "h")
	if !m.tocOpen() || m.navFocus != navFocusExplore ||
		m.explore.section != sectionHistory {
		t.Fatal("h did not open HISTORY walk")
	}
	m = typeNotesKeys(m, "h")
	if m.tocOpen() || m.navFocus != navFocusBody || m.notesFocused() {
		t.Fatal("h close did not focus body")
	}
	if !m.notes.sidebar.open {
		t.Error("h close closed the docnote panel too")
	}
	// e closes EXPLORE.
	m = typeNotesKeys(m, "e")
	if !m.tocOpen() || m.navFocus != navFocusExplore {
		t.Fatal("e did not open EXPLORE walk")
	}
	m = typeNotesKeys(m, "e")
	if m.tocOpen() || m.navFocus != navFocusBody {
		t.Fatal("e close did not focus body")
	}
	// Esc closes the navbar (docnote already closed).
	m.notes.sidebar.open = false
	m = typeNotesKeys(m, "t")
	m, _ = m.update(kEsc)
	if m.tocOpen() || m.navFocus != navFocusBody {
		t.Fatal("Esc navbar close did not focus body")
	}
}

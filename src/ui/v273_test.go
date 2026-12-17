package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// v2.7.3 queue item 1: 1-char padding all around code
// blocks, background-coloured where a background is set.
func TestCodeBlockPadding(t *testing.T) {
	src := "# Doc\n\n```\naa\nb\n```\n\nAfter.\n"
	lines := plainLines(t, src)
	i := findLine(lines, "aa")
	if i < 1 || i+2 >= len(lines) {
		t.Fatalf("code line at %d:\n%s", i, strings.Join(lines, "\n"))
	}
	if strings.TrimSpace(lines[i-1]) != "" {
		t.Errorf("no blank padding line above code: %q", lines[i-1])
	}
	if !strings.Contains(lines[i], " aa ") {
		t.Errorf("code line lacks side padding: %q", lines[i])
	}
	if strings.TrimSpace(lines[i+2]) != "" {
		t.Errorf("no blank padding line below code: %q", lines[i+2])
	}
	// The padding lines carry the background fill.
	out := renderPlain(t, src)
	raw := strings.Split(out.content, "\n")
	if i < len(raw) && !strings.Contains(raw[i-1], "48;") {
		t.Errorf("top padding line lacks background: %q", raw[i-1])
	}
}

// v2.7.3 queue item 2: a collapsed section's indicator is
// always visible at rest (the + glyph; - unfolded stays
// hidden until walked upon).
func TestCollapsedIndicatorVisibleAtRest(t *testing.T) {
	m := renderTocPager(t, foldBody, 200, 40)
	selectFold(t, &m, "Alpha")
	m, _ = m.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Deselect by moving away is unnecessary: the display
	// content itself must carry the glyph.
	found := false
	for _, l := range m.links {
		if l.kind == kindFold && l.text == "Alpha" {
			line := strings.Split(dispPlain(m), "\n")[l.line]
			if cellSlice(line, l.col, l.col+1) != "+" {
				t.Errorf("collapsed indicator cell = %q on %q, want +",
					cellSlice(line, l.col, l.col+1), line)
			}
			found = true
		}
		if l.kind == kindFold && l.text == "Beta" {
			line := strings.Split(dispPlain(m), "\n")[l.line]
			if cellSlice(line, l.col, l.col+1) != " " {
				t.Errorf("unfolded indicator visible at rest on %q", line)
			}
		}
	}
	if !found {
		t.Fatal("no Alpha fold stop after folding")
	}
}

// v2.7.3 queue items 3+6: native conversion resolves
// fragment-only citation links against the full article
// URL, converts an infobox-style table (block content in a
// cell) to a Markdown table, and gives alt-less images a
// readable alt instead of bare URL text.
func TestNativeInfoboxAndCiteLinks(t *testing.T) {
	page := `<html><head><title>Integrated circuit</title></head><body>
<article>
<p>` + strings.Repeat("An integrated circuit is a compact assembly of electronic circuits. ", 8) + `</p>
<table class="infobox"><tbody>
<tr><th colspan="2">Integrated circuit</th></tr>
<tr><td colspan="2"><a href="/wiki/File:EPROM.jpg"><img src="//thumb.wikimedia.org/EPROM_Microchip.jpg" alt=""></a>
<div>Close-up view of an EPROM die.</div></td></tr>
<tr><th>Component type</th><td>Semiconductor device</td></tr>
<tr><th>Inventor</th><td>Jack Kilby</td></tr>
</tbody></table>
<p>Claim.<a href="#cite_note-1">[1]</a></p>
</article></body></html>`
	md, err := convertHTMLNative(
		"https://en.wikipedia.org/wiki/Integrated_circuit", []byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md,
		"https://en.wikipedia.org/wiki/Integrated_circuit#cite_note-1") {
		t.Errorf("cite link lost article path:\n%s", md)
	}
	if strings.Contains(md, "Component typeSemiconductor") {
		t.Errorf("infobox cells run together:\n%s", md)
	}
	if !strings.Contains(md, "| Component type | Semiconductor device |") &&
		!strings.Contains(md, "| Inventor | Jack Kilby |") {
		t.Errorf("infobox not a Markdown table:\n%s", md)
	}
	if strings.Contains(md, "![](//thumb") || strings.Contains(md, "![](https://thumb") {
		t.Errorf("image still alt-less:\n%s", md)
	}
	if !strings.Contains(md, "EPROM Microchip") {
		t.Errorf("image alt not filled from filename:\n%s", md)
	}
}

// v2.7.3 queue item 4: the modal splice must not replay a
// link underline closed inside the box across the rest of
// the row (dotted-line artifacts right of the Open dialog).
func TestModalSpliceNoUnderlineResidue(t *testing.T) {
	// Underline opens before the box, closes inside the
	// spliced region; trailing spaces follow.
	line := "\x1b[4:4m" + strings.Repeat("a", 30) + "\x1b[24m" +
		strings.Repeat(" ", 40)
	out := spliceCells(line, 10, 30, "│ BOX │")
	after := out[strings.Index(out, "BOX")+len("BOX │"):]
	// The replayed state must net out: underline-off after
	// any underline-on.
	on := strings.LastIndex(after, "\x1b[4:4m")
	off := strings.LastIndex(after, "\x1b[24m")
	if on > off {
		t.Errorf("underline left on after splice: %q", after)
	}
}

// v2.7.3 queue item 5: protocol-less host in the Open
// dialog loads as a web page when no such file exists;
// shell mode still gates fetching.
func TestOpenDialogProtocolLessHost(t *testing.T) {
	for input, want := range map[string]bool{
		"en.wikipedia.org":         true,
		"en.wikipedia.org/wiki/IC": true,
		"example.com:8080/x?y=1":   true,
		"localhost":                false,
		"notes":                    false,
		"../etc/passwd":            false,
		"a b.com":                  false,
		"-bad.com":                 false,
		"example.com:port":         false,
	} {
		if got := looksLikeHost(input); got != want {
			t.Errorf("looksLikeHost(%q) = %v, want %v", input, got, want)
		}
	}

	dir := t.TempDir()
	cfg := Config{GlamourEnabled: true, GlamourStyle: "dark", Path: dir}
	m := newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	m.openDlg.input.SetValue("en.wikipedia.org")
	cmd := m.submitOpenDialog()
	if cmd == nil {
		t.Fatal("submit returned no command")
	}
	if m.openDlg != nil {
		t.Fatalf("dialog still open, err=%q", m.openDlg.err)
	}
	if m.pendingOpen == nil || m.pendingOpen.input != "http://en.wikipedia.org" {
		t.Errorf("pendingOpen = %+v, want http://en.wikipedia.org", m.pendingOpen)
	}

	// Shell mode without shell_web: fetching stays gated.
	cfg = Config{GlamourEnabled: true, GlamourStyle: "dark",
		Path: dir, ShellMode: true, ShellRoot: dir}
	m = newModel(cfg, "").(model)
	m.common.width, m.common.height = 120, 36
	m.openOpenDialog()
	m.openDlg.input.SetValue("en.wikipedia.org")
	m.submitOpenDialog()
	if m.openDlg == nil ||
		!strings.Contains(m.openDlg.err, "web fetching is disabled") {
		t.Errorf("shell dialog = %+v, want web-disabled rejection", m.openDlg)
	}
}

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func render280(t *testing.T, src string, mutate func(*Config)) (pagerModel, linkBuild) {
	t.Helper()
	common := &commonModel{
		cfg: Config{
			GlamourEnabled: true, GlamourStyle: "dark",
			GlamourMaxWidth: 80, MaxIndent: 50, PanStep: 8,
			PanIndicatorRight: " >", PanIndicatorLeft: "< ",
			SixelSupported: true,
		},
		styles: newStyles(true), width: 160, height: 40,
	}
	if mutate != nil {
		mutate(&common.cfg)
	}
	m := newPagerModel(common)
	m.currentDocument = markdown{Note: "test.md", localPath: "/tmp/nonexistent/test.md"}
	m.setSize(160, 40)
	out, err := glamourRender(m, src)
	if err != nil {
		t.Fatal(err)
	}
	return m, out
}

const notesSrc = "# T\n\nSocrates[^s] and Plato[&>p] and Aristotle[&<a].\n\n[^s]: knows nothing\n[&>p]: dialogues\n[&<a]: lyceum\n"

func TestSidenoteStopsAndTooltip(t *testing.T) {
	m, out := render280(t, notesSrc, nil)
	if len(out.notes) != 3 {
		t.Fatalf("notes = %d, want 3", len(out.notes))
	}
	plain := plainish(out.content)
	if strings.Contains(plain, "knows nothing") {
		t.Errorf("definition leaked into body: %q", plain)
	}
	var noteLinks int
	for _, l := range out.links {
		if l.kind == kindNote {
			noteLinks++
		}
	}
	if noteLinks != 3 {
		t.Fatalf("note stops = %d, want 3", noteLinks)
	}
	// Install and walk onto the first marker: tooltip shows.
	m.canonContent, m.canonLinks, m.canonNotes = out.content, out.links, out.notes
	m.margin = out.margin
	m.applyFolds()
	m.refreshContent()
	for i, l := range m.links {
		if l.kind == kindNote {
			m.selIdx = i
			break
		}
	}
	if view := plainish(m.View()); !strings.Contains(view, "knows nothing") || !strings.Contains(view, "[pin: p]") {
		t.Errorf("tooltip missing from view:\n%s", view)
	}
	// Pin it: margin note, tooltip gone.
	m.togglePin(0)
	view := plainish(m.View())
	if !strings.Contains(view, "knows nothing") || !strings.Contains(view, "[unpin: p]") {
		t.Errorf("pinned note missing:\n%s", view)
	}
	m.togglePin(0)
	if m.pinnedNotes[0] {
		t.Error("unpin failed")
	}
}

func TestSidenotesEndnotesMode(t *testing.T) {
	_, out := render280(t, notesSrc, func(c *Config) { c.Sidenotes = "endnotes" })
	plain := plainish(out.content)
	if !strings.Contains(plain, "Notes") || !strings.Contains(plain, "knows nothing") {
		t.Errorf("endnotes missing:\n%s", plain)
	}
	found := false
	for _, l := range out.links {
		if l.dest == "#zogg-endnote-1" {
			found = true
		}
	}
	if !found {
		t.Error("endnote marker link missing")
	}
	if _, ok := out.anchors["zogg-endnote-1"]; !ok {
		t.Error("endnote anchor missing")
	}
}

func TestImagePlaceholderAndLoad(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{200, 40, 40, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "# T\n\n![a red square](pic.png)\n\n![](pic.png)\n\n[![linked](pic.png)](https://example.org)\n\n![svg](x.svg)\n"
	m, out := render280(t, src, nil)
	m.currentDocument.localPath = filepath.Join(dir, "test.md")
	if len(out.images) != 3 {
		t.Fatalf("images = %d, want 3 (svg excluded)", len(out.images))
	}
	plain := plainish(out.content)
	if !strings.Contains(plain, "a red square") {
		t.Errorf("placeholder missing:\n%s", plain)
	}
	m.canonContent, m.canonLinks, m.canonImages = out.content, out.links, out.images
	m.margin = out.margin
	m.applyFolds()
	m.refreshContent()
	// Follow the first image stop: loads thumbnail.
	for i, l := range m.links {
		if l.kind == kindImage {
			m.selIdx = i
			break
		}
	}
	cmd, ok := m.followSelected()
	if !ok || cmd == nil {
		t.Fatal("image follow not consumed")
	}
	msg := cmd()
	loaded, isLoaded := msg.(imageLoadedMsg)
	if !isLoaded || loaded.err != nil {
		t.Fatalf("load msg = %#v", msg)
	}
	m.onImageLoaded(loaded)
	// v2.8.3: load opens the overlay frame, not in-flow rows.
	if m.overlayImage != 0 || !strings.Contains(m.canonImages[0].overlay, "\x1bP") {
		t.Fatal("overlay frame not opened / no sixel")
	}
	// R25: hints in the status bar only, none in the frame.
	view := plainish(m.View())
	if !strings.Contains(view, "IMAGE · Esc close · z zoom · q quit · i info") {
		t.Errorf("status owner hint missing:\n%s", view)
	}
	if strings.Contains(view, "z: zoom") || strings.Contains(view, "? Help") {
		t.Errorf("in-frame or false hint shown:\n%s", view)
	}
	m2, _ := m.update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m2.overlayImage != -1 {
		t.Error("esc did not close overlay")
	}
}

func TestImageNoSixelAltText(t *testing.T) {
	_, out := render280(t, "# T\n\n![alt text](pic.png)\n", func(c *Config) {
		c.SixelSupported = false
	})
	if len(out.images) != 0 {
		t.Fatal("images transformed without sixel")
	}
	if !strings.Contains(plainish(out.content), "alt text") {
		t.Error("alt text missing")
	}
}

func TestSixelEncoder(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			img.Set(x, y, color.RGBA{0, 255, 0, 255})
		}
	}
	seq := encodeSixel(img)
	if !strings.HasPrefix(seq, "\x1bP0;1;0q") || !strings.HasSuffix(seq, "\x1b\\") {
		t.Errorf("bad sixel framing: %q", seq[:min(len(seq), 40)])
	}
	if !strings.Contains(seq, "#30;2;0;100;0") {
		t.Error("green register missing")
	}
	pw, ph, rows := fitImageSize(800, 400, 80, 20, 0, 0)
	if pw != 800 || ph != 400 || rows != 20 {
		t.Errorf("fit = %d %d %d", pw, ph, rows)
	}
}

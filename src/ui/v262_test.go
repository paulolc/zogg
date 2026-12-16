package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Code block background_color applied (v2.6.2): both the
// outer code_block background and chroma.background reach
// the rendered code lines as truecolor background SGR.
// Chroma's terminal formatters clear the Background
// pseudo-token, so the fork propagates the effective
// background into the token entries.
func TestCodeBlockBackgroundApplied(t *testing.T) {
	body := "# Title\n\n```yaml\napiVersion: v1\nkind: Policy\n```\n"
	for _, tc := range []struct {
		name string
		json string
	}{
		{"both", `{"document":{"margin":2},"code_block":{"color":"#d0d0d0","background_color":"#f3f3f3","indent":2,"margin":0,"chroma":{"text":{"color":"#d0d0d0"},"background":{"background_color":"#f3f3f3"}}}}`},
		{"outer only", `{"document":{"margin":2},"code_block":{"background_color":"#f3f3f3","chroma":{"text":{"color":"#d0d0d0"}}}}`},
		{"chroma only", `{"document":{"margin":2},"code_block":{"chroma":{"text":{"color":"#d0d0d0"},"background":{"background_color":"#f3f3f3"}}}}`},
	} {
		style := filepath.Join(t.TempDir(), "style.json")
		if err := os.WriteFile(style, []byte(tc.json), 0o644); err != nil {
			t.Fatal(err)
		}
		m := renderTocPagerStyled(t, body, style, 200, 40)
		found := false
		for _, line := range strings.Split(m.cleanContent, "\n") {
			if strings.Contains(line, "apiVersion") &&
				strings.Contains(line, "48;2;243;243;243") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no 48;2;243;243;243 on code line in %q",
				tc.name, m.cleanContent)
		}
	}
}

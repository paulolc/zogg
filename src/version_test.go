package main

import (
	"strings"
	"testing"
)

// TestVersionSourceDefault checks that a build from source reports
// zogg 2.12.0 (release tooling may still override the value via
// ldflags, which does not affect this source default).
func TestVersionSourceDefault(t *testing.T) {
	if Version != "2.12.0" {
		t.Errorf("Version = %q, want \"2.12.0\"", Version)
	}
	// The report carries the fork's name, not cobra's command name,
	// and renders the version through the template placeholder.
	if vt := rootCmd.VersionTemplate(); !strings.Contains(vt, "zogg version {{.Version}}") {
		t.Errorf("version template = %q, want it to report zogg and the version", vt)
	}
}

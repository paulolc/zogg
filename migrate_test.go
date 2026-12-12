package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestMigrateLegacyDirsCopies seeds glow-era config, state and
// caches and checks the first zogg run copies them into place,
// renamed, with the old directories untouched.
func TestMigrateLegacyDirsCopies(t *testing.T) {
	base := t.TempDir()
	configDir := filepath.Join(base, "config", "zogg")
	cacheDir := filepath.Join(base, "cache", "zogg")
	writeFile(t, filepath.Join(base, "config", "glow", "glow.yml"), "width: 80\n")
	writeFile(t, filepath.Join(base, "config", "glow", "glowex-state.json"), `{"stops":[]}`)
	writeFile(t, filepath.Join(base, "cache", "glow", "web-cache", "example.com", "page.md"), "# page\n")
	writeFile(t, filepath.Join(base, "cache", "glow", "glowex-mermaid", "abc.txt"), "diagram\n")

	migrateLegacyDirs(configDir, cacheDir)

	if got := readFile(t, filepath.Join(configDir, "zogg.yml")); got != "width: 80\n" {
		t.Errorf("migrated config = %q", got)
	}
	if got := readFile(t, filepath.Join(configDir, "zogg-state.json")); got != `{"stops":[]}` {
		t.Errorf("migrated state = %q", got)
	}
	if got := readFile(t, filepath.Join(cacheDir, "web-cache", "example.com", "page.md")); got != "# page\n" {
		t.Errorf("migrated web cache = %q", got)
	}
	if got := readFile(t, filepath.Join(cacheDir, "zogg-mermaid", "abc.txt")); got != "diagram\n" {
		t.Errorf("migrated mermaid cache = %q", got)
	}
	// The old directories are the rollback: untouched.
	if got := readFile(t, filepath.Join(base, "config", "glow", "glow.yml")); got != "width: 80\n" {
		t.Errorf("legacy config changed: %q", got)
	}
	if got := readFile(t, filepath.Join(base, "cache", "glow", "glowex-mermaid", "abc.txt")); got != "diagram\n" {
		t.Errorf("legacy cache changed: %q", got)
	}
}

// TestMigrateLegacyDirsNoOpWhenZoggExists: once the zogg
// directory exists, migration never runs again and cannot
// overwrite what zogg wrote.
func TestMigrateLegacyDirsNoOpWhenZoggExists(t *testing.T) {
	base := t.TempDir()
	configDir := filepath.Join(base, "config", "zogg")
	cacheDir := filepath.Join(base, "cache", "zogg")
	writeFile(t, filepath.Join(base, "config", "glow", "glow.yml"), "legacy\n")
	writeFile(t, filepath.Join(configDir, "zogg.yml"), "current\n")
	writeFile(t, filepath.Join(base, "cache", "glow", "web-cache", "a.md"), "legacy\n")
	writeFile(t, filepath.Join(cacheDir, "web-cache", "a.md"), "current\n")

	migrateLegacyDirs(configDir, cacheDir)

	if got := readFile(t, filepath.Join(configDir, "zogg.yml")); got != "current\n" {
		t.Errorf("config overwritten: %q", got)
	}
	if got := readFile(t, filepath.Join(cacheDir, "web-cache", "a.md")); got != "current\n" {
		t.Errorf("cache overwritten: %q", got)
	}
}

// TestMigrateLegacyDirsNoLegacy: with no glow directories,
// nothing is created (the default-config path creates the
// config directory later, as before).
func TestMigrateLegacyDirsNoLegacy(t *testing.T) {
	base := t.TempDir()
	configDir := filepath.Join(base, "config", "zogg")
	cacheDir := filepath.Join(base, "cache", "zogg")

	migrateLegacyDirs(configDir, cacheDir)

	if _, err := os.Stat(configDir); !os.IsNotExist(err) {
		t.Errorf("config dir created without legacy: %v", err)
	}
	if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
		t.Errorf("cache dir created without legacy: %v", err)
	}
}

// TestMigrateLegacyDirsPartial: a glow directory holding only
// some entries migrates what it has.
func TestMigrateLegacyDirsPartial(t *testing.T) {
	base := t.TempDir()
	configDir := filepath.Join(base, "config", "zogg")
	writeFile(t, filepath.Join(base, "config", "glow", "glowex-state.json"), `{"stops":[1]}`)

	migrateLegacyDirs(configDir, "")

	if got := readFile(t, filepath.Join(configDir, "zogg-state.json")); got != `{"stops":[1]}` {
		t.Errorf("migrated state = %q", got)
	}
	if _, err := os.Stat(filepath.Join(configDir, "zogg.yml")); !os.IsNotExist(err) {
		t.Errorf("config invented: %v", err)
	}
}

// TestLegacyEnvFallback: GLOW_ spellings fill unset ZOGG_
// variables and never override set ones.
func TestLegacyEnvFallback(t *testing.T) {
	t.Setenv("GLOW_WIDTH", "100")
	t.Setenv("GLOW_STYLE", "dark")
	t.Setenv("ZOGG_STYLE", "light")
	// Ensure the ZOGG_ target starts unset regardless of the
	// ambient environment.
	if v, ok := os.LookupEnv("ZOGG_WIDTH"); ok {
		t.Setenv("ZOGG_WIDTH", v)
		_ = os.Unsetenv("ZOGG_WIDTH")
		defer func() { _ = os.Setenv("ZOGG_WIDTH", v) }()
	}

	applyLegacyEnvFallback()

	if got := os.Getenv("ZOGG_WIDTH"); got != "100" {
		t.Errorf("ZOGG_WIDTH = %q, want fallback 100", got)
	}
	if got := os.Getenv("ZOGG_STYLE"); got != "light" {
		t.Errorf("ZOGG_STYLE = %q, want set value to win", got)
	}
}

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/charmbracelet/log"
)

// The v2.0.0 rename (design B18): zogg's first run copies the
// glow-era config, session state and caches into their new
// homes, leaving the old directories untouched as the rollback.
// Migration is copy-only and one-shot: it happens only while
// the new directory is absent, so it can never overwrite
// anything zogg itself has written.

// migrateLegacyDirs copies the glow-era config/state and
// caches into the zogg directories. configDir and cacheDir
// are zogg's directories; the legacy ones are their "glow"
// siblings. Each half migrates independently, only while its
// zogg directory is absent and the glow one exists. Failures
// are logged and otherwise ignored: a failed copy must never
// stop the reader from starting.
func migrateLegacyDirs(configDir, cacheDir string) {
	if configDir != "" {
		legacy := filepath.Join(filepath.Dir(configDir), "glow")
		if dirAbsent(configDir) && dirExists(legacy) {
			copyLegacy(configDir, legacy, [][2]string{
				{"glow.yml", "zogg.yml"},
				{"glowex-state.json", "zogg-state.json"},
			})
		}
	}
	if cacheDir != "" {
		legacy := filepath.Join(filepath.Dir(cacheDir), "glow")
		if dirAbsent(cacheDir) && dirExists(legacy) {
			copyLegacy(cacheDir, legacy, [][2]string{
				{"web-cache", "web-cache"},
				{"glowex-mermaid", "zogg-mermaid"},
			})
		}
	}
}

func dirAbsent(dir string) bool {
	_, err := os.Stat(dir)
	return errors.Is(err, fs.ErrNotExist)
}

func dirExists(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// copyLegacy creates dstDir and copies each named entry that
// exists in srcDir to its new name. Entries that do not exist
// are skipped: a glow directory holding only a config, or
// only state, migrates what it has.
func copyLegacy(dstDir, srcDir string, entries [][2]string) {
	if err := os.MkdirAll(dstDir, 0o755); err != nil { //nolint:gosec
		log.Warn("Could not create directory for migration", "dir", dstDir, "err", err)
		return
	}
	for _, e := range entries {
		src := filepath.Join(srcDir, e[0])
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(dstDir, e[1])
		if err := copyTree(dst, src); err != nil {
			log.Warn("Could not migrate", "from", src, "to", dst, "err", err)
		} else {
			log.Debug("Migrated", "from", src, "to", dst)
		}
	}
}

// copyTree copies a file or a directory tree, preserving
// permission bits. Symlinks are followed and copied as the
// files they point at; anything else (devices, sockets) is
// skipped.
func copyTree(dst, src string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(dst, e.Name()), filepath.Join(src, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	in, err := os.Open(src) //nolint:gosec
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()) //nolint:gosec
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

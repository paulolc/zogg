package ui

import (
	"os"
	"path/filepath"
	"strings"
)

// Login-shell mode (design B17, settled Dec 12, 2026): zogg
// as a user's login shell under the system sshd — logging in
// lands in the browser over a confined root, exiting is
// confirmed with the same EXIT/STAY dialog as normal mode
// (v2.4.5), and nothing else is reachable. System
// sshd does transport, authentication and PTY allocation;
// zogg only needs shell mode: confinement, command refusal
// (in main), and restrictions. The built-in SSH server route
// was considered and set aside; there is no anonymous public
// browsing in this design.
//
// Restrictions in shell mode: the editor key and Save As are
// disabled (an editor is a shell escape), OS-opener hand-offs
// are inert, external renderers are off unless shell_renderers
// enables them, and web fetching is configurable (shell_web,
// default off). Print-location-on-exit is suppressed: there
// is no shell prompt for the path to land at. History is
// ephemeral by default in shell mode (design B21,
// session_persistence): concurrent ssh users share the one
// account, so each session's stack lives in RAM unless the
// account config explicitly selects disk.

// shellRoot resolves the confinement root: shell_root from
// the configuration, defaulting to the user's home directory.
// The result is absolute with symlinks resolved, so checks
// compare real paths, not path text.
func (c Config) shellRoot() string {
	root := c.ShellRoot
	if root == "" {
		root, _ = os.UserHomeDir()
	}
	if strings.HasPrefix(root, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			root = filepath.Join(home, root[2:])
		}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs
}

// servedPath reports whether path may be shown or opened in
// shell mode: inside the root after symlink resolution, with
// no hidden component below the root. Outside shell mode
// everything is served.
func (c Config) servedPath(path string) bool {
	if !c.ShellMode {
		return true
	}
	root := c.shellRoot()
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	if rel == "." {
		return true
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if strings.HasPrefix(part, ".") {
			return false // hidden files and directories are not served
		}
	}
	return true
}

// ShellStartPath is where a shell session starts: the
// configured shell_start document when it is inside the root,
// else the root itself (the file browser over it).
func (c Config) ShellStartPath() string {
	root := c.shellRoot()
	if c.ShellStart != "" {
		start := c.ShellStart
		if !filepath.IsAbs(start) {
			start = filepath.Join(root, start)
		}
		if c.servedPath(start) {
			if info, err := os.Stat(start); err == nil && !info.IsDir() {
				return start
			}
		}
	}
	return root
}

// webAllowed reports whether http(s) destinations may load in
// the pager: always outside shell mode; in shell mode only
// when shell_web enables it (default off).
func (c Config) webAllowed() bool {
	return !c.ShellMode || c.ShellWeb
}

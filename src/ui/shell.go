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
//
// v2.9.3: ssh deep-linking — a `-c` command request is
// accepted only when it is a single http(s) URL (still
// subject to shell_web) or a path inside the served root,
// with shell mode forced; everything else keeps the
// browse-only refusal. Paths outside the served root and
// file:// URLs are refused everywhere in shell mode: deep
// links, followed links, and the Open dialog alike. The
// Exit dialog gains RESTART in shell mode, with a distinct
// exit code the wrapper loop (scripts/zogg-shell.sh)
// restarts on, picking up a new binary without dropping
// the ssh connection.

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

// Exit codes for shell mode (v2.9.3): EXIT disconnects
// with ExitDisconnect; RESTART leaves with ExitRestart
// and the wrapper loop (scripts/zogg-shell.sh) runs zogg
// again — a new binary if one was installed meanwhile.
// 75 is EX_TEMPFAIL (sysexits.h), the conventional
// "try again" code; the wrapper hardcodes it, keep the
// two in sync.
const (
	ExitDisconnect = 0
	ExitRestart    = 75
)

// DeepLinkTarget validates an ssh `-c` command string as
// a deep link (v2.9.3): exactly one whitespace-free token
// that is either a single http(s) URL — loaded only when
// shell_web allows web fetching, as any web load in shell
// mode — or a path (absolute, ~/-relative, or relative to
// the served root) naming an existing file or directory
// inside the served root. Everything else — a real
// command, several words, another scheme (file:// above
// all), a path outside the root or hidden within it, a
// path that does not exist — is refused, with the reason
// for the refusal message. cfg must carry ShellMode and
// the shell root/web settings; the returned target is
// the URL or the absolute path to open.
func DeepLinkTarget(cfg Config, command string) (target, reason string) {
	const browseOnly = "this account is browse-only; command execution is not available"
	arg := strings.TrimSpace(command)
	if arg == "" || strings.ContainsAny(arg, " \t\r\n'\"\x60") {
		return "", browseOnly
	}
	if schemeRe.MatchString(arg) {
		// A URL: http(s) only, sanitised to the Open
		// dialog's browser limits. file:// and every
		// other scheme keep the browse-only refusal.
		if err := sanitizeOpenURL(arg); err != nil {
			return "", browseOnly
		}
		if !cfg.webAllowed() {
			return "", "web fetching is disabled in shell mode"
		}
		return arg, ""
	}
	path := arg
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cfg.shellRoot(), path)
	}
	path = filepath.Clean(path)
	if !cfg.servedPath(path) {
		return "", browseOnly
	}
	if _, err := os.Stat(path); err != nil {
		return "", browseOnly
	}
	return path, ""
}

package main

import (
	"os"
	"strings"
	"testing"
)

// v2.9.3: ssh deep-linking argument handling and the
// restart wrapper script.

func TestParseShellInvocationDeepLink(t *testing.T) {
	// sshd command form: argv0 is the shell path, -c with
	// one command string. The pair is stripped so cobra
	// never sees it; shell mode is forced by main on a
	// validated deep link, not by detection here.
	shell, command, hasCommand, rest, _ := parseShellInvocation(
		[]string{"/usr/local/bin/zogg", "-c", "https://example.com/"})
	if shell || !hasCommand || command != "https://example.com/" {
		t.Errorf("shell=%v hasCommand=%v command=%q", shell, hasCommand, command)
	}
	if len(rest) != 1 || rest[0] != "/usr/local/bin/zogg" {
		t.Errorf("rest = %v, want argv0 only", rest)
	}
	// Wrapper form: --shell passes through, -c extracted.
	shell, command, hasCommand, rest, _ = parseShellInvocation(
		[]string{"zogg", "--shell", "-c", "docs/page.md"})
	if !shell || !hasCommand || command != "docs/page.md" ||
		len(rest) != 2 || rest[1] != "--shell" {
		t.Errorf("shell=%v command=%q rest=%v", shell, command, rest)
	}
	// Extra words join the command string, so validation
	// refuses the multi-word form (scp and friends).
	_, command, hasCommand, _, _ = parseShellInvocation(
		[]string{"zogg", "-c", "scp", "-t", "."})
	if !hasCommand || command != "scp -t ." {
		t.Errorf("command = %q, want joined %q", command, "scp -t .")
	}
	// --shell-root is captured for validation and kept for
	// cobra, in both spellings.
	_, _, _, rest, root := parseShellInvocation(
		[]string{"zogg", "--shell-root", "/srv/docs", "-c", "a.md"})
	if root != "/srv/docs" || len(rest) != 3 {
		t.Errorf("root=%q rest=%v", root, rest)
	}
	_, _, _, _, root = parseShellInvocation(
		[]string{"zogg", "--shell-root=/srv/docs"})
	if root != "/srv/docs" {
		t.Errorf("root = %q", root)
	}
	// Plain login and plain CLI carry no command.
	if _, _, hasCommand, _, _ = parseShellInvocation(
		[]string{"-zogg"}); hasCommand {
		t.Error("login shell reported a command")
	}
	if _, _, hasCommand, _, _ = parseShellInvocation(
		[]string{"zogg", "doc.md"}); hasCommand {
		t.Error("CLI file argument reported a command")
	}
}

func TestWrapperScriptRestartsOn75(t *testing.T) {
	data, err := os.ReadFile("../scripts/zogg-shell.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	for _, want := range []string{
		"while :; do", "--shell", "-eq 75", "ZOGG_BIN",
		"/usr/local/bin/zogg",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("wrapper missing %q", want)
		}
	}
	if info, err := os.Stat("../scripts/zogg-shell.sh"); err != nil ||
		info.Mode()&0o111 == 0 {
		t.Errorf("wrapper not executable: %v %v", info, err)
	}
}

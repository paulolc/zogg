package main

import "testing"

// Tests for design B17 shell invocation detection: login-shell
// argv0 or --shell enters shell mode; a -c command request is
// extracted for deep-link validation in main (v2.9.3; refused
// browse-only when it is not a single URL or in-root path),
// whatever argv0 says — sshd runs commands for a login-shell
// account with argv0 set to the shell path, not "-zogg"
// (found live Dec 12, 2026).
func TestShellInvocation(t *testing.T) {

	cases := []struct {
		args           []string
		shell, command bool
	}{
		{[]string{"zogg"}, false, false},
		{[]string{"zogg", "doc.md"}, false, false},
		{[]string{"-zogg"}, true, false},
		{[]string{"zogg", "--shell"}, true, false},
		{[]string{"-zogg", "-c", "ls"}, true, true},
		{[]string{"zogg", "--shell", "-c", "scp -t ."}, true, true},
		// sshd command form: argv0 is the shell path, no --shell.
		{[]string{"/usr/local/bin/zogg", "-c", "ls"}, false, true},
		{[]string{"zogg", "-c", "scp -t ."}, false, true},
	}
	for _, c := range cases {
		shell, _, command, _, _ := parseShellInvocation(c.args)
		if shell != c.shell || command != c.command {
			t.Errorf("parseShellInvocation(%v) shell=%v command=%v, want (%v, %v)",
				c.args, shell, command, c.shell, c.command)
		}
	}
}

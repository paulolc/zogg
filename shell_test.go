package main

import (
	"os"
	"testing"
)

// Tests for design B17 shell invocation detection: login-shell
// argv0 or --shell enters shell mode; a -c command request is
// refused in main before anything runs, whatever argv0 says —
// sshd runs commands for a login-shell account with argv0 set
// to the shell path, not "-zogg" (found live Dec 12, 2026).
func TestShellInvocation(t *testing.T) {
	old := os.Args
	defer func() { os.Args = old }()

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
		os.Args = c.args
		shell, command := shellInvocation()
		if shell != c.shell || command != c.command {
			t.Errorf("shellInvocation(%v) = (%v, %v), want (%v, %v)",
				c.args, shell, command, c.shell, c.command)
		}
	}
}

package main

import (
	"os"
	"testing"
)

// Tests for design B17 shell invocation detection: login-shell
// argv0 or --shell enters shell mode; a -c command request is
// refused in main before anything runs.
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

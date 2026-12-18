#!/bin/sh
# zogg-shell.sh — login-shell wrapper for zogg's shell
# mode (v2.9.3).
#
# Install as the browse-only account's shell (add its
# path to /etc/shells first), e.g.:
#
#   sudo install -m 0755 scripts/zogg-shell.sh /usr/local/bin/zogg-shell
#   echo /usr/local/bin/zogg-shell | sudo tee -a /etc/shells
#   sudo useradd -m -s /usr/local/bin/zogg-shell reader
#
# The loop is the point: zogg's shell-mode Exit dialog
# offers RESTART, which leaves with exit code 75
# (EX_TEMPFAIL; ui.ExitRestart in src/ui/shell.go — keep
# the two in sync). The wrapper then runs zogg again, so
# a newly installed binary is picked up without dropping
# the ssh connection. EXIT (code 0) and every other code
# break the loop and disconnect, propagating the code.
#
# Arguments pass through untouched: an interactive login
# arrives with none, an ssh command request as
# `-c <command>`, which zogg itself validates as a deep
# link (a single http(s) URL or a path inside the served
# root) or refuses browse-only. On RESTART the same
# arguments run again, so a deep-linked session restarts
# at its deep link.
#
# ZOGG_BIN overrides the binary path (default
# /usr/local/bin/zogg).

zogg_bin=${ZOGG_BIN:-/usr/local/bin/zogg}

while :; do
	"$zogg_bin" --shell "$@"
	code=$?
	[ "$code" -eq 75 ] || exit "$code"
done

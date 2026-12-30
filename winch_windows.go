//go:build windows

package main

import "os"

// Windows has no SIGWINCH; resize polling is future work.
func notifyWinch(ch chan os.Signal) {}

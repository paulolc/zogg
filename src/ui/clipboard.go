package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/muesli/termenv"
)

// lastCopy is zogg's own copy/cut register (R23): Ctrl+V
// reaching zogg pastes this. The terminal's paste arrives as
// bracketed paste; zogg never reads the OS clipboard.
var lastCopy string

// copyText writes text to the clipboard (OSC 52 + native)
// and records it in the register.
func copyText(text string) {
	lastCopy = text
	termenv.Copy(text)
	_ = clipboard.WriteAll(text)
}

// copySelectionSource (Ctrl+C/y, R22) lives in
// sourcemap.go, where the source mapping is.

// fieldDragMotion/Release: drag selection inside dialog
// fields, owned and clipped by the press region (R26).
// Implemented in fieldedit.go.
func (m *pagerModel) fieldDragMotion(msg tea.MouseMotionMsg) (tea.Cmd, bool) {
	return m.fieldDragMotionImpl(msg)
}

func (m *pagerModel) fieldDragRelease(msg tea.MouseReleaseMsg) (tea.Cmd, bool) {
	return m.fieldDragReleaseImpl(msg)
}

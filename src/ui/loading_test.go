package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// runCmd executes a command the way bubbletea would, unwrapping
// batches (a tracked load batches its spinner tick with the
// work, v1.10.0) and skipping spinner ticks, returning the
// first real message.
func runCmd(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if m := runCmd(t, sub); m != nil {
				if _, isTick := m.(spinnerTickMsg); !isTick {
					return m
				}
			}
		}
		return nil
	}
	return msg
}

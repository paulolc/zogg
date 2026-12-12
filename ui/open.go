package ui

import (
	"os/exec"
	"runtime"
)

// openExternal hands a destination to the OS opener. The content is never
// fetched by zogg itself (design F1).
func openExternal(dest string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dest)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", dest)
	default:
		cmd = exec.Command("xdg-open", dest)
	}
	return cmd.Start()
}

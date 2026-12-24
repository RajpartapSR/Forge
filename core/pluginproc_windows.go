//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// hidePluginWindow keeps a console window from flashing up when a plugin's program starts.
func hidePluginWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

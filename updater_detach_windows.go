//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// detach starts cmd without a console and outside the app's process group,
// so it outlives the app.
func detach(cmd *exec.Cmd) {
	const detachedProcess, newProcessGroup = 0x00000008, 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | newProcessGroup, HideWindow: true}
}

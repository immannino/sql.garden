//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in its own process group, so it outlives the app.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

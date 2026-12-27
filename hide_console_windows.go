package main

import (
	"os/exec"
	"syscall"
)

// hideConsole stops a console window appearing for a command-line tool.
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

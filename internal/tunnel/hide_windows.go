package tunnel

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a console window appearing for ssh.
func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

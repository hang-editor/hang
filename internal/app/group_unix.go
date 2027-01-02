//go:build !windows && !js

package app

import (
	"os/exec"
	"syscall"
)

// ownGroup runs cmd in a process group of its own, and makes cancelling
// it stop the whole group, so the programs it started stop with it.
func ownGroup(cmd *exec.Cmd) {
	// A session of its own, which is a group of its own without hang's
	// terminal: in a background group of that terminal, the kernel stops
	// a program that touches it (SIGTTOU, SIGTTIN), and it waits forever.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

//go:build !windows && !js

package app

import (
	"os/exec"
	"syscall"
)

// newProcessGroup starts cmd in a group of its own, so that stopping it
// stops what it started too.
func newProcessGroup(cmd *exec.Cmd) {
	// A session of its own, which is a group of its own without hang's
	// terminal: in a background group of that terminal, the kernel stops
	// a program that touches it (SIGTTOU, SIGTTIN), and it waits forever.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// killProcessGroup kills cmd and its group. The process is killed by
// itself too: macOS can refuse to signal a group (EPERM) while one of
// its processes is a zombie.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
}

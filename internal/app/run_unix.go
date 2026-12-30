//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

// newProcessGroup starts cmd in a group of its own, so that stopping it
// stops what it started too.
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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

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

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

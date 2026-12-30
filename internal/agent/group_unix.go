//go:build !windows

package agent

import (
	"os/exec"
	"syscall"
)

// newProcessGroup starts cmd in a group of its own, so that stopping the
// agent stops what it started too.
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup kills cmd and its group; the process by itself too,
// as macOS can refuse to signal a group while one of it is a zombie.
func killProcessGroup(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}

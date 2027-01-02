//go:build !windows && !js

package agent

import (
	"os/exec"
	"syscall"
)

// newProcessGroup starts cmd in a session of its own, which is a group of
// its own too, so that stopping the agent stops what it started. The new
// session has no controlling terminal: in a group of hang's terminal
// that is not in front, anything the agent runs that touches the
// terminal (as a shell setting it up) would be stopped by the kernel
// (SIGTTOU, SIGTTIN), and the agent with it, waiting forever.
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// killProcessGroup kills cmd and its group; the process by itself too,
// as macOS can refuse to signal a group while one of it is a zombie.
func killProcessGroup(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}

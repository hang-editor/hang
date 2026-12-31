//go:build !windows && !js

package shell

import (
	"os/exec"
	"syscall"
)

// inGroup starts c in a session of its own, which is a process group of
// its own without hang's terminal, and has cancelling it kill that group:
// what the command started stops with it.
func inGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		return c.Process.Kill() // macOS can refuse to signal a group with a zombie
	}
}

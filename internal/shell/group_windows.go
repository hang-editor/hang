//go:build windows

package shell

import "os/exec"

// inGroup leaves c as it is: cancelling it kills the command alone.
func inGroup(c *exec.Cmd) {}

package dap

import "os/exec"

// ownGroup leaves cmd as it is on Windows.
func ownGroup(cmd *exec.Cmd) {}

// killGroup kills cmd alone on Windows.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// descendants finds nothing on Windows.
func descendants(pid int) []int { return nil }

// killAll does nothing on Windows.
func killAll(pids []int) {}

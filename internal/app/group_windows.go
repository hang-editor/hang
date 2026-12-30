package app

import "os/exec"

// ownGroup leaves cmd as it is on Windows: cancelling it stops the
// program alone.
func ownGroup(cmd *exec.Cmd) {}

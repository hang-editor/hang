// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups (see internal/proc).

package app

import "os/exec"

func newProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

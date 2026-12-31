// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups (see internal/proc).

package agent

import "os/exec"

func newProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) { _ = cmd.Process.Kill() }

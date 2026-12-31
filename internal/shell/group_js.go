// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups (see internal/proc).

package shell

import "os/exec"

// inGroup leaves c as it is: cancelling it kills the command alone.
func inGroup(c *exec.Cmd) {}

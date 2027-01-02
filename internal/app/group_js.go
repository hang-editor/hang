// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups (see internal/proc).

package app

import "os/exec"

// ownGroup leaves cmd as it is in the browser: cancelling it stops the
// program alone.
func ownGroup(cmd *exec.Cmd) {}

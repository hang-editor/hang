// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups (see internal/proc).

package dap

import (
	"os/exec"

	"github.com/hang-editor/hang/internal/proc"
)

// ownGroup leaves cmd as it is in the browser.
func ownGroup(cmd *exec.Cmd) {}

// killGroup kills cmd alone in the browser.
func killGroup(cmd *exec.Cmd) {
	_ = proc.Kill(cmd)
}

// descendants finds nothing in the browser.
func descendants(pid int) []int { return nil }

// killAll does nothing in the browser.
func killAll(pids []int) {}

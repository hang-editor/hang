//go:build !unix

package recovery

import "os"

func processRunning(pid int) bool {
	// os.FindProcess fails for processes that are gone on Windows.
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	p.Release()
	return true
}

//go:build !js

package app

import (
	"io"
	"os/exec"

	"github.com/hang-editor/hang/internal/shell"
)

// runArgv is the program and arguments :run starts for command: the
// shell, reading it.
func runArgv(command string) []string {
	return shell.Command(command)
}

// startRun starts cmd, which writes to cmd.Stdout and cmd.Stderr, with a
// pipe to its input; wait waits for it to exit and for its output.
func startRun(cmd *exec.Cmd) (stdin io.WriteCloser, wait func() error, err error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return in, cmd.Wait, nil
}

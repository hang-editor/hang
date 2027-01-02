// In the browser (js/wasm) the programs hang starts run in web workers,
// without process groups or a shell (see internal/proc).

package app

import (
	"io"
	"os/exec"

	"github.com/hang-editor/hang/internal/cmdargs"
	"github.com/hang-editor/hang/internal/proc"
)

func newProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) {
	_ = proc.Kill(cmd)
}

// runArgv is the program and arguments :run starts for command: its
// words, as there is no shell to read it.
func runArgv(command string) []string {
	return cmdargs.Split(command)
}

// startRun starts cmd, which writes to cmd.Stdout and cmd.Stderr, with a
// pipe to its input; wait waits for it to exit and for its output.
func startRun(cmd *exec.Cmd) (stdin io.WriteCloser, wait func() error, err error) {
	w := cmd.Stdout
	in, out, err := proc.Start(cmd, true)
	if err != nil {
		return nil, nil, err
	}
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(w, out)
		close(copied)
	}()
	return in, func() error {
		err := proc.Wait(cmd)
		<-copied
		return err
	}, nil
}

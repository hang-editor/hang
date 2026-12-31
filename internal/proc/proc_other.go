//go:build !js

package proc

import (
	"io"
	"os/exec"
)

// LookPath finds the program name as exec.LookPath does.
func LookPath(name string) (string, error) { return exec.LookPath(name) }

// Start starts cmd. With pipe, it returns pipes to the program's
// standard input and output, as cmd.StdinPipe and cmd.StdoutPipe do;
// cmd.Stdout and cmd.Stderr are written to as exec writes them.
func Start(cmd *exec.Cmd, pipe bool) (stdin io.WriteCloser, stdout io.ReadCloser, err error) {
	if pipe {
		if stdin, err = cmd.StdinPipe(); err != nil {
			return nil, nil, err
		}
		if stdout, err = cmd.StdoutPipe(); err != nil {
			return nil, nil, err
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return stdin, stdout, nil
}

// Wait waits for cmd to exit, as cmd.Wait does.
func Wait(cmd *exec.Cmd) error { return cmd.Wait() }

// Kill kills cmd, if it started.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// Pid is cmd's process id, or 0 before it started.
func Pid(cmd *exec.Cmd) int {
	if cmd.Process == nil {
		return 0
	}
	return cmd.Process.Pid
}

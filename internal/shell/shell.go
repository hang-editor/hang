// Package shell runs shell commands for the editor's pipe commands.
package shell

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Default is the shell commands run in, as Helix's defaults: sh on
// Unix, cmd on Windows.
var Default = func() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/C"}
	}
	return []string{"sh", "-c"}
}()

// Interactive is the shell :terminal opens: $SHELL, else the system's
// (%ComSpec% on Windows, /bin/sh elsewhere).
func Interactive() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	if runtime.GOOS == "windows" {
		if sh := os.Getenv("ComSpec"); sh != "" {
			return sh
		}
		return "cmd.exe"
	}
	return "/bin/sh"
}

// Command is argv running command in the Default shell.
func Command(command string) []string {
	return append(append([]string(nil), Default...), command)
}

// Runner returns a function that runs cmd in argv (e.g. sh -c), feeding
// it input when there is one, as Helix's shell_impl: a failing command's
// stderr, or a succeeding one's when it wrote any, is the output; a
// failure without stderr is an error.
func Runner(argv []string) func(cmd string, input *string) (string, error) {
	return func(cmd string, input *string) (string, error) {
		if len(argv) == 0 {
			return "", errors.New("No shell set")
		}
		c := exec.Command(argv[0], append(append([]string(nil), argv[1:]...), cmd)...)
		var stdout, stderr bytes.Buffer
		c.Stdout, c.Stderr = &stdout, &stderr
		if input != nil {
			c.Stdin = strings.NewReader(*input)
		}
		err := c.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return "", err
		}
		if err != nil {
			if stderr.Len() == 0 {
				return "", fmt.Errorf("Shell command failed: status %d", exit.ExitCode())
			}
			return stderr.String(), nil
		}
		if stderr.Len() > 0 {
			return stderr.String(), nil
		}
		return stdout.String(), nil
	}
}

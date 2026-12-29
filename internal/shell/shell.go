// Package shell runs shell commands for the editor's pipe commands.
package shell

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Default is the shell commands run in, as Helix's default on Unix.
var Default = []string{"sh", "-c"}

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

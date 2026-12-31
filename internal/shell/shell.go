// Package shell runs shell commands for the editor's pipe commands.
package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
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
// it input when there is one. Its output is what the command wrote to
// stdout, or to stderr when it wrote nothing else; a failing command is
// an error with what it wrote to stderr, so a complaint such as "command
// not found" never replaces the text it was given. Cancelling ctx stops
// the command and what it started.
func Runner(argv []string) func(ctx context.Context, cmd string, input *string) (string, error) {
	return func(ctx context.Context, cmd string, input *string) (string, error) {
		if len(argv) == 0 {
			return "", errors.New("No shell set")
		}
		c := exec.CommandContext(ctx, argv[0], append(append([]string(nil), argv[1:]...), cmd)...)
		inGroup(c)
		// A process that left the group and keeps the output open must
		// not keep the command running once it has ended.
		c.WaitDelay = 2 * time.Second
		var stdout, stderr bytes.Buffer
		c.Stdout, c.Stderr = &stdout, &stderr
		if input != nil {
			c.Stdin = strings.NewReader(*input)
		}
		err := c.Run()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return "", err
		}
		if err != nil {
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return "", fmt.Errorf("Shell command failed: %s", msg)
			}
			return "", fmt.Errorf("Shell command failed: status %d", exit.ExitCode())
		}
		if stdout.Len() == 0 {
			return stderr.String(), nil
		}
		return stdout.String(), nil
	}
}

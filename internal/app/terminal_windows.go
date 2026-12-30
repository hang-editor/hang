//go:build windows

package app

import "errors"

func startTerminal(t *terminal, argv []string, dir string, env []string) (terminalProcess, error) {
	return nil, errors.New("not supported on Windows yet")
}

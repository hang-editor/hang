// In the browser (js/wasm) there are no terminals: no program runs as a
// process of its own.

package app

import "errors"

func startTerminal(t *terminal, argv []string, dir string, env []string) (terminalProcess, error) {
	return nil, errors.New("terminals are not available in the browser")
}

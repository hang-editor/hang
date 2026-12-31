// Package proc starts the programs hang talks to, the language servers
// and debug adapters: with os/exec on most systems, and in the browser
// (js/wasm) through the page hang runs in, which runs some programs in
// web workers of their own (web/hang-worker.js). Callers build an
// exec.Cmd as usual and start, wait for and kill it through proc.
package proc

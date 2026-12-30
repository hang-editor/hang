//go:build unix

package app

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Quitting right after a session ended by itself waits for its adapter
// to stop, so that none is left running.
func TestQuitAfterSessionEndedStopsAdapter(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space G l")
	d.until("started", func() bool { return m.debug != nil })
	pid := m.debug.client.Pid()
	d.until("the program ended", func() bool { return m.debug == nil })
	m.Close()
	p, _ := os.FindProcess(pid)
	if err := p.Signal(syscall.Signal(0)); err == nil {
		_ = p.Kill()
		t.Errorf("the adapter (pid %d) still runs after hang closed", pid)
	}
}

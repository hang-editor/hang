package app

import (
	"path/filepath"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/dap/daptest"
)

func fakeDebugger() Debugger {
	return Debugger{Config: daptest.Config(), Files: []string{".prog"}, Launch: map[string]any{"program": "{file}"}}
}

func TestDebugSession(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.prog": "a\nb\nc\nd\ne\n", "notes.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	d := drive(t, m)
	sized(m, 60, 12)
	stopLine := func() int {
		if m.debug == nil || !m.debug.stopped {
			return -1
		}
		return m.debug.stopLine
	}

	// Without a session the controls say how to start one.
	d.press("space G c")
	if !strings.Contains(m.message, ":debug-start") {
		t.Errorf("continue without a session: %q", m.message)
	}
	// A breakpoint on the third line, then launch: it stops there.
	d.press("2 j space G b g g space G l")
	d.until("stopped", func() bool { return stopLine() == 2 })
	if l, _ := cursorLineCol(m); l != 2 {
		t.Errorf("the cursor is on line %d, not where it stopped", l)
	}
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[2], stopSign) {
		t.Errorf("no stop sign:\n%s", strings.Join(rows[:4], "\n"))
	}
	if !strings.Contains(m.message, "breakpoint") {
		t.Errorf("message %q", m.message)
	}
	// The program's output shows in a panel.
	d.until("output", func() bool {
		for _, b := range m.bufs {
			if b.title == "[debug]" && strings.Contains(b.ed.Text().String(), "running") {
				return true
			}
		}
		return false
	})
	// Stepping goes one line on.
	d.press("space G n")
	d.until("stepped", func() bool { return stopLine() == 3 })
	// A breakpoint set while debugging is sent: continue stops there.
	d.press("j space G b space G c")
	d.until("at the new breakpoint", func() bool { return stopLine() == 4 })
	// Continuing past the last breakpoint ends the program and session.
	d.press("space G c")
	d.until("ended", func() bool { return m.debug == nil })
	if !strings.Contains(m.message, "exited") {
		t.Errorf("at the end: %q", m.message)
	}
	if strings.Contains(frame(m), stopSign) {
		t.Error("the stop sign stays after the session")
	}
}

func TestDebugStartWithoutADebugger(t *testing.T) {
	dir := writeFiles(t, map[string]string{"notes.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "notes.txt")}, Options{Debuggers: []Debugger{fakeDebugger()}})
	if err != nil {
		t.Fatal(err)
	}
	cmdline(m, "debug-start")
	if !strings.Contains(m.message, "no debugger for notes.txt") {
		t.Errorf("message %q", m.message)
	}
	cmdline(m, "debug-stop")
	if !strings.Contains(m.message, "no debug session") {
		t.Errorf("stop without a session: %q", m.message)
	}
}

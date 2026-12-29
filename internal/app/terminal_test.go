//go:build !windows

package app

import (
	"strings"
	"testing"
)

func TestTerminal(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	m, err := Open([]string{dir + "/a.txt"}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 20)
	d := drive(t, m)
	d.press(": " + keysOfText("terminal printf 'ready\\n'; cat") + " enter")
	if m.b.term == nil || !m.b.term.typing {
		t.Fatal("the terminal has the keys")
	}
	if !strings.Contains(m.b.name(), "[terminal] printf") {
		t.Errorf("name %q", m.b.name())
	}
	d.until("ready", func() bool { return strings.Contains(frame(m), "ready") })
	// Keys go to cat, which echoes the line back after the terminal's echo.
	d.press(keysOfText("hello hang") + " enter")
	d.until("the echo", func() bool { return strings.Count(frame(m), "hello hang") == 2 })
	if m.b.ed.Text().String() != "" {
		t.Errorf("typed into the buffer: %q", m.b.ed.Text().String())
	}
	// The emulator follows the window's size.
	if m.b.term.w != m.win.w || m.b.term.h != m.win.h-1 {
		t.Errorf("terminal %dx%d, window %dx%d", m.b.term.w, m.b.term.h, m.win.w, m.win.h)
	}

	d.press(`ctrl+\`)
	if m.b.term.typing {
		t.Fatal(`ctrl+\ keeps the keys in the terminal`)
	}
	d.press("ctrl+w k")
	if m.b.term != nil {
		t.Fatalf("still in the terminal: %q", m.b.name())
	}
	d.press("ctrl+w j i")
	if m.b.term == nil || !m.b.term.typing {
		t.Fatal("i types into the terminal again")
	}
	// ctrl+d ends cat, and so the terminal.
	d.press("ctrl+d")
	d.until("the end", func() bool { return m.b.term.done })
	if !strings.Contains(m.message, "exited") || m.b.term.typing {
		t.Errorf("message %q", m.message)
	}
}

func TestTerminalClose(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 20)
	d := drive(t, m)
	d.press(": " + keysOfText("terminal sleep 30") + " enter")
	term := m.b.term
	d.press(`ctrl+\ : ` + keysOfText("buffer-close") + " enter")
	d.until("the program to end", func() bool { return term.done })
}

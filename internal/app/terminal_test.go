//go:build !windows && !js

package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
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
	d.until("ready", func() bool { return showsRow(m, "ready") })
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
	// esc gives the keys back too, so esc ctrl+w moves to another window.
	d.press("esc ctrl+w ctrl+w")
	if m.b.term != nil {
		t.Fatalf("esc ctrl+w ctrl+w: still in the terminal: %q", m.b.name())
	}
	d.press("ctrl+w ctrl+w")
	if m.b.term == nil || m.b.term.typing {
		t.Fatal("back in the terminal, keys with hang")
	}
	// esc there types again, sending esc: esc esc sends esc.
	d.press("i esc esc")
	if !m.b.term.typing {
		t.Fatal("esc esc keeps typing")
	}
	d.until("the echoed esc", func() bool { return showsRow(m, "^[") })
	d.press("enter") // so ctrl+d below ends an empty line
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

func TestTerminalScrollback(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 20)
	d := drive(t, m)
	d.press(": " + keysOfText("terminal seq 1 100; echo end; cat") + " enter")
	term := m.b.term
	shows := func(line string) bool { return showsRow(m, line) }
	d.until("the output", func() bool { return shows("end") })
	if shows("50") {
		t.Fatal("line 50 shows before scrolling")
	}
	// While the terminal has the keys, k goes to the program.
	d.press("k")
	if term.emu.ScrollOffset() != 0 {
		t.Fatal("k scrolled while typing")
	}
	d.press(`backspace ctrl+\ ctrl+b ctrl+b ctrl+b ctrl+b ctrl+b`)
	if term.emu.ScrollOffset() == 0 || !strings.Contains(m.b.name(), "lines back") {
		t.Fatalf("offset %d, name %q", term.emu.ScrollOffset(), m.b.name())
	}
	d.until("an early line", func() bool { return shows("60") || shows("50") || shows("70") })
	d.press("g")
	if term.emu.ScrollOffset() != 0 || !shows("end") {
		t.Errorf("g returns to the live screen: offset %d", term.emu.ScrollOffset())
	}
	// The wheel scrolls back too, and typing returns.
	m.Update(tea.MouseWheelMsg{X: 2, Y: m.win.y + 2, Button: tea.MouseWheelUp})
	if term.emu.ScrollOffset() != wheelLines {
		t.Errorf("wheel: offset %d", term.emu.ScrollOffset())
	}
	d.press("i x")
	if term.emu.ScrollOffset() != 0 || !term.typing {
		t.Errorf("typing keeps the view back: offset %d", term.emu.ScrollOffset())
	}
}

// showsRow reports whether a row of the screen is line, spaces and the
// cursor aside.
func showsRow(m *Model, line string) bool {
	for _, r := range strings.Split(frame(m), "\n") {
		if strings.TrimSpace(strings.Trim(r, "█")) == line {
			return true
		}
	}
	return false
}

func TestTerminalText(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 20)
	d := drive(t, m)
	d.press(": " + keysOfText("terminal seq 1 100; echo end; cat") + " enter")
	d.until("the output", func() bool { return showsRow(m, "end") })
	term := m.b.term
	d.press(`ctrl+\ ctrl+b ctrl+b`)
	top := term.emu.ScrollbackLen() - term.emu.ScrollOffset() // the view's first line
	d.press("v")
	if m.b.term != nil || !strings.HasPrefix(m.b.name(), "[terminal text] seq") {
		t.Fatalf("shows %q", m.b.name())
	}
	got := m.b.ed.Text().String()
	if !strings.HasPrefix(got, "1\n2\n3\n") || !strings.Contains(got, "\n100\nend\n") {
		t.Errorf("text %q", got)
	}
	r := m.b.ed.Text()
	line := r.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(r))
	if line != top {
		t.Errorf("cursor on line %d, view top %d", line, top)
	}
	// hang's keys work on it: select the line and yank it.
	d.press(`x y`)
	if !m.b.ed.ReadOnly {
		t.Error("the text is editable")
	}
	d.press("g a")
	if m.b.term != term {
		t.Errorf("g a shows %q", m.b.name())
	}
}

func TestTerminalMouse(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 20)
	d := drive(t, m)
	d.press(": " + keysOfText(`terminal stty raw -echo; printf '\033[?1000h\033[?1006hready\n'; head -c 9 | od -An -c`) + " enter")
	d.until("ready", func() bool { return showsRow(m, "ready") })
	w := m.win
	// A click on the terminal's third column, second row.
	m.Update(tea.MouseClickMsg{X: w.x + 2, Y: w.y + 1, Button: tea.MouseLeft})
	d.until("the program to report it", func() bool {
		f := frame(m)
		return strings.Contains(f, "<   0   ;   3   ;   2   M")
	})
	if m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()) != 0 {
		t.Error("the click moved hang's cursor")
	}
}

package app

import (
	"fmt"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/hang-editor/hang/internal/shell"
	"github.com/hang-editor/hang/internal/text"
)

// terminal is a program running in a pseudo-terminal, shown in a window
// (:terminal). cvt emulates the terminal; the process side is per
// platform (startTerminal).
type terminal struct {
	emu     *cvt.SafeEmulator
	command string
	// typing sends keys to the program; esc or ctrl+\ gives them back to
	// hang.
	typing bool
	// w and h are the emulator's size, following its window.
	w, h int

	proc     terminalProcess
	changed  chan struct{}
	exited   chan error
	done     bool
	err      error
	stopOnce sync.Once
}

// terminalProcess is the platform's side of a terminal.
type terminalProcess interface {
	pid() int
	resize(w, h int)
	stop()
}

// terminalOutput says the screen changed or the program ended.
type terminalOutput struct {
	t    *terminal
	done bool
	err  error
}

// openTerminal is :terminal [command]: a split below runs the command (or
// the user's shell) in a terminal and takes the keys.
func (m *Model) openTerminal(args []string) tea.Cmd {
	command := strings.Join(args, " ")
	argv := shell.Command(command)
	if command == "" {
		sh := shell.Interactive()
		argv, command = []string{sh}, sh
	}
	t, err := runTerminal(argv, command, m.opts.Root, nil, m.terminalSize())
	if err != nil {
		m.fail("terminal: " + err.Error())
		return nil
	}
	return m.showTerminal(t)
}

// terminalSize is the size a new terminal starts with: the split below
// the window shown.
func (m *Model) terminalSize() [2]int {
	return [2]int{max(m.win.w, 20), max(m.textHeight()/2, 5)}
}

// runTerminal starts argv in a new terminal of the size given; env nil
// is hang's environment. It does not touch the model, so it may run on
// any goroutine.
func runTerminal(argv []string, command, dir string, env []string, size [2]int) (*terminal, error) {
	w, h := size[0], size[1]
	t := &terminal{emu: cvt.NewSafeEmulator(w, h), command: command, typing: true, w: w, h: h,
		changed: make(chan struct{}, 1), exited: make(chan error, 1)}
	proc, err := startTerminal(t, argv, dir, env)
	if err != nil {
		return nil, err
	}
	t.proc = proc
	return t, nil
}

// showTerminal shows a started terminal in a split below, taking the
// keys.
func (m *Model) showTerminal(t *terminal) tea.Cmd {
	b := m.addBuffer("", "")
	b.ed.ReadOnly = true
	b.term = t
	m.split(false)
	m.showOnly(b)
	return t.next()
}

// next waits until the screen changes or the program ends.
func (t *terminal) next() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-t.changed:
			return terminalOutput{t: t}
		case err := <-t.exited:
			return terminalOutput{t: t, done: true, err: err}
		}
	}
}

// screenChanged is called by the reader after each write to the emulator.
func (t *terminal) screenChanged() {
	select {
	case t.changed <- struct{}{}:
	default:
	}
}

func (m *Model) terminalOutput(msg terminalOutput) tea.Cmd {
	t := msg.t
	if !msg.done {
		return t.next()
	}
	t.done, t.typing, t.err = true, false, msg.err
	status := "exited"
	if msg.err != nil {
		status = msg.err.Error()
	}
	m.message = fmt.Sprintf("[terminal] %s: %s", t.command, status)
	return nil
}

// stop ends the program and the emulator.
func (t *terminal) stop() {
	t.stopOnce.Do(func() {
		if t.proc != nil {
			t.proc.stop()
		}
		_ = t.emu.Close()
	})
}

// terminalKey sends a key to the program, unless it is esc or ctrl+\,
// which give the keys back to hang (esc again sends esc).
func (m *Model) terminalKey(msg tea.KeyPressMsg) tea.Cmd {
	t := m.b.term
	if k := msg.String(); k == "esc" || k == `ctrl+\` {
		t.typing = false
		m.message = "Keys go to hang; i, a or enter type into the terminal again, esc sends esc"
		return nil
	}
	t.emu.SetScrollOffset(0) // typing shows the live screen
	t.emu.SendKey(uv.KeyPressEvent{Code: msg.Code, Text: msg.Text, Mod: msg.Mod, ShiftedCode: msg.ShiftedCode, BaseCode: msg.BaseCode})
	return nil
}

// sendEsc types into the terminal again, starting with esc.
func (t *terminal) sendEsc() {
	t.typing = true
	t.emu.SetScrollOffset(0)
	t.emu.SendKey(uv.KeyPressEvent{Code: uv.KeyEscape})
}

// renderTerminal draws a terminal's screen into its window, following the
// window's size.
func (m *Model) renderTerminal(win *window) ([]string, *tea.Cursor) {
	t := win.b.term
	height := max(win.h-1, 1)
	if win.w != t.w || height != t.h {
		t.w, t.h = win.w, height
		t.emu.Resize(t.w, t.h)
		if t.proc != nil {
			t.proc.resize(t.w, t.h)
		}
	}
	var rows []string
	if t.emu.ScrollOffset() > 0 { // the view of the scrollback
		view := uv.NewScreenBuffer(t.w, t.h)
		t.emu.Draw(view, view.Bounds())
		rows = strings.Split(view.Render(), "\n")
	} else {
		rows = strings.Split(t.emu.Render(), "\n")
	}
	lines := make([]string, height)
	for i := range lines {
		if i < len(rows) {
			lines[i] = pad(rows[i], win.w)
		} else {
			lines[i] = strings.Repeat(" ", win.w)
		}
	}
	if !t.typing || t.emu.CursorHidden() || t.emu.ScrollOffset() > 0 {
		return lines, nil
	}
	pos := t.emu.CursorPosition()
	cur := tea.NewCursor(pos.X, pos.Y)
	return lines, cur
}

// scrollTerminal moves a terminal's view n lines back into its scrollback
// (forward for negative n).
func (t *terminal) scroll(n int) {
	t.emu.SetScrollOffset(min(max(t.emu.ScrollOffset()+n, 0), t.emu.ScrollbackLen()))
}

// terminalViewKey scrolls a terminal that does not have the keys; false
// for keys it leaves to hang.
func (m *Model) terminalViewKey(k string) bool {
	t := m.b.term
	half := max(t.h/2, 1)
	switch k {
	case "k", "up":
		t.scroll(1)
	case "j", "down":
		t.scroll(-1)
	case "ctrl+u":
		t.scroll(half)
	case "ctrl+d":
		t.scroll(-half)
	case "ctrl+b", "pgup":
		t.scroll(t.h)
	case "ctrl+f", "pgdown":
		t.scroll(-t.h)
	case "g", "end", "G":
		t.emu.SetScrollOffset(0)
	case "v":
		m.terminalText()
	default:
		return false
	}
	return true
}

// terminalText is v in a terminal without the keys: its text, scrollback
// included, in a read-only buffer, for searching, selecting and copying
// with hang's keys. The cursor starts on the line at the top of the view.
func (m *Model) terminalText() {
	t := m.b.term
	back := t.emu.ScrollbackLen()
	if t.emu.IsAltScreen() {
		back = 0 // only the screen exists
	}
	all := t.emu.Text(uv.Position{X: 0, Y: -back}, uv.Position{X: t.w - 1, Y: t.h - 1})
	all = strings.TrimRight(all, "\n") + "\n"
	top := max(back-t.emu.ScrollOffset(), 0)
	b := m.addBuffer("", all)
	b.title = "[terminal text] " + t.command
	b.ed.ReadOnly = true
	m.show(b)
	r := b.ed.Text()
	line := min(top, max(r.LenLines()-2, 0))
	b.ed.SetSelection(text.Single(r.LineStart(line), r.LineStart(line)))
	m.scroll()
	m.message = "The terminal's text; ga goes back to the terminal"
}

// terminalMouse passes a mouse event to the program of the focused
// terminal while it has the keys and the pointer is on its screen: clicks,
// releases and motion always (cvt drops what the program did not ask
// for), the wheel on the alternate screen only, since on the main screen
// it scrolls back through the history. False leaves the event to hang.
func (m *Model) terminalMouse(msg tea.MouseMsg) bool {
	ev := msg.Mouse()
	w := m.win
	t := w.b.term
	if t == nil || !t.typing || m.drag != nil {
		return false
	}
	x, y := ev.X-w.x, ev.Y-w.y
	if x < 0 || x >= w.w || y < 0 || y >= t.h {
		return false
	}
	e := uv.Mouse{X: x, Y: y, Button: ev.Button, Mod: ev.Mod}
	switch msg.(type) {
	case tea.MouseClickMsg:
		t.emu.SendMouse(uv.MouseClickEvent(e))
	case tea.MouseReleaseMsg:
		t.emu.SendMouse(uv.MouseReleaseEvent(e))
	case tea.MouseMotionMsg:
		t.emu.SendMouse(uv.MouseMotionEvent(e))
	case tea.MouseWheelMsg:
		if !t.emu.IsAltScreen() {
			return false
		}
		t.emu.SendMouse(uv.MouseWheelEvent(e))
	default:
		return false
	}
	return true
}

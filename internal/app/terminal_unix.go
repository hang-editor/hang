//go:build !windows && !js

package app

import (
	"os"
	"os/exec"

	"github.com/creack/pty"
)

// ptyProcess is a terminal's program on a pseudo-terminal.
type ptyProcess struct {
	cmd *exec.Cmd
	pty *os.File
}

// startTerminal starts argv on a pseudo-terminal of t's size and connects
// it to t's emulator; env is the program's whole environment, or nil for
// hang's.
func startTerminal(t *terminal, argv []string, dir string, env []string) (terminalProcess, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(t.w), Rows: uint16(t.h)})
	if err != nil {
		return nil, err
	}
	p := &ptyProcess{cmd: cmd, pty: f}
	go func() { // the program's output to the screen
		buf := make([]byte, 32*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				_, _ = t.emu.Write(buf[:n])
				t.screenChanged()
			}
			if err != nil {
				return
			}
		}
	}()
	go func() { // keys and the emulator's answers to the program
		buf := make([]byte, 4096)
		for {
			n, err := t.emu.Read(buf)
			if n > 0 {
				if _, err := f.Write(buf[:n]); err != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		t.exited <- err
	}()
	return p, nil
}

func (p *ptyProcess) pid() int { return p.cmd.Process.Pid }

func (p *ptyProcess) resize(w, h int) {
	_ = pty.Setsize(p.pty, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
}

func (p *ptyProcess) stop() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	_ = p.pty.Close()
}

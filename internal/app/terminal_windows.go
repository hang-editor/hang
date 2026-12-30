//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// conptyProcess is a terminal's program on a Windows pseudo-console
// (ConPTY): the program sees a console of the terminal's size, and the
// console's output, with its escape sequences, comes out of a pipe.
type conptyProcess struct {
	process windows.Handle
	id      int
	console windows.Handle
	in, out *os.File // to the console, from the console
	once    sync.Once
}

// startTerminal starts argv on a pseudo-console of t's size and connects
// it to t's emulator; env is the program's whole environment, or nil for
// hang's.
func startTerminal(t *terminal, argv []string, dir string, env []string) (terminalProcess, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	// The console reads what hang writes to inW, and writes to outW
	// what hang reads from outR.
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, fmt.Errorf("pipe: %w", err)
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		closeHandles(inR, inW)
		return nil, fmt.Errorf("pipe: %w", err)
	}
	var console windows.Handle
	if err := windows.CreatePseudoConsole(consoleSize(t.w, t.h), inR, outW, 0, &console); err != nil {
		closeHandles(inR, inW, outR, outW)
		return nil, fmt.Errorf("pseudo-console (Windows 10 1809 or later): %w", err)
	}
	closeHandles(inR, outW) // the console has its own
	p := &conptyProcess{console: console, in: os.NewFile(uintptr(inW), "conpty-in"), out: os.NewFile(uintptr(outR), "conpty-out")}
	if err := p.create(path, argv, dir, env); err != nil {
		windows.ClosePseudoConsole(console)
		_ = p.in.Close()
		_ = p.out.Close()
		return nil, err
	}
	read := make(chan struct{})
	go func() { // the program's output to the screen
		defer close(read)
		buf := make([]byte, 32*1024)
		for {
			n, err := p.out.Read(buf)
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
				if _, err := p.in.Write(buf[:n]); err != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		_, _ = windows.WaitForSingleObject(p.process, windows.INFINITE)
		var code uint32
		err := windows.GetExitCodeProcess(p.process, &code)
		if err == nil && code != 0 {
			err = fmt.Errorf("exit status %d", code)
		}
		// The console stays until closed; closing it ends the output, so
		// the program's last output is on the screen before it is said
		// to have exited.
		p.closeConsole()
		select {
		case <-read:
		case <-time.After(time.Second):
		}
		t.exited <- err
	}()
	return p, nil
}

// create starts the program on the pseudo-console.
func (p *conptyProcess) create(path string, argv []string, dir string, env []string) error {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	// The attribute's value is the console handle itself, not a pointer
	// to it.
	console := p.console
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		return err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES // none: the console's are used
	cmdLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, argv[1:]...)))
	if err != nil {
		return err
	}
	var dirPtr *uint16
	if dir != "" {
		if dirPtr, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	if env == nil {
		env = os.Environ()
	}
	block, err := envBlock(append(env, "TERM=xterm-256color", "COLORTERM=truecolor"))
	if err != nil {
		return err
	}
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(nil, cmdLine, nil, nil, false, flags, block, dirPtr, &si.StartupInfo, &pi); err != nil {
		return fmt.Errorf("starting %s: %w", path, err)
	}
	_ = windows.CloseHandle(pi.Thread)
	p.process, p.id = pi.Process, int(pi.ProcessId)
	return nil
}

// envBlock is env as CreateProcess takes it: each "key=value" ended by a
// zero, the whole ended by another.
func envBlock(env []string) (*uint16, error) {
	var block []uint16
	for _, kv := range env {
		s, err := windows.UTF16FromString(kv) // with its zero
		if err != nil {
			return nil, err
		}
		block = append(block, s...)
	}
	block = append(block, 0)
	return &block[0], nil
}

func consoleSize(w, h int) windows.Coord {
	return windows.Coord{X: int16(max(w, 1)), Y: int16(max(h, 1))}
}

func closeHandles(hs ...windows.Handle) {
	for _, h := range hs {
		_ = windows.CloseHandle(h)
	}
}

func (p *conptyProcess) pid() int { return p.id }

func (p *conptyProcess) resize(w, h int) {
	_ = windows.ResizePseudoConsole(p.console, consoleSize(w, h))
}

// closeConsole closes the pseudo-console once, which ends its output.
func (p *conptyProcess) closeConsole() {
	p.once.Do(func() {
		windows.ClosePseudoConsole(p.console)
		_ = p.in.Close()
	})
}

func (p *conptyProcess) stop() {
	_ = windows.TerminateProcess(p.process, 1)
	p.closeConsole()
	_ = p.out.Close()
}

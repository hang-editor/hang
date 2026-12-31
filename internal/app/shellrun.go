package app

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/editor"
)

// shellRunning is a shell command running in the background for a
// buffer's selections (|, !, $ and their typed commands) or for :sh
// (b nil).
type shellRunning struct {
	b       *buffer
	locks   bool // b refuses changes until it ends
	cmd     string
	cancel  context.CancelFunc
	stopped bool
}

// shellDone is a shell command that ended: what its runs printed, and
// what went wrong.
type shellDone struct {
	run    *shellRunning
	outs   []string
	errs   []error
	finish func(outs []string, errs []error)
}

// startShell runs what the editor of b asked for in the background. The
// editor refuses changes meanwhile; esc stops it.
func (m *Model) startShell(b *buffer, r editor.ShellRun) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	run := &shellRunning{b: b, locks: r.Locks, cmd: r.Cmd, cancel: cancel}
	m.shells = append(m.shells, run)
	m.message = "Running " + r.Cmd + " (esc stops it)"
	shell := m.shared.Shell
	return func() tea.Msg {
		var outs []string
		var errs []error
		for _, in := range r.Inputs {
			out, err := shell(ctx, r.Cmd, in)
			outs, errs = append(outs, out), append(errs, err)
			if err != nil && (r.StopAtError || ctx.Err() != nil) {
				break
			}
		}
		cancel()
		return shellDone{run: run, outs: outs, errs: errs, finish: r.Finish}
	}
}

// startSh runs :sh's command in the background and shows what it
// printed in a popup.
func (m *Model) startSh(command string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	run := &shellRunning{cmd: command, cancel: cancel}
	m.shells = append(m.shells, run)
	m.message = "Running " + command + " (esc stops it)"
	shell := m.shared.Shell
	return func() tea.Msg {
		out, err := shell(ctx, command, nil)
		cancel()
		return shellDone{run: run, outs: []string{out}, errs: []error{err}}
	}
}

// shellEnded carries out what a shell command's end means: its output
// goes in, or why it did not is said.
func (m *Model) shellEnded(msg shellDone) {
	run := msg.run
	m.shells = deleteShell(m.shells, run)
	if run.locks {
		run.b.ed.SetBusy("")
	}
	if run.stopped {
		m.message, m.isError = "Stopped "+run.cmd, false
		return
	}
	if run.b == nil { // :sh
		if err := msg.errs[0]; err != nil {
			m.fail(err.Error())
			return
		}
		m.hover = strings.TrimRight(msg.outs[0], "\n") // shown in a popup
		m.message = "Command run"
		return
	}
	ed := run.b.ed
	ed.Message, ed.IsError = "", false
	msg.finish(msg.outs, msg.errs)
	if run.b == m.b {
		m.message, m.isError = "", false
		m.editorMessage()
	} else if ed.IsError {
		m.fail(ed.Message)
	}
}

// stopShell stops the shell command running for the focused buffer, or
// :sh's, reporting whether there was one.
func (m *Model) stopShell() bool {
	for _, run := range m.shells {
		if run.b == m.b || run.b == nil {
			run.stopped = true
			run.cancel()
			m.message = "Stopping " + run.cmd
			return true
		}
	}
	return false
}

// stopShellsOf stops the shell commands running for b, which closes.
func (m *Model) stopShellsOf(b *buffer) {
	for _, run := range m.shells {
		if run.b == b {
			run.stopped = true
			run.cancel()
		}
	}
}

func deleteShell(runs []*shellRunning, run *shellRunning) []*shellRunning {
	for i, r := range runs {
		if r == run {
			return append(runs[:i], runs[i+1:]...)
		}
	}
	return runs
}

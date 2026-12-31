package editor

import (
	"context"
	"strings"

	"github.com/hang-editor/hang/internal/text"
)

// ShellFunc runs cmd in the shell, with input on stdin when it is not
// nil, and returns what it printed; cancelling ctx stops it.
type ShellFunc func(ctx context.Context, cmd string, input *string) (string, error)

// ShellRun asks the program to run a shell command in the background,
// once for each of Inputs (nil: nothing on stdin), one after another,
// stopping at a failing run when StopAtError. When all have ended the
// program calls Finish with the runs' outputs and errors, in order (the
// runs not made have neither), then lifts Busy. While a command whose
// output goes into the text runs, the editor refuses changes to the
// text, saying so (SetBusy).
type ShellRun struct {
	Cmd         string
	Inputs      []*string
	StopAtError bool
	// Locks tells that the editor refuses changes until Busy is lifted.
	Locks  bool
	Finish func(outs []string, errs []error)
}

// SetBusy has the editor refuse changes to its text, telling why, while
// what is non-empty: a shell command running for its selections.
func (e *Editor) SetBusy(what string) { e.busy = what }

// Busy is what keeps the text from changing, empty when nothing does.
func (e *Editor) Busy() string { return e.busy }

// shellJob runs cmd for inputs and finishes with what they printed: at
// once, or as a ShellRun the program runs in the background.
// With lock the text may not change until it has finished (the output
// goes into it); the commands that leave the text as it is do not lock.
func (e *Editor) shellJob(cmd string, inputs []*string, stopAtError, lock bool, finish func(outs []string, errs []error)) {
	if e.shared.ShellInBackground {
		if lock {
			e.busy = cmd
		}
		e.Emit(ShellRun{Cmd: cmd, Inputs: inputs, StopAtError: stopAtError, Locks: lock, Finish: finish})
		return
	}
	run := e.shell()
	var outs []string
	var errs []error
	for _, in := range inputs {
		out, err := run(context.Background(), cmd, in)
		outs, errs = append(outs, out), append(errs, err)
		if err != nil && stopAtError {
			break
		}
	}
	finish(outs, errs)
}

type shellBehavior uint8

const (
	shellReplace shellBehavior = iota
	shellIgnore
	shellInsert
	shellAppend
)

// The shell commands: they run at once, or in the background when the
// program runs ShellRun effects (Shared.ShellInBackground).
var (
	ShellPipe = &Action{Name: "shell-pipe", Help: "Pipe selections through shell command",
		Run: shellPrompt("pipe:", shellReplace)}
	ShellPipeTo = &Action{Name: "shell-pipe-to", Help: "Pipe selections into shell command ignoring output",
		Run: shellPrompt("pipe-to:", shellIgnore)}
	ShellInsertOutput = &Action{Name: "shell-insert-output", Help: "Insert shell command output before selections",
		Run: shellPrompt("insert-output:", shellInsert)}
	ShellAppendOutput = &Action{Name: "shell-append-output", Help: "Append shell command output after selections",
		Run: shellPrompt("append-output:", shellAppend)}
	ShellKeepPipe = &Action{Name: "shell-keep-pipe", Help: "Filter selections with shell predicate", Run: func(e *Editor, c Ctx) {
		e.OpenPrompt("keep-pipe:", func(e *Editor, input string) {
			if input == "" {
				return
			}
			t, sel, version := e.text, e.sel, e.version
			var inputs []*string
			for _, r := range sel.Ranges {
				frag := r.Fragment(t)
				inputs = append(inputs, &frag)
			}
			e.shellJob(input, inputs, false, false, func(_ []string, errs []error) {
				if e.version != version {
					e.Fail("The text changed while " + input + " ran: nothing was kept")
					return
				}
				var ranges []text.Range
				index := -1
				for i, r := range sel.Ranges {
					if errs[i] != nil {
						continue
					}
					ranges = append(ranges, r)
					if i >= sel.Primary && index < 0 {
						index = len(ranges) - 1
					}
				}
				if len(ranges) == 0 {
					e.Fail("No selections remaining")
					return
				}
				if index < 0 {
					index = len(ranges) - 1
				}
				e.SetSelection(text.Selection{Ranges: ranges, Primary: index})
			})
		})
	}}
)

// shell is the shared runner, or one that always fails.
func (e *Editor) shell() ShellFunc {
	if e.shared.Shell != nil {
		return e.shared.Shell
	}
	return func(context.Context, string, *string) (string, error) { return "", errNoShell }
}

type shellError string

func (s shellError) Error() string { return string(s) }

const errNoShell = shellError("No shell set")

func shellPrompt(label string, b shellBehavior) func(e *Editor, c Ctx) {
	return func(e *Editor, c Ctx) {
		e.OpenPrompt(label, func(e *Editor, input string) {
			if input != "" {
				e.runShell(input, b)
			}
		})
	}
}

// runShell is Helix's shell: piping commands run once per selection,
// the others once for all.
func (e *Editor) runShell(cmd string, b shellBehavior) {
	if b != shellIgnore && e.refused() {
		return
	}
	pipe := b == shellReplace || b == shellIgnore
	t, sel, version := e.text, e.sel, e.version
	inputs := []*string{nil}
	if pipe {
		inputs = nil
		for _, r := range sel.Ranges {
			in := r.Fragment(t)
			inputs = append(inputs, &in)
		}
	}
	e.shellJob(cmd, inputs, true, b != shellIgnore, func(outs []string, errs []error) {
		for _, err := range errs {
			if err != nil {
				e.Fail(err.Error())
				return
			}
		}
		if b == shellIgnore {
			return
		}
		if e.version != version {
			e.Fail("The text changed while " + cmd + " ran: its output was not put in")
			return
		}
		var edits []text.Edit
		var ranges []text.Range
		offset := 0
		for i, r := range sel.Ranges {
			out := outs[0]
			in := sel.Ranges[0].Fragment(t)
			if pipe {
				out, in = outs[i], *inputs[i]
			}
			if !strings.HasSuffix(in, "\n") && strings.HasSuffix(out, "\n") {
				out = strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r")
			}
			// Programs write line feeds; the buffer's line break goes in.
			out = e.WithLineEnding(out)
			from, to, deleted := r.From(), r.From(), 0
			switch b {
			case shellReplace:
				from, to, deleted = r.From(), r.To(), r.To()-r.From()
			case shellAppend:
				from, to = r.To(), r.To()
			}
			anchor := to + offset - deleted
			nr := text.Range{Anchor: anchor, Head: anchor + len(out)}
			if r.Head < r.Anchor {
				nr = nr.Flip()
			}
			ranges = append(ranges, nr)
			offset += len(out) - deleted
			edits = append(edits, text.Edit{From: from, To: to, Text: out})
		}
		nsel := text.Selection{Ranges: ranges, Primary: sel.Primary}
		e.Apply(text.NewChangeSet(t.Len(), edits), &nsel)
		e.Commit()
	})
}

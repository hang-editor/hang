package editor

import (
	"strings"

	"github.com/hang-editor/hang/internal/text"
)

// ShellFunc runs cmd in the shell, with input on stdin when it is not
// nil, and returns what it printed.
type ShellFunc func(cmd string, input *string) (string, error)

type shellBehavior uint8

const (
	shellReplace shellBehavior = iota
	shellIgnore
	shellInsert
	shellAppend
)

// The shell commands, as Helix's: they run synchronously.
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
			run := e.shell()
			var ranges []text.Range
			index := -1
			for i, r := range e.sel.Ranges {
				frag := r.Fragment(e.text)
				if _, err := run(input, &frag); err != nil {
					continue
				}
				ranges = append(ranges, r)
				if i >= e.sel.Primary && index < 0 {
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
	}}
)

// shell is the shared runner, or one that always fails.
func (e *Editor) shell() ShellFunc {
	if e.shared.Shell != nil {
		return e.shared.Shell
	}
	return func(string, *string) (string, error) { return "", errNoShell }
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
	pipe := b == shellReplace || b == shellIgnore
	run := e.shell()
	t := e.text
	var edits []text.Edit
	var ranges []text.Range
	var shared *string
	offset := 0
	for _, r := range e.sel.Ranges {
		var output string
		if shared != nil {
			output = *shared
		} else {
			in := r.Fragment(t)
			var input *string
			if pipe {
				input = &in
			}
			out, err := run(cmd, input)
			if err != nil {
				e.Fail(err.Error())
				return
			}
			if !strings.HasSuffix(in, "\n") && strings.HasSuffix(out, "\n") {
				out = strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r")
			}
			// Programs write line feeds; the buffer's line break goes in.
			out = e.WithLineEnding(out)
			if !pipe {
				shared = &out
			}
			output = out
		}
		from, to, deleted := r.From(), r.From(), 0
		switch b {
		case shellReplace:
			from, to, deleted = r.From(), r.To(), r.To()-r.From()
		case shellAppend:
			from, to = r.To(), r.To()
		}
		anchor := to + offset - deleted
		nr := text.Range{Anchor: anchor, Head: anchor + len(output)}
		if r.Head < r.Anchor {
			nr = nr.Flip()
		}
		ranges = append(ranges, nr)
		offset += len(output) - deleted
		edits = append(edits, text.Edit{From: from, To: to, Text: output})
	}
	if b == shellIgnore {
		return
	}
	sel := text.Selection{Ranges: ranges, Primary: e.sel.Primary}
	e.Apply(text.NewChangeSet(t.Len(), edits), &sel)
	e.Commit()
}

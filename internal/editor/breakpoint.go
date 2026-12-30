package editor

import (
	"slices"

	"github.com/hang-editor/hang/internal/text"
)

// Breakpoint is a breakpoint of a document: its line (from 0), and when
// set, the condition under which it stops, the message it logs instead
// of stopping, and the hits it waits for, as the debugger reads them
// ("3", ">= 3").
type Breakpoint struct {
	Line      int
	Condition string
	Log       string
	Hits      string
}

// Plain reports whether it stops whenever it is reached.
func (b Breakpoint) Plain() bool { return b.Condition == "" && b.Log == "" && b.Hits == "" }

type breakpoint struct {
	pos                  int // the start of its line
	condition, log, hits string
}

func (b breakpoint) plain() bool { return b.condition == "" && b.log == "" && b.hits == "" }

// Breakpoints are the lines (from 0) with a breakpoint, in order.
func (e *Editor) Breakpoints() []int {
	out := make([]int, len(e.breakpoints))
	for i, b := range e.breakpoints {
		out[i] = e.text.ByteToLine(b.pos)
	}
	return out
}

// BreakpointList are the breakpoints with their conditions, in order.
func (e *Editor) BreakpointList() []Breakpoint {
	out := make([]Breakpoint, len(e.breakpoints))
	for i, b := range e.breakpoints {
		out[i] = Breakpoint{e.text.ByteToLine(b.pos), b.condition, b.log, b.hits}
	}
	return out
}

// HasBreakpoints reports whether any line has a breakpoint.
func (e *Editor) HasBreakpoints() bool { return len(e.breakpoints) > 0 }

// HasBreakpoint reports whether line (from 0) has a breakpoint.
func (e *Editor) HasBreakpoint(line int) bool { return e.breakpointAt(e.text.LineStart(line)) >= 0 }

// BreakpointOn is the breakpoint of line (from 0).
func (e *Editor) BreakpointOn(line int) (Breakpoint, bool) {
	i := e.breakpointAt(e.text.LineStart(line))
	if i < 0 {
		return Breakpoint{}, false
	}
	b := e.breakpoints[i]
	return Breakpoint{line, b.condition, b.log, b.hits}, true
}

func (e *Editor) breakpointAt(pos int) int {
	return slices.IndexFunc(e.breakpoints, func(b breakpoint) bool { return b.pos == pos })
}

// SetBreakpoints puts breakpoints on these lines (from 0) only.
func (e *Editor) SetBreakpoints(lines []int) {
	e.breakpoints = nil
	for _, l := range lines {
		if l >= 0 && l < e.text.LenLines() {
			e.breakpoints = append(e.breakpoints, breakpoint{pos: e.text.LineStart(l)})
		}
	}
	e.tidyBreakpoints()
}

// SetBreakpointList puts these breakpoints, with their conditions, on
// their lines, leaving out lines the document lacks.
func (e *Editor) SetBreakpointList(bps []Breakpoint) {
	e.breakpoints = nil
	for _, b := range bps {
		if b.Line >= 0 && b.Line < e.text.LenLines() {
			e.breakpoints = append(e.breakpoints, breakpoint{e.text.LineStart(b.Line), b.Condition, b.Log, b.Hits})
		}
	}
	e.tidyBreakpoints()
}

// SetBreakpointCondition gives the breakpoint on each cursor's line a
// condition, a log message and the hits it waits for, setting one where
// there is none; with all empty, the breakpoints stop always.
func (e *Editor) SetBreakpointCondition(condition, log, hits string) {
	for _, r := range e.sel.Ranges {
		start := e.text.LineStart(e.text.ByteToLine(r.Cursor(e.text)))
		if i := e.breakpointAt(start); i >= 0 {
			e.breakpoints[i].condition, e.breakpoints[i].log, e.breakpoints[i].hits = condition, log, hits
		} else {
			e.breakpoints = append(e.breakpoints, breakpoint{start, condition, log, hits})
		}
	}
	e.tidyBreakpoints()
}

// tidyBreakpoints sorts the breakpoints and merges those that came onto
// one line. The later one wins, which after an edit is the line's own (a
// deleted line's moves onto the next), unless it is plain and the other
// has a condition or message.
func (e *Editor) tidyBreakpoints() {
	slices.SortStableFunc(e.breakpoints, func(a, b breakpoint) int { return a.pos - b.pos })
	out := e.breakpoints[:0]
	for _, b := range e.breakpoints {
		if n := len(out); n > 0 && out[n-1].pos == b.pos {
			if !b.plain() {
				out[n-1] = b
			}
			continue
		}
		out = append(out, b)
	}
	e.breakpoints = out
}

// mapBreakpoints keeps each breakpoint on its line through a change; a
// deleted line's breakpoint goes to the line that takes its place.
func (e *Editor) mapBreakpoints(c text.ChangeSet) {
	for i, b := range e.breakpoints {
		e.breakpoints[i].pos = e.text.LineStart(e.text.ByteToLine(c.MapPos(b.pos, text.After)))
	}
	e.tidyBreakpoints()
}

// ToggleBreakpoint sets a breakpoint on each cursor's line, or removes
// it where there is one, as Helix's toggle-breakpoint.
var ToggleBreakpoint = &Action{Name: "toggle-breakpoint", Help: "Toggle breakpoint", Run: func(e *Editor, c Ctx) {
	seen := map[int]bool{}
	for _, r := range e.sel.Ranges {
		start := e.text.LineStart(e.text.ByteToLine(r.Cursor(e.text)))
		if seen[start] {
			continue
		}
		seen[start] = true
		if i := e.breakpointAt(start); i >= 0 {
			e.breakpoints = slices.Delete(e.breakpoints, i, i+1)
		} else {
			e.breakpoints = append(e.breakpoints, breakpoint{pos: start})
		}
	}
	e.tidyBreakpoints()
}}

// commandAction runs a : command line, for commands the program carries
// out.
func commandAction(name, line, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(CommandLine{Line: line}) }}
}

// CommandAction runs command with its arguments, for keys a config binds
// to a command value with arguments.
func CommandAction(name, command string, args []string, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(RunCommand{Name: command, Args: args, Ctx: c}) }}
}

// promptAction opens the command line with command typed, for the rest.
func promptAction(name, command, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) {
		CommandMode.Run(e, c)
		e.PromptInsert(command + " ")
	}}
}

// editBreakpoint opens the command line on command and the primary
// cursor line's breakpoint's value, to change it.
func editBreakpoint(name, command, help string, value func(Breakpoint) string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) {
		line := e.text.ByteToLine(e.sel.PrimaryRange().Cursor(e.text))
		b, _ := e.BreakpointOn(line)
		CommandMode.Run(e, c)
		e.PromptInsert(command + " " + value(b))
	}}
}

// The breakpoint editors of Helix's debug menu.
var (
	EditBreakpointCondition = editBreakpoint("debug-edit-condition", "debug-condition", "Edit breakpoint condition on current line", func(b Breakpoint) string { return b.Condition })
	EditBreakpointLog       = editBreakpoint("debug-edit-log", "debug-log", "Edit breakpoint log message on current line", func(b Breakpoint) string { return b.Log })
)

// The debug commands of Helix's debug menu, run by the program.
var (
	DapLaunch   = commandAction("debug-start", "debug-start", "Launch debug target")
	DapContinue = commandAction("debug-continue", "debug-continue", "Continue program execution")
	// The coding agent's.
	AgentPrompt          = promptAction("agent-prompt", "agent", "Write a prompt for the coding agent")
	AgentPromptSelection = promptAction("agent-prompt-selection", "agent-selection", "Write a prompt for the coding agent, given the selections or the file")
	AgentShow            = commandAction("agent", "agent", "Show the coding agent's pane, starting the agent")
	AgentPick            = commandAction("agent-pick", "agent-pick", "Pick the coding agent")
	AgentMode            = commandAction("agent-mode", "agent-mode", "Pick the coding agent's mode")
	AgentCommands        = commandAction("agent-commands", "agent-commands", "Pick one of the coding agent's slash commands")
	AgentSet             = commandAction("agent-set", "agent-set", "Change a setting of the coding agent, such as its model")
	AgentSessions        = commandAction("agent-sessions", "agent-sessions", "Continue an earlier session of the coding agent")
	AgentCancel          = commandAction("agent-cancel", "agent-cancel", "Stop the coding agent's prompt")
	AgentStop            = commandAction("agent-stop", "agent-stop", "Stop the coding agent")
	DapPause             = commandAction("debug-pause", "debug-pause", "Pause program execution")
	DapNext              = commandAction("debug-next", "debug-next", "Step to next")
	DapStepIn            = commandAction("debug-step-in", "debug-step-in", "Step in")
	DapStepOut           = commandAction("debug-step-out", "debug-step-out", "Step out")
	DapTerminate         = commandAction("debug-stop", "debug-stop", "End debug session")
	DapVariables         = commandAction("debug-variables", "debug-variables", "List variables")
	DapFrames            = commandAction("debug-frames", "debug-frames", "Switch stack frame")
	DapThreads           = commandAction("debug-threads", "debug-threads", "Switch current thread")
	DapRestart           = commandAction("debug-restart", "debug-restart", "Restart debugging session")
	DapEval              = commandAction("debug-eval", "debug-eval", "Evaluate the selection")
	// DapBreakpoints is hang's: Helix has no list of breakpoints.
	IncomingCalls  = commandAction("incoming-calls", "incoming-calls", "Pick a caller of the function under the cursor")
	OutgoingCalls  = commandAction("outgoing-calls", "outgoing-calls", "Pick a function the one under the cursor calls")
	Supertypes     = commandAction("supertypes", "supertypes", "Pick a supertype of the type under the cursor")
	Subtypes       = commandAction("subtypes", "subtypes", "Pick a subtype of the type under the cursor")
	RunPrompt      = promptAction("run-prompt", "run", "Run a shell command, its output streaming into a window below")
	RunAgain       = commandAction("run", "run", "Run the last command again")
	RunStop        = commandAction("run-stop", "run-stop", "Stop the running command")
	Terminal       = commandAction("terminal", "terminal", "Open your shell in a terminal below")
	TerminalPrompt = promptAction("terminal-prompt", "terminal", "Run a command in a terminal below")
	ShellPrompt    = promptAction("shell-prompt", "run-shell-command", "Run a shell command and show what it prints")
	DapTest        = commandAction("debug-test", "debug-test", "Debug the test around the cursor")
	DapBreakpoints = commandAction("debug-breakpoints", "debug-breakpoints", "List the breakpoints in open files")
)

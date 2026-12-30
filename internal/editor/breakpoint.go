package editor

import (
	"slices"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// Breakpoints are the lines (from 0) with a breakpoint, in order.
func (e *Editor) Breakpoints() []int {
	out := make([]int, len(e.breakpoints))
	for i, p := range e.breakpoints {
		out[i] = e.text.ByteToLine(p)
	}
	return out
}

// HasBreakpoints reports whether any line has a breakpoint.
func (e *Editor) HasBreakpoints() bool { return len(e.breakpoints) > 0 }

// HasBreakpoint reports whether line (from 0) has a breakpoint.
func (e *Editor) HasBreakpoint(line int) bool {
	return slices.Contains(e.breakpoints, e.text.LineStart(line))
}

// SetBreakpoints puts breakpoints on these lines (from 0) only.
func (e *Editor) SetBreakpoints(lines []int) {
	e.breakpoints = nil
	for _, l := range lines {
		if l >= 0 && l < e.text.LenLines() {
			e.breakpoints = append(e.breakpoints, e.text.LineStart(l))
		}
	}
	e.tidyBreakpoints()
}

func (e *Editor) tidyBreakpoints() {
	slices.Sort(e.breakpoints)
	e.breakpoints = slices.Compact(e.breakpoints)
}

// mapBreakpoints keeps each breakpoint on its line through a change; a
// deleted line's breakpoint goes to the line that takes its place.
func (e *Editor) mapBreakpoints(c text.ChangeSet) {
	for i, p := range e.breakpoints {
		e.breakpoints[i] = e.text.LineStart(e.text.ByteToLine(c.MapPos(p, text.After)))
	}
	e.tidyBreakpoints()
}

// ToggleBreakpoint sets a breakpoint on each cursor's line, or removes
// it where there is one, as Helix's toggle_breakpoint.
var ToggleBreakpoint = &Action{Name: "toggle_breakpoint", Help: "Toggle breakpoint", Run: func(e *Editor, c Ctx) {
	seen := map[int]bool{}
	for _, r := range e.sel.Ranges {
		start := e.text.LineStart(e.text.ByteToLine(r.Cursor(e.text)))
		if seen[start] {
			continue
		}
		seen[start] = true
		if i := slices.Index(e.breakpoints, start); i >= 0 {
			e.breakpoints = slices.Delete(e.breakpoints, i, i+1)
		} else {
			e.breakpoints = append(e.breakpoints, start)
		}
	}
	e.tidyBreakpoints()
}}

// commandAction runs a : command line, for commands the program carries
// out.
func commandAction(name, line, help string) *Action {
	return &Action{Name: name, Help: help, Run: func(e *Editor, c Ctx) { e.Emit(CommandLine{Line: line}) }}
}

// The debug commands of Helix's debug menu, run by the program.
var (
	DapLaunch    = commandAction("dap_launch", "debug-start", "Launch debug target")
	DapContinue  = commandAction("dap_continue", "debug-continue", "Continue program execution")
	DapPause     = commandAction("dap_pause", "debug-pause", "Pause program execution")
	DapNext      = commandAction("dap_next", "debug-next", "Step to next")
	DapStepIn    = commandAction("dap_step_in", "debug-step-in", "Step in")
	DapStepOut   = commandAction("dap_step_out", "debug-step-out", "Step out")
	DapTerminate = commandAction("dap_terminate", "debug-stop", "End debug session")
	DapVariables = commandAction("dap_variables", "debug-variables", "List variables")
	DapFrames    = commandAction("dap_switch_stack_frame", "debug-frames", "Switch stack frame")
	DapEval      = commandAction("dap_eval", "debug-eval", "Evaluate the selection")
)

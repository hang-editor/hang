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

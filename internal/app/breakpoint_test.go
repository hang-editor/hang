package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"slices"
	"strings"
	"testing"
)

func TestBreakpoints(t *testing.T) {
	m := sized(New("a.txt", "one\ntwo\nthree\n", Options{}), 40, 8)
	w0 := gutterWidth(m.b)
	press(m, "j space G b")
	if got := m.b.ed.Breakpoints(); !slices.Equal(got, []int{1}) {
		t.Fatalf("breakpoints %v, want [1]", got)
	}
	if gutterWidth(m.b) != w0+1 {
		t.Error("no sign column for the breakpoint")
	}
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[1], breakpointSign) || strings.Contains(rows[0], breakpointSign) {
		t.Errorf("gutter:\n%s", strings.Join(rows[:3], "\n"))
	}
	// A line added above moves it along with its line.
	press(m, "g g O z e r o esc")
	if got := m.b.ed.Breakpoints(); !slices.Equal(got, []int{2}) {
		t.Errorf("after a line above: %v, want [2]", got)
	}
	// Toggling again removes it; the column goes with the last one.
	press(m, "2 j space G b")
	if got := m.b.ed.Breakpoints(); len(got) != 0 {
		t.Errorf("toggled off: %v", got)
	}
	if gutterWidth(m.b) != w0 {
		t.Error("the sign column stays without breakpoints")
	}
	// Every cursor's line, each once.
	press(m, "g g C C space G b")
	if got := m.b.ed.Breakpoints(); !slices.Equal(got, []int{0, 1, 2}) {
		t.Errorf("with three cursors: %v", got)
	}
}

func TestBreakpointConditionsFollowEdits(t *testing.T) {
	m := sized(New("a.txt", "one\ntwo\nthree\n", Options{}), 40, 8)
	cmdline(m, "debug-condition x > 1")
	press(m, "j")
	cmdline(m, "debug-log x is {x}")
	press(m, "g g O z e r o esc")
	want := []editor.Breakpoint{{Line: 1, Condition: "x > 1"}, {Line: 2, Log: "x is {x}"}}
	if got := m.b.ed.BreakpointList(); !slices.Equal(got, want) {
		t.Errorf("after adding a line: %v, want %v", got, want)
	}
	// Deleting the conditional's line merges it into the next one, whose
	// log message stays.
	press(m, "j x d")
	if got := m.b.ed.BreakpointList(); len(got) != 1 || got[0].Log != "x is {x}" {
		t.Errorf("after deleting a line: %v", got)
	}
	// toggling removes it with its message.
	press(m, "space G b")
	if m.b.ed.HasBreakpoints() {
		t.Error("the breakpoint stayed")
	}
}

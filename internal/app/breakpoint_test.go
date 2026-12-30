package app

import (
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

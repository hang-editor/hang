package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// Stopped, the lines above the stop show the values of the variables they
// name; running on hides them, and the option turns them off.
func TestDebugInlineValues(t *testing.T) {
	src := "start\nline = 1\nprogram line\nnext\nline after\n"
	for _, wrap := range []bool{true, false} {
		dir := writeFiles(t, map[string]string{"main.prog": src})
		m, err := Open([]string{filepath.Join(dir, "main.prog")}, Options{Debuggers: []Debugger{fakeDebugger()}})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		sized(m, 70, 14)
		if !wrap {
			cmdline(m, "set soft-wrap.enable false")
		}
		d.press("2 j space G b space G l")
		d.until("values", func() bool { return strings.Contains(frame(m), "rogram line program = {...}, line = 3") })
		f := frame(m)
		for _, want := range []string{"line = 1 line = 3", "rogram line program = {...}, line = 3"} {
			if !strings.Contains(f, want) {
				t.Errorf("wrap %v: no %q in\n%s", wrap, want, f)
			}
		}
		if strings.Contains(f, "after line =") || strings.Contains(f, "start line") {
			t.Errorf("wrap %v: values below the stop or on lines naming none:\n%s", wrap, f)
		}
		cmdline(m, "set debug.inline-values false")
		if strings.Contains(frame(m), "= {...}") {
			t.Errorf("wrap %v: shown with the option off:\n%s", wrap, frame(m))
		}
		cmdline(m, "set debug.inline-values true")
		d.press("space G c")
		d.until("ran on", func() bool { return !strings.Contains(frame(m), "= {...}") })
		m.Close()
	}
}

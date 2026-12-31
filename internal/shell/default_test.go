package shell

import (
	"runtime"
	"slices"
	"testing"
)

func TestShellChoice(t *testing.T) {
	t.Setenv("SHELL", "/my/shell")
	if got := Interactive(); got != "/my/shell" {
		t.Errorf("Interactive with SHELL set: %q", got)
	}
	want := []string{"sh", "-c", "echo hi"}
	if runtime.GOOS == "windows" {
		want = []string{"cmd", "/C", "echo hi"}
	}
	if got := Command("echo hi"); !slices.Equal(got, want) {
		t.Errorf("Command: %q", got)
	}
}

// A command's stdout is the output, or its stderr when there is nothing
// else; a failing command's stderr is its error, never output that would
// replace the selections.
func TestRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the commands are sh's")
	}
	run := Runner(Default)
	in := "hello\n"
	for _, c := range []struct{ cmd, out, err string }{
		{"tr a-z A-Z", "HELLO\n", ""},
		{"echo out; echo warning >&2", "out\n", ""},
		{"echo only >&2", "only\n", ""},
		{"echo nope >&2; exit 2", "", "Shell command failed: nope"},
		{"exit 3", "", "Shell command failed: status 3"},
	} {
		out, err := run(c.cmd, &in)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if out != c.out || got != c.err {
			t.Errorf("%q: %q, %q; want %q, %q", c.cmd, out, got, c.out, c.err)
		}
	}
}

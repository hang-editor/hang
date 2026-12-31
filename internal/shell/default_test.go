package shell

import (
	"context"
	"runtime"
	"slices"
	"testing"
	"time"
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
		out, err := run(context.Background(), c.cmd, &in)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if out != c.out || got != c.err {
			t.Errorf("%q: %q, %q; want %q, %q", c.cmd, out, got, c.out, c.err)
		}
	}
}

// Cancelling a command stops it and what it started, at once.
func TestCancelStopsTheCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := Runner(Default)(ctx, "sleep 30 | cat; sleep 30", nil)
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a cancelled command reported no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled command still runs")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("stopping took %v", took)
	}
}

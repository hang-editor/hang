package app

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestShellCommands(t *testing.T) {
	var got []string
	fake := func(_ context.Context, cmd string, input *string) (string, error) {
		in := "<nil>"
		if input != nil {
			in = *input
		}
		got = append(got, cmd+":"+in)
		if cmd == "fail" {
			return "", errors.New("Shell command failed: status 1")
		}
		return "OUT\n", nil
	}
	m := sized(New("a.txt", "foo bar\n", Options{Shell: fake}), 40, 10)
	d := drive(t, m)
	d.press("w | u p enter")
	d.until("the pipe's output", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || len(got) != 1 || got[0] != "up:foo " {
		t.Fatalf("pipe: %q %q", s, got)
	}
	d.press("! f a i l enter")
	d.until("the failure", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || m.message != "Shell command failed: status 1" {
		t.Errorf("failure: %q %q", s, m.message)
	}
	// One undo step per command.
	press(m, "u")
	if s := m.b.ed.Text().String(); s != "foo bar\n" {
		t.Errorf("undo: %q", s)
	}
}

func TestDefaultShell(t *testing.T) {
	m := sized(New("a.txt", "foo bar\n", Options{}), 40, 10)
	d := drive(t, m)
	d.press("x | t r space a - z space A - Z enter")
	d.until("tr's output", func() bool { return len(m.shells) == 0 })
	if s := m.b.ed.Text().String(); s != "FOO BAR\n" {
		t.Errorf("sh: %q", s)
	}
}

// A shell command runs in the background: keys keep working, the text
// waits for its output, esc stops it, and output reaches its buffer
// after the focus moved on.
func TestShellInBackground(t *testing.T) {
	release := make(chan struct{})
	fake := func(ctx context.Context, cmd string, input *string) (string, error) {
		select {
		case <-release:
			return "OUT", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	dir := writeFiles(t, map[string]string{"a.txt": "foo bar\n", "b.txt": "other\n"})
	m, err := Open([]string{dir + "/a.txt", dir + "/b.txt"}, Options{Shell: fake})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 60, 12)
	d := drive(t, m)
	a := m.b
	d.press("w | s l o w enter")
	if len(m.shells) != 1 || !strings.Contains(m.message, "esc stops it") {
		t.Fatalf("running: %d running, %q", len(m.shells), m.message)
	}
	d.press("l i x")
	if got := a.ed.Text().String(); got != "foo bar\n" || !strings.Contains(m.message, "slow is still running") {
		t.Errorf("typing while it runs: %q, %q", got, m.message)
	}
	d.press("esc esc")
	d.until("the command stopped", func() bool { return len(m.shells) == 0 })
	if got := a.ed.Text().String(); got != "foo bar\n" || m.message != "Stopped slow" {
		t.Errorf("stopped: %q, %q", got, m.message)
	}
	d.press("i x esc")
	if got := a.ed.Text().String(); got == "foo bar\n" {
		t.Error("the text cannot be edited after the command stopped")
	}
	d.press("u g g w | s l o w enter")
	d.press("space b")
	d.press(keysOfText("b.txt") + " enter")
	if m.b == a {
		t.Fatal("the focus did not move on")
	}
	close(release)
	d.until("the output", func() bool { return len(m.shells) == 0 })
	if got := a.ed.Text().String(); got != "OUTbar\n" {
		t.Errorf("the output reached %q", got)
	}
}

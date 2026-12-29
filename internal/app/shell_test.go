package app

import (
	"errors"
	"testing"
)

func TestShellCommands(t *testing.T) {
	var got []string
	fake := func(cmd string, input *string) (string, error) {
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
	press(m, "w | u p enter")
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || len(got) != 1 || got[0] != "up:foo " {
		t.Fatalf("pipe: %q %q", s, got)
	}
	press(m, "! f a i l enter")
	if s := m.b.ed.Text().String(); s != "OUTbar\n" || m.b.ed.Message != "Shell command failed: status 1" {
		t.Errorf("failure: %q %q", s, m.b.ed.Message)
	}
	// One undo step per command.
	press(m, "u")
	if s := m.b.ed.Text().String(); s != "foo bar\n" {
		t.Errorf("undo: %q", s)
	}
}

func TestDefaultShell(t *testing.T) {
	m := sized(New("a.txt", "foo bar\n", Options{}), 40, 10)
	press(m, "x | t r space a - z space A - Z enter")
	if s := m.b.ed.Text().String(); s != "FOO BAR\n" {
		t.Errorf("sh: %q", s)
	}
}

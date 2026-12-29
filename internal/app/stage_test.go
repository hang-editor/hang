package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageHunk(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\nfive\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	index := func() string {
		out, err := exec.Command("git", "-C", dir, "show", ":a.txt").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	// Change the first and the last line, unsaved; stage only the first.
	d.press("A " + keysOfText("!") + " esc g e A " + keysOfText("?") + " esc g g")
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	if m.message != "Staged 1 change" {
		t.Fatalf("message %q", m.message)
	}
	if got := index(); got != "one!\ntwo\nthree\nfour\nfive\n" {
		t.Errorf("index %q", got)
	}
	// Again: nothing new there.
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("a reply", func() bool { return m.message != "" })
	if !m.isError || !strings.Contains(m.message, "no unstaged changes") {
		t.Errorf("message %q", m.message)
	}
	// Both lines selected stage the other one too.
	d.press("%")
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	if got := index(); got != "one!\ntwo\nthree\nfour\nfive?\n" {
		t.Errorf("index %q, message %q", got, m.message)
	}
}

func TestStageHunkNewFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"sub/new.txt": "fresh\n"})
	git(t, dir, "init", "-q")
	m, err := Open([]string{filepath.Join(dir, "sub", "new.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	out, err := exec.Command("git", "-C", dir, "show", ":sub/new.txt").Output()
	if err != nil || string(out) != "fresh\n" {
		t.Errorf("index %q %v, message %q", out, err, m.message)
	}
}

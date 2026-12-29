package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobalSearch(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.txt":     "alpha\nNeedle here\n",
		"sub/b.txt": "x needle y\n",
		"c.txt":     "nothing\n",
	})
	m, err := Open([]string{filepath.Join(dir, "c.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space / n e e d l e")
	d.until("results", func() bool { return m.picker != nil && !m.picker.Loading && m.picker.Len() == 2 })
	got := strings.Join(m.picker.Matches(), "|")
	if !strings.Contains(got, "a.txt:2  Needle here") || !strings.Contains(got, "sub/b.txt:1  x needle y") {
		t.Fatalf("matches %q", got)
	}
	// An upper-case letter makes it case-sensitive.
	d.press("backspace backspace backspace backspace backspace backspace N e e d l e")
	d.until("case", func() bool { return m.picker != nil && !m.picker.Loading && m.picker.Len() == 1 })
	d.press("enter")
	tx := m.b.ed.Text()
	c := m.b.ed.Selection().PrimaryRange().Cursor(tx)
	if filepath.Base(m.b.path) != "a.txt" || tx.ByteToLine(c) != 1 {
		t.Errorf("opened %q at %d", m.b.path, c)
	}
	// A broken pattern says so.
	d.press("space / (")
	d.until("error", func() bool { return strings.Contains(m.message, "invalid regex") })
}

func TestChangedFilePicker(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := writeFiles(t, map[string]string{"kept.txt": "k\n", "gone.txt": "g\n", "edit.txt": "e\n"})
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("changed\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644)
	git("rm", "-q", "gone.txt")

	m, err := Open([]string{filepath.Join(dir, "kept.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space g")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	got := strings.Join(m.picker.Matches(), "|")
	for _, want := range []string{"modified  edit.txt", "added     new.txt", "deleted   gone.txt"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "kept") {
		t.Errorf("lists an unchanged file: %q", got)
	}
	d.press("e d i t enter")
	if filepath.Base(m.b.path) != "edit.txt" {
		t.Errorf("opened %q", m.b.path)
	}
}

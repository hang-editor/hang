package app

import (
	"os"
	"path/filepath"

	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestStatuslineOptions(t *testing.T) {
	m := sized(New("dir/a.txt", "one\ntwo\nthree\nfour\n", Options{}), 50, 6)
	status := func() string {
		frame(m)
		return ansi.Strip(m.renderStatus(m.win, true))
	}
	if got := status(); !strings.HasPrefix(got, " NOR  dir/a.txt") || !strings.HasSuffix(strings.TrimRight(got, " "), "1:1") {
		t.Fatalf("default %q", got)
	}
	cmdline(m, "set statusline.left mode,file-base-name")
	cmdline(m, "set statusline.center file-type")
	cmdline(m, "set statusline.right position-percentage,total-line-numbers,file-line-ending")
	press(m, "j")
	got := status()
	if !strings.HasPrefix(got, " NOR  a.txt ") || !strings.HasSuffix(strings.TrimRight(got, " "), "40%  5  LF") {
		t.Errorf("configured %q", got)
	}
	if !strings.Contains(got, "plaintext") && !strings.Contains(got, "text") {
		t.Errorf("no file type in %q", got)
	}
	if err := m.setOption("statusline.left", "mode,clock"); err == nil || !strings.Contains(err.Error(), "clock") {
		t.Errorf("an unknown element: %v", err)
	}
	// A long name gives way at its start; the right side stays.
	cmdline(m, "set statusline.left mode,file-name")
	m.b.path = strings.Repeat("long/", 20) + "end.txt"
	got = status()
	if !strings.Contains(got, "…") || !strings.Contains(got, "end.txt") || !strings.HasSuffix(strings.TrimRight(got, " "), "LF") {
		t.Errorf("shortened %q", got)
	}
}

func TestStatuslineVersionControl(t *testing.T) {
	dir := commitRepo(t)
	git(t, dir, "checkout", "-q", "-b", "feature")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init()) // before sized, which would drop the loading
	sized(m, 60, 6)
	cmdline(m, "set statusline.right version-control,position")
	d.until("branch", func() bool { return m.b.branch != "" })
	if got := ansi.Strip(m.renderStatus(m.win, true)); !strings.HasSuffix(strings.TrimRight(got, " "), "feature  1:1") {
		t.Errorf("status %q", got)
	}
	// Outside a repository it shows nothing.
	if b := gitBranch(filepath.Join(t.TempDir(), "x.txt")); b != "" {
		t.Errorf("outside a repository: %q", b)
	}
}

// A file opened by its absolute path, as a jump to a definition opens it,
// is named from the working folder when it is inside it, and from the
// root otherwise; after :cd, from the new working folder.
func TestFileNameIsRelativeToTheWorkingFolder(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	inner := filepath.Join(dir, "greeting", "greeting.zirr")
	far := filepath.Join(outside, "far.txt")
	for _, p := range []string{inner, far} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := sized(New("", "", Options{}), 250, 6)
	status := func() string {
		frame(m)
		return ansi.Strip(m.renderStatus(m.win, true))
	}
	cmdline(m, "open "+inner)
	if got, want := status(), filepath.Join("greeting", "greeting.zirr"); !strings.HasPrefix(got, " NOR  "+want+" ") {
		t.Errorf("inside the working folder: %q, want it to name %s", got, want)
	}
	cmdline(m, "open "+far)
	if got := status(); !strings.HasPrefix(got, " NOR  "+far+" ") {
		t.Errorf("outside the working folder: %q, want it to name %s", got, far)
	}
	cmdline(m, "cd "+filepath.Join(dir, "greeting"))
	cmdline(m, "buffer-previous")
	if got := status(); !strings.HasPrefix(got, " NOR  greeting.zirr ") {
		t.Errorf("after :cd: %q, want it to name greeting.zirr", got)
	}
}

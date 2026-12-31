//go:build unix

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Writing a file with the tree open does not wait for git, which in a
// large repository may take seconds to report the tree's marks.
func TestFileTreeGitInBackground(t *testing.T) {
	slow := slowGit(t)
	dir := writeFiles(t, map[string]string{"a.txt": "a\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 100, 12)
	d := drive(t, m)
	d.press("space t esc") // git answers quickly the first time
	if err := os.WriteFile(slow, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	d.press("i x esc : w enter")
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("writing waited %v for git", took)
	}
	d.until("git's marks read again", func() bool { return !m.tree.gitLoading && !m.tree.gitStale })
}

// slowGit puts a git first in PATH that takes a second for each command
// once the file it returns exists, and is the real git otherwise.
func slowGit(t *testing.T) (slow string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	bin, slow := t.TempDir(), filepath.Join(t.TempDir(), "slow")
	script := "#!/bin/sh\nif [ -e '" + slow + "' ]; then sleep 1; fi\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return slow
}

// Moving through the changed files' picker does not wait for git to
// report each file's changes for the preview.
func TestChangedFilePreviewInBackground(t *testing.T) {
	slow := slowGit(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("A\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("B\n"), 0o644)
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	sized(m, 120, 24)
	d := drive(t, m)
	d.press("space g")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	if err := os.WriteFile(slow, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	d.press("down")
	_ = m.View()
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("moving waited %v for git", took)
	}
	if f := frame(m); !strings.Contains(f, "reading the changes") {
		t.Errorf("the preview does not say it reads the changes:\n%s", f)
	}
	d.until("the changes", func() bool { return !strings.Contains(frame(m), "reading the changes") })
}

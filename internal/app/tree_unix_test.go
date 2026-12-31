//go:build unix

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Writing a file with the tree open does not wait for git, which in a
// large repository may take seconds to report the tree's marks.
func TestFileTreeGitInBackground(t *testing.T) {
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

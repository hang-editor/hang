package recovery

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recovery")
	path := filepath.Join(t.TempDir(), "notes.txt")
	if _, ok, err := Find(dir, path); ok || err != nil {
		t.Fatalf("nothing yet: %v %v", ok, err)
	}
	if err := Write(dir, path, "unsaved\n"); err != nil {
		t.Fatal(err)
	}
	e, ok, err := Find(dir, path)
	if !ok || err != nil || e.Text != "unsaved\n" || e.Path != path || e.PID != os.Getpid() {
		t.Fatalf("found %+v %v %v", e, ok, err)
	}
	if e.Live() {
		t.Error("our own entry is no other live session")
	}
	if err := Write(dir, path, "newer\n"); err != nil {
		t.Fatal(err)
	}
	if e, _, _ := Find(dir, path); e.Text != "newer\n" {
		t.Errorf("rewritten: %q", e.Text)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Errorf("one file per path, no temporary files left: %v", files)
	}
	if info, _ := os.Stat(filepath.Join(dir, files[0].Name())); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", info.Mode())
	}
	if err := Remove(dir, path); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Find(dir, path); ok {
		t.Error("removed")
	}
	if err := Remove(dir, path); err != nil {
		t.Errorf("removing twice: %v", err)
	}
}

func TestRelativePathsMatch(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(t.TempDir())
	abs, _ := filepath.Abs("a.txt")
	if err := Write(dir, "a.txt", "x"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Find(dir, abs); !ok {
		t.Error("a relative and an absolute path name the same file")
	}
}

func TestLive(t *testing.T) {
	if !(Entry{PID: os.Getppid()}).Live() {
		t.Error("the parent process is running")
	}
	if (Entry{PID: 0}).Live() || (Entry{PID: 1 << 30}).Live() {
		t.Error("no such process")
	}
}

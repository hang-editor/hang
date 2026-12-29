package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// pressRun sends keys and performs the commands they return.
func pressRun(m *Model, seq string) {
	for _, k := range strings.Fields(seq) {
		_, cmd := m.Update(keyMsg(k))
		run(m, cmd)
	}
}

func TestBuffers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 8)
	if !strings.Contains(frame(m), "a.txt (1/2)") {
		t.Fatalf("status:\n%s", frame(m))
	}
	press(m, "x y g n")
	if m.b.path != b {
		t.Fatalf("g n should show b.txt, shows %s", m.b.path)
	}
	press(m, "P") // registers are shared between buffers
	if got := m.b.ed.Text().String(); got != "alpha\nbeta\n" {
		t.Errorf("b.txt is %q", got)
	}
	press(m, "g p i ! esc")
	if got := m.bufs[0].ed.Text().String(); got != "!alpha\n" {
		t.Errorf("a.txt is %q", got)
	}
	press(m, ": q enter")
	if m.quitting || !strings.Contains(m.message, "2 unsaved buffer(s)") {
		t.Fatalf("quit with unsaved buffers: %q", m.message)
	}
	press(m, ": w a enter")
	for path, want := range map[string]string{a: "!alpha\n", b: "alpha\nbeta\n"} {
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Errorf("%s = %q", path, data)
		}
	}
	// Opening an open file shows its buffer instead of a second one.
	pressRun(m, ": o space "+strings.Join(strings.Split(b, ""), " ")+" enter")
	if len(m.bufs) != 2 || m.b.path != b {
		t.Errorf("%d buffers, showing %s", len(m.bufs), m.b.path)
	}
	press(m, ": b c enter")
	if len(m.bufs) != 1 || m.b.path != a {
		t.Errorf("after closing: %d buffers, showing %s", len(m.bufs), m.b.path)
	}
	press(m, "i x esc : b c enter")
	if len(m.bufs) != 1 || !m.isError {
		t.Error(":bc refuses unsaved changes")
	}
	press(m, ": b c ! enter")
	if len(m.bufs) != 1 || m.b.path != "" {
		t.Errorf("closing the last buffer leaves a scratch buffer, got %q", m.b.path)
	}
}

func TestFilePicker(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.go": "package main\n", "sub/notes.txt": "notes\n", ".hidden/x.txt": "x"})
	m := sized(New("", "", Options{Root: dir}), 60, 16)
	pressRun(m, "space f")
	if m.picker == nil || m.picker.Loading {
		t.Fatal("the file picker should be open with its files")
	}
	if got := strings.Join(m.picker.Matches(), " "); strings.Contains(got, "hidden") || !strings.Contains(got, "sub/notes.txt") {
		t.Errorf("files: %s", got)
	}
	f := frame(m)
	if !strings.Contains(f, "Files") || !strings.Contains(f, "2/2") {
		t.Errorf("picker frame:\n%s", f)
	}
	pressRun(m, "n o t enter")
	if m.picker != nil || filepath.Base(m.b.path) != "notes.txt" || m.b.ed.Text().String() != "notes\n" {
		t.Errorf("chose %q", m.b.path)
	}
	pressRun(m, "space b")
	if got := m.picker.Matches(); len(got) != 2 {
		t.Fatalf("buffers: %v", got)
	}
	pressRun(m, "s c r a t c h enter")
	if m.b.path != "" {
		t.Errorf("the buffer picker should show the scratch buffer, shows %q", m.b.path)
	}
	pressRun(m, "space f esc")
	if m.picker != nil {
		t.Error("esc closes the picker")
	}
}

func TestListFilesUsesGit(t *testing.T) {
	files, err := listFiles("../..")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range files {
		found[f] = true
	}
	if !found["go.mod"] || !found["internal/app/app.go"] {
		t.Errorf("the repository's files are missing: %d files", len(files))
	}
}

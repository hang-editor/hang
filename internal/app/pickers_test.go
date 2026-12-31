package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenDirectory(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "sub/b.txt": "beta\n"})
	m, err := Open([]string{dir}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	if m.picker == nil || m.pickerKind != "files" {
		t.Fatal("a directory opens the file picker")
	}
	if m.b.path != "" || len(m.bufs) != 1 {
		t.Errorf("only a scratch buffer is open: %q %d", m.b.path, len(m.bufs))
	}
	d.until("the files", func() bool { return strings.Contains(frame(m), "b.txt") })
	d.press("b enter")
	if m.b.path != filepath.Join(dir, "sub", "b.txt") || m.b.ed.Text().String() != "beta\n" {
		t.Errorf("opened %q", m.b.path)
	}
	if len(m.bufs) != 1 {
		t.Errorf("the empty scratch buffer is replaced, %d buffers", len(m.bufs))
	}

	// Files given with it open as usual.
	m, err = Open([]string{filepath.Join(dir, "a.txt"), dir}, Options{})
	if err != nil || m.b.path != filepath.Join(dir, "a.txt") || !m.startPicker {
		t.Errorf("file and directory: %v %q", err, m.b.path)
	}
}

func TestGotoDirectory(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "see sub/ now\n", "sub/b.txt": "beta\n", "c.txt": "other\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 12)
	// g f on a directory opens the file picker on it, not on the root.
	d.press("w w g f")
	if m.picker == nil || m.pickerKind != "files" || m.isError {
		t.Fatalf("no file picker: %q", m.message)
	}
	d.until("the files", func() bool { return strings.Contains(strings.Join(m.picker.Matches(), "\n"), "b.txt") })
	if got := m.picker.Matches(); len(got) != 1 || got[0] != "b.txt" {
		t.Errorf("matches %v", got)
	}
	d.press("enter")
	if m.b.path != filepath.Join(dir, "sub", "b.txt") {
		t.Errorf("opened %q", m.b.path)
	}
	// The next file picker lists the root again.
	d.press("space f")
	d.until("the root's files", func() bool { return strings.Contains(strings.Join(m.picker.Matches(), "\n"), "c.txt") })
	d.press("c enter")
	if m.b.path != filepath.Join(dir, "c.txt") {
		t.Errorf("opened %q", m.b.path)
	}
}

// :o on a folder opens the file picker on it, as its help says.
func TestOpenCommandDirectory(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "sub/b.txt": "beta\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press(": o space")
	d.press(keysOfText(filepath.Join(dir, "sub")))
	d.press("enter")
	if m.picker == nil || m.pickerKind != "files" || m.isError {
		t.Fatalf("no file picker: %q", m.message)
	}
	d.until("the folder's files", func() bool { return strings.Contains(strings.Join(m.picker.Matches(), "\n"), "b.txt") })
	d.press("enter")
	if m.b.path != filepath.Join(dir, "sub", "b.txt") {
		t.Errorf("opened %q", m.b.path)
	}
}

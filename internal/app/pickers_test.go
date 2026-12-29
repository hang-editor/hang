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

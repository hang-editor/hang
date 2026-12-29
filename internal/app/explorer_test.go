package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFileExplorer(t *testing.T) {
	dir := writeFiles(t, map[string]string{"b.txt": "b\n", "a.txt": "a\n", "zdir/inner.txt": "inner\n", "adir/x.txt": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "zdir", "inner.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 14)
	press(m, "space e")
	if m.picker == nil || m.pickerKind != "explorer" {
		t.Fatal("no explorer")
	}
	if got := strings.Join(m.picker.Matches(), " "); got != "../ adir/ zdir/ a.txt b.txt" {
		t.Fatalf("entries %q", got)
	}
	// Into a folder, then a file.
	press(m, "a d i r / enter")
	if got := strings.Join(m.picker.Matches(), " "); got != "../ x.txt" {
		t.Fatalf("adir entries %q", got)
	}
	press(m, "x enter")
	if filepath.Base(m.b.path) != "x.txt" || m.picker != nil {
		t.Errorf("opened %q", m.b.path)
	}
	// space E starts at the buffer's folder; .. goes up.
	press(m, "space E")
	if got := strings.Join(m.picker.Matches(), " "); got != "../ x.txt" {
		t.Fatalf("buffer folder entries %q", got)
	}
	press(m, "enter") // ../
	if got := strings.Join(m.picker.Matches(), " "); !strings.HasPrefix(got, "../ adir/ zdir/") {
		t.Errorf("after ..: %q", got)
	}
}

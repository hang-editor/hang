package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBufferline(t *testing.T) {
	dir := writeFiles(t, map[string]string{"one.txt": "first\n", "two.txt": "second\nline\n"})
	m, err := Open([]string{filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 8)
	top := func() string { return strings.Split(frame(m), "\n")[0] }
	if strings.Contains(top(), "two.txt") {
		t.Fatalf("never by default: %q", top())
	}
	cmdline(m, "set bufferline multiple")
	if got := top(); !strings.HasPrefix(got, " one.txt  two.txt") {
		t.Fatalf("bufferline %q", got)
	}
	// The windows start below it: the first text row is the second row.
	if got := strings.Split(frame(m), "\n")[1]; !strings.Contains(got, "irst") {
		t.Errorf("first text row %q", got)
	}
	// A click on a name shows that buffer; a click in the text still
	// lands on the row drawn there.
	click(m, 11, 0, 0)
	if m.b.path != filepath.Join(dir, "two.txt") {
		t.Fatalf("click showed %s", m.b.path)
	}
	click(m, gutterWidth(m.b)+1, 2, 0)
	if l, c := cursorLineCol(m); l != 1 || c != 1 { // from 0
		t.Errorf("click in the text went to %d:%d, want 1:1", l, c)
	}
	press(m, "i x esc")
	if got := top(); !strings.Contains(got, "two.txt[+]") {
		t.Errorf("a changed buffer is marked: %q", got)
	}
	// multiple hides it with one buffer left; always keeps it.
	cmdline(m, "buffer-close!")
	if strings.Contains(top(), "one.txt ") {
		t.Errorf("multiple with one buffer: %q", top())
	}
	cmdline(m, "set bufferline always")
	if got := top(); strings.TrimRight(got, " ") != " one.txt" {
		t.Errorf("always with one buffer: %q", got)
	}
}

func TestBufferlineKeepsTheShownBuffer(t *testing.T) {
	files := map[string]string{}
	var paths []string
	for _, n := range []string{"alpha.txt", "bravo.txt", "charlie.txt", "delta.txt"} {
		files[n] = n + "\n"
	}
	dir := writeFiles(t, files)
	for _, n := range []string{"alpha.txt", "bravo.txt", "charlie.txt", "delta.txt"} {
		paths = append(paths, filepath.Join(dir, n))
	}
	m, err := Open(paths, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 24, 8)
	cmdline(m, "set bufferline always")
	cmdline(m, "buffer-next")
	cmdline(m, "buffer-next")
	cmdline(m, "buffer-next") // delta, the last
	top := strings.Split(frame(m), "\n")[0]
	if !strings.Contains(top, "delta.txt") || strings.Contains(top, "alpha") {
		t.Errorf("bufferline %q", top)
	}
}

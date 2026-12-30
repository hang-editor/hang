package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteBufferClose(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	a := filepath.Join(dir, "a.txt")
	m, err := Open([]string{a, filepath.Join(dir, "b.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 8)
	press(m, "i x esc : w b c enter")
	if data, _ := os.ReadFile(a); string(data) != "xa\n" {
		t.Errorf("a.txt %q", data)
	}
	if m.bufferOf(a) != nil || len(m.bufs) != 1 {
		t.Errorf("a.txt still open: %d buffers, message %q", len(m.bufs), m.message)
	}
	// With ! the missing folder is made.
	deep := filepath.Join(dir, "new", "c.txt")
	press(m, ": w b c ! space "+keysOfText(deep)+" enter")
	if data, err := os.ReadFile(deep); err != nil || string(data) != "b\n" {
		t.Errorf("%s: %q %v (message %q)", deep, data, err, m.message)
	}
}

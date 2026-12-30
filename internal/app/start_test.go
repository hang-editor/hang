package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// Started without a file, hang shows its mark and first steps; they go
// once there is something to edit.
func TestStartScreen(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 20)
	if f := frame(m); !strings.Contains(f, hangMark[3]) || !strings.Contains(f, "learn the keys") {
		t.Fatalf("no start screen:\n%s", f)
	}
	press(m, "i")
	if strings.Contains(frame(m), "learn the keys") {
		t.Errorf("the start screen stays in insert mode:\n%s", frame(m))
	}
	press(m, "x esc")
	if strings.Contains(frame(m), "learn the keys") {
		t.Errorf("the start screen stays over text:\n%s", frame(m))
	}

	small := sized(New("", "", Options{}), 18, 10)
	if strings.Contains(frame(small), "█") && strings.Contains(frame(small), "quit") {
		t.Errorf("the start screen in a window too small for it:\n%s", frame(small))
	}

	path := filepath.Join(t.TempDir(), "empty.txt")
	file := sized(New(path, "", Options{}), 60, 20)
	if strings.Contains(frame(file), "learn the keys") {
		t.Errorf("the start screen over an empty file:\n%s", frame(file))
	}
}

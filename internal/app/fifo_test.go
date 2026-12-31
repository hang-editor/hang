//go:build unix

package app

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A named pipe waits for a writer: hang leaves it alone instead.
func TestOpenNamedPipe(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n"})
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan *Model)
	go func() {
		m, err := Open([]string{pipe, filepath.Join(dir, "a.txt")}, Options{})
		if err != nil {
			t.Error(err)
		}
		done <- m
	}()
	var m *Model
	select {
	case m = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("opening a named pipe blocks")
	}
	if m == nil {
		return
	}
	if !m.isError || !strings.Contains(m.message, "is not a file but a pipe or device") || filepath.Base(m.b.path) != "a.txt" {
		t.Errorf("message %q, shown %q", m.message, m.b.path)
	}
	if p := m.previewOf(pipe); p.note != "a pipe or device" {
		t.Errorf("preview note %q", p.note)
	}
}

// Writing to a named pipe neither waits for a reader nor replaces the
// pipe with a file.
func TestWriteNamedPipe(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n"})
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	done := make(chan struct{})
	go func() {
		press(m, ": "+keysOfText("w! "+pipe)+" enter")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writing to a named pipe blocks")
	}
	if !m.isError || !strings.Contains(m.message, "is not a file but a pipe or device") {
		t.Errorf("message %q", m.message)
	}
	if info, err := os.Lstat(pipe); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe is now %v (%v)", info.Mode(), err)
	}
}

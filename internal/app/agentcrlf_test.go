package app

import (
	"os"
	"path/filepath"
	"testing"
)

// What an agent writes keeps the file's line breaks: an open buffer's, a
// file's on disk, and a new file gets what was sent.
func TestAgentWriteKeepsLineBreaks(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"open.txt":   "one\r\ntwo\r\n",
		"closed.txt": "one\r\ntwo\r\n",
		"lf.txt":     "one\ntwo\n",
	})
	m, err := Open([]string{filepath.Join(dir, "open.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, c := range []struct{ name, write, want string }{
		{"open.txt", "one\ntwo\nthree\n", "one\r\ntwo\r\nthree\r\n"},
		{"closed.txt", "one\r\nnew\nthree\n", "one\r\nnew\r\nthree\r\n"},
		{"lf.txt", "one\r\ntwo\r\n", "one\ntwo\n"},
		{"new.txt", "a\nb\n", "a\nb\n"},
	} {
		path := filepath.Join(dir, c.name)
		if err := m.agentWriteFile(path, c.write); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if data, _ := os.ReadFile(path); string(data) != c.want {
			t.Errorf("%s: the file holds %q, want %q", c.name, data, c.want)
		}
	}
	if got := m.b.ed.Text().String(); got != "one\r\ntwo\r\nthree\r\n" {
		t.Errorf("the open buffer holds %q", got)
	}
}

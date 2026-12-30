package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPipedTextOpensFirst(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a file\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Piped: "diff --git a/x b/x\n+added\n"})
	if err != nil {
		t.Fatal(err)
	}
	if m.b.path != "" || !strings.HasPrefix(m.b.ed.Text().String(), "diff --git") {
		t.Fatalf("shown first: %q (%s)", m.b.ed.Text().String(), m.b.path)
	}
	if len(m.bufs) != 2 {
		t.Errorf("%d buffers, want the file and the piped text", len(m.bufs))
	}
	if m.b.lexer == nil {
		t.Error("the piped diff should be colored by its content")
	}
	// Nothing to save: :q quits.
	cmdline(m, "quit")
	if !m.quitting {
		t.Errorf("piped text should not keep :q from quitting: %q", m.message)
	}
}

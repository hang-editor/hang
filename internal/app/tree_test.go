package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFileTree(t *testing.T) {
	dir := writeFiles(t, map[string]string{"src/main.go": "package main\n", "src/util.go": "package main\n", "README": "hi\n", ".git/HEAD": "x\n"})
	m, err := Open([]string{filepath.Join(dir, "README")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 12)
	rows := func() []string { return strings.Split(frame(m), "\n") }
	treeText := func() string {
		var out []string
		for _, r := range rows() {
			if i := strings.Index(r, "│"); i >= 0 {
				out = append(out, strings.TrimRight(r[:i], " "))
			}
		}
		return strings.Join(out, "\n")
	}

	press(m, "space t")
	if m.tree == nil || !m.tree.focused {
		t.Fatal("space t shows and focuses the tree")
	}
	if m.win.x != treeWidth+1 {
		t.Errorf("the window starts at %d", m.win.x)
	}
	got := treeText()
	if !strings.Contains(got, "▸ src") || !strings.Contains(got, "  README") || strings.Contains(got, ".git") {
		t.Fatalf("tree:\n%s", got)
	}
	// Folders come first: src, then README, which is shown and selected.
	if m.tree.rows[m.tree.cursor].name != "README" {
		t.Errorf("selected %q", m.tree.rows[m.tree.cursor].name)
	}

	press(m, "k l")
	if got := treeText(); !strings.Contains(got, "▾ src") || !strings.Contains(got, "main.go") {
		t.Fatalf("expanded:\n%s", got)
	}
	press(m, "j j enter") // util.go
	if filepath.Base(m.b.path) != "util.go" || m.tree.focused {
		t.Fatalf("opened %q, focused %v", m.b.path, m.tree.focused)
	}
	// Keys go to the file again.
	press(m, "x")
	if m.b.ed.Selection().PrimaryRange().IsEmpty() {
		t.Error("x went to the tree")
	}
	// Opening another buffer moves the mark.
	press(m, "g p")
	if filepath.Base(m.b.path) != "README" {
		t.Fatalf("shown %q", m.b.path)
	}
	if m.tree.rows[m.tree.cursor].name != "README" {
		t.Errorf("the tree follows the buffer: %q", m.tree.rows[m.tree.cursor].name)
	}

	press(m, "space t") // focus
	if !m.tree.focused {
		t.Fatal("space t from a window focuses the tree")
	}
	press(m, "h") // on README: nothing above it but the root
	press(m, "space t")
	if m.tree != nil {
		t.Errorf("space t in the tree hides it")
	}
	frame(m)
	if m.win.x != 0 {
		t.Errorf("the window starts at %d after hiding", m.win.x)
	}
}

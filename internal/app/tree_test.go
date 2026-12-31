package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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

func TestFileTreeMouse(t *testing.T) {
	dir := writeFiles(t, map[string]string{"src/main.go": "package main\n", "src/util.go": "package main\n", "README": "hi\n"})
	m, err := Open([]string{filepath.Join(dir, "README")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 12)
	press(m, "space t esc")
	frame(m)
	// Rows: 0 the title, 1 src/, 2 README.
	m.Update(tea.MouseClickMsg{X: 3, Y: 1, Button: tea.MouseLeft})
	if !m.tree.open[filepath.Join(dir, "src")] || !m.tree.focused {
		t.Fatalf("a click opens the folder and focuses the tree: %v", m.tree.focused)
	}
	frame(m)
	// Now 2 is src/main.go.
	m.Update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft})
	if filepath.Base(m.b.path) != "main.go" || m.tree.focused {
		t.Fatalf("a click opens the file: %q, focused %v", m.b.path, m.tree.focused)
	}
	m.Update(tea.MouseWheelMsg{X: 3, Y: 3, Button: tea.MouseWheelDown})
	if m.tree.cursor != len(m.tree.rows)-1 {
		t.Errorf("the wheel moves the selection: %d of %d", m.tree.cursor, len(m.tree.rows))
	}
	// Clicks right of the tree still go to the windows.
	press(m, "space t")
	if !m.tree.focused {
		t.Fatal("space t focuses the tree")
	}
	m.Update(tea.MouseClickMsg{X: treeWidth + 8, Y: 0, Button: tea.MouseLeft})
	if m.tree.focused {
		t.Error("a click in a window leaves the focus in the tree")
	}
}

func TestFileTreeIgnored(t *testing.T) {
	dir := writeFiles(t, map[string]string{".gitignore": "build/\n*.log\n", "build/out": "x\n", "a.log": "x\n", "main.go": "package main\n"})
	git(t, dir, "init", "-q")
	m, err := Open([]string{filepath.Join(dir, "main.go")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 12)
	names := func() string {
		var out []string
		for _, r := range m.tree.rows {
			out = append(out, r.name)
		}
		return strings.Join(out, " ")
	}
	press(m, "space t")
	if got := names(); got != ".gitignore main.go" {
		t.Errorf("rows %q", got)
	}
	press(m, "I")
	if got := names(); got != "build .gitignore a.log main.go" {
		t.Errorf("with ignored files: %q", got)
	}
}

func TestFileTreeFileOperations(t *testing.T) {
	dir := writeFiles(t, map[string]string{"src/main.go": "package main\n", "README": "hi\n"})
	m, err := Open([]string{filepath.Join(dir, "src", "main.go")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 14)
	d := drive(t, m)
	exists := func(rel string) bool { _, err := os.Stat(filepath.Join(dir, rel)); return err == nil }
	selected := func() string { return m.tree.rows[m.tree.cursor].name }

	d.press("space t") // main.go is selected
	// a on a file adds next to it, and the new file opens.
	d.press("a " + keysOfText("util.go") + " enter")
	d.until("the new file", func() bool { return filepath.Base(m.b.path) == "util.go" })
	if !exists("src/util.go") || m.tree.focused {
		t.Fatalf("util.go: exists %v, focused %v", exists("src/util.go"), m.tree.focused)
	}
	// A folder, from the tree; the input shows in the tree's last row.
	d.press("space t a " + keysOfText("pkg/"))
	if !strings.Contains(frame(m), "New: pkg/") {
		t.Errorf("no input row:\n%s", frame(m))
	}
	// A long name of wide letters keeps the tree its width.
	d.press(keysOfText("文書文書文書文書文書文書文書文書文書文書"))
	for i, line := range m.renderTree(10) {
		if w := ansi.StringWidth(line); w != treeWidth {
			t.Errorf("tree line %d is %d columns wide: %q", i, w, line)
		}
	}
	if !strings.Contains(frame(m), "文書▏") {
		t.Errorf("the end of the input shows:\n%s", frame(m))
	}
	for range 20 {
		d.press("backspace")
	}
	d.press("enter")
	if !exists("src/pkg") || selected() != "pkg" {
		t.Fatalf("pkg/: exists %v, selected %q", exists("src/pkg"), selected())
	}
	// Renaming the open util.go moves its buffer along.
	d.press("k k") // util.go is below main.go, folders first: pkg, main.go, util.go
	for selected() != "util.go" {
		d.press("j")
	}
	util := m.bufferOf(filepath.Join(dir, "src", "util.go"))
	d.press("r " + strings.Repeat("backspace ", 2) + keysOfText("txt") + " enter")
	d.until("the rename", func() bool { return exists("src/util.txt") })
	if util.path != filepath.Join(dir, "src", "util.txt") || selected() != "util.txt" {
		t.Errorf("buffer %q, selected %q", util.path, selected())
	}
	// Renaming the folder moves the buffers of its files.
	main := m.bufferOf(filepath.Join(dir, "src", "main.go"))
	for selected() != "src" {
		d.press("k")
	}
	d.press("r " + strings.Repeat("backspace ", 3) + keysOfText("lib") + " enter")
	d.until("the folder rename", func() bool { return exists("lib/main.go") })
	if main.path != filepath.Join(dir, "lib", "main.go") || util.path != filepath.Join(dir, "lib", "util.txt") {
		t.Errorf("buffers %q, %q", main.path, util.path)
	}
	// d asks first: n keeps it, y deletes the folder and closes its buffers.
	d.press("d n")
	if !exists("lib") {
		t.Fatal("n deleted the folder")
	}
	d.press("d y")
	d.until("the deletion", func() bool { return !exists("lib") })
	if m.bufferIndex(main) >= 0 || m.bufferIndex(util) >= 0 {
		t.Error("the deleted files' buffers stay open")
	}
	// esc leaves the input without doing anything.
	d.press("a " + keysOfText("x") + " esc")
	if m.tree.input != nil || exists("x") {
		t.Error("esc created x")
	}
}

func TestFileTreeGitStatus(t *testing.T) {
	dir := writeFiles(t, map[string]string{"kept.txt": "x\n", "edit.txt": "x\n", "src/old.go": "package src\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("changed\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "src", "new.go"), []byte("package src\n"), 0o644)
	m, err := Open([]string{filepath.Join(dir, "kept.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 12)
	press(m, "space t")
	row := func(name string) string {
		for _, r := range strings.Split(frame(m), "\n") {
			if i := strings.Index(r, "│"); i > 0 && strings.Contains(r[:i], " "+name+" ") {
				return strings.TrimRight(r[:i], " ")
			}
		}
		return ""
	}
	if r := row("edit.txt"); !strings.HasSuffix(r, " M") {
		t.Errorf("edit.txt: %q", r)
	}
	if r := row("src"); !strings.HasSuffix(r, " •") {
		t.Errorf("src: %q", r)
	}
	if r := row("kept.txt"); strings.HasSuffix(r, "M") || strings.HasSuffix(r, "A") {
		t.Errorf("kept.txt: %q", r)
	}
	press(m, "g l") // open src
	if r := row("new.go"); !strings.HasSuffix(r, " A") {
		t.Errorf("new.go: %q\n%s", r, frame(m))
	}
	// Writing kept.txt changed marks it, once git has been asked again
	// in the background.
	d := drive(t, m)
	d.press("esc i x esc : w enter")
	d.until("kept.txt marked changed", func() bool { return strings.HasSuffix(row("kept.txt"), " M") })
}

func TestFileTreeBelowTheBufferline(t *testing.T) {
	dir := writeFiles(t, map[string]string{"src/main.go": "package main\n", "README": "hi\n"})
	m, err := Open([]string{filepath.Join(dir, "README")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 12)
	cmdline(m, "set bufferline always")
	press(m, "space t esc")
	rows := strings.Split(frame(m), "\n")
	if !strings.HasPrefix(rows[0], " README") || !strings.Contains(rows[2], "src") {
		t.Fatalf("the bufferline above the tree:\n%s", strings.Join(rows[:4], "\n"))
	}
	// Rows: 0 the bufferline, 1 the tree's title, 2 src/.
	m.Update(tea.MouseClickMsg{X: 3, Y: 2, Button: tea.MouseLeft})
	if !m.tree.open[filepath.Join(dir, "src")] {
		t.Fatal("a click on the second tree row opens src/")
	}
	frame(m)
	m.Update(tea.MouseClickMsg{X: 5, Y: 3, Button: tea.MouseLeft}) // src/main.go
	if filepath.Base(m.b.path) != "main.go" {
		t.Fatalf("opened %q", m.b.path)
	}
	// A click on the bufferline above the tree shows that buffer.
	m.Update(tea.MouseClickMsg{X: 2, Y: 0, Button: tea.MouseLeft})
	if filepath.Base(m.b.path) != "README" {
		t.Errorf("bufferline click showed %q", m.b.path)
	}
}

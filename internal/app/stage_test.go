package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestStageHunk(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\nfive\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	index := func() string {
		out, err := exec.Command("git", "-C", dir, "show", ":a.txt").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	// Change the first and the last line, unsaved; stage only the first.
	d.press("A " + keysOfText("!") + " esc g e A " + keysOfText("?") + " esc g g")
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	if m.message != "Staged 1 change" {
		t.Fatalf("message %q", m.message)
	}
	if got := index(); got != "one!\ntwo\nthree\nfour\nfive\n" {
		t.Errorf("index %q", got)
	}
	// Again: nothing new there.
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("a reply", func() bool { return m.message != "" })
	if !m.isError || !strings.Contains(m.message, "no unstaged changes") {
		t.Errorf("message %q", m.message)
	}
	// Both lines selected stage the other one too.
	d.press("%")
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	if got := index(); got != "one!\ntwo\nthree\nfour\nfive?\n" {
		t.Errorf("index %q, message %q", got, m.message)
	}
}

func TestStageHunkNewFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"sub/new.txt": "fresh\n"})
	git(t, dir, "init", "-q")
	m, err := Open([]string{filepath.Join(dir, "sub", "new.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return m.message != "" })
	out, err := exec.Command("git", "-C", dir, "show", ":sub/new.txt").Output()
	if err != nil || string(out) != "fresh\n" {
		t.Errorf("index %q %v, message %q", out, err, m.message)
	}
}

func TestUnstageHunk(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\nfive\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	index := func() string {
		out, err := exec.Command("git", "-C", dir, "show", ":a.txt").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	cmd := func(name string) {
		d.press(": " + keysOfText(name) + " enter")
		d.until(name, func() bool { return m.message != "" })
	}
	// Stage both changes, then add a line above them in the buffer only,
	// so buffer and index lines no longer match.
	d.press("A " + keysOfText("!") + " esc g e A " + keysOfText("?") + " esc %")
	cmd("stage-hunk")
	d.press("g g O " + keysOfText("zero") + " esc")
	// The cursor on the last line: unstage only that change.
	d.press("g e")
	cmd("unstage-hunk")
	if m.message != "Unstaged 1 change" {
		t.Fatalf("message %q", m.message)
	}
	if got := index(); got != "one!\ntwo\nthree\nfour\nfive\n" {
		t.Errorf("index %q", got)
	}
	if got := m.b.ed.Text().String(); got != "zero\none!\ntwo\nthree\nfour\nfive?\n" {
		t.Errorf("the buffer changed: %q", got)
	}
	cmd("unstage-hunk")
	if !strings.Contains(m.message, "no staged changes") {
		t.Errorf("message %q", m.message)
	}
	// The first line (now the buffer's second) unstages too.
	d.press("g g j")
	cmd("unstage-hunk")
	if got := index(); got != "one\ntwo\nthree\nfour\nfive\n" {
		t.Errorf("index %q, message %q", got, m.message)
	}
}

func TestUnstageHunkNewFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"new.txt": "fresh\n", "old.txt": "x\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "old.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	git(t, dir, "add", "new.txt")
	m, err := Open([]string{filepath.Join(dir, "new.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 10)
	d := drive(t, m)
	d.press(": " + keysOfText("unstage-hunk") + " enter")
	d.until("unstaged", func() bool { return m.message != "" })
	out, _ := exec.Command("git", "-C", dir, "ls-files", "--", "new.txt").Output()
	if len(out) != 0 || m.message != "Unstaged 1 change" {
		t.Errorf("still in the index: %q, message %q", out, m.message)
	}
}

func TestGutterComparesWithTheIndex(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	d.run(cmd) // loads the gutter's base
	d.press("A " + keysOfText("!") + " esc g e A " + keysOfText("?") + " esc g g")
	d.until("two changes", func() bool { return len(m.b.ed.Diff()) == 2 })
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("the staged change to lose its mark", func() bool { return len(m.b.ed.Diff()) == 1 })
	if h := m.b.ed.Diff()[0]; h.After.Start != 2 {
		t.Errorf("the mark left is on line %d", h.After.Start)
	}
	d.press(": " + keysOfText("unstage-hunk") + " enter")
	d.until("the mark to come back", func() bool { return len(m.b.ed.Diff()) == 2 })
}

// A file with classic Mac line breaks diffs, stages and searches by line.
func TestCRFileInGit(t *testing.T) {
	dir := commitRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "mac.txt"), []byte("one\rtwo\rthree\r"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "mac.txt")
	git(t, dir, "commit", "-q", "-m", "mac")
	m, err := Open([]string{filepath.Join(dir, "mac.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 10}) // it loads the git base
	d.run(cmd)
	// Changing the second line marks that line only.
	d.press("j A " + keysOfText("!") + " esc")
	d.until("the diff", func() bool { return m.b.base != nil && m.b.diffed == m.b.ed.Version() })
	if h := m.b.ed.Diff(); len(h) != 1 || h[0].After.Start != 1 || h[0].After.End != 2 {
		t.Errorf("hunks %+v", h)
	}
	// Staging it writes the file's carriage returns into the index.
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return strings.HasPrefix(m.message, "Staged") })
	out, err := exec.Command("git", "-C", dir, "show", ":mac.txt").Output()
	if err != nil || string(out) != "one\rtwo!\rthree\r" {
		t.Errorf("index %q %v", out, err)
	}
	// Global search finds lines in it.
	items, err := globalSearch(dir, "three")
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Label, ":3") {
		var labels []string
		for _, it := range items {
			labels = append(labels, it.Label)
		}
		t.Errorf("search: %v %v", labels, err)
	}
}

// A file in another encoding diffs and stages in it: git holds its bytes.
func TestEncodedFileInGit(t *testing.T) {
	dir := commitRepo(t)
	write := func(name, enc, s string) {
		data, err := encode(s, enc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("wide.txt", encUTF16LE, "eins\nzwei\ndrei\n")
	git(t, dir, "add", "wide.txt")
	git(t, dir, "commit", "-q", "-m", "wide")
	m, err := Open([]string{filepath.Join(dir, "wide.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	d.run(cmd)
	d.press("j A " + keysOfText("!") + " esc")
	d.until("the diff", func() bool { return m.b.base != nil && m.b.diffed == m.b.ed.Version() })
	if h := m.b.ed.Diff(); len(h) != 1 || h[0].After.Start != 1 || h[0].After.End != 2 {
		t.Errorf("hunks %+v", h)
	}
	d.press(": " + keysOfText("stage-hunk") + " enter")
	d.until("staged", func() bool { return strings.HasPrefix(m.message, "Staged") })
	out, err := exec.Command("git", "-C", dir, "show", ":wide.txt").Output()
	want, _ := encode("eins\nzwei!\ndrei\n", encUTF16LE)
	if err != nil || string(out) != string(want) {
		t.Errorf("index %q %v", out, err)
	}
}

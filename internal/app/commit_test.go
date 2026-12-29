package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// commitRepo makes a repository with one commit; git ignores the machine's
// config (identity, signing) for the rest of the test.
func commitRepo(t *testing.T) string {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@localhost")
	}
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	return dir
}

func lastCommit(t *testing.T, dir string) string {
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestCommitBuffer(t *testing.T) {
	dir := commitRepo(t)
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 12)
	d := drive(t, m)
	cmd := func(c string) { d.press(": " + keysOfText(c) + " enter") }

	cmd("commit")
	if !m.isError || !strings.Contains(m.message, "Nothing is staged") {
		t.Fatalf("message %q", m.message)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o644)
	git(t, dir, "add", "a.txt")

	cmd("commit")
	if filepath.Base(m.b.path) != "COMMIT_EDITMSG" {
		t.Fatalf("shows %q, message %q", m.b.path, m.message)
	}
	if text := m.b.ed.Text().String(); !strings.HasPrefix(text, "\n#") || !strings.Contains(text, "#\tM  a.txt") {
		t.Errorf("template %q", text)
	}
	// An empty message is refused, and the buffer stays.
	cmd("w")
	d.until("git", func() bool { return m.isError })
	if !strings.Contains(m.message, "empty commit message") || filepath.Base(m.b.path) != "COMMIT_EDITMSG" {
		t.Fatalf("message %q, shown %q", m.message, m.b.path)
	}
	d.press("g g i " + keysOfText("Add two") + " esc")
	cmd("w")
	d.until("the commit", func() bool { return strings.Contains(m.message, "Add two") })
	if got := lastCommit(t, dir); got != "Add two" {
		t.Errorf("committed %q", got)
	}
	if filepath.Base(m.b.path) != "a.txt" || len(m.bufs) != 1 {
		t.Errorf("the message buffer stays: %q, %d buffers", m.b.path, len(m.bufs))
	}
}

func TestCommitMessage(t *testing.T) {
	dir := commitRepo(t)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o644)
	git(t, dir, "add", "a.txt")
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 12)
	d := drive(t, m)
	d.press(": " + keysOfText("commit Add two lines") + " enter")
	d.until("the commit", func() bool { return m.message != "" && !strings.HasPrefix(m.message, ":") })
	if got := lastCommit(t, dir); got != "Add two lines" {
		t.Errorf("committed %q, message %q", got, m.message)
	}
}

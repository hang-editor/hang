package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Inline blame shows who last changed the cursor line, once turned on.
func TestInlineBlame(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\ntwo\n"})
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	git(t, dir, "init", "-q")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first lines")
	defer func(old func() time.Time) { now = old }(now)
	now = func() time.Time { return time.Date(2026, 1, 4, 1, 0, 0, 0, time.UTC) }

	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 8)
	d := drive(t, m)
	row := func(i int) string { return strings.Split(frame(m), "\n")[i] }
	const label = "test, 3 days ago • first lines"
	d.press("l") // an update
	if strings.Contains(frame(m), label) {
		t.Fatal("blame shows while off")
	}

	d.press(": " + keysOfText("toggle inline-blame") + " enter")
	d.until("the blame", func() bool { return m.b.blame != nil })
	if !strings.Contains(row(0), " 1 o") || !strings.Contains(row(0), label) {
		t.Errorf("first row: %q", row(0))
	}
	d.press("j")
	if strings.Contains(row(0), label) || !strings.Contains(row(1), label) {
		t.Errorf("the blame follows the cursor:\n%s", frame(m))
	}
	// Unsaved lines are nobody's yet; the blame is asked for again.
	d.press("o n e w esc")
	d.until("the new blame", func() bool { return m.b.blameVersion == m.b.ed.Version() && !m.b.blaming })
	if !strings.Contains(row(2), "new") || !strings.Contains(row(2), "Not committed yet") {
		t.Errorf("new line:\n%s", frame(m))
	}
	// Soft wrap draws it too.
	m.softWrap = true
	if !strings.Contains(frame(m), "Not committed yet") {
		t.Errorf("wrapped:\n%s", frame(m))
	}
}

// Outside git, inline blame stays quiet.
func TestInlineBlameOutsideGit(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 8)
	d := drive(t, m)
	d.press(": " + keysOfText("toggle inline-blame") + " enter")
	d.until("git to give up", func() bool { return m.b.blameOff })
	if m.isError {
		t.Errorf("message %q", m.message)
	}
}

func TestAgo(t *testing.T) {
	for d, want := range map[time.Duration]string{
		10 * time.Second:         "just now",
		time.Minute:              "1 minute ago",
		5 * time.Hour:            "5 hours ago",
		3 * 24 * time.Hour:       "3 days ago",
		65 * 24 * time.Hour:      "2 months ago",
		2 * 365 * 24 * time.Hour: "2 years ago",
	} {
		if got := ago(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// Files in other encodings, or whose lines break with lone carriage
// returns, are blamed as git holds them, not as uncommitted.
func TestBlameInFileFormat(t *testing.T) {
	dir := commitRepo(t)
	for _, f := range []fileFormat{{encoding: encUTF16LE}, {encoding: encLatin1}, {cr: true}} {
		src := "eins\nzwei\ndrei\n"
		data, err := f.file(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", "f.txt")
		msg := fmt.Sprintf("in %+v", f)
		git(t, dir, "commit", "-q", "-m", msg)
		lines, err := gitBlame(filepath.Join(dir, "f.txt"), src, f)
		if err != nil || len(lines) != 3 {
			t.Fatalf("%+v: %d lines, %v", f, len(lines), err)
		}
		for i, l := range lines {
			if strings.Trim(l.hash, "0") == "" || l.summary != msg {
				t.Errorf("%+v: line %d is %+v", f, i+1, l)
			}
		}
	}
}

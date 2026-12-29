package app

import (
	"path/filepath"
	"testing"
)

func TestLastAccessedAndModified(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(dir, "c.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 12)
	name := func() string { return filepath.Base(m.b.path) }
	start := name()
	press(m, "g a")
	if m.message != "no last accessed buffer" {
		t.Fatalf("message %q", m.message)
	}
	press(m, "g n") // next buffer
	second := name()
	press(m, "g a")
	if name() != start {
		t.Fatalf("g a: %s, want %s", name(), start)
	}
	press(m, "g a") // toggles back
	if name() != second {
		t.Errorf("g a again: %s, want %s", name(), second)
	}
	// g m: the other buffer edited last.
	press(m, "g m")
	if m.message != "no last modified buffer" {
		t.Fatalf("message %q", m.message)
	}
	press(m, "i x esc") // edit the second
	press(m, "g n")
	third := name()
	press(m, "i y esc")
	press(m, "g m")
	if name() != second {
		t.Errorf("g m from %s: %s, want %s", third, name(), second)
	}
	press(m, "g m")
	if name() != third {
		t.Errorf("g m back: %s, want %s", name(), third)
	}
}

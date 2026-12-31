package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// :w refuses a read-only file, which the rename would replace anyway, and
// :w! writes it, keeping it read-only.
func TestWriteReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions that apply")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "ro.txt")
	if err := os.WriteFile(path, []byte("a\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.press("i x esc : w enter")
	if data, _ := os.ReadFile(path); string(data) != "a\n" || !m.isError || !strings.Contains(m.message, "read-only; :w! writes it anyway") {
		t.Fatalf(":w wrote %q, message %q", data, m.message)
	}
	d.press(": w ! enter")
	data, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if string(data) != "xa\n" || m.isError || info.Mode().Perm() != 0o444 {
		t.Fatalf(":w! wrote %q, mode %v, message %q", data, info.Mode().Perm(), m.message)
	}
	d.press("i y esc : w enter") // the force was for one write
	if data, _ := os.ReadFile(path); string(data) != "xa\n" || !m.isError {
		t.Fatalf("a later :w wrote %q, message %q", data, m.message)
	}
}

// A write that cannot happen says why, without temporary file names.
func TestWriteFailureMessages(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "new", "f.txt")
	folder := filepath.Join(dir, "d.txt")
	if err := os.WriteFile(folder, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path   string
		before func()
		want   string
	}{
		{missing, nil, "does not exist; :w! creates it"},
		{folder, func() { os.Remove(folder); os.Mkdir(folder, 0o755) }, "d.txt is a folder"},
	} {
		m, err := Open([]string{c.path}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		d := drive(t, m)
		if c.before != nil {
			c.before()
		}
		d.press("i x esc : w enter")
		if !m.isError || !strings.Contains(m.message, c.want) || strings.Contains(m.message, ".hang-") {
			t.Errorf("%s: message %q, want %q", filepath.Base(c.path), m.message, c.want)
		}
	}
}

// Bytes that are not UTF-8 show as �, one cell each, and are saved as
// they were.
func TestInvalidUTF8(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(path, []byte("a\xffb\xc3c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	m = sized(m, 40, 4)
	if f := frame(m); !strings.Contains(f, "�b�c") {
		t.Fatalf("frame:\n%s", f)
	}
	d := drive(t, m)
	d.press("i X esc : w enter")
	if data, _ := os.ReadFile(path); string(data) != "Xa\xffb\xc3c\n" {
		t.Fatalf("saved %q", data)
	}
}

// :w does not replace a file another program changed since hang read it,
// nor another existing file it is given; :w! does.
func TestWriteKeepsOthersChanges(t *testing.T) {
	dir := t.TempDir()
	a, other := filepath.Join(dir, "a.txt"), filepath.Join(dir, "other.txt")
	os.WriteFile(a, []byte("one\n"), 0o644)
	os.WriteFile(other, []byte("keep\n"), 0o644)
	m, err := Open([]string{a}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	os.WriteFile(a, []byte("changed elsewhere, and longer\n"), 0o644)
	d.press("i X esc : w enter")
	if data, _ := os.ReadFile(a); string(data) != "changed elsewhere, and longer\n" || !m.isError || !strings.Contains(m.message, ":w! replaces it, :reload takes its version") {
		t.Fatalf(":w wrote %q, message %q", data, m.message)
	}
	d.press(": w ! enter")
	if data, _ := os.ReadFile(a); string(data) != "Xone\n" || m.isError {
		t.Fatalf(":w! wrote %q, message %q", data, m.message)
	}
	d.press("i Y esc : w enter") // hang's own write is no change from elsewhere
	if data, _ := os.ReadFile(a); string(data) != "XYone\n" || m.isError {
		t.Fatalf("then :w wrote %q, message %q", data, m.message)
	}
	d.press(": w space")
	d.press(keysOfText(other))
	d.press("enter")
	if data, _ := os.ReadFile(other); string(data) != "keep\n" || !m.isError || !strings.Contains(m.message, "other.txt exists") {
		t.Fatalf(":w other wrote %q, message %q", data, m.message)
	}
	if m.b.path != a {
		t.Fatalf("a refused write renamed the buffer to %q", m.b.path)
	}
	d.press(": w ! space")
	d.press(keysOfText(other))
	d.press("enter")
	if data, _ := os.ReadFile(other); string(data) != "XYone\n" || m.isError {
		t.Fatalf(":w! other wrote %q, message %q", data, m.message)
	}
}

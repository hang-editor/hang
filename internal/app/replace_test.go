package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceAll(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.txt":     "foo bar\nfoo\n",
		"sub/b.txt": "x foo\n",
		"c.bin":     "foo\x00foo",
		"d.txt":     "nothing here\n",
	})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "sub", "b.txt")
	m, err := Open([]string{a}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 80, 12)
	cmd := func(line string) { d.press(": " + keysOfText(line) + " enter") }

	// Unsaved text counts: the buffer, not the file, is searched.
	d.press("i f o o space esc")
	cmd("replace-all f(o+) b$1")
	d.until("replaced", func() bool { return strings.HasPrefix(m.message, "replaced") })
	if m.message != "replaced 4 match(es) in 2 file(s); :wa writes them" {
		t.Errorf("message %q", m.message)
	}
	if got := m.bufferOf(a).ed.Text().String(); got != "boo boo bar\nboo\n" {
		t.Errorf("a.txt %q", got)
	}
	bb := m.bufferOf(b)
	if bb == nil || bb.ed.Text().String() != "x boo\n" || !bb.ed.Modified(bb.saved) {
		t.Fatalf("b.txt opened and changed, not written: %+v", bb)
	}
	if data, _ := os.ReadFile(b); string(data) != "x foo\n" {
		t.Errorf("b.txt was written: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "c.bin")); string(data) != "foo\x00foo" || m.bufferOf(filepath.Join(dir, "c.bin")) != nil {
		t.Error("the binary file was touched")
	}
	if m.bufferOf(filepath.Join(dir, "d.txt")) != nil {
		t.Error("a file without matches was opened")
	}
	// Each file's replacements are one undo step.
	m.show(m.bufferOf(a))
	d.press("u")
	if got := m.b.ed.Text().String(); got != "foo foo bar\nfoo\n" {
		t.Errorf("after u: %q", got)
	}

	// Replacements may have spaces; upper case makes the regex
	// case-sensitive.
	cmd("replace-all Foo never")
	d.until("nothing", func() bool { return strings.HasPrefix(m.message, "no matches") })
	cmd("replace-all bar a b")
	d.until("replaced with spaces", func() bool { return strings.HasPrefix(m.message, "replaced 1") })
	if got := m.b.ed.Text().String(); got != "foo foo a b\nfoo\n" {
		t.Errorf("with spaces %q", got)
	}
	cmd("replace-all (")
	if !m.isError || !strings.Contains(m.message, "invalid regex") {
		t.Errorf("bad regex: %q", m.message)
	}

	// alt+r in the global search starts :replace-all with its pattern.
	d.press("space /")
	d.press(keysOfText("foo a"))
	d.press("alt+r")
	if m.picker != nil {
		t.Fatal("the search is still open")
	}
	if label, input, open := m.b.ed.Prompt(); !open || label != ":" || input != `replace-all foo\x20a ` {
		t.Errorf("prompt %q %q %v", label, input, open)
	}
	d.press(keysOfText("x") + " enter")
	d.until("replaced from the search", func() bool { return strings.HasPrefix(m.message, "replaced 1") })
	if got := m.b.ed.Text().String(); got != "foo x b\nfoo\n" {
		t.Errorf("from the search %q", got)
	}
}

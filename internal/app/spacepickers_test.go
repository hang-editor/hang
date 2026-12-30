package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJumplistPicker(t *testing.T) {
	m := sized(New("a.txt", "one\ntwo\nthree\nfour\n", Options{}), 60, 12)
	press(m, "g e g g j j") // g e and g g are jumps
	press(m, "space j")
	if m.picker == nil || m.pickerKind != "jumps" {
		t.Fatalf("no jumplist picker")
	}
	got := m.picker.Matches()
	if len(got) != 2 || !strings.Contains(got[0], ":4  four") || !strings.Contains(got[1], ":1  one") {
		t.Fatalf("jumps %q", got)
	}
	press(m, "enter") // the newest: the end of the file
	tx := m.b.ed.Text()
	if l := tx.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(tx)); l != 3 || m.picker != nil {
		t.Errorf("line %d", l)
	}
}

func TestLastPickerAndPalette(t *testing.T) {
	m := sized(New("a.txt", "abc\ndef\n", Options{}), 60, 12)
	press(m, "space ?")
	if m.picker == nil || m.pickerKind != "commands" {
		t.Fatal("no command palette")
	}
	press(m, "g o t o - l a s t - l i n e")
	if got := m.picker.Matches(); len(got) == 0 || !strings.HasPrefix(got[0], "goto-last-line") || !strings.HasSuffix(got[0], "(g e)") {
		t.Fatalf("matches %q", got)
	}
	press(m, "esc")
	// space ' reopens it as it was.
	press(m, "space '")
	if m.picker == nil || m.picker.Query() != "goto-last-line" {
		t.Fatalf("last picker %v", m.picker)
	}
	press(m, "enter")
	tx := m.b.ed.Text()
	if l := tx.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(tx)); l != 1 {
		t.Errorf("palette did not run goto-last-line: line %d", l)
	}
}

func TestFilePickerInBufferDirectory(t *testing.T) {
	dir := writeFiles(t, map[string]string{"top.txt": "t\n", "sub/a.txt": "a\n", "sub/b.txt": "b\n"})
	m, err := Open([]string{filepath.Join(dir, "sub", "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space F")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	if m.pickedRoot != filepath.Join(dir, "sub") {
		t.Fatalf("root %q", m.pickedRoot)
	}
	for _, f := range m.picker.Matches() {
		if strings.Contains(f, "top") {
			t.Errorf("lists %q outside the buffer's folder", f)
		}
	}
}

func TestSpaceWindow(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 60, 12)
	press(m, "space w v")
	if n := len(m.windows()); n != 2 {
		t.Errorf("windows %d", n)
	}
}

func TestCommandPaletteTypedCommands(t *testing.T) {
	m := New("t.txt", "one\n", Options{})
	sized(m, 120, 30)
	press(m, "space ?")
	press(m, ":"+" "+keysOfText("lsp-log"))
	it, ok := m.picker.Selected()
	if v, isTyped := it.Value.(typedItem); !ok || !isTyped || v.doc.names[0] != "lsp-log" {
		t.Fatalf("selected %+v", it)
	}
	press(m, "esc space ? "+keysOfText(":terminal")+" enter")
	if _, input, open := m.b.ed.Prompt(); !open || input != "terminal " {
		t.Errorf("prompt %q open %v", input, open)
	}
}

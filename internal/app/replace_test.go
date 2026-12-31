package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hang-editor/hang/internal/text"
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
	sized(m, 100, 16)
	cmd := func(line string) { d.press(": " + keysOfText(line) + " enter") }
	txt := func(path string) string { return m.bufferOf(path).ed.Text().String() }

	// Every match is listed, checked, unsaved text included; nothing
	// changes before enter.
	d.press("i f o o space esc")
	cmd("replace-all f(o+) b$1")
	d.until("the Replace picker", func() bool { return m.picker != nil && m.pickerKind == "replace" })
	if got := m.picker.Matches(); len(got) != 4 || !strings.HasSuffix(got[0], "a.txt:1  foo foo bar → boo foo bar") ||
		!strings.HasSuffix(got[3], "b.txt:1  x foo → x boo") {
		t.Fatalf("matches %q", got)
	}
	if f := frame(m); !strings.Contains(f, "4 checked") || !strings.Contains(f, "[x] ") {
		t.Errorf("the boxes:\n%s", f)
	}
	if txt(a) != "foo foo bar\nfoo\n" || m.bufferOf(b) != nil {
		t.Error("replaced before enter")
	}
	// tab unchecks the selected match and moves on: keep the second.
	d.press("down tab")
	if f := frame(m); !strings.Contains(f, "3 checked") {
		t.Errorf("after tab:\n%s", f)
	}
	d.press("enter")
	if m.picker != nil {
		t.Fatal("still open")
	}
	if m.message != "replaced 3 matches in 2 files; :wa writes them" {
		t.Errorf("message %q", m.message)
	}
	if got := txt(a); got != "boo foo bar\nboo\n" {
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

	// A file changed after the search is left alone; ctrl+a unchecks all,
	// esc replaces nothing.
	cmd("replace-all (foo|boo) X")
	d.until("the picker again", func() bool { return m.picker != nil && m.pickerKind == "replace" && m.picker.Len() == 4 })
	bb.ed.ApplyEdits([]text.Edit{{From: 0, To: 0, Text: "!"}})
	d.press("enter")
	if !m.isError || !strings.Contains(m.message, "replaced 3 matches in 1 file") || !strings.Contains(m.message, "left alone: "+displayPath(b)) {
		t.Errorf("stale message %q", m.message)
	}
	if got := bb.ed.Text().String(); got != "!x boo\n" {
		t.Errorf("the changed file %q", got)
	}
	if got := txt(a); got != "X X bar\nX\n" {
		t.Errorf("a.txt %q", got)
	}
	cmd("replace-all X Y")
	d.until("the picker", func() bool { return m.picker != nil && m.pickerKind == "replace" })
	d.press("ctrl+a")
	if f := frame(m); !strings.Contains(f, "0 checked") {
		t.Errorf("ctrl+a:\n%s", f)
	}
	d.press("ctrl+a esc")
	if txt(a) != "X X bar\nX\n" {
		t.Error("esc replaced")
	}

	cmd("replace-all Never x")
	d.until("nothing", func() bool { return strings.HasPrefix(m.message, "no matches") })
	cmd("replace-all (")
	if !m.isError || !strings.Contains(m.message, "invalid regex") {
		t.Errorf("bad regex: %q", m.message)
	}

	// alt+r in the global search starts :replace-all with its pattern.
	d.press("space /")
	d.press(keysOfText("X bar"))
	d.press("alt+r")
	if m.picker != nil {
		t.Fatal("the search is still open")
	}
	if label, input, open := m.b.ed.Prompt(); !open || label != ":" || input != `replace-all X\x20bar ` {
		t.Errorf("prompt %q %q %v", label, input, open)
	}
	d.press(keysOfText("a b") + " enter")
	d.until("the picker from the search", func() bool { return m.picker != nil && m.pickerKind == "replace" })
	d.press("enter")
	if got := txt(a); got != "X a b\nX\n" {
		t.Errorf("from the search %q", got)
	}
}

func TestReplaceInBuffer(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one two one\n", "b.txt": "one\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 16)
	m.show(m.bufferOf(a))
	d.press(": " + keysOfText("replace one 1") + " enter")
	if m.picker == nil || m.picker.Len() != 2 {
		t.Fatalf("the buffer's two matches: %v", m.picker)
	}
	d.press("tab enter") // keep the first
	if got := m.bufferOf(a).ed.Text().String(); got != "one two 1\n" {
		t.Errorf("a.txt %q", got)
	}
	if got := m.bufferOf(b).ed.Text().String(); got != "one\n" {
		t.Errorf("the other buffer changed: %q", got)
	}

	// A scratch buffer has no path, and works too.
	sm := sized(New("", "aa\n", Options{}), 80, 12)
	press(sm, ": "+keysOfText("replace a b")+" enter")
	if sm.picker == nil || sm.picker.Len() != 2 {
		t.Fatalf("scratch matches: %v", sm.picker)
	}
	press(sm, "enter")
	if got := sm.b.ed.Text().String(); got != "bb\n" {
		t.Errorf("scratch %q", got)
	}
}

// With text selected, :replace replaces in the selections only; with
// only cursors, in the whole buffer.
func TestReplaceInSelections(t *testing.T) {
	m := sized(New("", "one one\none\none one\n", Options{}), 80, 12)
	press(m, "x : "+keysOfText("replace one 1")+" enter")
	if m.picker == nil || m.picker.Len() != 2 || !strings.HasSuffix(m.picker.Title, "in the selections") {
		t.Fatalf("the first line's matches: %v", m.picker)
	}
	press(m, "enter")
	if got := m.b.ed.Text().String(); got != "1 1\none\none one\n" {
		t.Errorf("first line: %q", got)
	}
	// The second and third lines.
	press(m, "j x x : "+keysOfText("replace one 2")+" enter enter")
	if got := m.b.ed.Text().String(); got != "1 1\n2\n2 2\n" {
		t.Errorf("two lines: %q", got)
	}
	press(m, "g g ; : "+keysOfText("replace \\d 3")+" enter")
	if m.picker == nil || m.picker.Len() != 5 {
		t.Fatalf("a cursor replaces in the whole buffer: %v", m.picker)
	}
}

func TestNumberedGroups(t *testing.T) {
	re := regexp.MustCompile(`(\w+)-(?P<x>\w+)`)
	for repl, want := range map[string]string{
		"$1_new":  "ab_new",
		"$2$1":    "cdab",
		"${1}x":   "abx",
		"$1":      "ab",
		"$$1x":    "$1x",
		"$x!":     "cd!",
		"$12":     "",
		"cost: $": "cost: $",
	} {
		got := string(re.ExpandString(nil, numberedGroups(repl), "ab-cd", re.FindStringSubmatchIndex("ab-cd")))
		if got != want {
			t.Errorf("%q: %q, want %q", repl, got, want)
		}
	}
}

// The files :replace-all lists are read away from the update loop, in
// the charset their .editorconfig names: what was read then is listed,
// even if the file changes before the list arrives.
func TestReplaceAllReadsInTheBackground(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".editorconfig": "[*.txt]\ncharset = latin1\n",
		"a.txt":         "caf\xe9 q\n",
		"open.txt":      "y\n",
	})
	m, err := Open([]string{filepath.Join(dir, "open.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 100, 16)
	press(m, ": "+keysOfText("replace-all q z"))
	_, cmd := m.Update(keyMsg("enter"))
	var found replaceFound
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		case replaceFound:
			found = msg
		}
	}
	run(cmd)
	if len(found.files) != 1 {
		t.Fatalf("found %+v", found)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed since\n"), 0o644)
	m.Update(found)
	if m.picker == nil || m.pickerKind != "replace" {
		t.Fatalf("no Replace picker: %q", m.message)
	}
	if got := m.picker.Matches(); len(got) != 1 || !strings.HasSuffix(got[0], "a.txt:1  café q → café z") {
		t.Errorf("matches %q", got)
	}
}

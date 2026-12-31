package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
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

// An agent's write keeps the file's encoding, whether or not it is open,
// and the agent reads its text decoded.
func TestAgentWriteKeepsEncoding(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, before, after string }{
		{"u16.txt", "\xff\xfeh\x00i\x00\n\x00", "\xff\xfeh\x00o\x00\n\x00"},
		{"bom.txt", "\xef\xbb\xbfhi\n", "\xef\xbb\xbfho\n"},
	} {
		for _, open := range []bool{true, false} {
			p := filepath.Join(dir, c.name)
			if err := os.WriteFile(p, []byte(c.before), 0o644); err != nil {
				t.Fatal(err)
			}
			var files []string
			if open {
				files = []string{p}
			}
			m, err := Open(files, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := m.agentReadFile(p, 0, 0); got != "hi\n" || err != nil {
				t.Errorf("%s open=%v: read %q %v", c.name, open, got, err)
			}
			if err := m.agentWriteFile(p, "ho\n"); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(p); string(data) != c.after {
				t.Errorf("%s open=%v: wrote %q, want %q", c.name, open, data, c.after)
			}
		}
	}
}

// :read inserts a file's text decoded, as opening it would show it, and
// what is on disk even when the file is open with changes.
func TestReadDecodes(t *testing.T) {
	dir := t.TempDir()
	a, u16 := filepath.Join(dir, "a.txt"), filepath.Join(dir, "u16.txt")
	os.WriteFile(a, []byte("\n"), 0o644)
	os.WriteFile(u16, []byte("\xff\xfeh\x00i\x00\n\x00"), 0o644)
	m, err := Open([]string{u16, a}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.press("g n") // a.txt
	d.press(": " + keysOfText("read "+u16) + " enter")
	if got := m.b.ed.Text().String(); got != "\nhi\n" {
		t.Errorf("after :read %q", got)
	}
	d.press("g p i X esc g n") // u16.txt changed, not saved
	d.press(": " + keysOfText("read "+u16) + " enter")
	if got := m.b.ed.Text().String(); strings.Contains(got, "X") || strings.Count(got, "hi") != 2 {
		t.Errorf("after reading the changed file %q", got)
	}
}

func TestWorkspaceEditOverwritesOpenFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "old\n"})
	path := filepath.Join(dir, "a.txt")
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	uri := hlsp.URI(path)
	err = m.applyWorkspaceEdit(&hlsp.Client{}, hlsp.WorkspaceEdit{Changes: []hlsp.DocumentChange{
		{Kind: "create", URI: uri, Overwrite: true},
		{URI: uri, Edits: []lsp.TextEdit{{NewText: "new\n"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.b.ed.Text().String(); got != "new\n" {
		t.Errorf("text %q", got)
	}
	press(m, ": w enter")
	if m.isError {
		t.Errorf("saving: %s", m.message)
	}
	press(m, "u")
	if got := m.b.ed.Text().String(); got != "old\n" {
		t.Errorf("the edit is one undo step, got %q", got)
	}
}

func TestWorkspaceEditRenamesOverOpenFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	err = m.applyWorkspaceEdit(&hlsp.Client{}, hlsp.WorkspaceEdit{Changes: []hlsp.DocumentChange{
		{Kind: "rename", URI: hlsp.URI(a), NewURI: hlsp.URI(b), Overwrite: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, x := range m.bufs {
		shown = append(shown, filepath.Base(x.path)+"="+x.ed.Text().String())
	}
	if len(shown) != 1 || shown[0] != "b.txt=a\n" {
		t.Errorf("buffers %q", shown)
	}
}

func TestOpenUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions that apply")
	}
	dir := writeFiles(t, map[string]string{"a.txt": "a\n", "secret.txt": "s\n"})
	secret := filepath.Join(dir, "secret.txt")
	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{secret, filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatalf("hang does not start: %v", err)
	}
	if len(m.bufs) != 1 || filepath.Base(m.b.path) != "a.txt" {
		t.Errorf("shown %q of %d buffers", m.b.path, len(m.bufs))
	}
	if !m.isError || !strings.Contains(m.message, "hang may not read ") || !strings.Contains(m.message, "secret.txt; its permissions keep it out") {
		t.Errorf("message %q", m.message)
	}
}

func TestWriteInPlace(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix links and permissions that apply")
	}
	dir := t.TempDir()

	// A hard link: both names see the saved text.
	a, other := filepath.Join(dir, "a.txt"), filepath.Join(dir, "other.txt")
	if err := os.WriteFile(a, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, other); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{a}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "i N esc : w enter")
	if data, _ := os.ReadFile(other); string(data) != "Nold\n" || m.isError {
		t.Errorf("the other name has %q; message %q", data, m.message)
	}

	// A file in a folder hang may not write in, but may write itself.
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(locked, "b.txt")
	if err := os.WriteFile(b, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	m, err = Open([]string{b}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "i N esc : w enter")
	if data, _ := os.ReadFile(b); string(data) != "Nold\n" || m.isError {
		t.Errorf("b.txt has %q; message %q", data, m.message)
	}
}

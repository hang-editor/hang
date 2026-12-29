package app

import (
	"code.knabel.dev/zirric-lang/hang/internal/diff"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// pressRun sends keys and performs the commands they return.
func pressRun(m *Model, seq string) {
	for _, k := range strings.Fields(seq) {
		_, cmd := m.Update(keyMsg(k))
		run(m, cmd)
	}
}

func TestBuffers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"})
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m, err := Open([]string{a, b}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 8)
	if !strings.Contains(frame(m), "a.txt (1/2)") {
		t.Fatalf("status:\n%s", frame(m))
	}
	press(m, "x y g n")
	if m.b.path != b {
		t.Fatalf("g n should show b.txt, shows %s", m.b.path)
	}
	press(m, "P") // registers are shared between buffers
	if got := m.b.ed.Text().String(); got != "alpha\nbeta\n" {
		t.Errorf("b.txt is %q", got)
	}
	// g ] and g [ do what g n and g p do.
	press(m, "g [")
	if m.b.path != a {
		t.Fatalf("g [ should show a.txt, shows %s", m.b.path)
	}
	press(m, "g ]")
	if m.b.path != b {
		t.Fatalf("g ] should show b.txt, shows %s", m.b.path)
	}
	press(m, "g p i ! esc")
	if got := m.bufs[0].ed.Text().String(); got != "!alpha\n" {
		t.Errorf("a.txt is %q", got)
	}
	press(m, ": q enter")
	if m.quitting || !strings.Contains(m.message, "2 unsaved buffer(s)") {
		t.Fatalf("quit with unsaved buffers: %q", m.message)
	}
	press(m, ": w a enter")
	for path, want := range map[string]string{a: "!alpha\n", b: "alpha\nbeta\n"} {
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Errorf("%s = %q", path, data)
		}
	}
	// Opening an open file shows its buffer instead of a second one.
	pressRun(m, ": o space "+strings.Join(strings.Split(b, ""), " ")+" enter")
	if len(m.bufs) != 2 || m.b.path != b {
		t.Errorf("%d buffers, showing %s", len(m.bufs), m.b.path)
	}
	press(m, ": b c enter")
	if len(m.bufs) != 1 || m.b.path != a {
		t.Errorf("after closing: %d buffers, showing %s", len(m.bufs), m.b.path)
	}
	press(m, "i x esc : b c enter")
	if len(m.bufs) != 1 || !m.isError {
		t.Error(":bc refuses unsaved changes")
	}
	press(m, ": b c ! enter")
	if len(m.bufs) != 1 || m.b.path != "" {
		t.Errorf("closing the last buffer leaves a scratch buffer, got %q", m.b.path)
	}
}

func TestFilePicker(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.go": "package main\n", "sub/notes.txt": "notes\n", ".hidden/x.txt": "x"})
	m := sized(New("", "", Options{Root: dir}), 60, 16)
	pressRun(m, "i x esc space f") // a scratch buffer with text stays open
	if m.picker == nil || m.picker.Loading {
		t.Fatal("the file picker should be open with its files")
	}
	if got := strings.Join(m.picker.Matches(), " "); strings.Contains(got, "hidden") || !strings.Contains(got, "sub/notes.txt") {
		t.Errorf("files: %s", got)
	}
	f := frame(m)
	if !strings.Contains(f, "Files") || !strings.Contains(f, "3/3") { // two files and the folder sub/
		t.Errorf("picker frame:\n%s", f)
	}
	pressRun(m, "n o t enter")
	if m.picker != nil || filepath.Base(m.b.path) != "notes.txt" || m.b.ed.Text().String() != "notes\n" {
		t.Errorf("chose %q", m.b.path)
	}
	pressRun(m, "space b")
	if got := m.picker.Matches(); len(got) != 2 {
		t.Fatalf("buffers: %v", got)
	}
	pressRun(m, "s c r a t c h enter")
	if m.b.path != "" {
		t.Errorf("the buffer picker should show the scratch buffer, shows %q", m.b.path)
	}
	pressRun(m, "space f esc")
	if m.picker != nil {
		t.Error("esc closes the picker")
	}
}

func TestListFilesUsesGit(t *testing.T) {
	files, err := listFiles("../..")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range files {
		found[f] = true
	}
	if !found["go.mod"] || !found["internal/app/app.go"] {
		t.Errorf("the repository's files are missing: %d files", len(files))
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@localhost"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestChangeMarkers(t *testing.T) {
	dir := writeFiles(t, map[string]string{"f.txt": "one\ntwo\nthree\nfour\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", "f.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nnew\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	run(m, m.Init())
	sized(m, 30, 8)
	rows := strings.Split(frame(m), "\n")
	for i, want := range []string{"  1 ", "  2▍TWO", "  3 three", "  4▍new", "  5 four"} {
		if !strings.HasPrefix(rows[i], want) {
			t.Errorf("row %d = %q, want %q", i, rows[i], want)
		}
	}
	pressRun(m, "] g")
	if got := m.b.ed.Selection().PrimaryRange(); got.From() != 4 || got.To() != 8 {
		t.Errorf("] g selects %v", got)
	}
	// A deleted line marks the line after it, once the diff catches up.
	pressRun(m, "% d i o n e enter t h r e e enter f o u r enter esc")
	if rows := strings.Split(frame(m), "\n"); !strings.HasPrefix(rows[1], "  2▔three") {
		t.Errorf("deletion mark: %q", rows[1])
	}
	// Saving reloads the base; the index did not change, so the mark stays.
	pressRun(m, ": w enter")
	if d := m.b.ed.Diff(); len(d) != 1 || d[0].Kind() != diff.Deleted {
		t.Errorf("after saving: %v", d)
	}
}

func TestNoMarkersOutsideGit(t *testing.T) {
	dir := writeFiles(t, map[string]string{"f.txt": "one\n"})
	m, _ := Open([]string{filepath.Join(dir, "f.txt")}, Options{})
	run(m, m.Init())
	pressRun(m, "i x esc")
	if m.b.base != nil || m.b.ed.Diff() != nil {
		t.Error("a file outside git has nothing to compare with")
	}
}

func TestEditorConfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".editorconfig": "root = true\n[*]\nindent_style = space\nindent_size = 2\ntrim_trailing_whitespace = true\ninsert_final_newline = true\n[*.go]\nindent_style = tab\n",
		"a.txt":         "one  \ntwo\t\nthree",
		"b.go":          "package b\n",
	})
	m, err := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.go")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.b.ed.Indent(); got != "  " {
		t.Errorf("a.txt indents with %q", got)
	}
	if got := m.bufs[1].ed.Indent(); got != "\t" {
		t.Errorf("b.go indents with %q", got)
	}
	press(m, "> : w enter")
	data, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if string(data) != "  one\ntwo\nthree\n" {
		t.Errorf("saved %q", data)
	}
	if m.b.ed.Text().String() != string(data) || m.b.ed.Modified(m.b.saved) {
		t.Error("the buffer should match the file after saving")
	}
	press(m, "u")
	if got := m.b.ed.Text().String(); got != "  one  \ntwo\t\nthree" {
		t.Errorf("undo takes the whitespace fixes back: %q", got)
	}
}

func TestTabWidth(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".editorconfig": "root = true\n[*.go]\nindent_style = tab\ntab_width = 8\n",
		"a.go":          "\tx\nabcdefghijk\n",
		"b.txt":         "\tx\n",
	})
	m, err := Open([]string{filepath.Join(dir, "a.go"), filepath.Join(dir, "b.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 30, 6)
	if got := m.b.ed.TabWidth(); got != 8 {
		t.Fatalf("tab width %d", got)
	}
	// The tab is drawn 8 wide, and the status line counts it so.
	press(m, "l")
	f := frame(m)
	if !strings.Contains(f, "        █") || !strings.Contains(f, "1:9") {
		t.Errorf("frame:\n%s", f)
	}
	// Moving down keeps the column the tab makes.
	press(m, "j")
	if got := m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()); got != 3+8 {
		t.Errorf("cursor at %d", got)
	}
	// Files without the property keep 4.
	if got := m.bufs[1].ed.TabWidth(); got != 4 {
		t.Errorf("b.txt tab width %d", got)
	}
}

func TestLineEndings(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".editorconfig": "root = true\n[*.lf]\nend_of_line = lf\n[*.crlf]\nend_of_line = crlf\ninsert_final_newline = true\n",
		"a.txt":         "one\r\ntwo\r\n",
		"b.lf":          "one\r\ntwo\n",
		"c.crlf":        "one\ntwo",
	})
	m, err := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.lf"), filepath.Join(dir, "c.crlf")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 30, 6)
	// Without the property, new lines take the file's line break.
	press(m, "o x esc i enter esc")
	if got := m.b.ed.Text().String(); got != "one\r\nx\r\n\r\ntwo\r\n" {
		t.Errorf("a.txt: %q", got)
	}
	// end_of_line rewrites the line breaks on save, as one undo step.
	press(m, "g n : w enter")
	if data, _ := os.ReadFile(filepath.Join(dir, "b.lf")); string(data) != "one\ntwo\n" {
		t.Errorf("b.lf saved %q", data)
	}
	press(m, "g n o x esc : w enter")
	if data, _ := os.ReadFile(filepath.Join(dir, "c.crlf")); string(data) != "one\r\nx\r\ntwo\r\n" {
		t.Errorf("c.crlf saved %q", data)
	}
}

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGlobalSearch(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.txt":     "alpha\nNeedle here\n",
		"sub/b.txt": "x needle y\n",
		"c.txt":     "nothing\n",
	})
	m, err := Open([]string{filepath.Join(dir, "c.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space / n e e d l e")
	d.until("results", func() bool { return m.picker != nil && !m.picker.Loading && m.picker.Len() == 2 })
	got := strings.Join(m.picker.Matches(), "|")
	if !strings.Contains(got, "a.txt:2  Needle here") || !strings.Contains(got, "sub/b.txt:1  x needle y") {
		t.Fatalf("matches %q", got)
	}
	// An upper-case letter makes it case-sensitive.
	d.press("backspace backspace backspace backspace backspace backspace N e e d l e")
	d.until("case", func() bool { return m.picker != nil && !m.picker.Loading && m.picker.Len() == 1 })
	d.press("enter")
	tx := m.b.ed.Text()
	c := m.b.ed.Selection().PrimaryRange().Cursor(tx)
	if filepath.Base(m.b.path) != "a.txt" || tx.ByteToLine(c) != 1 {
		t.Errorf("opened %q at %d", m.b.path, c)
	}
	// A broken pattern says so.
	d.press("space / (")
	d.until("error", func() bool { return strings.Contains(m.message, "invalid regex") })
}

func TestChangedFilePicker(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := writeFiles(t, map[string]string{"kept.txt": "k\n", "gone.txt": "g\n", "edit.txt": "e\n"})
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("changed\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644)
	git("rm", "-q", "gone.txt")

	m, err := Open([]string{filepath.Join(dir, "kept.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space g")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	got := strings.Join(m.picker.Matches(), "|")
	for _, want := range []string{"modified          edit.txt", "added             new.txt", "deleted   staged  gone.txt"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	// alt+s stages the selected file and keeps it selected; again unstages.
	staged := func() string {
		out, _ := exec.Command("git", "-C", dir, "diff", "--cached", "--name-only").Output()
		return strings.Join(strings.Fields(string(out)), " ")
	}
	selected := func() changedItem { it, _ := m.picker.Selected(); return it.Value.(changedItem) }
	d.press("n e w")
	d.press("alt+s")
	d.until("staged", func() bool { return m.message == "Staged new.txt" })
	if got := staged(); got != "gone.txt new.txt" {
		t.Errorf("staged %q", got)
	}
	if v := selected(); filepath.Base(v.path) != "new.txt" || !v.staged {
		t.Errorf("selected %+v", v)
	}
	d.press("alt+s")
	d.until("unstaged", func() bool { return m.message == "Unstaged new.txt" })
	if got := staged(); got != "gone.txt" {
		t.Errorf("staged %q", got)
	}
	d.press("backspace backspace backspace")
	if strings.Contains(got, "kept") {
		t.Errorf("lists an unchanged file: %q", got)
	}
	d.press("e d i t enter")
	if filepath.Base(m.b.path) != "edit.txt" {
		t.Errorf("opened %q", m.b.path)
	}
}

func TestChangedFilePreviewShowsTheDiff(t *testing.T) {
	dir := writeFiles(t, map[string]string{"edit.txt": "one\ntwo\n", "gone.txt": "bye\n"})
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	os.WriteFile(filepath.Join(dir, "edit.txt"), []byte("one\nTWO\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("fresh\n"), 0o644)
	os.Remove(filepath.Join(dir, "gone.txt"))
	m, err := Open([]string{filepath.Join(dir, "edit.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 120, 24)
	d.press("space g")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	// git reports the changes in the background, the preview showing
	// that it reads them meanwhile.
	preview := func(name string) *preview {
		m.picker.SetQuery(name)
		_, cmd := m.Update(nil)
		d.run(cmd)
		it, _ := m.picker.Selected()
		d.until(name+"'s changes", func() bool { p := m.previewOf(it.Value); return p == nil || p.note != "reading the changes" })
		return m.previewOf(it.Value)
	}
	p := preview("edit")
	if p == nil || !p.diff || strings.Join(p.lines, "|") != "@@ -1,2 +1,2 @@| one|-two|+TWO" {
		t.Fatalf("edit.txt preview: %+v", p)
	}
	if f := frame(m); !strings.Contains(f, "+TWO") || !strings.Contains(f, "(changes)") {
		t.Errorf("the diff is not drawn:\n%s", f)
	}
	if p := preview("new"); p == nil || p.diff || !strings.Contains(p.text.String(), "fresh") {
		t.Errorf("an untracked file shows its text: %+v", p)
	}
	if p := preview("gone"); p == nil || !p.diff || !strings.Contains(strings.Join(p.lines, "|"), "-bye") {
		t.Errorf("a deleted file shows what went: %+v", p)
	}
}

// A file whose name looks like a pattern stages alone.
func TestStageFileNamedLikeAPattern(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := writeFiles(t, map[string]string{"kept.txt": "k\n"})
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	os.WriteFile(filepath.Join(dir, "a*.txt"), []byte("star\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "ab.txt"), []byte("other\n"), 0o644)
	m, err := Open([]string{filepath.Join(dir, "kept.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	sized(m, 60, 12)
	d.press("space g")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading })
	m.picker.SetQuery("a*")
	if it, _ := m.picker.Selected(); filepath.Base(it.Value.(changedItem).path) != "a*.txt" {
		t.Fatalf("selected %v", it.Value)
	}
	d.press("alt+s")
	d.until("staged", func() bool { return m.message == "Staged a*.txt" })
	out, _ := exec.Command("git", "-C", dir, "diff", "--cached", "--name-only").Output()
	if got := strings.TrimSpace(string(out)); got != "a*.txt" {
		t.Errorf("staged %q", got)
	}
}

// The file picker lists names with accents, spaces and quotes as they
// are, and opens them.
func TestFilePickerUnusualNames(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := writeFiles(t, map[string]string{"café.txt": "c\n", "two words.txt": "t\n", `quo"te.txt`: "q\n"})
	cmd := exec.Command("git", "-C", dir, "init", "-q")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	exec.Command("git", "-C", dir, "add", "café.txt").Run() // tracked, the others untracked
	files, err := listFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	if got := strings.Join(files, "|"); got != `café.txt|quo"te.txt|two words.txt` {
		t.Errorf("listed %q", got)
	}
}

// A copied file, which git reports with its source, is one entry.
func TestChangedFilesCopy(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := writeFiles(t, map[string]string{"source.txt": strings.Repeat("some text\n", 20)})
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "status.renames", "copies")
	git("add", ".")
	git("commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "copy.txt"), []byte(strings.Repeat("some text\n", 20)), 0o644)
	os.WriteFile(filepath.Join(dir, "source.txt"), []byte(strings.Repeat("some text\n", 19)+"changed\n"), 0o644)
	git("add", ".")
	list := changedFiles(dir).(changedList)
	var got []string
	for _, it := range list.items {
		got = append(got, strings.Join(strings.Fields(it.Label), " "))
	}
	if strings.Join(got, "|") != "copied staged copy.txt|modified staged source.txt" {
		t.Errorf("listed %q", got)
	}
}

// A file's preview shows its text at once and is highlighted in the
// background, so moving through a picker never waits for highlighting.
func TestPreviewHighlightsInTheBackground(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.go": "package a\n\nfunc A() {}\n", "b.txt": "b\n"})
	m, err := Open([]string{filepath.Join(dir, "b.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 120, 24)
	d := drive(t, m)
	d.press("space f")
	d.until("listed", func() bool { return m.picker != nil && !m.picker.Loading && m.picker.Len() == 2 })
	m.picker.SetQuery("a.go")
	_, cmd := m.Update(nil)
	_ = m.View()
	p := m.previews[filepath.Join(dir, "a.go")]
	if p == nil || !strings.Contains(p.text.String(), "func A") || p.hl != nil {
		t.Fatalf("before highlighting: %+v", p)
	}
	d.run(cmd)
	d.until("highlighted", func() bool { return p.hl != nil })
}

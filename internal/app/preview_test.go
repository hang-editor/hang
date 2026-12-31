package app

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPickerPreview(t *testing.T) {
	var long strings.Builder
	for i := range 100 {
		long.WriteString("line ")
		long.WriteString(strings.Repeat("x", i%7))
		long.WriteString("\n")
	}
	// A folder name long enough that the explorer's title, the folder's
	// path, is cut on any system, whatever its temporary folder.
	files := map[string]string{
		"a.txt":          "alpha one\nalpha two\n",
		"sub/b.txt":      "beta\n",
		"sub/inner/c.go": "package c\n",
		"bin.dat":        "ab\x00cd",
		"long.txt":       long.String(),
	}
	const deep = "a-folder-with-a-name-long-enough-to-be-cut"
	nested := map[string]string{}
	for name, text := range files {
		nested[deep+"/"+name] = text
	}
	dir := filepath.Join(writeFiles(t, nested), deep)
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)

	// The explorer: folders list their entries, files their text.
	d.press("space e")
	d.until("the explorer", func() bool { return m.picker != nil && m.pickerKind == "explorer" })
	sel := func(q string) {
		t.Helper()
		m.picker.SetQuery(q)
	}
	if f := frame(m); !strings.Contains(f, "…") {
		t.Errorf("the long title is not cut:\n%s", f)
	}
	sel("sub/")
	if f := frame(m); !strings.Contains(f, "inner/") || !strings.Contains(f, "b.txt") {
		t.Errorf("folder preview:\n%s", f)
	}
	sel("bin")
	if f := frame(m); !strings.Contains(f, "binary file") {
		t.Errorf("binary preview:\n%s", f)
	}
	sel("a.txt")
	if f := frame(m); !strings.Contains(f, "alpha two") {
		t.Errorf("file preview:\n%s", f)
	}
	d.press("esc")

	// A search result shows its line in the middle, marked.
	d.press("space /")
	for _, k := range "line xxxxx" {
		if k == ' ' {
			d.press("space")
		} else {
			d.press(string(k))
		}
	}
	d.press("enter")
	d.until("the results", func() bool {
		return m.picker != nil && m.pickerKind == "global-search" && m.picker.Len() > 1 && !m.picker.Loading
	})
	it, _ := m.picker.Selected()
	g := it.Value.(grepItem)
	p := m.previewOf(g)
	if p.line != g.line-1 {
		t.Errorf("marked line %d, want %d", p.line, g.line-1)
	}
	if f := frame(m); !strings.Contains(f, "││ line xxxxx") {
		t.Errorf("search preview:\n%s", f)
	}
	// Further down, the marked line is in the middle of the preview.
	d.press("down down down down down down")
	it, _ = m.picker.Selected()
	g = it.Value.(grepItem)
	lines := strings.Split(frame(m), "\n")
	mid := lines[2+(m.height-4-3)/2+1] // box top, title, then half the rows
	if want := "line " + strings.Repeat("x", (g.line-1)%7); !strings.Contains(mid[strings.LastIndex(mid, "││"):], want) {
		t.Errorf("line %d not in the middle:\n%s", g.line, strings.Join(lines, "\n"))
	}

	// Narrow screens have no room for a preview.
	sized(m, 60, 20)
	if f := frame(m); strings.Contains(f, "long.txt") && strings.Count(f, "╭") > 1 {
		t.Errorf("a preview at 60 columns:\n%s", f)
	}
}

func TestFilePickerFolders(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "sub/b.txt": "beta\n", "sub/deep/c.txt": "gamma\n"})
	m, err := Open([]string{dir}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 20)
	d.until("the files", func() bool { return m.picker != nil && m.picker.Len() > 0 && !m.picker.Loading })
	got := m.picker.Matches()
	want := []string{"a.txt", "sub/b.txt", "sub/deep/c.txt", "sub/", "sub/deep/"}
	if strings.Join(sortedCopy(got), ",") != strings.Join(sortedCopy(want), ",") {
		t.Fatalf("items %v", got)
	}
	// A folder previews its entries and opens the explorer on it.
	m.picker.SetQuery("sub/deep/")
	if it, _ := m.picker.Selected(); it.Label != "sub/deep/" {
		t.Fatalf("selected %q", it.Label)
	}
	if f := frame(m); !strings.Contains(f, "c.txt") {
		t.Errorf("folder preview:\n%s", f)
	}
	d.press("enter")
	if m.picker == nil || m.pickerKind != "explorer" || !strings.HasSuffix(m.picker.Title, "deep") {
		t.Fatalf("not browsing sub/deep: %v", m.picker)
	}
	// backspace with nothing typed goes up a folder.
	d.press("backspace")
	if m.picker == nil || !strings.HasSuffix(m.picker.Title, "sub") {
		t.Fatalf("not browsing sub: %v", m.picker.Title)
	}
	d.press("x backspace") // with a query, backspace edits it
	if !strings.HasSuffix(m.picker.Title, "sub") || m.picker.Query() != "" {
		t.Errorf("backspace on a query: %q %q", m.picker.Title, m.picker.Query())
	}
	d.press("b enter")
	if !strings.HasSuffix(m.b.path, filepath.Join("sub", "b.txt")) {
		t.Errorf("opened %q", m.b.path)
	}
}

func sortedCopy(s []string) []string {
	c := append([]string{}, s...)
	sort.Strings(c)
	return c
}

// A UTF-16 file previews as its text, not as a binary file.
func TestPreviewDecodes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "u16.txt")
	if err := os.WriteFile(p, []byte("\xff\xfeh\x00i\x00\n\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pv := m.previewOf(p)
	if pv.note != "" || pv.text.String() != "hi\n" {
		t.Errorf("note %q, text %q", pv.note, pv.text.String())
	}
}

func TestPreviewWideTitle(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	title := strings.Repeat("文書", 10) + ".txt" // 44 columns, 24 letters
	box := m.renderPreview(&preview{title: title, note: "empty"}, 34, 6)
	for _, line := range strings.Split(box, "\n") {
		if w := ansi.StringWidth(line); w != 34 {
			t.Errorf("line %q is %d columns", line, w)
		}
	}
	if !strings.Contains(box, "書.txt") {
		t.Errorf("the end of the title shows:\n%s", box)
	}
}

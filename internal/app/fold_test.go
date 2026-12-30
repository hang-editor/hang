package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/lsp/lsptest"
)

func TestFoldsInTheWindow(t *testing.T) {
	var body strings.Builder
	body.WriteString("func main\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&body, "\tstep %d\n", i)
	}
	body.WriteString("end\nafter\n")
	dir := writeFiles(t, map[string]string{"a.txt": body.String()})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 10)
	press(m, "z a")
	rows := strings.Split(frame(m), "\n")
	if !strings.Contains(rows[0], "main ⋯ 30 lines") {
		t.Errorf("header row %q", rows[0])
	}
	if !strings.HasPrefix(strings.TrimLeft(rows[1], " "), "32 end") {
		t.Errorf("row after the fold %q", rows[1])
	}
	// j and k step over the fold; the view does not scroll for it.
	press(m, "j j")
	if l := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Head); l != 32 {
		t.Errorf("j j went to line %d", l+1)
	}
	if m.win.top != 0 {
		t.Errorf("scrolled to %d", m.win.top)
	}
	// A click on the row below the fold lands on its line.
	click(m, gutterWidth(m.b)+1, 1, 0)
	if l := m.b.ed.Text().ByteToLine(m.b.ed.Selection().PrimaryRange().Head); l != 31 {
		t.Errorf("click went to line %d", l+1)
	}
	// Going into the fold opens it and scrolls to the cursor.
	press(m, "2 0 g g")
	if len(m.b.ed.Folds()) != 0 {
		t.Errorf("folds %v", m.b.ed.Folds())
	}
	if f := frame(m); !strings.Contains(f, "step 19") || strings.Contains(f, "⋯") {
		t.Errorf("after goto into the fold:\n%s", f)
	}
}

func TestFoldsWithSoftWrap(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "head\n\tone\n\ttwo\n\tthree\nlast\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 4)
	press(m, ": " + keysOfText("set soft-wrap.enable true") + " enter z a j")
	rows := strings.Split(frame(m), "\n")
	if !strings.Contains(rows[0], "head ⋯ 3 lines") || !strings.Contains(rows[1], "5 ") {
		t.Errorf("rows:\n%s", strings.Join(rows, "\n"))
	}
}

func TestFoldsFromTheServer(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.fake": "func a {\none\ntwo\n}\nrest\n"})
	m, err := Open([]string{filepath.Join(dir, "a.fake")}, Options{Servers: []hlsp.ServerConfig{lsptest.Config(".fake")}})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 60, 8)
	d.until("the ranges", func() bool { return m.b.foldsAsked == m.b.ed.Version() && !m.b.foldsBusy })
	d.press("z a")
	rows := strings.Split(frame(m), "\n")
	if !strings.Contains(rows[0], "⋯ 2 lines") || !strings.Contains(rows[1], "4 }") {
		t.Errorf("rows:\n%s", strings.Join(rows, "\n"))
	}
}

func TestClickOnAFoldMarkerUnfolds(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "head\n\tone\n\ttwo\nlast\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 6)
	m.mouseOn = true
	press(m, "z a")
	// A click on the text keeps the fold.
	click(m, gutterWidth(m.b)+1, 0, 0)
	if len(m.b.ed.Folds()) != 1 {
		t.Fatal("a click on the header's text unfolded")
	}
	row := strings.Split(frame(m), "\n")[0]
	x := strings.Index(row, "⋯")
	x = len([]rune(row[:x])) // in cells
	click(m, x+2, 0, 0)
	if len(m.b.ed.Folds()) != 0 {
		t.Errorf("a click on the marker kept the fold; row %q", row)
	}
}

package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/text"
)

func TestSplits(t *testing.T) {
	m := sized(New("f.txt", "one\ntwo\nthree\n", Options{}), 41, 10)
	press(m, "ctrl+w v")
	if n := len(m.windows()); n != 2 {
		t.Fatalf("%d windows", n)
	}
	first, second := m.windows()[0], m.windows()[1]
	if m.win != second || first.w != 20 || second.w != 20 || second.x != 21 {
		t.Fatalf("layout: %+v %+v", *first, *second)
	}
	golden(t, "vsplit", frame(m))

	// The new window has its own selection; edits move the other's.
	press(m, "j x d")
	if got := m.b.ed.Text().String(); got != "one\nthree\n" {
		t.Fatalf("text %q", got)
	}
	press(m, "ctrl+w h")
	if m.win != first {
		t.Fatal("ctrl+w h focuses the left window")
	}
	if got := markExtents(m.b.ed); got != "|o|ne\nthree\n" {
		t.Errorf("the left window kept its selection: %q", got)
	}

	// A horizontal split inside the left window.
	press(m, "ctrl+w s")
	ws := m.windows()
	if len(ws) != 3 || m.win != ws[1] || ws[0].h+ws[1].h != 9 || ws[1].x != 0 {
		t.Fatalf("after hsplit: %d windows", len(ws))
	}
	press(m, "ctrl+w k")
	if m.win != ws[0] {
		t.Error("ctrl+w k goes up")
	}
	press(m, "ctrl+w l")
	if m.win != second {
		t.Error("ctrl+w l goes right")
	}
	press(m, "ctrl+w w")
	if m.win != ws[0] {
		t.Error("ctrl+w w wraps to the first window")
	}

	press(m, "ctrl+w q")
	if len(m.windows()) != 2 {
		t.Errorf("ctrl+w q: %d windows", len(m.windows()))
	}
	press(m, "ctrl+w o")
	if len(m.windows()) != 1 || m.win.w != 41 || m.win.h != 9 {
		t.Errorf("ctrl+w o: %d windows", len(m.windows()))
	}
	press(m, "ctrl+w q")
	if !m.isError {
		t.Error("the last window stays")
	}
}

func TestSplitCommands(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 12)
	pressRun(m, ": v s space "+strings.Join(strings.Split(filepath.Join(dir, "b.txt"), ""), " ")+" enter")
	ws := m.windows()
	if len(ws) != 2 || filepath.Base(ws[0].b.path) != "a.txt" || filepath.Base(ws[1].b.path) != "b.txt" || m.win != ws[1] {
		t.Fatalf(":vs b.txt: %d windows", len(ws))
	}
	f := frame(m)
	if !strings.Contains(f, "alpha") || !strings.Contains(f, "eta") {
		t.Errorf("both files shown:\n%s", f)
	}
	press(m, ": s p enter")
	if len(m.windows()) != 3 || m.windows()[2].b != m.windows()[1].b {
		t.Errorf(":sp splits the focused window")
	}
	press(m, "i x esc : q enter")
	if m.quitting || len(m.windows()) != 2 {
		t.Fatalf(":q closes a window while others remain")
	}
	press(m, ": q enter : q enter")
	if m.quitting || !strings.Contains(m.message, "unsaved") {
		t.Fatalf(":q in the last window still guards unsaved changes: %q", m.message)
	}
	press(m, ": q a ! enter")
	if !m.quitting {
		t.Error(":qa! quits")
	}
}

func TestClosingABufferUpdatesItsWindows(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n"})
	m, _ := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")}, Options{})
	sized(m, 60, 12)
	press(m, "ctrl+w v g n") // right window shows b.txt
	press(m, "ctrl+w h ctrl+w s g n")
	if got := len(m.windows()); got != 3 {
		t.Fatalf("%d windows", got)
	}
	press(m, ": b c enter") // b.txt is shown twice
	for _, w := range m.windows() {
		if filepath.Base(w.b.path) != "a.txt" {
			t.Errorf("window %d still shows %s", w.id, w.b.path)
		}
	}
	if !strings.Contains(frame(m), "alpha") {
		t.Error("frame")
	}
}

// markExtents draws the focused window's selection.
func markExtents(ed interface {
	Text() text.Rope
	Selection() text.Selection
}) string {
	t := ed.Text()
	s := t.String()
	var b strings.Builder
	marks := map[int]int{}
	for _, r := range ed.Selection().Ranges {
		marks[r.From()]++
		marks[r.To()]++
	}
	for i := 0; i <= len(s); i++ {
		b.WriteString(strings.Repeat("|", marks[i]))
		if i < len(s) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func TestSwapAndTranspose(t *testing.T) {
	m := sized(New("f.txt", "one\n", Options{}), 41, 10)
	left := m.win
	press(m, "ctrl+w v")
	right := m.win
	// Swapping moves the focused window, which keeps the focus.
	press(m, "ctrl+w H")
	if ws := m.windows(); ws[0] != right || ws[1] != left || m.win != right || right.x != 0 || left.x != 21 {
		t.Fatalf("after swapping left: %+v %+v", *ws[0], *ws[1])
	}
	press(m, "ctrl+w H") // nothing further left
	if m.windows()[0] != right {
		t.Error("swapped past the edge")
	}
	press(m, "ctrl+w L")
	if ws := m.windows(); ws[0] != left || ws[1] != right {
		t.Error("swapping right")
	}
	// Transposing stacks the windows, and back.
	press(m, "ctrl+w t")
	if right.x != 0 || right.y == 0 || left.y != 0 || right.w != 41 {
		t.Fatalf("after transposing: %+v %+v", *left, *right)
	}
	press(m, "ctrl+w K")
	if ws := m.windows(); ws[0] != right || right.y != 0 {
		t.Error("swapping up")
	}
	press(m, "ctrl+w ctrl+t")
	if right.x != 0 || left.x != 21 || right.y != 0 || left.y != 0 {
		t.Errorf("transposed back: %+v %+v", *left, *right)
	}

	// ctrl+w n v splits on a new scratch buffer; the file stays open.
	press(m, "ctrl+w n v")
	if len(m.windows()) != 3 || m.b.path != "" || m.b.ed.Text().String() != "" || len(m.bufs) != 2 {
		t.Errorf("new split: %d windows, %q, %d buffers", len(m.windows()), m.b.path, len(m.bufs))
	}
	press(m, "ctrl+w n s")
	if ws := m.windows(); len(ws) != 4 || m.win.y == 0 {
		t.Errorf("new hsplit: %d windows at %d", len(ws), m.win.y)
	}
}

func TestScrollPerBuffer(t *testing.T) {
	long := strings.Repeat("line\n", 100)
	dir := writeFiles(t, map[string]string{"a.txt": long, "b.txt": long})
	m, err := Open([]string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 12)
	// Scroll a.txt down, then switch away and back: its view returns.
	// The cursor moves up within the view, which stays: scrolling to the
	// cursor from the start would end elsewhere.
	press(m, "5 0 g g k k k")
	top := m.win.top
	if top == 0 {
		t.Fatal("did not scroll")
	}
	press(m, "g n")
	if m.b.path != filepath.Join(dir, "b.txt") || m.win.top != 0 {
		t.Fatalf("b.txt at %d, cursor %d, path %s", m.win.top, m.b.ed.Selection().PrimaryRange().Cursor(m.b.ed.Text()), m.b.path)
	}
	press(m, "g p")
	if m.win.top != top {
		t.Errorf("a.txt back at %d, was %d", m.win.top, top)
	}
	// Another window keeps its own.
	press(m, "ctrl+w v g n g p")
	if m.win.top != top {
		t.Errorf("the new window shows a.txt at %d", m.win.top)
	}
}

// A pane that opens takes the focus, unless keys are being typed into
// another window, and showing it again where it is visible leaves the
// focus where it is.
func TestNewPanesTakeTheFocus(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "one\n"})
	m, err := Open([]string{filepath.Join(dir, "a.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	source := m.b
	m.showPanel(config.Panel{Title: "results", Text: "first"})
	panel := m.b
	if panel == source || !panel.panel {
		t.Fatalf("focused %q, want the new panel", m.b.name())
	}
	press(m, "ctrl+w k")
	m.showPanel(config.Panel{Title: "results", Text: "second"})
	if m.b != source || panel.ed.Text().String() != "second" {
		t.Errorf("updating a shown panel moved the focus to %q", m.b.name())
	}
	// Closed, then shown again while typing: the keys stay in the file.
	m.closeWindow(m.windows()[1])
	press(m, "i")
	m.showPanel(config.Panel{Title: "results", Text: "third"})
	if m.b != source || !m.visible(panel) {
		t.Errorf("a pane opened while typing took the focus: %q", m.b.name())
	}
	press(m, "x esc")
	if got := source.ed.Text().String(); got != "xone\n" {
		t.Errorf("typed into %q", got)
	}
}

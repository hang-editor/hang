package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestScrollCommands(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "line%02d\n", i)
	}
	m := sized(New("f.txt", b.String(), Options{}), 40, 12) // 10 text rows, margin 3
	at := func() (line, top int) {
		tx := m.b.ed.Text()
		return tx.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(tx)), m.win.top
	}
	check := func(what string, line, top int) {
		t.Helper()
		if l, tp := at(); l != line || tp != top {
			t.Errorf("%s: cursor line %d top %d, want %d %d", what, l, tp, line, top)
		}
	}
	if h := m.textHeight(); h != 10 {
		t.Fatalf("text height %d", h)
	}

	// ctrl+d and ctrl+u move view and cursor half a page.
	press(m, "ctrl+d")
	check("ctrl+d", 5, 2) // the margin pulls the view back at the top
	press(m, "ctrl+d")
	check("ctrl+d again", 10, 7)
	press(m, "ctrl+u")
	check("ctrl+u", 5, 2)
	// ctrl+f and ctrl+b move the view a page; the cursor follows only when
	// the view leaves it, to the line inside the margin.
	press(m, "ctrl+f")
	check("ctrl+f", 15, 12)
	press(m, "ctrl+b")
	check("ctrl+b", 8, 2)
	press(m, "k k")
	press(m, "ctrl+b")
	check("ctrl+b at the top", 6, 0)

	// The view modes align the view with the cursor, keeping the margin.
	press(m, "5 0 g g z t")
	check("zt", 49, 46)
	press(m, "z b")
	check("zb", 49, 43)
	press(m, "z z")
	check("zz", 49, 45)
	press(m, "z c")
	check("zc", 49, 45)
	// z j scrolls a line (count lines), moving the cursor only if needed.
	press(m, "z j")
	check("zj", 49, 46)
	press(m, "3 z j")
	check("3zj", 52, 49)
	press(m, "z k")
	check("zk", 52, 48)
	// Z stays open until a key it does not know.
	press(m, "Z k k k esc")
	check("Zkkk", 51, 45) // the view's bottom edge pushes the cursor up
	press(m, "k")
	check("k after Z", 50, 45)
	if m.b.ed.Mode().Name != "normal" {
		t.Errorf("mode %s", m.b.ed.Mode().Name)
	}

	// In select mode, scrolling extends the selection.
	press(m, "v ctrl+d")
	r := m.b.ed.Selection().PrimaryRange()
	if tx := m.b.ed.Text(); tx.ByteToLine(r.Anchor) != 50 || tx.ByteToLine(r.Cursor(tx)) != 55 {
		t.Errorf("select ctrl+d: %+v", r)
	}
}

func TestAlignViewMiddle(t *testing.T) {
	m := sized(New("f.txt", strings.Repeat("x", 200)+"\n", Options{}), 40, 6)
	m.softWrap = false // horizontal scrolling is for unwrapped lines
	press(m, "g l")
	left := m.win.left
	press(m, "z m")
	w := 40 - gutterWidth(m.b)
	if m.win.left == left || m.win.left != 199-w/2 {
		t.Errorf("left %d (was %d), want %d", m.win.left, left, 199-w/2)
	}
}

func TestGotoWindow(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "line%02d\n", i)
	}
	m := sized(New("f.txt", b.String(), Options{}), 40, 12) // 10 rows, margin 3
	line := func() int {
		tx := m.b.ed.Text()
		return tx.ByteToLine(m.b.ed.Selection().PrimaryRange().Cursor(tx))
	}
	for _, c := range []struct {
		keys string
		want int
	}{
		{"z T", 3}, {"2 z T", 4}, {"9 z T", 6}, {"z C", 4}, {"z B", 6}, {"2 z B", 5},
	} {
		press(m, c.keys)
		if got := line(); got != c.want || m.win.top != 0 {
			t.Errorf("%s: line %d top %d, want %d", c.keys, got, m.win.top, c.want)
		}
	}
	// Relative to the view, wherever it is.
	press(m, "ctrl+f ctrl+f z T")
	if got := line(); got != m.win.top+3 || m.win.top == 0 {
		t.Errorf("after paging: line %d top %d", got, m.win.top)
	}
	// Select mode extends.
	press(m, "v z B")
	r := m.b.ed.Selection().PrimaryRange()
	if tx := m.b.ed.Text(); tx.ByteToLine(r.Anchor) != m.win.top+3 || tx.ByteToLine(r.Head) != m.win.top+6 {
		t.Errorf("select z B: %+v", r)
	}
}

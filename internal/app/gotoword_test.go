package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestGotoWordLabels(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "word%02d other\n", i)
	}
	m := sized(New("a.txt", b.String(), Options{}), 40, 8) // 6 text rows
	press(m, "ctrl+f g w")
	f := frame(m)
	ls := m.b.ed.JumpLabels()
	if len(ls) == 0 {
		t.Fatal("no labels")
	}
	// The labels replace the text they sit on: some word now starts with
	// two label letters instead of "wo".
	if strings.Count(f, "word") >= 12 {
		t.Fatalf("labels not drawn:\n%s", f)
	}
	top := m.win.top
	press(m, "a a")
	tx := m.b.ed.Text()
	r := m.b.ed.Selection().PrimaryRange()
	if l := tx.ByteToLine(r.From()); l < top || l >= top+6 {
		t.Errorf("label aa jumped to line %d, outside %d..%d", l, top, top+5)
	}
	if len(m.b.ed.JumpLabels()) != 0 || strings.Contains(frame(m), "aaord") {
		t.Errorf("labels stay after the jump")
	}
}

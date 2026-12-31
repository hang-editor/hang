package app

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/text"
)

// The column counted from marks kept along a long line is the column
// counted from the line's start, after moves either way and edits
// anywhere.
func TestColumnMarks(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	parts := []string{"a", "bc ", "\t", "世", "e\u0301", "🇩🇪", " "}
	var sb strings.Builder
	sb.WriteString("first\n")
	for sb.Len() < 300_000 {
		sb.WriteString(parts[r.Intn(len(parts))])
	}
	sb.WriteString("\nlast\n")
	m := New("a.txt", sb.String(), Options{})
	b := m.b
	for i := range 1000 {
		tx := b.ed.Text()
		if i%7 == 3 {
			at := text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()))
			ins := parts[r.Intn(len(parts))]
			if r.Intn(4) == 0 {
				ins += "\n"
			}
			b.ed.Apply(text.NewChangeSet(tx.Len(), []text.Edit{{From: at, To: at, Text: ins}}), nil)
			tx = b.ed.Text()
		}
		pos := text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()+1))
		if i%3 == 0 { // close to the last one, as moving does
			pos = text.EnsureGraphemeBoundaryPrev(tx, max(0, min(tx.Len(), pos/2+r.Intn(200)-100)))
		}
		if got, want := b.visualColumn(pos), editor.VisualColumn(tx, pos, b.ed.TabWidth()); got != want {
			t.Fatalf("step %d, at %d: column %d, want %d", i, pos, got, want)
		}
	}
}

// Moving up and down with the columns counted from the buffer's marks
// lands where counting from the lines' starts lands.
func TestVerticalMovesWithColumnMarks(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	parts := []string{"a", "bc ", "\t", "世", "e\u0301", "🇩🇪", " "}
	long := func(n int) string {
		var sb strings.Builder
		for sb.Len() < n {
			sb.WriteString(parts[r.Intn(len(parts))])
		}
		return sb.String()
	}
	src := "short\n" + long(200_000) + "\n\tx\n" + long(150_000) + "\n世界\n" + long(300_000) + "\n"
	m := New("a.txt", src, Options{})
	b := m.b
	cols := bufferColumns{b}
	for i := range 600 {
		tx := b.ed.Text()
		switch i % 9 {
		case 4:
			at := text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()))
			b.ed.Apply(text.NewChangeSet(tx.Len(), []text.Edit{{From: at, To: at, Text: parts[r.Intn(len(parts))]}}), nil)
			tx = b.ed.Text()
		case 7:
			b.visualColumn(text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()+1)))
		}
		pos := text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()+1))
		rg := text.Range{Anchor: pos, Head: pos}
		count, down, goal := 1+r.Intn(3), r.Intn(2) == 0, -1
		if r.Intn(3) == 0 {
			goal = r.Intn(250_000)
		}
		got, gotCol := editor.MoveVerticallyWith(tx, rg, count, down, false, goal, b.ed.TabWidth(), cols)
		want, wantCol := editor.MoveVertically(tx, rg, count, down, false, goal, b.ed.TabWidth())
		if got != want || gotCol != wantCol {
			t.Fatalf("step %d, from %d, %d %v goal %d: %v col %d, want %v col %d", i, pos, count, down, goal, got, gotCol, want, wantCol)
		}
	}
}

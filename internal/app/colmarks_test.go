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

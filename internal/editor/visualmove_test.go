package editor

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/text"
)

// Moving visually with the rows of a line laid out only as far as the
// move goes lands where it lands with whole lines laid out.
func TestMoveVisuallyPartLayouts(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	words := []string{"a", "bb", "ccc ", " ", "\t", "日本", "e\u0301", "\n", "longerword "}
	for range 2000 {
		var sb strings.Builder
		for range r.Intn(80) {
			sb.WriteString(words[r.Intn(len(words))])
		}
		tx := text.NewRope(sb.String())
		width, tab := 1+r.Intn(12), 1+r.Intn(4)
		pos := 0
		if tx.Len() > 0 {
			pos = text.EnsureGraphemeBoundaryPrev(tx, r.Intn(tx.Len()+1))
		}
		rg := text.Range{Anchor: pos, Head: pos}
		count, down, goal := 1+r.Intn(5), r.Intn(2) == 0, -1
		if r.Intn(3) == 0 {
			goal = r.Intn(width)
		}
		got, gotCol := MoveVisually(tx, rg, count, down, false, goal, tab, width)
		want, wantCol := MoveVisuallyWith(tx, rg, count, down, false, goal, func(line, _, _ int) Layout { return LayoutLine(tx, line, width, tab) })
		if got != want || gotCol != wantCol {
			t.Fatalf("%q width %d tab %d from %d, %d %v goal %d: got %v col %d, want %v col %d", tx.String(), width, tab, pos, count, down, goal, got, gotCol, want, wantCol)
		}
	}
}

// The visual line motions take their layouts from the editor's layout
// source, and land where they land laying lines out anew.
func TestLayoutSource(t *testing.T) {
	src := strings.Repeat("word ", 200) + "\n" + strings.Repeat("x", 50) + "\n" + strings.Repeat("ab ", 100)
	for _, keys := range []string{"j", "j j j", "5 j", "g l k", "g e k k", "G 3 k", "v j j"} {
		plain := New(src, HelixModes(), "normal")
		plain.SetSoftWrap(17)
		plain.HandleKeys(keys)
		withSource := New(src, HelixModes(), "normal")
		withSource.SetSoftWrap(17)
		calls := 0
		withSource.SetLayoutSource(func(line, width, tab, untilRow, untilPos int) Layout {
			calls++
			return LayoutLinePart(withSource.Text(), line, width, tab, nil, untilRow, untilPos)
		})
		withSource.HandleKeys(keys)
		if calls == 0 {
			t.Errorf("%s: the layout source was not asked", keys)
		}
		if got, want := withSource.Selection(), plain.Selection(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", keys, got, want)
		}
	}
}

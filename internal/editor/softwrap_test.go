package editor

import (
	"slices"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// rowsOf renders a layout as text rows, virtual text in brackets.
func rowsOf(l Layout) []string {
	rows := make([]strings.Builder, l.Rows())
	for i, ind := range l.Indicators {
		rows[i+1].WriteString(strings.Repeat(" ", ind) + WrapIndicator)
	}
	open := 0
	for _, g := range l.Glyphs {
		b := &rows[g.Row]
		if g.Virtual != open {
			if open != 0 {
				b.WriteString("]")
			}
			if g.Virtual != 0 {
				b.WriteString("[")
			}
			open = g.Virtual
		}
		b.WriteString(g.Text)
	}
	out := make([]string, len(rows))
	for i := range rows {
		out[i] = rows[i].String()
	}
	return out
}

func TestLayoutLineWraps(t *testing.T) {
	// At 40 columns max-wrap is 10: words move to the next row whole.
	r := text.NewRope("alpha bravo charlie delta echo foxtrot golf hotel india juliet\n")
	got := rowsOf(LayoutLine(r, 0, 40, 4))
	want := []string{"alpha bravo charlie delta echo foxtrot ", "↪ golf hotel india juliet "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rows %q, want %q", got, want)
	}
	// At 12 it is 3: longer words are split at the edge.
	got = rowsOf(LayoutLine(text.NewRope("one two three\n"), 0, 12, 4))
	want = []string{"one two thre", "↪ e "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rows %q, want %q", got, want)
	}
}

func TestLayoutLineVirtualTextWraps(t *testing.T) {
	r := text.NewRope("let x = compute(a)\n")
	got := rowsOf(LayoutLineWith(r, 0, 16, 4, []Virtual{{At: 5, Text: ": SomeLongType"}}))
	// The hint takes room like text: what follows moves to the next rows.
	var hint strings.Builder
	for _, g := range LayoutLineWith(r, 0, 16, 4, []Virtual{{At: 5, Text: ": SomeLongType"}}).Glyphs {
		if g.Virtual == 1 {
			hint.WriteString(g.Text)
		}
	}
	if len(got) < 2 || hint.String() != ": SomeLongType" {
		t.Errorf("rows %q, hint %q", got, hint.String())
	}
	for _, row := range got {
		if n := len([]rune(strings.NewReplacer("[", "", "]", "").Replace(row))); n > 16 {
			t.Errorf("row %q is %d columns wide", row, n)
		}
	}
	// Positions skip the hint: the x after it is still found.
	l := LayoutLineWith(r, 0, 16, 4, []Virtual{{At: 5, Text: ": SomeLongType"}})
	row, col := l.visualRowCol(5)
	if p := l.PosAt(row, col); p != 5 {
		t.Errorf("posAt(visualRowCol(5)) = %d", p)
	}
}

// The ASCII shortcut keeps graphemes whole: a letter with a combining
// mark after it, and a CRLF line break, are one grapheme each.
func TestLayoutGraphemesAfterASCII(t *testing.T) {
	r := text.NewRope("ae\u0301x\r\n")
	var got []string
	for _, g := range LayoutLine(r, 0, 0, 4).Glyphs {
		got = append(got, r.Slice(g.Pos, g.Pos+g.Len))
	}
	want := []string{"a", "e\u0301", "x", "\r\n"}
	if !slices.Equal(got, want) {
		t.Errorf("graphemes %q, want %q", got, want)
	}
}

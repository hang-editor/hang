package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/text"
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

// A partial layout's rows are those of the whole layout, up to what was
// asked for.
func TestLayoutLinePart(t *testing.T) {
	line := strings.Repeat("word another ", 400) + "\n"
	r := text.NewRope(line + "next\n")
	whole := LayoutLine(r, 0, 30, 4)
	for _, c := range []struct{ row, pos int }{{0, -1}, {3, -1}, {-1, 100}, {2, 1000}, {-1, len(line) - 2}} {
		part := LayoutLinePart(r, 0, 30, 4, nil, c.row, c.pos)
		if !part.Partial && len(part.Glyphs) != len(whole.Glyphs) {
			t.Errorf("%+v: not partial, but %d of %d glyphs", c, len(part.Glyphs), len(whole.Glyphs))
		}
		if !part.Covers(c.row, c.pos) {
			t.Errorf("%+v: does not cover what was asked", c)
		}
		if len(part.Glyphs) >= len(whole.Glyphs) && part.Partial {
			t.Errorf("%+v: partial with every glyph", c)
		}
		if !slices.Equal(part.Glyphs, whole.Glyphs[:len(part.Glyphs)]) || !slices.Equal(part.Indicators, whole.Indicators[:len(part.Indicators)]) {
			t.Errorf("%+v: the prefix differs from the whole layout", c)
		}
		if c.pos >= 0 && part.RowOf(c.pos) != whole.RowOf(c.pos) {
			t.Errorf("%+v: row of pos %d, want %d", c, part.RowOf(c.pos), whole.RowOf(c.pos))
		}
	}
	if p := LayoutLinePart(r, 0, 30, 4, nil, 0, -1); !p.Partial || len(p.Glyphs) > 100 {
		t.Errorf("the first row of a long line laid out %d glyphs (partial %v)", len(p.Glyphs), p.Partial)
	}
	if p := LayoutLinePart(r, 0, 30, 4, nil, 0, -1); p.Covers(-1, -1) {
		t.Error("a partial layout covers the whole line")
	}
	// Asking past the end lays out all of it.
	if p := LayoutLinePart(r, 0, 30, 4, nil, 10000, -1); p.Partial || len(p.Glyphs) != len(whole.Glyphs) {
		t.Errorf("past the end: partial %v, %d glyphs", p.Partial, len(p.Glyphs))
	}
}

// An unwrapped layout up to a column is the whole layout's prefix.
func TestLayoutLineCols(t *testing.T) {
	r := text.NewRope(strings.Repeat("a\tbc ", 300) + "\n")
	whole := LayoutLine(r, 0, 0, 4)
	part := LayoutLineCols(r, 0, 4, nil, 50)
	if !part.Partial || !part.CoversCols(50) || part.CoversCols(5000) || part.CoversCols(-1) {
		t.Errorf("partial %v, covers 50 %v", part.Partial, part.CoversCols(50))
	}
	if len(part.Glyphs) > 40 || !slices.Equal(part.Glyphs, whole.Glyphs[:len(part.Glyphs)]) {
		t.Errorf("%d glyphs, or not the whole layout's prefix", len(part.Glyphs))
	}
	if all := LayoutLineCols(r, 0, 4, nil, 1<<30); all.Partial || len(all.Glyphs) != len(whole.Glyphs) {
		t.Errorf("past the end: partial %v, %d of %d glyphs", all.Partial, len(all.Glyphs), len(whole.Glyphs))
	}
}

// A wide grapheme that overflows the end of a row with text before it
// goes to the next row. Pushed back to start a word of its own, it once
// overflowed again forever, and hang froze.
func TestLayoutWideGraphemeAtRowEnd(t *testing.T) {
	for _, c := range []struct {
		line  string
		width int
	}{{"ab🇪", 3}, {"🇪b🇪", 4}, {"  ab🇪", 5}, {"dxxéword  éé  🇪🇩🇪", 7}, {"ab世", 3}} {
		l := LayoutLine(text.NewRope(c.line+"\n"), 0, c.width, 4)
		last := l.Glyphs[len(l.Glyphs)-2] // before the line break
		if last.Row == 0 || last.Col+last.Width > c.width+1 {
			t.Errorf("%q at width %d: the wide grapheme at row %d, column %d", c.line, c.width, last.Row, last.Col)
		}
	}
}

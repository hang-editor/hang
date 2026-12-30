package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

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

// A layout resumed after an edit is the layout of the edited line from
// its start, for random lines, edits, widths and virtual texts.
func TestLayoutLineFrom(t *testing.T) {
	pieces := []string{"word", "ab", " ", " ", "  ", "\t", "世界", "e\u0301", "🇩🇪", "👍🏽", "x", "longerword", "-"}
	rng := rand.New(rand.NewPCG(1, 2))
	resumed := 0
	for n := 0; n < 3000; n++ {
		var sb strings.Builder
		if rng.IntN(3) == 0 {
			sb.WriteString("    ")
		}
		for i := rng.IntN(80); i >= 0; i-- {
			sb.WriteString(pieces[rng.IntN(len(pieces))])
		}
		line := sb.String()
		before := text.NewRope("first\n" + line + "\nlast\n")
		start := before.LineStart(1)
		// An edit inside the line: an insertion or a deletion.
		q := start + rng.IntN(len(line)+1)
		for q < start+len(line) && !utf8.RuneStart(line[q-start]) {
			q++
		}
		ins := pieces[rng.IntN(len(pieces))]
		del := 0
		if rng.IntN(2) == 0 {
			ins = ""
			for q+del < start+len(line) && del < 3 {
				del++
				for q+del < start+len(line) && !utf8.RuneStart(line[q+del-start]) {
					del++
				}
			}
		}
		after := text.NewRope(before.String()[:q] + ins + before.String()[q+del:])
		var virt []Virtual
		if rng.IntN(2) == 0 {
			virt = []Virtual{{At: start + 2, Text: ": int"}, {At: int(^uint(0) >> 1), Text: " lens"}}
		}
		width := []int{0, 7, 20, 40}[rng.IntN(4)]
		untilRow, untilPos, untilCol := -1, -1, -1
		if rng.IntN(3) == 0 {
			untilRow, untilCol = rng.IntN(5), rng.IntN(60)
		}
		var prev, want Layout
		if width > 0 {
			prev = LayoutLinePart(before, 1, width, 4, virt, untilRow, untilPos)
			want = LayoutLinePart(after, 1, width, 4, virt, untilRow, untilPos)
		} else {
			prev = LayoutLineCols(before, 1, 4, virt, untilCol)
			want = LayoutLineCols(after, 1, 4, virt, untilCol)
		}
		if resumeFrom(prev, virt, q, after, virt) != nil {
			resumed++
		}
		got := LayoutLineFrom(prev, virt, q, after, 1, width, 4, virt, untilRow, untilPos, untilCol)
		if !slices.Equal(got.Glyphs, want.Glyphs) || !slices.Equal(got.Indicators, want.Indicators) || got.Partial != want.Partial {
			t.Fatalf("width %d, line %q, edit at %d: -%d +%q\ngot  %v %v %v\nwant %v %v %v", width, line, q-start, del, ins,
				got.Glyphs, got.Indicators, got.Partial, want.Glyphs, want.Indicators, want.Partial)
		}
	}
	if resumed < 1000 {
		t.Errorf("only %d of 3000 layouts resumed", resumed)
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

// A column counted from a mark after an edit past the mark is the column
// counted from the line's start.
func TestVisualColumnFrom(t *testing.T) {
	pieces := []string{"ab", " ", "\t", "世", "e", "\u0301", "🇩", "🇪", "👍", "🏽", "\u200d", "x"}
	rng := rand.New(rand.NewPCG(3, 4))
	boundary := func(s string, p int) int {
		for p < len(s) && !utf8.RuneStart(s[p]) {
			p++
		}
		return p
	}
	for n := 0; n < 20000; n++ {
		var sb strings.Builder
		for i := rng.IntN(20); i >= 0; i-- {
			sb.WriteString(pieces[rng.IntN(len(pieces))])
		}
		line := sb.String()
		before := text.NewRope("x\n" + line + "\n")
		p1 := 2 + boundary(line, rng.IntN(len(line)+1))
		_, mark := VisualColumnFrom(before, ColumnMark{2, 0}, p1, 4)
		// An edit after the mark's first character.
		q := boundary(before.String(), mark.Pos+1+rng.IntN(len(line)+3-mark.Pos))
		q = min(q, 2+len(line))
		if q <= mark.Pos {
			continue
		}
		ins := pieces[rng.IntN(len(pieces))]
		after := text.NewRope(before.String()[:q] + ins + before.String()[q:])
		end := after.LineStart(1) + len(line) + len(ins)
		for _, p2 := range []int{mark.Pos, q, q + len(ins), end, boundary(after.String(), mark.Pos+rng.IntN(end-mark.Pos+1))} {
			if p2 < mark.Pos || p2 > end {
				continue
			}
			got, _ := VisualColumnFrom(after, mark, p2, 4)
			if want := VisualColumn(after, p2, 4); got != want {
				t.Fatalf("line %q, mark %v, insert %q at %d: column of %d is %d, want %d", line, mark, ins, q-2, p2-2, got, want)
			}
		}
	}
}

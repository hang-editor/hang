package text

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

func randomEdits(rng *rand.Rand, doc string) []Edit {
	var edits []Edit
	pos := 0
	for pos < len(doc) && rng.Intn(4) != 0 {
		from := pos + rng.Intn(len(doc)-pos+1)
		to := from + rng.Intn(len(doc)-from+1)
		if rng.Intn(2) == 0 {
			to = from
		}
		texts := []string{"", "x", "yz", "\n", "ab\ncd"}
		edits = append(edits, Edit{from, to, texts[rng.Intn(len(texts))]})
		pos = to + 1
	}
	return edits
}

func applyNaive(doc string, edits []Edit) string {
	out := ""
	pos := 0
	for _, e := range edits {
		out += doc[pos:e.From] + e.Text
		pos = e.To
	}
	return out + doc[pos:]
}

func TestChangeSetApplyInvertCompose(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 2000; i++ {
		doc := "hello world\nsecond line\n"[:rng.Intn(25)]
		edits := randomEdits(rng, doc)
		c := NewChangeSet(len(doc), edits)
		after := c.Apply(NewRope(doc))
		if want := applyNaive(doc, edits); after.String() != want {
			t.Fatalf("apply %v to %q: got %q want %q", edits, doc, after.String(), want)
		}
		if back := c.Invert(NewRope(doc)).Apply(after); back.String() != doc {
			t.Fatalf("invert %v of %q: got %q", edits, doc, back.String())
		}
		next := NewChangeSet(after.Len(), randomEdits(rng, after.String()))
		want := next.Apply(after).String()
		if got := c.Compose(next).Apply(NewRope(doc)).String(); got != want {
			t.Fatalf("compose: got %q want %q", got, want)
		}
		if e := c.Edits(); applyNaive(doc, e) != after.String() {
			t.Fatalf("Edits() round trip failed for %v", edits)
		}
	}
}

func TestMapPos(t *testing.T) {
	// "abcdef": insert "XY" at 2, replace "de" with "Q".
	c := NewChangeSet(6, []Edit{{2, 2, "XY"}, {3, 5, "Q"}})
	cases := []struct {
		pos   int
		assoc Assoc
		want  int
	}{
		{0, Before, 0},
		{2, Before, 2},
		{2, After, 4},
		{3, After, 5}, // start of a replacement stays at its start
		{4, After, 6}, // inside a replacement goes after the inserted text
		{4, Before, 5},
		{5, Before, 6},
		{6, Before, 7},
	}
	for _, tc := range cases {
		if got := c.MapPos(tc.pos, tc.assoc); got != tc.want {
			t.Errorf("MapPos(%d, %d) = %d, want %d", tc.pos, tc.assoc, got, tc.want)
		}
	}
	same := NewChangeSet(6, []Edit{{1, 4, "XYZ"}})
	if got := same.MapPos(2, AfterSticky); got != 2 {
		t.Errorf("sticky position in equal-length replacement = %d, want 2", got)
	}
}

func TestHistoryUndoRedoBranches(t *testing.T) {
	doc := NewRope("abc")
	sel := Single(0, 1)
	h := NewHistory()
	apply := func(e Edit) {
		c := NewChangeSet(doc.Len(), []Edit{e})
		h.Commit(doc, c, sel, sel)
		doc = c.Apply(doc)
	}
	undo := func() bool {
		c, _, ok := h.Undo()
		if ok {
			doc = c.Apply(doc)
		}
		return ok
	}
	redo := func() bool {
		c, _, ok := h.Redo()
		if ok {
			doc = c.Apply(doc)
		}
		return ok
	}
	apply(Edit{3, 3, "d"})
	apply(Edit{4, 4, "e"})
	undo()
	apply(Edit{4, 4, "X"}) // new branch
	if doc.String() != "abcdX" {
		t.Fatalf("got %q", doc.String())
	}
	undo()
	undo()
	if doc.String() != "abc" || undo() {
		t.Fatalf("undo to root: got %q", doc.String())
	}
	redo()
	redo()
	if doc.String() != "abcdX" || redo() {
		t.Fatalf("redo follows the latest branch: got %q", doc.String())
	}
}

func TestMarkupRoundTrip(t *testing.T) {
	for _, s := range []string{
		"#[one|]# two",
		"#[|one]# two",
		"#(a|)# b #[c|]#",
		"x#[|]#",
	} {
		text, sel, err := ParseMarkup(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := FormatMarkup(text, sel); got != s {
			t.Errorf("round trip of %q gave %q", s, got)
		}
	}
	_, sel := MustParseMarkup("#[|one]# two")
	if sel.Ranges[0] != (Range{3, 0}) {
		t.Errorf("backward range parsed as %v", sel.Ranges[0])
	}
}

func TestGraphemeBoundaries(t *testing.T) {
	r := NewRope("e\u0301x🇩🇪\r\ny")
	var got []int
	for pos := 0; pos < r.Len(); pos = NextGraphemeBoundary(r, pos) {
		got = append(got, pos)
	}
	want := []int{0, 3, 4, 12, 14}
	if len(got) != len(want) {
		t.Fatalf("boundaries %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("boundaries %v, want %v", got, want)
		}
	}
	for i := len(want) - 1; i > 0; i-- {
		if p := PrevGraphemeBoundary(r, want[i]); p != want[i-1] {
			t.Errorf("PrevGraphemeBoundary(%d) = %d, want %d", want[i], p, want[i-1])
		}
	}
}

// A change set with many edits, applied in one pass, gives what applying
// its edits to the string one by one gives.
func TestApplyManyEdits(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	s := strings.Repeat("line with é and 漢字\n", 400)
	var c ChangeSet
	var want strings.Builder
	pos := 0
	for pos < len(s) {
		n := min(r.Intn(20), len(s)-pos)
		c.retain(n)
		want.WriteString(s[pos : pos+n])
		pos += n
		switch r.Intn(3) {
		case 0:
			c.insert("ins")
			want.WriteString("ins")
		case 1:
			if d := min(r.Intn(3), len(s)-pos); d > 0 {
				c.delete(d)
				pos += d
			}
		}
	}
	got := c.Apply(NewRope(s))
	if got.String() != want.String() {
		t.Fatalf("got %d bytes, want %d", got.Len(), want.Len())
	}
	if got.LenLines() != strings.Count(want.String(), "\n")+1 || got.LenChars() != utf8.RuneCountInString(want.String()) {
		t.Errorf("measured %d lines, %d chars", got.LenLines(), got.LenChars())
	}
}

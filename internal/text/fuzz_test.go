package text

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// fuzzInserts are the texts FuzzChanges inserts: plain, empty, line
// breaks and characters of several bytes and UTF-16 units.
var fuzzInserts = []string{"", "a", "bc", "\n", "\r\n", "x\ny", "é", "日本", "😀", "\t", strings.Repeat("long ", 300)}

// edits reads sorted, non-overlapping edits on boundaries between
// characters of s from data, consuming three bytes an edit.
func fuzzEdits(s string, data []byte) ([]Edit, string, []byte) {
	var starts []int
	for i := range s {
		starts = append(starts, i)
	}
	starts = append(starts, len(s))
	var edits []Edit
	var out strings.Builder
	at := 0 // index into starts
	n := 0
	if len(data) > 0 {
		n, data = int(data[0]%5), data[1:]
	}
	for ; n > 0 && len(data) >= 3; n-- {
		from := min(at+int(data[0]%8), len(starts)-1)
		to := min(from+int(data[1]%4), len(starts)-1)
		ins := fuzzInserts[int(data[2])%len(fuzzInserts)]
		data = data[3:]
		out.WriteString(s[starts[at]:starts[from]])
		out.WriteString(ins)
		edits = append(edits, Edit{From: starts[from], To: starts[to], Text: ins})
		at = to
	}
	out.WriteString(s[starts[at]:])
	return edits, out.String(), data
}

// FuzzChanges applies changes to a rope and checks them against the same
// edits on a string, along with composing, inverting and the rope's
// measures.
func FuzzChanges(f *testing.F) {
	f.Add("hello\nworld\n", []byte{2, 1, 2, 4, 3, 1, 6, 2, 0, 1, 3, 2})
	f.Add("日本語 é\r\n😀\n", []byte{4, 0, 3, 8, 1, 1, 9, 2, 0, 5, 7, 3, 10})
	f.Add(strings.Repeat("abc\n", 400), []byte{3, 7, 3, 10, 6, 0, 10, 2, 3, 5, 3, 1, 1, 1, 1})
	f.Fuzz(func(t *testing.T, s string, data []byte) {
		if !utf8.ValidString(s) || len(s) > 5000 {
			t.Skip()
		}
		rope := NewRope(s)
		checkMeasures(t, rope, s)
		for round := 0; round < 4 && len(data) > 0; round++ {
			edits1, want1, rest := fuzzEdits(s, data)
			c1 := NewChangeSet(len(s), edits1)
			edits2, want2, rest := fuzzEdits(want1, rest)
			c2 := NewChangeSet(len(want1), edits2)
			data = rest

			r1 := c1.Apply(rope)
			if got := r1.String(); got != want1 {
				t.Fatalf("applying %+v to %q: %q, want %q", edits1, s, got, want1)
			}
			if c1.LenBefore() != len(s) || c1.LenAfter() != len(want1) {
				t.Fatalf("lengths %d→%d, want %d→%d", c1.LenBefore(), c1.LenAfter(), len(s), len(want1))
			}
			if got := c1.Invert(rope).Apply(r1).String(); got != s {
				t.Fatalf("inverting %+v on %q: %q", edits1, s, got)
			}
			if got := NewChangeSet(len(s), c1.Edits()).Apply(rope).String(); got != want1 {
				t.Fatalf("rebuilding %+v from Edits %+v: %q, want %q", edits1, c1.Edits(), got, want1)
			}
			if got := c1.Compose(c2).Apply(rope).String(); got != want2 {
				t.Fatalf("composing %+v and %+v on %q: %q, want %q", edits1, edits2, s, got, want2)
			}
			// Mapping keeps positions in the changed text.
			for _, p := range []int{0, len(s) / 2, len(s)} {
				for _, assoc := range []Assoc{Before, After} {
					if m := c1.MapPos(p, assoc); m < 0 || m > len(want1) {
						t.Fatalf("mapping %d through %+v: %d outside 0..%d", p, edits1, m, len(want1))
					}
				}
			}
			checkMeasures(t, r1, want1)
			s, rope = want1, r1
		}
	})
}

func checkMeasures(t *testing.T, r Rope, s string) {
	t.Helper()
	if got := r.String(); got != s {
		t.Fatalf("rope %q, want %q", got, s)
	}
	if r.Len() != len(s) || r.LenChars() != utf8.RuneCountInString(s) || r.LenUTF16() != len(utf16.Encode([]rune(s))) {
		t.Fatalf("measures of %q: %d bytes, %d chars, %d UTF-16", s, r.Len(), r.LenChars(), r.LenUTF16())
	}
	if want := strings.Count(s, "\n") + 1; r.LenLines() != want {
		t.Fatalf("%q has %d lines, rope says %d", s, want, r.LenLines())
	}
	start := 0
	for line, l := range strings.SplitAfter(s, "\n") {
		if got := r.LineStart(line); got != start {
			t.Fatalf("line %d of %q starts at %d, rope says %d", line, s, start, got)
		}
		if got := r.ByteToLine(start); got != line {
			t.Fatalf("byte %d of %q is on line %d, rope says %d", start, s, line, got)
		}
		start += len(l)
	}
	chars := 0
	for i := range s {
		if got := r.ByteToChar(i); got != chars {
			t.Fatalf("byte %d of %q is char %d, rope says %d", i, s, chars, got)
		}
		if got := r.CharToByte(chars); got != i {
			t.Fatalf("char %d of %q is byte %d, rope says %d", chars, s, i, got)
		}
		chars++
	}
}

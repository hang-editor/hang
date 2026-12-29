package diff

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		name, before, after string
		want                []Hunk
	}{
		{"same", "a\nb\n", "a\nb\n", nil},
		{"added", "a\nc\n", "a\nb\nc\n", []Hunk{{Lines{1, 1}, Lines{1, 2}}}},
		{"deleted", "a\nb\nc\n", "a\nc\n", []Hunk{{Lines{1, 2}, Lines{1, 1}}}},
		{"modified", "a\nb\nc\n", "a\nB\nc\n", []Hunk{{Lines{1, 2}, Lines{1, 2}}}},
		{"two", "a\nb\nc\nd\ne\n", "x\nb\nc\nd\n", []Hunk{{Lines{0, 1}, Lines{0, 1}}, {Lines{4, 5}, Lines{4, 4}}}},
		{"from empty", "", "a\n", []Hunk{{Lines{0, 0}, Lines{0, 1}}}},
		{"no final newline", "a\nb", "a\nb\n", []Hunk{{Lines{1, 2}, Lines{1, 3}}}},
		{"moved", "a\nb\nc\n", "b\nc\na\n", []Hunk{{Lines{0, 1}, Lines{0, 0}}, {Lines{3, 3}, Lines{2, 3}}}},
	} {
		if got := Compare(c.before, c.after); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// apply rebuilds b from a and the hunks, which must be in order and
// disjoint.
func apply(a, b []string, hunks []Hunk) []string {
	var out []string
	ai := 0
	for _, h := range hunks {
		out = append(out, a[ai:h.Before.Start]...)
		out = append(out, b[h.After.Start:h.After.End]...)
		ai = h.Before.End
	}
	return append(out, a[ai:]...)
}

func TestRandomEditsRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	words := []string{"a\n", "b\n", "c\n", "d\n"}
	for i := 0; i < 2000; i++ {
		a := make([]string, r.Intn(12))
		for j := range a {
			a[j] = words[r.Intn(len(words))]
		}
		b := make([]string, r.Intn(12))
		for j := range b {
			b[j] = words[r.Intn(len(words))]
		}
		hunks := CompareLines(a, b)
		if got := apply(a, b, hunks); strings.Join(got, "") != strings.Join(b, "") {
			t.Fatalf("%q -> %q: hunks %v rebuild %q", a, b, hunks, got)
		}
		// A shortest script: changed lines never exceed a naive diff.
		changed := 0
		for _, h := range hunks {
			changed += h.Before.Len() + h.After.Len()
			if h.Before.Len() == 0 && h.After.Len() == 0 {
				t.Fatalf("empty hunk in %v", hunks)
			}
		}
		if changed > len(a)+len(b) {
			t.Fatalf("too many changes: %v", hunks)
		}
	}
}

func TestTooManyEditsGiveOneHunk(t *testing.T) {
	var a, b []string
	for i := 0; i < MaxEdits+10; i++ {
		a = append(a, "a\n")
		b = append(b, "b\n")
	}
	a = append([]string{"same\n"}, a...)
	b = append([]string{"same\n"}, b...)
	want := []Hunk{{Lines{1, len(a)}, Lines{1, len(b)}}}
	if got := CompareLines(a, b); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func BenchmarkSmallEditInLargeFile(b *testing.B) {
	var lines []string
	for i := 0; i < 20000; i++ {
		lines = append(lines, strings.Repeat("x", i%40)+"\n")
	}
	before := strings.Join(lines, "")
	lines[10000] = "changed\n"
	lines = append(lines[:5000], lines[5001:]...)
	after := strings.Join(lines, "")
	for b.Loop() {
		Compare(before, after)
	}
}

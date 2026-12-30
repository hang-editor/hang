package diff

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// Scattered changes too many for the shortest edit script still come out
// as separate hunks, not one from the first change to the last.
func TestManyChangesStaySeparate(t *testing.T) {
	var a, b []string
	for i := 0; i < 9000; i++ {
		line := fmt.Sprintf("line %d\n", i)
		a = append(a, line)
		if i%2 == 0 {
			line = fmt.Sprintf("changed %d\n", i)
		}
		b = append(b, line)
	}
	hunks := CompareLines(a, b)
	if len(hunks) != 4500 {
		t.Fatalf("%d hunks, want 4500: first %v, last %v", len(hunks), hunks[0], hunks[len(hunks)-1])
	}
	for i, h := range hunks {
		if want := (Hunk{Lines{2 * i, 2*i + 1}, Lines{2 * i, 2*i + 1}}); h != want {
			t.Fatalf("hunk %d is %v, want %v", i, h, want)
		}
	}
}

// Whatever path the comparison takes, its hunks turn a into b.
func TestHunksTurnOneTextIntoTheOther(t *testing.T) {
	defer func(b int) { budget = b }(budget)
	rnd := rand.New(rand.NewSource(2))
	words := []string{"a\n", "b\n", "c\n", "d\n", "e\n", "f\n"}
	for n := 0; n < 2000; n++ {
		budget = rnd.Intn(4) // tiny, so the fallback runs
		var a []string
		for i := rnd.Intn(30); i > 0; i-- {
			if rnd.Intn(3) == 0 {
				a = append(a, fmt.Sprintf("u%d\n", rnd.Intn(1000))) // mostly unique
			} else {
				a = append(a, words[rnd.Intn(len(words))])
			}
		}
		b := slices.Clone(a)
		for i := rnd.Intn(8); i > 0 && len(b) > 0; i-- {
			p := rnd.Intn(len(b))
			switch rnd.Intn(3) {
			case 0:
				b = slices.Delete(b, p, p+1)
			case 1:
				b = slices.Insert(b, p, words[rnd.Intn(len(words))])
			default:
				b[p] = fmt.Sprintf("u%d\n", rnd.Intn(1000))
			}
		}
		hunks := CompareLines(a, b)
		var got []string
		at := 0
		for i, h := range hunks {
			if h.Before.Start < at || (i > 0 && h.Before.Start == hunks[i-1].Before.End && h.After.Start == hunks[i-1].After.End) {
				t.Fatalf("hunks out of order or touching: %v", hunks)
			}
			got = append(got, a[at:h.Before.Start]...)
			got = append(got, b[h.After.Start:h.After.End]...)
			at = h.Before.End
		}
		got = append(got, a[at:]...)
		if !slices.Equal(got, b) {
			t.Fatalf("budget %d\na %q\nb %q\nhunks %v\ngot %q", budget, strings.Join(a, ""), strings.Join(b, ""), hunks, strings.Join(got, ""))
		}
	}
}

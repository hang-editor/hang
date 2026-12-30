package text

import (
	"math/rand"
	"testing"
)

// Mapping a selection in one pass gives what mapping each of its ranges
// on its own gives, for inserts, deletions and replacements at and around
// the ranges' ends.
func TestSelectionMapsInOnePass(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	texts := []string{"", "x", "ab", "abc"}
	for n := 0; n < 3000; n++ {
		docLen := 1 + rnd.Intn(40)
		var edits []Edit
		for p := 0; p <= docLen; {
			p += rnd.Intn(5)
			if p > docLen {
				break
			}
			to := min(p+rnd.Intn(3), docLen)
			edits = append(edits, Edit{From: p, To: to, Text: texts[rnd.Intn(len(texts))]})
			p = to + 1
		}
		c := NewChangeSet(docLen, edits)
		var ranges []Range
		for p := 0; p <= docLen; {
			a := p + rnd.Intn(3)
			h := min(a+rnd.Intn(4), docLen)
			if a > docLen {
				break
			}
			if rnd.Intn(2) == 0 {
				a, h = h, a
			}
			ranges = append(ranges, Range{a, h})
			p = max(a, h) + 1
		}
		if len(ranges) == 0 {
			continue
		}
		s := Selection{Ranges: ranges}
		want := s.Transform(func(r Range) Range { return referenceMap(c, r) })
		if got := s.Map(c); !equalSelections(got, want) {
			t.Fatalf("edits %v, ranges %v:\n got %v\nwant %v", edits, ranges, got, want)
		}
	}
}

func equalSelections(a, b Selection) bool {
	if a.Primary != b.Primary || len(a.Ranges) != len(b.Ranges) {
		return false
	}
	for i := range a.Ranges {
		if a.Ranges[i] != b.Ranges[i] {
			return false
		}
	}
	return true
}

// referenceMap maps a range with the plain loop over the changes that
// posMapper replaced, one pass per position.
func referenceMap(c ChangeSet, r Range) Range {
	at := func(pos int, assoc Assoc) int {
		oldPos, newPos := 0, 0
		for i := 0; i < len(c.ops); i++ {
			o := c.ops[i]
			switch o.kind {
			case retain:
				if pos < oldPos+o.n {
					return newPos + pos - oldPos
				}
				oldPos += o.n
				newPos += o.n
			case del:
				if pos < oldPos+o.n {
					return newPos
				}
				oldPos += o.n
			case insert:
				if i+1 < len(c.ops) && c.ops[i+1].kind == del {
					n := c.ops[i+1].n
					i++
					if pos < oldPos+n {
						if pos == oldPos {
							return newPos
						}
						if ins := assoc.insertOffset(o.s); n == ins && assoc.sticky() {
							return newPos + pos - oldPos
						}
						return newPos + assoc.insertOffset(o.s)
					}
					oldPos += n
				} else if pos == oldPos {
					return newPos + assoc.insertOffset(o.s)
				}
				newPos += len(o.s)
			}
		}
		return newPos + max(pos-oldPos, 0)
	}
	switch {
	case r.Anchor == r.Head:
		p := at(r.Anchor, AfterSticky)
		return Range{p, p}
	case r.Anchor < r.Head:
		return Range{at(r.Anchor, AfterSticky), at(r.Head, BeforeSticky)}
	}
	return Range{at(r.Anchor, BeforeSticky), at(r.Head, AfterSticky)}
}

// A position before the last one mapped starts the walk again.
func TestPositionsOutOfOrder(t *testing.T) {
	c := NewChangeSet(20, []Edit{{2, 2, "ab"}, {5, 7, "x"}, {12, 15, ""}})
	m := posMapper{c: c}
	for _, pos := range []int{18, 3, 6, 0, 14, 2, 20, 5} {
		want := referenceMap(c, Range{pos, pos}).Head
		if got := m.mapPos(pos, AfterSticky); got != want {
			t.Errorf("%d maps to %d, want %d", pos, got, want)
		}
	}
}

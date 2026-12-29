// Package diff compares texts by lines with Myers' algorithm, for the
// gutter's change markers and for jumping between changes.
package diff

import (
	"slices"
	"strings"
)

// Lines is a half-open range of line numbers.
type Lines struct{ Start, End int }

// Len returns how many lines the range has.
func (l Lines) Len() int { return l.End - l.Start }

// Hunk is one change: Before's lines were replaced by After's. An empty
// Before is an insertion, an empty After a deletion just before After.Start.
type Hunk struct{ Before, After Lines }

// Kind classifies a hunk for display.
type Kind int

const (
	Added Kind = iota
	Modified
	Deleted
)

// Kind tells an insertion, a deletion and a modification apart.
func (h Hunk) Kind() Kind {
	switch {
	case h.Before.Len() == 0:
		return Added
	case h.After.Len() == 0:
		return Deleted
	}
	return Modified
}

// MaxEdits bounds the work for very different texts: past it, what remains
// between the common start and end becomes one hunk.
const MaxEdits = 4000

// SplitLines splits s after each newline, as a rope counts lines: text
// after the last newline, even none, is a line of its own.
func SplitLines(s string) []string {
	return strings.SplitAfter(s, "\n")
}

// Compare returns the hunks that turn before into after, in order.
func Compare(before, after string) []Hunk {
	return CompareLines(SplitLines(before), SplitLines(after))
}

// CompareLines returns the hunks that turn the lines a into the lines b.
func CompareLines(a, b []string) []Hunk {
	// Common lines at both ends cost nothing to skip and are the usual case.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	a, b = a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(a) == 0 && len(b) == 0 {
		return nil
	}

	// Number the lines so the algorithm compares ints.
	ids := map[string]int{}
	number := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, l := range lines {
			id, ok := ids[l]
			if !ok {
				id = len(ids)
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	na, nb := number(a), number(b)

	matches, ok := myers(na, nb, MaxEdits)
	if !ok {
		return []Hunk{{Lines{pre, pre + len(a)}, Lines{pre, pre + len(b)}}}
	}
	var hunks []Hunk
	ai, bi := 0, 0
	for _, mt := range append(matches, [2]int{len(a), len(b)}) {
		if mt[0] > ai || mt[1] > bi {
			hunks = append(hunks, Hunk{Lines{pre + ai, pre + mt[0]}, Lines{pre + bi, pre + mt[1]}})
		}
		ai, bi = mt[0]+1, mt[1]+1
	}
	return hunks
}

// myers returns the matching line pairs of a shortest edit script, or false
// if it needs more than maxD edits.
func myers(a, b []int, maxD int) ([][2]int, bool) {
	n, m := len(a), len(b)
	limit := n + m
	off := limit + 1
	v := make([]int, 2*limit+3)
	// trace[d] keeps v[k] for k in [-d-1, d+1] as it was before step d.
	var trace [][]int
	get := func(w []int, d, k int) int { return w[k+d+1] }
	end := -1
	for d := 0; d <= limit && end < 0; d++ {
		if d > maxD {
			return nil, false
		}
		trace = append(trace, slices.Clone(v[off-d-1:off+d+2]))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1] // down: a line of b inserted
			} else {
				x = v[off+k-1] + 1 // right: a line of a deleted
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x, y = x+1, y+1
			}
			v[off+k] = x
			if x >= n && y >= m {
				end = d
				break
			}
		}
	}

	var matches [][2]int
	x, y := n, m
	for d := end; d > 0; d-- {
		w := trace[d]
		k := x - y
		prevK := k - 1
		if k == -d || (k != d && get(w, d, k-1) < get(w, d, k+1)) {
			prevK = k + 1
		}
		px := get(w, d, prevK)
		py := px - prevK
		for x > px && y > py {
			x, y = x-1, y-1
			matches = append(matches, [2]int{x, y})
		}
		x, y = px, py
	}
	for x > 0 && y > 0 {
		x, y = x-1, y-1
		matches = append(matches, [2]int{x, y})
	}
	slices.Reverse(matches)
	return matches, true
}

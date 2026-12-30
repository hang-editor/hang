// Package diff compares texts by lines with Myers' algorithm, for the
// gutter's change markers and for jumping between changes.
package diff

import (
	"slices"
	"sort"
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

// MaxEdits bounds the work of the shortest edit script. Past it the texts
// are split at lines found once in each (patience diff), and the parts
// compared again; a part without such lines becomes one hunk.
const MaxEdits = 4000

// budget is MaxEdits, lowered by tests.
var budget = MaxEdits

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

	matches := match(na, nb, 0, 0, nil)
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

// match appends the matching line pairs of a and b, offset by ao and bo,
// to out: the shortest edit script's when it is cheap enough, otherwise
// those of the parts between unique common lines.
func match(a, b []int, ao, bo int, out [][2]int) [][2]int {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		out = append(out, [2]int{ao + pre, bo + pre})
		pre++
	}
	a, b, ao, bo = a[pre:], b[pre:], ao+pre, bo+pre
	suf := 0
	for suf < len(a) && suf < len(b) && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	a, b = a[:len(a)-suf], b[:len(b)-suf]
	if len(a) > 0 && len(b) > 0 {
		if ms, ok := myers(a, b, budget); ok {
			for _, mt := range ms {
				out = append(out, [2]int{ao + mt[0], bo + mt[1]})
			}
		} else {
			ai, bi := 0, 0
			for _, an := range anchors(a, b) {
				out = match(a[ai:an[0]], b[bi:an[1]], ao+ai, bo+bi, out)
				out = append(out, [2]int{ao + an[0], bo + an[1]})
				ai, bi = an[0]+1, an[1]+1
			}
			if ai > 0 || bi > 0 { // without anchors the part stays one hunk
				out = match(a[ai:], b[bi:], ao+ai, bo+bi, out)
			}
		}
	}
	for k := 0; k < suf; k++ {
		out = append(out, [2]int{ao + len(a) + k, bo + len(b) + k})
	}
	return out
}

// anchors returns the pairs of lines found exactly once in a and once in
// b, as many of them as keep their order in both (the longest increasing
// subsequence), in order.
func anchors(a, b []int) [][2]int {
	type seen struct{ inA, inB, atA, atB int }
	count := map[int]*seen{}
	for i, id := range a {
		s := count[id]
		if s == nil {
			s = &seen{}
			count[id] = s
		}
		s.inA++
		s.atA = i
	}
	for j, id := range b {
		if s := count[id]; s != nil {
			s.inB++
			s.atB = j
		}
	}
	var pairs [][2]int // ordered by their line in a
	for _, id := range a {
		if s := count[id]; s.inA == 1 && s.inB == 1 {
			pairs = append(pairs, [2]int{s.atA, s.atB})
		}
	}
	// Patience sorting: tails[k] is the pair ending the best increasing run
	// of length k+1; prev links each pair to the one before it.
	var tails []int
	prev := make([]int, len(pairs))
	for i, p := range pairs {
		k := sort.Search(len(tails), func(k int) bool { return pairs[tails[k]][1] >= p[1] })
		prev[i] = -1
		if k > 0 {
			prev[i] = tails[k-1]
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	if len(tails) == 0 {
		return nil
	}
	out := make([][2]int, len(tails))
	for i, k := tails[len(tails)-1], len(tails)-1; k >= 0; i, k = prev[i], k-1 {
		out[k] = pairs[i]
	}
	return out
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

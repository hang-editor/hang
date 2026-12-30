package text

import "sort"

// Range is one selection: the anchor stays put, the head moves. Both are
// byte offsets of gaps between graphemes. A range from 3 to 5 covers the
// graphemes starting at 3 and 4, and the cursor is drawn on the last
// grapheme in the direction of the head.
type Range struct {
	Anchor, Head int
}

// Point returns an empty range at pos.
func Point(pos int) Range { return Range{pos, pos} }

// From is the smaller end.
func (r Range) From() int { return min(r.Anchor, r.Head) }

// To is the larger end.
func (r Range) To() int { return max(r.Anchor, r.Head) }

// Len is the length in bytes.
func (r Range) Len() int { return r.To() - r.From() }

// IsEmpty reports whether the range covers nothing.
func (r Range) IsEmpty() bool { return r.Anchor == r.Head }

// Forward reports whether the head is at or after the anchor.
func (r Range) Forward() bool { return r.Head >= r.Anchor }

// Flip swaps anchor and head.
func (r Range) Flip() Range { return Range{r.Head, r.Anchor} }

// WithDirection returns the range pointing forward or backward.
func (r Range) WithDirection(forward bool) Range {
	if r.Forward() == forward || r.IsEmpty() {
		return r
	}
	return r.Flip()
}

// Overlaps reports whether the ranges share a grapheme, or start at the same
// place.
func (r Range) Overlaps(o Range) bool {
	return r.From() == o.From() || (r.To() > o.From() && o.To() > r.From())
}

// Contains reports whether pos lies inside the range.
func (r Range) Contains(pos int) bool {
	if r.IsEmpty() {
		return pos == r.Head
	}
	return r.From() <= pos && pos < r.To()
}

// Merge returns a range covering both, keeping a backward direction only if
// both point backward.
func (r Range) Merge(o Range) Range {
	if r.Anchor > r.Head && o.Anchor > o.Head {
		return Range{max(r.Anchor, o.Anchor), min(r.Head, o.Head)}
	}
	return Range{min(r.From(), o.From()), max(r.To(), o.To())}
}

// Cursor returns where the block cursor is drawn: the grapheme before the
// head of a forward range, the head otherwise.
func (r Range) Cursor(t Rope) int {
	if r.Head > r.Anchor {
		return PrevGraphemeBoundary(t, r.Head)
	}
	return r.Head
}

// CursorLine is the line the cursor is on.
func (r Range) CursorLine(t Rope) int { return t.ByteToLine(r.Cursor(t)) }

// LineRange returns the first and last line the range touches. A range
// ending right after a line break does not touch the next line.
func (r Range) LineRange(t Rope) (int, int) {
	from, to := r.From(), r.To()
	if to > from {
		to = PrevGraphemeBoundary(t, to)
	}
	return t.ByteToLine(from), t.ByteToLine(to)
}

// PutCursor moves the cursor to pos. With extend, the range grows or shrinks
// towards pos and keeps covering the grapheme under the anchor.
func (r Range) PutCursor(t Rope, pos int, extend bool) Range {
	if !extend {
		return Point(pos)
	}
	anchor := r.Anchor
	switch {
	case r.Head >= r.Anchor && pos < r.Anchor:
		anchor = NextGraphemeBoundary(t, r.Anchor)
	case r.Head < r.Anchor && pos >= r.Anchor:
		anchor = PrevGraphemeBoundary(t, r.Anchor)
	}
	if anchor <= pos {
		return Range{anchor, NextGraphemeBoundary(t, pos)}
	}
	return Range{anchor, pos}
}

// MinWidth1 widens an empty range to cover the grapheme after it.
func (r Range) MinWidth1(t Rope) Range {
	if r.Anchor == r.Head {
		return Range{r.Anchor, NextGraphemeBoundary(t, r.Head)}
	}
	return r
}

// GraphemeAligned moves both ends outwards to grapheme boundaries.
func (r Range) GraphemeAligned(t Rope) Range {
	switch {
	case r.Anchor == r.Head:
		p := EnsureGraphemeBoundaryPrev(t, r.Anchor)
		return Range{p, p}
	case r.Anchor < r.Head:
		return Range{EnsureGraphemeBoundaryPrev(t, r.Anchor), EnsureGraphemeBoundaryNext(t, r.Head)}
	}
	return Range{EnsureGraphemeBoundaryNext(t, r.Anchor), EnsureGraphemeBoundaryPrev(t, r.Head)}
}

// Fragment returns the text the range covers.
func (r Range) Fragment(t Rope) string { return t.Slice(r.From(), r.To()) }

// Map moves the range through changes. The ends stick to the text they
// cover, so text inserted at the edges stays outside the range.
func (r Range) Map(c ChangeSet) Range {
	m := posMapper{c: c}
	return r.mapWith(&m)
}

// mapWith maps the range's ends in order of position, so a selection's
// ranges are mapped in one pass.
func (r Range) mapWith(m *posMapper) Range {
	switch {
	case r.Anchor == r.Head:
		p := m.mapPos(r.Anchor, AfterSticky)
		return Range{p, p}
	case r.Anchor < r.Head:
		a := m.mapPos(r.Anchor, AfterSticky)
		return Range{a, m.mapPos(r.Head, BeforeSticky)}
	}
	h := m.mapPos(r.Head, AfterSticky)
	return Range{m.mapPos(r.Anchor, BeforeSticky), h}
}

// Selection is one or more ranges, sorted by position and never
// overlapping. One of them is the primary range.
type Selection struct {
	Ranges  []Range
	Primary int
}

// Single returns a selection of one range.
func Single(anchor, head int) Selection {
	return Selection{Ranges: []Range{{anchor, head}}}
}

// PrimaryRange returns the primary range.
func (s Selection) PrimaryRange() Range { return s.Ranges[s.Primary] }

// Len is the number of ranges.
func (s Selection) Len() int { return len(s.Ranges) }

// Transform applies f to every range and normalizes the result.
func (s Selection) Transform(f func(Range) Range) Selection {
	out := Selection{Ranges: make([]Range, len(s.Ranges)), Primary: s.Primary}
	for i, r := range s.Ranges {
		out.Ranges[i] = f(r)
	}
	return out.Normalize()
}

// Normalize sorts the ranges and merges those that overlap, keeping track
// of the primary range.
func (s Selection) Normalize() Selection {
	if len(s.Ranges) < 2 {
		return s
	}
	type indexed struct {
		r       Range
		primary bool
	}
	items := make([]indexed, len(s.Ranges))
	for i, r := range s.Ranges {
		items[i] = indexed{r, i == s.Primary}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].r.From() < items[j].r.From() })
	out := Selection{Ranges: make([]Range, 0, len(items))}
	for _, it := range items {
		if n := len(out.Ranges); n > 0 && out.Ranges[n-1].Overlaps(it.r) {
			out.Ranges[n-1] = it.r.Merge(out.Ranges[n-1])
			if it.primary {
				out.Primary = n - 1
			}
			continue
		}
		if it.primary {
			out.Primary = len(out.Ranges)
		}
		out.Ranges = append(out.Ranges, it.r)
	}
	return out
}

// Map moves every range through changes.
func (s Selection) Map(c ChangeSet) Selection {
	m := posMapper{c: c}
	return s.Transform(func(r Range) Range { return r.mapWith(&m) })
}

// EnsureInvariants keeps every range on grapheme boundaries and at least
// one grapheme wide, which is what normal mode expects.
func (s Selection) EnsureInvariants(t Rope) Selection {
	return s.Transform(func(r Range) Range { return r.MinWidth1(t).GraphemeAligned(t) })
}

// Cursors collapses every range onto its cursor.
func (s Selection) Cursors(t Rope) Selection {
	return s.Transform(func(r Range) Range { return Point(r.Cursor(t)) })
}

// Fragments returns the text of every range.
func (s Selection) Fragments(t Rope) []string {
	out := make([]string, len(s.Ranges))
	for i, r := range s.Ranges {
		out[i] = r.Fragment(t)
	}
	return out
}

// Package text holds hang's document model: an immutable rope, selections,
// changes and the undo history. Nothing in it does I/O.
//
// Positions are byte offsets into UTF-8 text. They always sit on a rune
// boundary; most commands also keep them on grapheme boundaries. Lines end at
// "\n" only, as in Helix's default build: a "\r" before it belongs to the line.
package text

import (
	"strings"
	"unicode/utf8"
)

// maxLeaf is the largest chunk a leaf holds, in bytes.
const maxLeaf = 1024

// Rope is an immutable text. Editing it returns a new Rope that shares
// everything the edit did not touch, so keeping old versions is cheap.
// The zero value is the empty text.
type Rope struct {
	root *node
}

type metrics struct {
	bytes int
	chars int // code points; each invalid byte counts as one
	utf16 int
	lines int // number of '\n'
}

func (m metrics) add(o metrics) metrics {
	return metrics{m.bytes + o.bytes, m.chars + o.chars, m.utf16 + o.utf16, m.lines + o.lines}
}

func measure(s string) metrics {
	m := metrics{bytes: len(s)}
	for _, r := range s {
		m.chars++
		m.utf16 += utf16Len(r)
		if r == '\n' {
			m.lines++
		}
	}
	return m
}

func utf16Len(r rune) int {
	if r >= 0x10000 && r <= utf8.MaxRune {
		return 2
	}
	return 1
}

// node is a height-balanced (AVL) binary tree. A leaf has height 0 and holds
// a chunk of whole runes; a branch holds the sum of its children's metrics.
type node struct {
	left, right *node
	leaf        string
	m           metrics
	height      int
}

func (n *node) isLeaf() bool { return n.left == nil }

func height(n *node) int {
	if n == nil {
		return -1
	}
	return n.height
}

func newLeaf(s string) *node {
	if s == "" {
		return nil
	}
	return &node{leaf: s, m: measure(s)}
}

func branch(l, r *node) *node {
	h := l.height
	if r.height > h {
		h = r.height
	}
	return &node{left: l, right: r, m: l.m.add(r.m), height: h + 1}
}

// rebalance builds a branch of a and b, rotating once if their heights
// differ by two.
func rebalance(a, b *node) *node {
	ha, hb := height(a), height(b)
	switch {
	case ha > hb+1:
		if height(a.left) >= height(a.right) {
			return branch(a.left, branch(a.right, b))
		}
		return branch(branch(a.left, a.right.left), branch(a.right.right, b))
	case hb > ha+1:
		if height(b.right) >= height(b.left) {
			return branch(branch(a, b.left), b.right)
		}
		return branch(branch(a, b.left.left), branch(b.left.right, b.right))
	}
	return branch(a, b)
}

// join concatenates two trees, merging small neighbouring leaves.
func join(l, r *node) *node {
	if l == nil {
		return r
	}
	if r == nil {
		return l
	}
	if l.isLeaf() && r.isLeaf() && len(l.leaf)+len(r.leaf) <= maxLeaf {
		return newLeaf(l.leaf + r.leaf)
	}
	switch {
	case l.height > r.height+1:
		return rebalance(l.left, join(l.right, r))
	case r.height > l.height+1:
		return rebalance(join(l, r.left), r.right)
	}
	return branch(l, r)
}

// split cuts a tree into the bytes before at and the bytes from at on.
func split(n *node, at int) (*node, *node) {
	switch {
	case n == nil:
		return nil, nil
	case at <= 0:
		return nil, n
	case at >= n.m.bytes:
		return n, nil
	case n.isLeaf():
		return newLeaf(n.leaf[:at]), newLeaf(n.leaf[at:])
	}
	lb := n.left.m.bytes
	switch {
	case at < lb:
		a, b := split(n.left, at)
		return a, join(b, n.right)
	case at == lb:
		return n.left, n.right
	}
	a, b := split(n.right, at-lb)
	return join(n.left, a), b
}

// chunks cuts s into pieces of at most maxLeaf bytes, at rune boundaries.
func chunks(s string) []string {
	var out []string
	for len(s) > maxLeaf {
		cut := maxLeaf
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		if cut == 0 {
			cut = maxLeaf
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func build(parts []string) *node {
	switch len(parts) {
	case 0:
		return nil
	case 1:
		return newLeaf(parts[0])
	}
	mid := len(parts) / 2
	return branch(build(parts[:mid]), build(parts[mid:]))
}

// NewRope returns a rope holding s.
func NewRope(s string) Rope {
	return Rope{build(chunks(s))}
}

func (r Rope) metrics() metrics {
	if r.root == nil {
		return metrics{}
	}
	return r.root.m
}

// Len is the length in bytes.
func (r Rope) Len() int { return r.metrics().bytes }

// LenChars is the number of code points.
func (r Rope) LenChars() int { return r.metrics().chars }

// LenUTF16 is the length in UTF-16 code units.
func (r Rope) LenUTF16() int { return r.metrics().utf16 }

// LenLines is the number of lines. A text ending in "\n" has an empty last line.
func (r Rope) LenLines() int { return r.metrics().lines + 1 }

// String returns the whole text.
func (r Rope) String() string { return r.Slice(0, r.Len()) }

// Replace returns a rope with the bytes [start, end) replaced by s.
func (r Rope) Replace(start, end int, s string) Rope {
	start, end = r.clamp(start), r.clamp(end)
	if start > end {
		start, end = end, start
	}
	left, rest := split(r.root, start)
	_, right := split(rest, end-start)
	return Rope{join(join(left, build(chunks(s))), right)}
}

// Insert returns a rope with s inserted at pos.
func (r Rope) Insert(pos int, s string) Rope { return r.Replace(pos, pos, s) }

// Delete returns a rope without the bytes [start, end).
func (r Rope) Delete(start, end int) Rope { return r.Replace(start, end, "") }

func (r Rope) clamp(pos int) int {
	if pos < 0 {
		return 0
	}
	if n := r.Len(); pos > n {
		return n
	}
	return pos
}

// Slice returns the bytes [start, end) as a string.
func (r Rope) Slice(start, end int) string {
	start, end = r.clamp(start), r.clamp(end)
	if start >= end {
		return ""
	}
	var b strings.Builder
	b.Grow(end - start)
	appendSlice(&b, r.root, start, end)
	return b.String()
}

func appendSlice(b *strings.Builder, n *node, start, end int) {
	if n == nil || start >= end {
		return
	}
	if n.isLeaf() {
		b.WriteString(n.leaf[max(start, 0):min(end, len(n.leaf))])
		return
	}
	lb := n.left.m.bytes
	if start < lb {
		appendSlice(b, n.left, start, min(end, lb))
	}
	if end > lb {
		appendSlice(b, n.right, max(start-lb, 0), end-lb)
	}
}

// Chunks calls yield with consecutive pieces of the text from byte start to
// end, stopping early if yield returns false.
func (r Rope) Chunks(start, end int, yield func(string) bool) {
	start, end = r.clamp(start), r.clamp(end)
	visitChunks(r.root, start, end, yield)
}

func visitChunks(n *node, start, end int, yield func(string) bool) bool {
	if n == nil || start >= end {
		return true
	}
	if n.isLeaf() {
		return yield(n.leaf[max(start, 0):min(end, len(n.leaf))])
	}
	lb := n.left.m.bytes
	if start < lb && !visitChunks(n.left, start, min(end, lb), yield) {
		return false
	}
	if end > lb {
		return visitChunks(n.right, max(start-lb, 0), end-lb, yield)
	}
	return true
}

// leafAt finds the leaf holding byte pos, preferring the leaf that starts at
// pos. It returns the leaf and the byte offset of its start.
func (r Rope) leafAt(pos int) (string, metrics) {
	var acc metrics
	n := r.root
	for n != nil && !n.isLeaf() {
		if pos < n.left.m.bytes {
			n = n.left
		} else {
			acc = acc.add(n.left.m)
			pos -= n.left.m.bytes
			n = n.right
		}
	}
	if n == nil {
		return "", acc
	}
	return n.leaf, acc
}

// RuneAt returns the rune starting at pos and its size, or (utf8.RuneError, 0)
// at the end of the text.
func (r Rope) RuneAt(pos int) (rune, int) {
	if pos < 0 || pos >= r.Len() {
		return utf8.RuneError, 0
	}
	leaf, acc := r.leafAt(pos)
	return utf8.DecodeRuneInString(leaf[pos-acc.bytes:])
}

// RuneBefore returns the rune ending at pos and its size, or
// (utf8.RuneError, 0) at the start of the text.
func (r Rope) RuneBefore(pos int) (rune, int) {
	if pos <= 0 || pos > r.Len() {
		return utf8.RuneError, 0
	}
	leaf, acc := r.leafAt(pos - 1)
	return utf8.DecodeLastRuneInString(leaf[:pos-acc.bytes])
}

// ByteToChar converts a byte offset to a code point index.
func (r Rope) ByteToChar(pos int) int {
	pos = r.clamp(pos)
	leaf, acc := r.leafAt(pos)
	if pos == r.Len() {
		return r.LenChars()
	}
	return acc.chars + utf8.RuneCountInString(leaf[:pos-acc.bytes])
}

// ByteToUTF16 converts a byte offset to a UTF-16 code unit index.
func (r Rope) ByteToUTF16(pos int) int {
	pos = r.clamp(pos)
	if pos == r.Len() {
		return r.LenUTF16()
	}
	leaf, acc := r.leafAt(pos)
	n := acc.utf16
	for _, c := range leaf[:pos-acc.bytes] {
		n += utf16Len(c)
	}
	return n
}

// CharToByte converts a code point index to a byte offset.
func (r Rope) CharToByte(c int) int {
	return r.descend(c, func(m metrics) int { return m.chars }, func(rn rune) int { return 1 })
}

// UTF16ToByte converts a UTF-16 code unit index to a byte offset. An index
// inside a surrogate pair maps to the start of its rune.
func (r Rope) UTF16ToByte(u int) int {
	return r.descend(u, func(m metrics) int { return m.utf16 }, utf16Len)
}

func (r Rope) descend(target int, by func(metrics) int, width func(rune) int) int {
	if target <= 0 {
		return 0
	}
	if target >= by(r.metrics()) {
		return r.Len()
	}
	pos := 0
	n := r.root
	for !n.isLeaf() {
		if target < by(n.left.m) {
			n = n.left
		} else {
			target -= by(n.left.m)
			pos += n.left.m.bytes
			n = n.right
		}
	}
	for i, c := range n.leaf {
		w := width(c)
		if target < w {
			return pos + i
		}
		target -= w
	}
	return pos + len(n.leaf)
}

// ByteToLine returns the line holding byte pos.
func (r Rope) ByteToLine(pos int) int {
	pos = r.clamp(pos)
	if pos == r.Len() {
		return r.metrics().lines
	}
	leaf, acc := r.leafAt(pos)
	return acc.lines + strings.Count(leaf[:pos-acc.bytes], "\n")
}

// LineStart returns the byte offset where line starts. Lines past the end
// start at the end of the text.
func (r Rope) LineStart(line int) int {
	if line <= 0 {
		return 0
	}
	if line > r.metrics().lines {
		return r.Len()
	}
	k := line // the line starts after the k-th '\n'
	pos := 0
	n := r.root
	for !n.isLeaf() {
		if k <= n.left.m.lines {
			n = n.left
		} else {
			k -= n.left.m.lines
			pos += n.left.m.bytes
			n = n.right
		}
	}
	for i := 0; i < len(n.leaf); i++ {
		if n.leaf[i] == '\n' {
			k--
			if k == 0 {
				return pos + i + 1
			}
		}
	}
	return pos + len(n.leaf)
}

// LineEnd returns the byte offset where line's content ends, before its
// "\n" or "\r\n".
func (r Rope) LineEnd(line int) int {
	if line >= r.LenLines()-1 {
		return r.Len()
	}
	end := r.LineStart(line+1) - 1
	if c, _ := r.RuneBefore(end); c == '\r' && end > r.LineStart(line) {
		end--
	}
	return end
}

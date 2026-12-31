package text

import (
	"fmt"
	"strings"
)

// Edit replaces the bytes [From, To) of a text with Text.
type Edit struct {
	From, To int
	Text     string
}

type opKind uint8

const (
	retain opKind = iota
	del
	insert
)

type op struct {
	kind opKind
	n    int    // bytes retained or deleted
	s    string // inserted text
}

func (o op) len() int {
	if o.kind == insert {
		return len(o.s)
	}
	return o.n
}

// ChangeSet turns one text into another: a sequence of retained, deleted
// and inserted runs covering the whole original text. Every edit goes
// through a ChangeSet, so undo, LSP synchronisation and stored positions
// all learn about it from the same place.
type ChangeSet struct {
	ops       []op
	lenBefore int
	lenAfter  int
}

// LenBefore is the length of the text the changes apply to.
func (c ChangeSet) LenBefore() int { return c.lenBefore }

// LenAfter is the length of the text they produce.
func (c ChangeSet) LenAfter() int { return c.lenAfter }

// IsEmpty reports whether applying the changes leaves the text as it is.
func (c ChangeSet) IsEmpty() bool {
	for _, o := range c.ops {
		if o.kind != retain {
			return false
		}
	}
	return true
}

func (c *ChangeSet) retain(n int) {
	if n <= 0 {
		return
	}
	c.lenBefore += n
	c.lenAfter += n
	if k := len(c.ops); k > 0 && c.ops[k-1].kind == retain {
		c.ops[k-1].n += n
		return
	}
	c.ops = append(c.ops, op{kind: retain, n: n})
}

func (c *ChangeSet) delete(n int) {
	if n <= 0 {
		return
	}
	c.lenBefore += n
	if k := len(c.ops); k > 0 && c.ops[k-1].kind == del {
		c.ops[k-1].n += n
		return
	}
	c.ops = append(c.ops, op{kind: del, n: n})
}

// insert keeps an insertion before a deletion it follows, so a replacement
// is always written insert-then-delete.
func (c *ChangeSet) insert(s string) {
	if s == "" {
		return
	}
	c.lenAfter += len(s)
	k := len(c.ops)
	switch {
	case k > 0 && c.ops[k-1].kind == insert:
		c.ops[k-1].s += s
	case k > 0 && c.ops[k-1].kind == del:
		if k > 1 && c.ops[k-2].kind == insert {
			c.ops[k-2].s += s
		} else {
			d := c.ops[k-1]
			c.ops[k-1] = op{kind: insert, s: s}
			c.ops = append(c.ops, d)
		}
	default:
		c.ops = append(c.ops, op{kind: insert, s: s})
	}
}

// NewChangeSet builds changes for a text of length docLen from edits sorted
// by position. Overlapping edits are a bug in the caller.
func NewChangeSet(docLen int, edits []Edit) ChangeSet {
	var c ChangeSet
	pos := 0
	for _, e := range edits {
		if e.From < pos || e.To < e.From || e.To > docLen {
			panic(fmt.Sprintf("text: edit %d..%d out of order or bounds (at %d of %d)", e.From, e.To, pos, docLen))
		}
		c.retain(e.From - pos)
		c.insert(e.Text)
		c.delete(e.To - e.From)
		pos = e.To
	}
	c.retain(docLen - pos)
	return c
}

// Identity returns changes that keep a text of length docLen as it is.
func Identity(docLen int) ChangeSet { return NewChangeSet(docLen, nil) }

// Apply returns the changed text.
func (c ChangeSet) Apply(t Rope) Rope {
	if t.Len() != c.lenBefore {
		panic(fmt.Sprintf("text: changes for %d bytes applied to %d", c.lenBefore, t.Len()))
	}
	edits := 0
	for _, o := range c.ops {
		if o.kind != retain {
			edits++
		}
	}
	if edits > manyEdits {
		return c.rebuild(t)
	}
	pos := 0
	for _, o := range c.ops {
		switch o.kind {
		case retain:
			pos += o.n
		case del:
			t = t.Delete(pos, pos+o.n)
		case insert:
			t = t.Insert(pos, o.s)
			pos += len(o.s)
		}
	}
	return t
}

// manyEdits is how many edits a change set makes before Apply builds the
// new text in one pass rather than editing the rope once for each: with
// thousands of cursors, each edit re-measuring its part of the rope
// cost more than reading the whole text once.
const manyEdits = 256

// rebuild is Apply as one pass over the text.
func (c ChangeSet) rebuild(t Rope) Rope {
	var sb strings.Builder
	sb.Grow(t.Len())
	pos := 0
	for _, o := range c.ops {
		switch o.kind {
		case retain:
			sb.WriteString(t.Slice(pos, pos+o.n))
			pos += o.n
		case del:
			pos += o.n
		case insert:
			sb.WriteString(o.s)
		}
	}
	sb.WriteString(t.Slice(pos, t.Len()))
	return NewRope(sb.String())
}

// Invert returns the changes that undo c. original is the text c applies to.
func (c ChangeSet) Invert(original Rope) ChangeSet {
	var out ChangeSet
	pos := 0
	for _, o := range c.ops {
		switch o.kind {
		case retain:
			out.retain(o.n)
			pos += o.n
		case del:
			out.insert(original.Slice(pos, pos+o.n))
			pos += o.n
		case insert:
			out.delete(len(o.s))
		}
	}
	return out
}

// Compose returns changes doing c and then next. next must apply to the
// text c produces.
func (c ChangeSet) Compose(next ChangeSet) ChangeSet {
	if c.lenAfter != next.lenBefore {
		panic(fmt.Sprintf("text: cannot compose changes producing %d bytes with changes for %d", c.lenAfter, next.lenBefore))
	}
	var out ChangeSet
	a, b := c.ops, next.ops
	var x, y op
	takeA := func() bool {
		if len(a) == 0 {
			return false
		}
		x, a = a[0], a[1:]
		return true
	}
	takeB := func() bool {
		if len(b) == 0 {
			return false
		}
		y, b = b[0], b[1:]
		return true
	}
	hasA, hasB := takeA(), takeB()
	for hasA || hasB {
		switch {
		case hasA && x.kind == del:
			out.delete(x.n)
			hasA = takeA()
		case hasB && y.kind == insert:
			out.insert(y.s)
			hasB = takeB()
		case !hasA || !hasB:
			panic("text: composed changes have different lengths")
		default:
			n := min(x.len(), y.len())
			switch {
			case x.kind == retain && y.kind == retain:
				out.retain(n)
			case x.kind == retain && y.kind == del:
				out.delete(n)
			case x.kind == insert && y.kind == retain:
				out.insert(x.s[:n])
			case x.kind == insert && y.kind == del:
				// Inserted, then deleted again: nothing remains.
			}
			if x.kind == insert {
				x.s = x.s[n:]
			} else {
				x.n -= n
			}
			if y.kind == del || y.kind == retain {
				y.n -= n
			}
			if x.len() == 0 {
				hasA = takeA()
			}
			if y.len() == 0 {
				hasB = takeB()
			}
		}
	}
	return out
}

// Assoc decides where a position goes when text is inserted right at it.
type Assoc uint8

const (
	// Before keeps the position before the inserted text.
	Before Assoc = iota
	// After moves the position after the inserted text.
	After
	// BeforeSticky acts like Before, but inside a replacement of the same
	// length the position keeps its offset into the new text.
	BeforeSticky
	// AfterSticky acts like After, with the same exception.
	AfterSticky
)

func (a Assoc) insertOffset(s string) int {
	if a == After || a == AfterSticky {
		return len(s)
	}
	return 0
}

func (a Assoc) sticky() bool { return a == BeforeSticky || a == AfterSticky }

// MapPos returns where pos ends up after the changes.
func (c ChangeSet) MapPos(pos int, assoc Assoc) int {
	m := posMapper{c: c}
	return m.mapPos(pos, assoc)
}

// Mapper maps positions through a change set in one pass when they are
// given in order (see posMapper).
type Mapper struct{ m posMapper }

// Mapper returns a Mapper for the changes.
func (c ChangeSet) Mapper() *Mapper { return &Mapper{posMapper{c: c}} }

// Map returns where pos ends up after the changes.
func (m *Mapper) Map(pos int, assoc Assoc) int { return m.m.mapPos(pos, assoc) }

// posMapper maps positions through a change set, resuming where the last
// position was found: positions given in order cost one pass over the
// changes in all, rather than one pass each. A position before the last
// one starts again from the beginning.
type posMapper struct {
	c                 ChangeSet
	i, oldPos, newPos int // the op reached and where it starts
	last              int
}

func (m *posMapper) mapPos(pos int, assoc Assoc) int {
	if pos < m.last {
		m.i, m.oldPos, m.newPos = 0, 0, 0
	}
	m.last = pos
	ops := m.c.ops
	for m.i < len(ops) {
		o := ops[m.i]
		switch o.kind {
		case retain:
			if pos < m.oldPos+o.n {
				return m.newPos + pos - m.oldPos
			}
			m.oldPos += o.n
			m.newPos += o.n
			m.i++
		case del:
			if pos < m.oldPos+o.n {
				return m.newPos
			}
			m.oldPos += o.n
			m.i++
		case insert:
			if m.i+1 < len(ops) && ops[m.i+1].kind == del {
				n := ops[m.i+1].n
				if pos < m.oldPos+n {
					if pos == m.oldPos {
						return m.newPos
					}
					if ins := assoc.insertOffset(o.s); n == ins && assoc.sticky() {
						return m.newPos + pos - m.oldPos
					}
					return m.newPos + assoc.insertOffset(o.s)
				}
				m.oldPos += n
				m.newPos += len(o.s)
				m.i += 2
			} else {
				if pos == m.oldPos {
					return m.newPos + assoc.insertOffset(o.s)
				}
				m.newPos += len(o.s)
				m.i++
			}
		}
	}
	return m.newPos + max(pos-m.oldPos, 0)
}

// Edits returns the changes as edits against the original text, in order.
// FirstChange is where the first edit starts, the same before and after
// the changes; -1 when they change nothing.
func (c ChangeSet) FirstChange() int {
	pos := 0
	for _, o := range c.ops {
		if o.kind != retain {
			return pos
		}
		pos += o.n
	}
	return -1
}

func (c ChangeSet) Edits() []Edit {
	var out []Edit
	pos := 0
	for i := 0; i < len(c.ops); i++ {
		o := c.ops[i]
		switch o.kind {
		case retain:
			pos += o.n
		case del:
			out = append(out, Edit{From: pos, To: pos + o.n})
			pos += o.n
		case insert:
			e := Edit{From: pos, To: pos, Text: o.s}
			if i+1 < len(c.ops) && c.ops[i+1].kind == del {
				i++
				e.To = pos + c.ops[i].n
				pos = e.To
			}
			out = append(out, e)
		}
	}
	return out
}

// Transaction is a change together with the selection it leaves behind.
// A nil Selection means the old selection is mapped through the changes.
type Transaction struct {
	Changes   ChangeSet
	Selection *Selection
}

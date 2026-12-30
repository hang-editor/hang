package text

import "time"

// History is an undo tree. Undoing and then editing starts a new branch;
// the old one stays reachable through its revision number.
type History struct {
	revisions []revision
	current   int
	// Now is the clock revisions are stamped with; tests set it.
	Now func() time.Time
}

type revision struct {
	parent int
	// lastChild is the child redo returns to: the one created or visited last.
	lastChild int
	changes   ChangeSet // from the parent's text to this one
	inversion ChangeSet // from this text back to the parent's
	// The selection before the change, restored by undo, and after it,
	// restored by redo.
	before, after Selection
	// at is when it was made.
	at time.Time
}

// NewHistory returns a history whose root is the unchanged document.
func NewHistory() *History {
	return &History{revisions: []revision{{parent: -1, lastChild: -1, at: time.Now()}}, Now: time.Now}
}

// Current is the revision the document is at. 0 is the original.
func (h *History) Current() int { return h.current }

// Commit records changes made to original, which was at the current
// revision, as a new child revision.
func (h *History) Commit(original Rope, changes ChangeSet, before, after Selection) {
	if changes.IsEmpty() {
		return
	}
	h.revisions = append(h.revisions, revision{
		parent:    h.current,
		lastChild: -1,
		changes:   changes,
		inversion: changes.Invert(original),
		before:    before,
		after:     after,
		at:        h.Now(),
	})
	id := len(h.revisions) - 1
	h.revisions[h.current].lastChild = id
	h.current = id
}

// Undo returns the changes going back to the parent revision and the
// selection to restore. ok is false at the root.
func (h *History) Undo() (changes ChangeSet, sel Selection, ok bool) {
	if h.current == 0 {
		return ChangeSet{}, Selection{}, false
	}
	r := h.revisions[h.current]
	h.revisions[r.parent].lastChild = h.current
	h.current = r.parent
	return r.inversion, r.before, true
}

// Redo returns the changes going forward to the most recent child and the
// selection to restore. ok is false when there is nothing to redo.
func (h *History) Redo() (changes ChangeSet, sel Selection, ok bool) {
	next := h.revisions[h.current].lastChild
	if next < 0 {
		return ChangeSet{}, Selection{}, false
	}
	h.current = next
	r := h.revisions[next]
	return r.changes, r.after, true
}

// LastEditPos is where the current revision changed the text, as Helix's
// last_edit_pos: the end of the change that touches the primary selection
// before it (or the first change), in the current text; false at the
// root.
func (h *History) LastEditPos() (int, bool) {
	if h.current == 0 {
		return 0, false
	}
	r := h.revisions[h.current]
	edits := r.changes.Edits()
	if len(edits) == 0 {
		return 0, false
	}
	primary := r.before.PrimaryRange()
	to := edits[0].To
	for _, ed := range edits {
		if (Range{Anchor: ed.From, Head: ed.To}).Overlaps(primary) {
			to = ed.To
			break
		}
	}
	return r.changes.MapPos(to, After), true
}

// Step is one change on the way to another revision, with the selection
// it restores.
type Step struct {
	Changes   ChangeSet
	Selection Selection
}

// Earlier jumps back n revisions in creation order, across branches, as
// Helix's earlier: the steps undo up to the common ancestor and redo down
// to the target. ok is false at the root.
func (h *History) Earlier(n int) ([]Step, bool) {
	if h.current == 0 {
		return nil, false
	}
	return h.jumpTo(max(h.current-n, 0)), true
}

// Later jumps forward n revisions in creation order, as Helix's later.
func (h *History) Later(n int) ([]Step, bool) {
	if h.current == len(h.revisions)-1 {
		return nil, false
	}
	return h.jumpTo(min(h.current+n, len(h.revisions)-1)), true
}

// EarlierBy jumps to the revision made closest to d before the current
// one, as Helix's earlier with a time period. ok is false at the root.
func (h *History) EarlierBy(d time.Duration) ([]Step, bool) {
	if h.current == 0 {
		return nil, false
	}
	return h.jumpTo(h.closestTo(h.revisions[h.current].at.Add(-d))), true
}

// LaterBy jumps to the revision made closest to d after the current one.
func (h *History) LaterBy(d time.Duration) ([]Step, bool) {
	if h.current == len(h.revisions)-1 {
		return nil, false
	}
	return h.jumpTo(h.closestTo(h.revisions[h.current].at.Add(d))), true
}

// closestTo is the revision made closest to t: revisions are in the order
// they were made.
func (h *History) closestTo(t time.Time) int {
	best := 0
	for i, r := range h.revisions {
		if r.at.Sub(t).Abs() < h.revisions[best].at.Sub(t).Abs() {
			best = i
		}
	}
	return best
}

func (h *History) jumpTo(to int) []Step {
	parent := func(n int) int { return max(h.revisions[n].parent, 0) }
	// The lowest common ancestor, as Helix finds it.
	a, b := h.current, to
	seenA, seenB := map[int]bool{}, map[int]bool{}
	lca := 0
	for {
		seenA[a], seenB[b] = true, true
		if seenA[b] {
			lca = b
			break
		}
		if seenB[a] {
			lca = a
			break
		}
		a, b = parent(a), parent(b)
	}
	var steps []Step
	for n := h.current; n != lca; n = parent(n) {
		r := h.revisions[n]
		h.revisions[r.parent].lastChild = n
		steps = append(steps, Step{r.inversion, r.before})
	}
	var down []int
	for n := to; n != lca; n = parent(n) {
		down = append(down, n)
	}
	for i := len(down) - 1; i >= 0; i-- {
		r := h.revisions[down[i]]
		h.revisions[r.parent].lastChild = down[i]
		steps = append(steps, Step{r.changes, r.after})
	}
	h.current = to
	return steps
}

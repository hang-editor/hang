package text

// History is an undo tree. Undoing and then editing starts a new branch;
// the old one stays reachable through its revision number.
type History struct {
	revisions []revision
	current   int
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
}

// NewHistory returns a history whose root is the unchanged document.
func NewHistory() *History {
	return &History{revisions: []revision{{parent: -1, lastChild: -1}}}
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

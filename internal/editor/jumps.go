package editor

import "code.knabel.dev/zirric-lang/hang/internal/text"

// Jump is a place to come back to: a document and a selection in it, as of
// one of its versions.
type Jump struct {
	// Doc identifies the document: the editor itself unless the program
	// says otherwise (see Editor.Doc).
	Doc     any
	Sel     text.Selection
	Version int
}

// jumpCapacity is how many jumps a list keeps, as in Helix.
const jumpCapacity = 30

// JumpList is a window's history of jumps, as Helix keeps one per view.
type JumpList struct {
	jumps   []Jump
	current int
}

func sameSelection(a, b text.Selection) bool {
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

// Clear forgets every jump.
func (l *JumpList) Clear() { l.jumps, l.current = nil, 0 }

// Push records a jump, forgetting the ones after the current place; a jump
// equal to the last one is not recorded twice.
func (l *JumpList) Push(j Jump) {
	l.jumps = l.jumps[:min(l.current, len(l.jumps))]
	if n := len(l.jumps); n > 0 && l.jumps[n-1].Doc == j.Doc && sameSelection(l.jumps[n-1].Sel, j.Sel) {
		l.current = n
		return
	}
	if len(l.jumps) >= jumpCapacity {
		l.jumps = append(l.jumps[:0:0], l.jumps[len(l.jumps)-jumpCapacity+1:]...)
	}
	l.jumps = append(l.jumps, j)
	l.current = len(l.jumps)
}

// Backward goes count jumps back. Leaving the newest place records where
// one is, to come forward to again.
func (l *JumpList) Backward(here Jump, count int) (Jump, bool) {
	target := l.current - count
	if target < 0 {
		return Jump{}, false
	}
	if l.current == len(l.jumps) {
		l.Push(here)
	}
	l.current = target
	return l.jumps[target], true
}

// Forward goes count jumps forward.
func (l *JumpList) Forward(count int) (Jump, bool) {
	if l.current+count >= len(l.jumps) {
		return Jump{}, false
	}
	l.current += count
	return l.jumps[l.current], true
}

// GotoJump asks the program to show a jump's document, which is not this
// editor's, and restore the jump there.
type GotoJump struct{ Jump Jump }

// here is the current place as a jump.
func (e *Editor) here() Jump { return Jump{Doc: e.doc(), Sel: e.sel, Version: e.version} }

func (e *Editor) doc() any {
	if e.Doc != nil {
		return e.Doc
	}
	return e
}

// PushJump records the current place in the jump list.
func (e *Editor) PushJump() { e.Jumps.Push(e.here()) }

// RestoreJump selects a jump's selection, moved through the edits made
// since it was recorded.
func (e *Editor) RestoreJump(j Jump) {
	sel := text.Selection{Ranges: append([]text.Range(nil), j.Sel.Ranges...), Primary: j.Sel.Primary}
	n := e.text.Len()
	cs, ok := e.ChangesSince(j.Version)
	for i, r := range sel.Ranges {
		if ok {
			r = text.Range{Anchor: cs.MapPos(r.Anchor, text.After), Head: cs.MapPos(r.Head, text.After)}
		}
		sel.Ranges[i] = text.Range{Anchor: min(r.Anchor, n), Head: min(r.Head, n)}
	}
	e.SetSelection(sel.EnsureInvariants(e.text))
}

func (e *Editor) jump(j Jump, ok bool) {
	if !ok {
		return
	}
	if j.Doc == e.doc() {
		e.RestoreJump(j)
	} else {
		e.Emit(GotoJump{j})
	}
}

var (
	JumpBackward = &Action{Name: "jump_backward", Help: "Jump backward on jumplist", Run: func(e *Editor, c Ctx) {
		e.jump(e.Jumps.Backward(e.here(), c.Count))
	}}
	JumpForward = &Action{Name: "jump_forward", Help: "Jump forward on jumplist", Run: func(e *Editor, c Ctx) {
		e.jump(e.Jumps.Forward(c.Count))
	}}
	SaveSelection = &Action{Name: "save_selection", Help: "Save current selection to jumplist", Run: func(e *Editor, c Ctx) {
		e.PushJump()
	}}
)

// All lists the jumps, oldest first.
func (l *JumpList) All() []Jump { return append([]Jump(nil), l.jumps...) }

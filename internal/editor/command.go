package editor

import (
	"github.com/hang-editor/hang/internal/text"
)

// Ctx is what a key press brings to a command.
type Ctx struct {
	// Count is the typed count, or 1.
	Count    int
	HasCount bool
	// Register is the chosen register, or "" for the default.
	Register string
	// Arg is the text of the key a command waited for, such as f's target.
	Arg string
}

// MotionInput is what a motion computes from.
type MotionInput struct {
	Text  text.Rope
	Range text.Range
	Ctx   Ctx
	// Extend is true when the mode keeps the anchor.
	Extend bool
	// Goal is the visual column of the last vertical move, or -1.
	Goal int
	// TabWidth is how many columns apart tab stops are.
	TabWidth int
	// WrapWidth is the width the text is soft-wrapped at, 0 without.
	WrapWidth int
	// Layout lays out a line of Text at WrapWidth, as LayoutLinePart; nil
	// lays it out anew.
	Layout func(line, untilRow, untilPos int) Layout
	// Columns counts the visual columns of Text; nil counts them from the
	// lines' starts.
	Columns Columns
}

// Motion proposes a new range for each selection. Modes decide what to do
// with it (see MotionBehavior).
type Motion struct {
	Name string
	Help string
	// Jump records the place before the motion in the jump list.
	Jump bool
	// Arg makes the motion wait for one more key, as f and t do.
	Arg bool
	// Repeatable motions are what alt+. repeats, as Helix's apply_motion.
	Repeatable bool
	// Inclusive motions end on their target grapheme rather than before it,
	// which decides what operators act on and where a caret rests.
	Inclusive bool
	// Linewise motions make operators act on whole lines.
	Linewise bool
	// Vertical motions keep the goal column between presses.
	Vertical bool
	// Move returns the range Helix's normal mode would select, and false if
	// the motion did not apply (for example, f found nothing).
	Move func(in MotionInput) (text.Range, bool)
	// VerticalMove is used instead of Move by vertical motions. It also
	// returns the goal column to keep.
	VerticalMove func(in MotionInput) (text.Range, int)
}

// Action is any other command.
type Action struct {
	Name string
	Help string
	// Jump records the place before the action in the jump list.
	Jump bool
	// Arg makes the action wait for one more key, as r does.
	Arg bool
	// Repeatable actions move the selection; alt+. repeats the last one.
	Repeatable bool
	Run        func(e *Editor, c Ctx)
}

func (e *Editor) applyMotion(m *Motion, c Ctx) {
	e.applyMotionAs(m, c, e.stack[len(e.stack)-1].mode.Motion)
}

// applyMotionAs applies m with the given behavior. Repeatable motions in
// Select or Extend behavior are recorded for alt+., keeping the behavior,
// as Helix's find_char keeps its extend.
func (e *Editor) applyMotionAs(m *Motion, c Ctx, behavior MotionBehavior) {
	f := e.stack[len(e.stack)-1]
	if m.Repeatable && (behavior == Select || behavior == Extend) {
		e.lastMotion = func(e *Editor) { e.applyMotionAs(m, c, behavior) }
	}
	if behavior == Operate && f.opCtx.HasCount {
		// "2 d 3 w" moves six words.
		c.Count *= f.opCtx.Count
		c.HasCount = true
	}
	goals := e.goals
	if !m.Vertical || len(goals) != len(e.sel.Ranges) {
		goals = make([]int, len(e.sel.Ranges))
		for i := range goals {
			goals[i] = -1
		}
	}
	newGoals := make([]int, len(e.sel.Ranges))
	spans := make([]text.Range, 0, len(e.sel.Ranges))
	ranges := make([]text.Range, len(e.sel.Ranges))
	for i, r := range e.sel.Ranges {
		in := MotionInput{Text: e.text, Range: r, Ctx: c, Extend: behavior == Extend, Goal: goals[i], TabWidth: e.TabWidth(), WrapWidth: e.wrapWidth, Layout: e.layoutFor(), Columns: e.columns}
		var proposed text.Range
		ok := true
		if m.Vertical {
			proposed, newGoals[i] = e.verticalMove(m, in)
		} else {
			proposed, ok = m.Move(in)
		}
		if !ok {
			ranges[i] = r
			spans = append(spans, r)
			continue
		}
		switch behavior {
		case Select:
			ranges[i] = proposed
		case Extend:
			if m.Vertical {
				ranges[i] = proposed // MoveVertically already extended.
			} else {
				ranges[i] = r.PutCursor(e.text, proposed.Cursor(e.text), true)
			}
		case Caret:
			ranges[i] = text.Point(e.caretTarget(m, proposed))
		case Operate:
			spans = append(spans, e.operatorSpan(m, r, proposed))
		}
	}
	if behavior == Operate {
		op, opCtx := f.operator, f.opCtx
		e.PopMode()
		if op != nil {
			// Undo returns to the caret, not to what the operator acted on.
			e.beginChange()
			e.SetSelection(text.Selection{Ranges: spans, Primary: e.sel.Primary}.Normalize())
			opCtx.Arg = c.Arg
			e.runAction(op, opCtx)
		}
		return
	}
	e.SetSelection(text.Selection{Ranges: ranges, Primary: e.sel.Primary}.Normalize())
	if m.Vertical && len(e.sel.Ranges) == len(newGoals) {
		e.goals = newGoals
	} else {
		e.goals = nil
	}
}

// caretTarget is where a Vim-style caret rests after a motion: on the target
// grapheme of an inclusive motion, before the target of an exclusive one.
func (e *Editor) caretTarget(m *Motion, proposed text.Range) int {
	if m.Inclusive {
		return proposed.Cursor(e.text)
	}
	return proposed.Head
}

// operatorSpan is what an operator acts on: from the old caret to the
// motion's target, including the target for inclusive motions, and whole
// lines for linewise ones.
func (e *Editor) operatorSpan(m *Motion, old, proposed text.Range) text.Range {
	from := old.Cursor(e.text)
	to := e.caretTarget(m, proposed)
	if m.Linewise {
		lo, hi := e.text.ByteToLine(from), e.text.ByteToLine(to)
		if lo > hi {
			lo, hi = hi, lo
		}
		return text.Range{Anchor: e.text.LineStart(lo), Head: e.text.LineStart(hi + 1)}
	}
	if to < from {
		from, to = to, from
		if m.Inclusive {
			// A backward inclusive motion still covers the old caret.
			to = text.NextGraphemeBoundary(e.text, to)
		}
	} else if m.Inclusive {
		to = text.NextGraphemeBoundary(e.text, to)
	}
	return text.Range{Anchor: from, Head: to}
}

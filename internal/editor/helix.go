package editor

import (
	"strings"

	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/text"
)

// Motions shared by every preset. They follow Helix: each returns the range
// Helix's normal mode selects.
var (
	MoveCharLeft = &Motion{Name: "move-char-left", Help: "Move left", Move: func(in MotionInput) (text.Range, bool) {
		return text.Point(text.NthPrevGraphemeBoundary(in.Text, in.Range.Cursor(in.Text), in.Ctx.Count)), true
	}}
	MoveCharRight = &Motion{Name: "move-char-right", Help: "Move right", Move: func(in MotionInput) (text.Range, bool) {
		return text.Point(text.NthNextGraphemeBoundary(in.Text, in.Range.Cursor(in.Text), in.Ctx.Count)), true
	}}
	MoveLineDown = &Motion{Name: "move-line-down", Help: "Move down", Vertical: true, Linewise: true,
		VerticalMove: func(in MotionInput) (text.Range, int) {
			return MoveVerticallyWith(in.Text, in.Range, in.Ctx.Count, true, in.Extend, in.Goal, in.TabWidth, in.Columns)
		}}
	MoveLineUp = &Motion{Name: "move-line-up", Help: "Move up", Vertical: true, Linewise: true,
		VerticalMove: func(in MotionInput) (text.Range, int) {
			return MoveVerticallyWith(in.Text, in.Range, in.Ctx.Count, false, in.Extend, in.Goal, in.TabWidth, in.Columns)
		}}

	MoveNextWordStart     = wordMotion("move-next-word-start", "Move to start of next word", NextWordStart, false)
	MovePrevWordStart     = wordMotion("move-prev-word-start", "Move to start of previous word", PrevWordStart, false)
	MoveNextWordEnd       = wordMotion("move-next-word-end", "Move to end of next word", NextWordEnd, true)
	MoveNextLongWordStart = wordMotion("move-next-long-word-start", "Move to start of next WORD", NextLongWordStart, false)
	MovePrevLongWordStart = wordMotion("move-prev-long-word-start", "Move to start of previous WORD", PrevLongWordStart, false)
	MoveNextLongWordEnd   = wordMotion("move-next-long-word-end", "Move to end of next WORD", NextLongWordEnd, true)

	FindTillChar = findMotion("find-till-char", "Move till next occurrence of char", true, false)
	FindNextChar = findMotion("find-next-char", "Move to next occurrence of char", true, true)
	TillPrevChar = findMotion("till-prev-char", "Move till previous occurrence of char", false, false)
	FindPrevChar = findMotion("find-prev-char", "Move to previous occurrence of char", false, true)

	GotoLineStart = &Motion{Name: "goto-line-start", Help: "Goto line start", Move: func(in MotionInput) (text.Range, bool) {
		return text.Point(in.Text.LineStart(in.Range.CursorLine(in.Text))), true
	}}
	GotoLineEnd = &Motion{Name: "goto-line-end", Help: "Goto line end", Inclusive: true, Move: func(in MotionInput) (text.Range, bool) {
		line := in.Range.CursorLine(in.Text)
		start := in.Text.LineStart(line)
		return text.Point(max(text.PrevGraphemeBoundary(in.Text, in.Text.LineEnd(line)), start)), true
	}}
	GotoFirstNonWhitespace = &Motion{Name: "goto-first-nonwhitespace", Help: "Goto first non-blank in line", Move: func(in MotionInput) (text.Range, bool) {
		pos, ok := FirstNonWhitespace(in.Text, in.Range.CursorLine(in.Text))
		return text.Point(pos), ok
	}}
	GotoFileStart = &Motion{Name: "goto-file-start", Help: "Goto line number <n> else file start", Linewise: true, Jump: true, Move: func(in MotionInput) (text.Range, bool) {
		if in.Ctx.HasCount {
			line := min(in.Ctx.Count-1, in.Text.LenLines()-1)
			return text.Point(in.Text.LineStart(line)), true
		}
		return text.Point(0), true
	}}
	GotoLastLine = &Motion{Name: "goto-last-line", Help: "Goto last line", Linewise: true, Jump: true, Move: func(in MotionInput) (text.Range, bool) {
		line := in.Text.LenLines() - 1
		if in.Text.LineStart(line) == in.Text.Len() && line > 0 {
			line-- // a trailing empty line is not a line to go to
		}
		return text.Point(in.Text.LineStart(line)), true
	}}
)

// GotoLine goes to line <n>; without a count it does nothing, as in Helix.
var GotoLine = &Motion{Name: "goto-line", Help: "Goto line", Linewise: true, Jump: true, Move: func(in MotionInput) (text.Range, bool) {
	if !in.Ctx.HasCount {
		return in.Range, false
	}
	line := min(in.Ctx.Count-1, in.Text.LenLines()-1)
	return text.Point(in.Text.LineStart(line)), true
}}

func wordMotion(name, help string, target WordTarget, inclusive bool) *Motion {
	return &Motion{Name: name, Help: help, Inclusive: inclusive, Move: func(in MotionInput) (text.Range, bool) {
		return WordMove(in.Text, in.Range, in.Ctx.Count, target), true
	}}
}

func findMotion(name, help string, forward, inclusive bool) *Motion {
	return &Motion{Name: name, Help: help, Arg: true, Inclusive: forward, Repeatable: true, Move: func(in MotionInput) (text.Range, bool) {
		ch := []rune(in.Ctx.Arg)[0]
		pos, ok := FindChar(in.Text, in.Range, ch, in.Ctx.Count, forward, inclusive)
		if !ok {
			return in.Range, false
		}
		return text.Point(in.Range.Cursor(in.Text)).PutCursor(in.Text, pos, true), true
	}}
}

// Actions of the Helix preset.
var (
	NormalMode = &Action{Name: "normal-mode", Help: "Enter normal mode", Run: func(e *Editor, c Ctx) {
		if e.Mode().Insert && e.restoreCursor {
			t := e.text
			e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
				head := r.To()
				if r.Head > r.Anchor {
					head = text.PrevGraphemeBoundary(t, head)
				}
				return text.Range{Anchor: r.From(), Head: head}
			}))
		}
		e.restoreCursor = false
		e.SetMode("normal")
	}}
	SelectMode = &Action{Name: "select-mode", Help: "Enter selection extend mode", Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			if r.IsEmpty() && r.Head == t.Len() {
				return text.Range{Anchor: text.PrevGraphemeBoundary(t, r.Anchor), Head: r.Head}
			}
			return r
		}))
		e.SetMode("select")
	}}
	InsertMode = &Action{Name: "insert-mode", Help: "Insert before selection", Run: func(e *Editor, c Ctx) {
		e.SetMode("insert")
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range { return text.Range{Anchor: r.To(), Head: r.From()} }))
	}}
	AppendMode = &Action{Name: "append-mode", Help: "Append after selection", Run: func(e *Editor, c Ctx) {
		e.SetMode("insert")
		e.restoreCursor = true
		last := e.sel.Ranges[len(e.sel.Ranges)-1]
		if end := e.text.Len(); !last.IsEmpty() && last.To() == end {
			e.Apply(text.NewChangeSet(end, []text.Edit{{From: end, To: end, Text: e.LineEnding()}}), nil)
		}
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			return text.Range{Anchor: r.From(), Head: text.NextGraphemeBoundary(t, r.To())}
		}))
	}}
	InsertAtLineStart = &Action{Name: "insert-at-line-start", Help: "Insert at start of line", Run: func(e *Editor, c Ctx) {
		e.SetMode("insert")
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			line := r.CursorLine(t)
			pos, ok := FirstNonWhitespace(t, line)
			if !ok {
				pos = t.LineStart(line)
			}
			return text.Point(pos)
		}))
	}}
	InsertAtLineEnd = &Action{Name: "insert-at-line-end", Help: "Insert at end of line", Run: func(e *Editor, c Ctx) {
		e.SetMode("insert")
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range { return text.Point(t.LineEnd(r.CursorLine(t))) }))
	}}
	OpenBelow = &Action{Name: "open-below", Help: "Open new line below selection", Run: func(e *Editor, c Ctx) { e.open(c, true) }}
	OpenAbove = &Action{Name: "open-above", Help: "Open new line above selection", Run: func(e *Editor, c Ctx) { e.open(c, false) }}

	DeleteSelection = &Action{Name: "delete-selection", Help: "Delete selection", Run: func(e *Editor, c Ctx) {
		e.deleteSelection(c, true)
		e.exitSelectMode()
	}}
	ChangeSelection = &Action{Name: "change-selection", Help: "Change selection", Run: func(e *Editor, c Ctx) {
		linewise := e.selectionIsLinewise()
		e.deleteSelection(c, true)
		if linewise {
			e.open(Ctx{Count: 1}, false)
			return
		}
		e.SetMode("insert")
	}}
	Yank = &Action{Name: "yank", Help: "Yank selection", Run: func(e *Editor, c Ctx) {
		e.SetRegister(register(c), e.sel.Fragments(e.text))
		e.exitSelectMode()
	}}
	PasteAfter  = &Action{Name: "paste-after", Help: "Paste after selection", Run: func(e *Editor, c Ctx) { e.pasteFrom(register(c), pasteAfter, c.Count) }}
	PasteBefore = &Action{Name: "paste-before", Help: "Paste before selection", Run: func(e *Editor, c Ctx) { e.pasteFrom(register(c), pasteBefore, c.Count) }}
	UndoAction  = &Action{Name: "undo", Help: "Undo change", Run: func(e *Editor, c Ctx) { e.Undo(c.Count) }}
	RedoAction  = &Action{Name: "redo", Help: "Redo change", Run: func(e *Editor, c Ctx) { e.Redo(c.Count) }}
	Earlier     = &Action{Name: "earlier", Help: "Move backward in history", Run: func(e *Editor, c Ctx) { e.Earlier(c.Count) }}
	Later       = &Action{Name: "later", Help: "Move forward in history", Run: func(e *Editor, c Ctx) { e.Later(c.Count) }}

	ExtendLineBelow = &Action{Name: "extend-line-below", Help: "Select current line, if already selected, extend to next line", Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			first, last := r.LineRange(t)
			start := t.LineStart(first)
			end := t.LineStart(min(last+1, t.LenLines()))
			if r.From() == start && r.To() == end {
				return text.Range{Anchor: start, Head: t.LineStart(min(last+c.Count+1, t.LenLines()))}
			}
			return text.Range{Anchor: start, Head: t.LineStart(min(last+c.Count, t.LenLines()))}
		}))
	}}
	// ExtendLineAbove is x upwards, as Helix's (unbound there): it selects
	// the line, or extends whole selected lines by the line above, with
	// the cursor on top.
	ExtendLineAbove = &Action{Name: "extend-line-above", Help: "Select current line, if already selected, extend to previous line", Run: func(e *Editor, c Ctx) {
		t := e.text
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			first, last := r.LineRange(t)
			start := t.LineStart(first)
			end := t.LineStart(min(last+1, t.LenLines()))
			if r.From() == start && r.To() == end {
				return text.Range{Anchor: end, Head: t.LineStart(max(first-c.Count, 0))}
			}
			return text.Range{Anchor: end, Head: t.LineStart(max(first-c.Count+1, 0))}
		}))
	}}
	// InsertCompletion enters insert mode before the selections and asks
	// for completions, for ctrl+space in normal mode (hang's own).
	InsertCompletion = &Action{Name: "insert-completion", Help: "Insert before selection and invoke completion popup", Run: func(e *Editor, c Ctx) {
		InsertMode.Run(e, c)
		e.Emit(LSPRequest{"completion"})
	}}
	CollapseSelection = &Action{Name: "collapse-selection", Help: "Collapse selection into single cursor", Run: func(e *Editor, c Ctx) {
		e.SetSelection(e.sel.Cursors(e.text))
	}}
	FlipSelections = &Action{Name: "flip-selections", Help: "Flip selection cursor and anchor", Run: func(e *Editor, c Ctx) {
		e.SetSelection(e.sel.Transform(text.Range.Flip))
	}}
	KeepPrimarySelection = &Action{Name: "keep-primary-selection", Help: "Keep primary selection", Run: func(e *Editor, c Ctx) {
		e.SetSelection(text.Selection{Ranges: []text.Range{e.sel.PrimaryRange()}})
	}}
	SelectAll = &Action{Name: "select-all", Help: "Select whole document", Run: func(e *Editor, c Ctx) {
		e.SetSelection(text.Single(0, e.text.Len()))
	}}
	SwitchCase = builtinChange("switch-case", "Switch (toggle) case")
	Replace    = &Action{Name: "replace-char", Help: "Replace with new char", Arg: true, Run: func(e *Editor, c Ctx) {
		e.replaceEach(func(s string) string {
			var b strings.Builder
			for _, g := range graphemes(s) {
				if g == "\n" || g == "\r\n" {
					b.WriteString(g)
				} else {
					b.WriteString(c.Arg)
				}
			}
			return b.String()
		})
		e.exitSelectMode()
	}}

	// Insert mode.
	DeleteCharBackward = &Action{Name: "delete-char-backward", Help: "Delete previous char", Run: func(e *Editor, c Ctx) {
		e.deleteBackward(c)
	}}
	InsertNewline = &Action{Name: "insert-newline", Help: "Insert newline char", Run: func(e *Editor, c Ctx) {
		e.insertNewline()
	}}
	InsertTab = &Action{Name: "smart-tab", Help: "Insert tab if all cursors have all whitespace to their left", Run: func(e *Editor, c Ctx) {
		e.smartTab()
	}}
)

func register(c Ctx) string {
	if c.Register == "" {
		return DefaultRegister
	}
	return c.Register
}

func (e *Editor) exitSelectMode() {
	if e.Mode().Name == "select" {
		e.SetMode("normal")
	}
}

func (e *Editor) deleteSelection(c Ctx, yank bool) {
	if yank && c.Register != "_" {
		e.SetRegister(register(c), e.sel.Fragments(e.text))
	}
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	for _, r := range e.sel.Ranges {
		edits = append(edits, text.Edit{From: r.From(), To: r.To()})
	}
	e.Apply(text.NewChangeSet(e.text.Len(), edits), nil)
}

// selectionIsLinewise reports whether every range covers whole lines.
func (e *Editor) selectionIsLinewise() bool {
	t := e.text
	for _, r := range e.sel.Ranges {
		if r.IsEmpty() || r.From() != t.LineStart(t.ByteToLine(r.From())) {
			return false
		}
		if r.To() != t.Len() && r.To() != t.LineStart(t.ByteToLine(r.To())) {
			return false
		}
	}
	return true
}

// lineIndent returns the leading spaces and tabs of line.
func lineIndent(t text.Rope, line int) string {
	start := t.LineStart(line)
	end := start
	for end < t.LineEnd(line) {
		c, n := t.RuneAt(end)
		if c != ' ' && c != '\t' {
			break
		}
		end += n
	}
	return t.Slice(start, end)
}

// open inserts a line below or above each range and moves the cursors there.
func (e *Editor) open(c Ctx, below bool) {
	e.SetMode("insert")
	t := e.text
	var edits []text.Edit
	var cursors []text.Range
	offset := 0
	for _, r := range e.sel.Ranges {
		line := t.ByteToLine(r.From())
		if below {
			line = t.ByteToLine(text.PrevGraphemeBoundary(t, r.To()))
		}
		indent := lineIndent(t, line)
		next := line
		if below {
			next = line + 1
		}
		var at, cursorInLine int
		var unit string
		if next == 0 {
			at = 0
			unit = indent + e.LineEnding()
			cursorInLine = 0
		} else {
			at = t.LineEnd(next - 1)
			unit = e.LineEnding() + indent
			cursorInLine = len(e.LineEnding())
		}
		ins := strings.Repeat(unit, c.Count)
		for i := 0; i < c.Count; i++ {
			cursors = append(cursors, text.Point(offset+at+cursorInLine+i*len(unit)+len(indent)))
		}
		edits = append(edits, text.Edit{From: at, To: at, Text: ins})
		offset += len(ins)
	}
	sel := text.Selection{Ranges: cursors, Primary: min(e.sel.Primary, len(cursors)-1)}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), &sel)
}

type pasteWhere int

const (
	pasteAfter pasteWhere = iota
	pasteBefore
	pasteCursor
)

// pasteFrom inserts a register's values after, before or at every range.
func (e *Editor) pasteFrom(reg string, where pasteWhere, count int) {
	values := e.pasted(reg)
	if len(values) == 0 {
		return
	}
	linewise := false
	for _, v := range values {
		if strings.HasSuffix(v, "\n") {
			linewise = true
		}
	}
	t := e.text
	var edits []text.Edit
	var ranges []text.Range
	offset := 0
	for i, r := range e.sel.Ranges {
		v := values[min(i, len(values)-1)]
		v = strings.Repeat(v, count)
		var pos int
		switch {
		case where == pasteCursor:
			pos = r.Cursor(t)
		case linewise && where == pasteAfter:
			_, last := r.LineRange(t)
			pos = t.LineStart(min(last+1, t.LenLines()))
		case linewise:
			pos = t.LineStart(t.ByteToLine(r.From()))
		case where == pasteAfter:
			pos = r.To()
		default:
			pos = r.From()
		}
		ranges = append(ranges, text.Range{Anchor: offset + pos, Head: offset + pos + len(v)}.WithDirection(r.Forward()))
		edits = append(edits, text.Edit{From: pos, To: pos, Text: v})
		offset += len(v)
	}
	sel := text.Selection{Ranges: ranges, Primary: e.sel.Primary}
	if e.Mode().Insert {
		e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
		return
	}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), &sel)
}

// replaceEach replaces the text of every range with f of it.
func (e *Editor) replaceEach(f func(string) string) {
	t := e.text
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	for _, r := range e.sel.Ranges {
		edits = append(edits, text.Edit{From: r.From(), To: r.To(), Text: f(r.Fragment(t))})
	}
	e.Apply(text.NewChangeSet(t.Len(), edits), nil)
}

// mergeEdits joins edits at the same position, which several ranges on one
// line can produce.
func mergeEdits(edits []text.Edit) []text.Edit {
	out := edits[:0:0]
	for _, ed := range edits {
		if n := len(out); n > 0 && ed.From < out[n-1].To {
			if ed.To > out[n-1].To {
				out[n-1].To = ed.To
			}
			out[n-1].Text += ed.Text
			continue
		}
		if n := len(out); n > 0 && ed.From == out[n-1].From && ed.To == out[n-1].To && ed.From == ed.To {
			out[n-1].Text += ed.Text
			continue
		}
		out = append(out, ed)
	}
	return out
}

func graphemes(s string) []string {
	var out []string
	r := text.NewRope(s)
	for pos := 0; pos < r.Len(); {
		next := text.NextGraphemeBoundary(r, pos)
		out = append(out, s[pos:next])
		pos = next
	}
	return out
}

// HelixModes returns the modes of the default preset: normal, select and
// insert, with Helix's keys.
func HelixModes() []*Mode {
	normal := keys.New("normal")
	bindMotions := func(k *keys.Keymap) {
		k.MustBind("h", MoveCharLeft)
		k.MustBind("left", MoveCharLeft)
		k.MustBind("l", MoveCharRight)
		k.MustBind("right", MoveCharRight)
		k.MustBind("j", MoveVisualLineDown)
		k.MustBind("down", MoveVisualLineDown)
		k.MustBind("k", MoveVisualLineUp)
		k.MustBind("up", MoveVisualLineUp)
		k.MustBind("w", MoveNextWordStart)
		k.MustBind("b", MovePrevWordStart)
		k.MustBind("e", MoveNextWordEnd)
		k.MustBind("W", MoveNextLongWordStart)
		k.MustBind("B", MovePrevLongWordStart)
		k.MustBind("E", MoveNextLongWordEnd)
		k.MustBind("t", FindTillChar)
		k.MustBind("f", FindNextChar)
		k.MustBind("T", TillPrevChar)
		k.MustBind("F", FindPrevChar)
		k.MustBind("home", GotoLineStart)
		k.MustBind("end", GotoLineEnd)
	}
	bindMotions(normal)
	g := keys.New("Goto")
	g.MustBind("g", GotoFileStart)
	g.MustBind("e", GotoLastLine)
	g.MustBind("h", GotoLineStart)
	g.MustBind("l", GotoLineEnd)
	g.MustBind("s", GotoFirstNonWhitespace)
	g.MustBind("d", GotoDefinition)
	g.MustBind("f", GotoFile)
	g.MustBind("D", GotoDeclaration)
	g.MustBind("y", GotoTypeDefinition)
	g.MustBind("i", GotoImplementation)
	g.MustBind("r", GotoReference)
	g.MustBind("n", GotoNextBuffer)
	g.MustBind("p", GotoPreviousBuffer)
	// Not Helix's: g ] and g [ go to the next and previous buffer too,
	// as hang's user asked.
	g.MustBind("]", GotoNextBuffer)
	g.MustBind("[", GotoPreviousBuffer)
	g.MustBind("|", GotoColumn)
	// Not Helix's: the call and type hierarchy, where the window jumps
	// were (they are z T, z C and z B).
	g.MustBind("c", IncomingCalls)
	g.MustBind("C", OutgoingCalls)
	g.MustBind("t", Supertypes)
	g.MustBind("T", Subtypes)
	g.MustBind(".", GotoLastModification)
	g.MustBind("a", GotoLastAccessedFile)
	g.MustBind("w", GotoWord)
	g.MustBind("m", GotoLastModifiedFile)
	g.MustBind("k", MoveLineUp)
	g.MustBind("j", MoveLineDown)
	if err := normal.BindSubmap("g", g); err != nil {
		panic(err)
	}
	match := keys.New("Match")
	match.MustBind("m", MatchBrackets)
	match.MustBind("i", SelectTextobjectInner)
	match.MustBind("a", SelectTextobjectAround)
	match.MustBind("s", SurroundAdd)
	match.MustBind("r", SurroundReplace)
	match.MustBind("d", SurroundDelete)
	if err := normal.BindSubmap("m", match); err != nil {
		panic(err)
	}
	for _, k := range []string{"alt+o", "alt+up"} {
		normal.MustBind(k, ExpandSelection)
	}
	for _, k := range []string{"alt+i", "alt+down"} {
		normal.MustBind(k, ShrinkSelection)
	}
	for _, k := range []string{"alt+n", "alt+right"} {
		normal.MustBind(k, SelectNextSibling)
	}
	for _, k := range []string{"alt+p", "alt+left"} {
		normal.MustBind(k, SelectPrevSibling)
	}
	next, prev := keys.New("Right bracket"), keys.New("Left bracket")
	next.MustBind("g", GotoNextChange)
	next.MustBind("f", GotoNextFunction)
	next.MustBind("t", GotoNextClass)
	next.MustBind("T", GotoNextTest)
	next.MustBind("G", GotoLastChange)
	next.MustBind("d", GotoNextDiag)
	next.MustBind("D", GotoLastDiag)
	prev.MustBind("d", GotoPrevDiag)
	prev.MustBind("D", GotoFirstDiag)
	prev.MustBind("g", GotoPrevChange)
	prev.MustBind("f", GotoPrevFunction)
	prev.MustBind("t", GotoPrevClass)
	prev.MustBind("T", GotoPrevTest)
	prev.MustBind("G", GotoFirstChange)
	prev.MustBind("space", AddNewlineAbove)
	prev.MustBind("p", GotoPrevParagraph)
	next.MustBind("p", GotoNextParagraph)
	next.MustBind("space", AddNewlineBelow)
	if err := normal.BindSubmap("]", next); err != nil {
		panic(err)
	}
	if err := normal.BindSubmap("[", prev); err != nil {
		panic(err)
	}
	win := keys.New("Window")
	for _, b := range []struct {
		keys []string
		a    *Action
	}{
		{[]string{"w", "ctrl+w"}, RotateView},
		{[]string{"s", "ctrl+s"}, HSplit},
		{[]string{"v", "ctrl+v"}, VSplit},
		{[]string{"q", "ctrl+q"}, WClose},
		{[]string{"o", "ctrl+o"}, WOnly},
		{[]string{"h", "ctrl+h", "left"}, JumpViewLeft},
		{[]string{"j", "ctrl+j", "down"}, JumpViewDown},
		{[]string{"k", "ctrl+k", "up"}, JumpViewUp},
		{[]string{"l", "ctrl+l", "right"}, JumpViewRight},
		{[]string{"H"}, SwapViewLeft},
		{[]string{"J"}, SwapViewDown},
		{[]string{"K"}, SwapViewUp},
		{[]string{"L"}, SwapViewRight},
		{[]string{"t", "ctrl+t"}, TransposeView},
		{[]string{">"}, GrowViewWidth},
		{[]string{"<"}, ShrinkViewWidth},
		{[]string{"+"}, GrowViewHeight},
		{[]string{"-"}, ShrinkViewHeight},
		{[]string{"="}, EqualizeViews},
		{[]string{"f"}, GotoFileHSplit},
		{[]string{"F"}, GotoFileVSplit},
	} {
		for _, k := range b.keys {
			win.MustBind(k, b.a)
		}
	}
	// ctrl+w n: splits on a new scratch buffer.
	newWin := keys.New("New split scratch buffer")
	newWin.MustBind("s", HSplitNew)
	newWin.MustBind("ctrl+s", HSplitNew)
	newWin.MustBind("v", VSplitNew)
	newWin.MustBind("ctrl+v", VSplitNew)
	if err := win.BindSubmap("n", newWin); err != nil {
		panic(err)
	}
	if err := normal.BindSubmap("ctrl+w", win); err != nil {
		panic(err)
	}
	// Scrolling, and the view modes z and Z (which stays open).
	for _, k := range []string{"ctrl+b", "pgup"} {
		normal.MustBind(k, PageUp)
	}
	for _, k := range []string{"ctrl+f", "pgdown"} {
		normal.MustBind(k, PageDown)
	}
	normal.MustBind("ctrl+u", PageCursorHalfUp)
	normal.MustBind("ctrl+d", PageCursorHalfDown)
	for _, sticky := range []bool{false, true} {
		view := keys.New("View")
		view.Sticky = sticky
		for _, b := range []struct {
			keys []string
			a    *Action
		}{
			{[]string{"z", "c"}, AlignViewCenter},
			{[]string{"a"}, ToggleFold},
			{[]string{"R"}, OpenAllFolds},
			{[]string{"M"}, CloseAllFolds},
			{[]string{"t"}, AlignViewTop},
			{[]string{"b"}, AlignViewBottom},
			{[]string{"m"}, AlignViewMiddle},
			// Not Helix's: the cursor to the view's top, center and
			// bottom, beside aligning the view to the cursor.
			{[]string{"T"}, GotoWindowTop},
			{[]string{"C"}, GotoWindowCenter},
			{[]string{"B"}, GotoWindowBottom},
			{[]string{"k", "up"}, ScrollUp},
			{[]string{"j", "down"}, ScrollDown},
			{[]string{"ctrl+b", "pgup"}, PageUp},
			{[]string{"ctrl+f", "pgdown"}, PageDown},
			{[]string{"ctrl+u", "backspace"}, PageCursorHalfUp},
			{[]string{"ctrl+d", "space"}, PageCursorHalfDown},
			{[]string{"/"}, Search},
			{[]string{"?"}, RSearch},
			{[]string{"n"}, SearchNext},
			{[]string{"N"}, SearchPrev},
		} {
			for _, k := range b.keys {
				view.MustBind(k, b.a)
			}
		}
		key := "z"
		if sticky {
			key = "Z"
		}
		if err := normal.BindSubmap(key, view); err != nil {
			panic(err)
		}
	}
	normal.MustBind(">", IndentLines)
	normal.MustBind("<", UnindentLines)
	normal.MustBind("=", FormatSelections)
	normal.MustBind("i", InsertMode)
	normal.MustBind("a", AppendMode)
	normal.MustBind("I", InsertAtLineStart)
	normal.MustBind("A", InsertAtLineEnd)
	normal.MustBind("o", OpenBelow)
	normal.MustBind("O", OpenAbove)
	normal.MustBind("v", SelectMode)
	normal.MustBind("d", DeleteSelection)
	normal.MustBind("c", ChangeSelection)
	normal.MustBind("y", Yank)
	normal.MustBind("p", PasteAfter)
	normal.MustBind("P", PasteBefore)
	normal.MustBind("u", UndoAction)
	normal.MustBind("U", RedoAction)
	normal.MustBind("alt+u", Earlier)
	normal.MustBind("ctrl+c", ToggleComments)
	normal.MustBind("alt+.", RepeatLastMotion)
	normal.MustBind("ctrl+z", SuspendAction)
	normal.MustBind("|", ShellPipe)
	normal.MustBind("alt+|", ShellPipeTo)
	normal.MustBind("!", ShellInsertOutput)
	normal.MustBind("alt+!", ShellAppendOutput)
	normal.MustBind("$", ShellKeepPipe)
	normal.MustBind("alt+U", Later)
	normal.MustBind("x", ExtendLineBelow)
	normal.MustBind(";", CollapseSelection)
	normal.MustBind("alt+;", FlipSelections)
	normal.MustBind(",", KeepPrimarySelection)
	normal.MustBind("%", SelectAll)
	normal.MustBind("~", SwitchCase)
	normal.MustBind("K", KeepSelections)
	normal.MustBind("ctrl+a", Increment)
	normal.MustBind("ctrl+x", Decrement)
	normal.MustBind("alt+K", RemoveSelections)
	for _, b := range []struct {
		key string
		a   *Action
	}{
		{"J", JoinSelections},
		{"alt+J", JoinSelectionsSpace},
		{"alt+,", RemovePrimarySelection},
		{"&", AlignSelections},
		{"_", TrimSelections},
		{"(", RotateSelectionsBackward},
		{")", RotateSelectionsForward},
		{"alt+(", RotateSelectionContentsBackward},
		{"alt+)", RotateSelectionContentsForward},
		{"alt+:", EnsureSelectionsForward},
		{"alt+-", MergeSelections},
		{"alt+_", MergeConsecutiveSelections},
		// Not Helix's: X is x upwards, as hang's user asked; Helix's X,
		// extend-to-line-bounds, stays a command without a key.
		{"X", ExtendLineAbove},
		{"alt+x", ShrinkToLineBounds},
		{"`", SwitchToLowercase},
		{"alt+`", SwitchToUppercase},
		{"alt+d", DeleteSelectionNoYank},
		{"alt+c", ChangeSelectionNoYank},
	} {
		normal.MustBind(b.key, b.a)
	}
	normal.MustBind("r", Replace)
	normal.MustBind("esc", NormalMode)
	normal.MustBind(":", CommandMode)
	normal.MustBind("/", Search)
	normal.MustBind("?", RSearch)
	normal.MustBind("n", SearchNext)
	normal.MustBind("G", GotoLine)
	normal.MustBind("C", CopySelectionOnNextLine)
	normal.MustBind("alt+C", CopySelectionOnPrevLine)
	normal.MustBind("ctrl+o", JumpBackward)
	normal.MustBind("ctrl+i", JumpForward)
	normal.MustBind("tab", JumpForward)
	normal.MustBind("ctrl+s", SaveSelection)
	normal.MustBind("N", SearchPrev)
	normal.MustBind("*", SearchSelectionWordBounds)
	normal.MustBind("alt+*", SearchSelection)
	normal.MustBind("s", SelectRegex)
	normal.MustBind("S", SplitSelection)
	normal.MustBind("alt+s", SplitSelectionOnNewline)
	normal.MustBind("Q", RecordMacro)
	normal.MustBind("q", ReplayMacro)
	normal.MustBind(".", RepeatLastInsert)
	normal.MustBind("R", ReplaceWithYanked)
	space := keys.New("Space")
	space.MustBind("k", Hover)
	space.MustBind("c", ToggleComments)
	space.MustBind("C", ToggleBlockComments)
	space.MustBind("alt+c", ToggleLineComments)
	space.MustBind("h", SelectReferences)
	space.MustBind("r", RenameSymbol)
	space.MustBind("s", SymbolPicker)
	space.MustBind("S", WorkspaceSymbolPicker)
	space.MustBind("d", DiagnosticsPicker)
	space.MustBind("D", WorkspaceDiagnosticsPicker)
	space.MustBind("a", CodeAction)
	// Not Helix's: the servers' workspace commands, beside code actions.
	space.MustBind("A", WorkspaceCommand)
	space.MustBind("f", FilePicker)
	space.MustBind("b", BufferPicker)
	space.MustBind("F", FilePickerInCurrentDirectory)
	space.MustBind("e", FileExplorer)
	// Not Helix's: the file tree beside the windows.
	space.MustBind("t", FileTree)
	space.MustBind("E", FileExplorerInCurrentBuffer)
	space.MustBind("j", JumplistPicker)
	space.MustBind("'", LastPicker)
	space.MustBind("?", CommandPalette)
	space.MustBind("/", GlobalSearch)
	space.MustBind("g", ChangedFilePicker)
	space.MustBind("o", RecentFilePicker)
	// Helix's debug menu.
	debug := keys.New("Debug")
	debug.MustBind("l", DapLaunch)
	debug.MustBind("b", ToggleBreakpoint)
	debug.MustBind("c", DapContinue)
	debug.MustBind("h", DapPause)
	debug.MustBind("n", DapNext)
	debug.MustBind("i", DapStepIn)
	debug.MustBind("o", DapStepOut)
	debug.MustBind("t", DapTerminate)
	debug.MustBind("v", DapVariables)
	debug.MustBind("f", DapFrames)
	debug.MustBind("e", DapEval)
	debug.MustBind("r", DapRestart)
	debug.MustBind("s", DapThreads)
	debug.MustBind("B", DapBreakpoints)
	debug.MustBind("T", DapTest)
	debug.MustBind("ctrl+c", EditBreakpointCondition)
	debug.MustBind("ctrl+l", EditBreakpointLog)
	if err := space.BindSubmap("G", debug); err != nil {
		panic(err)
	}
	// Not Helix's: the coding agent's menu.
	agentMenu := keys.New("Agent")
	agentMenu.MustBind("i", PromptFor("agent", "Write a prompt for the coding agent"))
	agentMenu.MustBind("s", PromptFor("agent-selection", "Write a prompt for the coding agent, given the selections or the file"))
	agentMenu.MustBind("o", AgentShow)
	agentMenu.MustBind("p", AgentPick)
	agentMenu.MustBind("m", AgentMode)
	agentMenu.MustBind("/", AgentCommands)
	agentMenu.MustBind("h", AgentSessions)
	agentMenu.MustBind(",", AgentSet)
	agentMenu.MustBind("c", AgentCancel)
	agentMenu.MustBind("q", AgentStop)
	if err := space.BindSubmap("i", agentMenu); err != nil {
		panic(err)
	}
	if err := space.BindSubmap("w", win); err != nil {
		panic(err)
	}
	// Not Helix's: running commands and terminals.
	run := keys.New("Run")
	run.MustBind("x", PromptFor("run", "Run a shell command, its output streaming into a window below"))
	run.MustBind("r", RunAgain)
	run.MustBind("s", RunStop)
	run.MustBind("t", PromptFor("terminal", "Run a command in a terminal below"))
	run.MustBind("T", Terminal)
	run.MustBind("!", PromptFor("run-shell-command", "Run a shell command and show what it prints"))
	if err := space.BindSubmap("x", run); err != nil {
		panic(err)
	}
	space.MustBind("y", YankToClipboard)
	space.MustBind("Y", YankMainSelectionToClipboard)
	space.MustBind("p", PasteClipboardAfter)
	space.MustBind("P", PasteClipboardBefore)
	space.MustBind("R", ReplaceSelectionsWithClipboard)
	if err := normal.BindSubmap("space", space); err != nil {
		panic(err)
	}

	sel := keys.New("select")
	sel.Parent = normal
	sel.MustBind("v", NormalMode)
	sel.MustBind("n", ExtendSearchNext)
	sel.MustBind("N", ExtendSearchPrev)
	sel.MustBind("esc", NormalMode)

	insert := keys.New("insert")
	insert.MustBind("esc", NormalMode)
	insert.MustBind("backspace", DeleteCharBackward)
	insert.MustBind("enter", InsertNewline)
	insert.MustBind("tab", InsertTab)
	insert.MustBind("ctrl+r", InsertRegister)
	insert.MustBind("ctrl+x", Completion)
	// Not Helix's: ctrl+space completes too, as hang's user asked; in
	// normal mode it enters insert mode first.
	insert.MustBind("ctrl+space", Completion)
	normal.MustBind("ctrl+space", InsertCompletion)
	for _, b := range []struct {
		key string
		c   keys.Command
	}{
		{"ctrl+s", CommitUndoCheckpoint},
		{"ctrl+w", DeleteWordBackward}, {"alt+backspace", DeleteWordBackward},
		{"alt+d", DeleteWordForward}, {"alt+delete", DeleteWordForward},
		{"ctrl+u", KillToLineStart}, {"ctrl+k", KillToLineEnd},
		{"ctrl+h", DeleteCharBackward}, {"shift+backspace", DeleteCharBackward},
		{"ctrl+d", DeleteCharForward}, {"delete", DeleteCharForward},
		{"ctrl+j", InsertNewline}, {"shift+tab", InsertTabUnit},
		{"up", MoveVisualLineUp}, {"down", MoveVisualLineDown}, {"left", MoveCharLeft}, {"right", MoveCharRight},
		{"home", GotoLineStart}, {"end", GotoLineEndNewline},
	} {
		insert.MustBind(b.key, b.c)
	}
	insert.MustBind("pgup", PageUp)
	insert.MustBind("pgdown", PageDown)

	return []*Mode{
		{Name: "normal", Keys: normal, Motion: Select, Counts: true, RegisterKey: `"`},
		{Name: "select", Keys: sel, Motion: Extend, Counts: true, RegisterKey: `"`},
		{Name: "insert", Keys: insert, Insert: true, Cursor: Bar},
	}
}

// NewHelix returns an editor with the default preset, in normal mode.
func NewHelix(s string) *Editor { return New(s, HelixModes(), "normal") }

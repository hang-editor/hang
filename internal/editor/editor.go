// Package editor is hang's editing core: one document, its selections, modes
// and the commands keys run. It does no I/O, so every behavior can be tested
// by feeding it keys.
package editor

import (
	"fmt"
	"github.com/hang-editor/hang/internal/diff"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/text"
)

// MotionBehavior is what a mode does with the range a motion proposes.
//
// A motion says where. The mode says what that means.
type MotionBehavior int

const (
	// Select takes the motion's range as the new selection (Helix normal).
	Select MotionBehavior = iota
	// Extend moves the head and keeps the anchor (Helix select, Vim visual).
	Extend
	// Caret moves a one-grapheme cursor and selects nothing (Vim normal).
	Caret
	// Operate leaves the mode and runs its operator on what the motion
	// crossed (Vim operator-pending).
	Operate
)

// CursorShape is how the cursor of a mode is drawn.
type CursorShape int

const (
	Block CursorShape = iota
	Bar
	Underline
)

// Mode is a named set of keys and the rules they follow.
type Mode struct {
	Name string
	Keys *keys.Keymap
	// Motion decides what motions do.
	Motion MotionBehavior
	// Insert types keys that are bound nowhere.
	Insert bool
	// Counts lets digits form a count; RegisterKey chooses a register.
	Counts      bool
	RegisterKey string
	Cursor      CursorShape
}

type frame struct {
	mode *Mode
	// operator runs when a motion completes in an Operate mode.
	operator *Action
	opCtx    Ctx
}

// Editor holds one document and everything typing into it changes.
type Editor struct {
	// cmdKeys are the keys of the command being typed outside insert
	// mode, and inserting the keys of the insert going on, from the
	// command that entered it: . repeats the last one (repeat.go).
	cmdKeys, inserting []string
	folds              []Fold // closed folds, by position
	// breakpoints are on the lines starting at their pos, in order.
	breakpoints []breakpoint
	// foldRanges are a language server's foldable ranges; nil folds by
	// indentation.
	foldRanges []foldRange
	tabWidth   int    // columns between tab stops; 0 is DefaultTabWidth
	lineEnding string // the line break new lines get; "" is "\n"
	// Jumps is the jump list in use: the editor's own, or the one of the
	// window showing it. Doc names this editor's document in jumps; the
	// editor itself when nil.
	Jumps *JumpList
	Doc   any

	text    text.Rope
	sel     text.Selection
	history *text.History
	// view is the active view, views the selections of the others.
	view  int
	views map[int]text.Selection

	// indent is the indent unit, such as "\t" or four spaces.
	indent string
	// viewport is the window's lines [first, last+1), for g w; jumpLabels
	// are shown while it waits.
	viewport  [2]int
	wrapWidth int // soft wrap width for the visual line motions, 0 without
	// layoutSource gives the visual line motions their layouts.
	layoutSource LayoutSource
	// columns counts columns for the vertical motions.
	columns Columns
	// busy is the shell command running for the selections, during which
	// the text may not change.
	busy       string
	jumpLabels []JumpLabel
	// lastMotion repeats the last repeatable motion (alt+.).
	lastMotion func(e *Editor)
	// comments are the language's comment tokens.
	comments CommentTokens

	// diags are the language servers' diagnostics.
	diags []Diagnostic

	// hunks are the changes against git or the disk, set by the program.
	hunks []diff.Hunk

	// shared is what all buffers of a program have in common.
	shared *Shared

	modes map[string]*Mode
	stack []frame

	machine keys.Machine
	// awaiting receives the next key's text, for commands like f and r.
	awaiting func(arg string)
	// symbols are functions and types from the language server, in the
	// text of symbolsVersion.
	symbols        []SymbolSpan
	symbolsVersion int
	// expansions are the selections before each expand-selection, for
	// shrink-selection.
	expansions []text.Selection
	// awaitCancel runs when the awaited key types nothing, such as esc.
	awaitCancel func()
	// goals are the visual columns vertical motions aim for, per range.
	goals []int
	// restoreCursor moves the cursor back one grapheme when append mode ends.
	restoreCursor bool

	// pending collects changes until they are committed to the history as
	// one undo step: after each command outside insert mode, and when
	// insert mode ends.
	pending       *text.ChangeSet
	pendingBefore text.Selection
	pendingText   text.Rope

	effects []Effect
	prompt  *prompt

	// Path is the file's path, for the % register.
	Path string
	// version counts changes to the text, including undo and redo; log
	// keeps the latest changes, so results computed for an older version
	// can be moved through them.
	version int
	log     []text.ChangeSet

	// Message is the last status message, for the UI; IsError marks it as
	// an error.
	Message string
	IsError bool

	// ReadOnly refuses every change to the text, undo and redo included,
	// such as of an output pane; the program may lift it for its own.
	ReadOnly bool
}

// refused tells whether the text may not change, saying so.
func (e *Editor) refused() bool {
	switch {
	case e.ReadOnly:
		e.Message, e.IsError = "The buffer is read-only", true
	case e.busy != "":
		e.Message, e.IsError = e.busy+" is still running: esc stops it", true
	}
	return e.ReadOnly || e.busy != ""
}

// New returns an editor holding s, with the cursor on its first grapheme.
func New(s string, modes []*Mode, initial string) *Editor {
	return NewShared(s, modes, initial, NewSharedState())
}

// NewShared returns an editor for one buffer of several, which share
// registers, macros and the clipboard.
func NewShared(s string, modes []*Mode, initial string, shared *Shared) *Editor {
	e := &Editor{
		text:    text.NewRope(s),
		history: text.NewHistory(),
		shared:  shared,
		modes:   map[string]*Mode{},
		Jumps:   &JumpList{},
	}
	for _, m := range modes {
		e.modes[m.Name] = m
	}
	e.stack = []frame{{mode: e.modeNamed(initial)}}
	e.sel = text.Single(0, 0).EnsureInvariants(e.text)
	e.indent = DetectIndent(e.text)
	if e.indent == "" {
		e.indent = DefaultIndent
	}
	return e
}

func (e *Editor) modeNamed(name string) *Mode {
	m, ok := e.modes[name]
	if !ok {
		panic(fmt.Sprintf("editor: no mode named %q", name))
	}
	return m
}

// Text returns the document.
func (e *Editor) Text() text.Rope { return e.text }

// Selection returns the current selection.
func (e *Editor) Selection() text.Selection { return e.sel }

// Mode returns the active mode.
func (e *Editor) Mode() *Mode { return e.stack[len(e.stack)-1].mode }

// PendingKeys returns the keys of a partly typed sequence, for the UI.
func (e *Editor) PendingKeys() []string { return e.machine.Keys() }

// PendingSubmap returns the submap waiting for its next key, or nil.
func (e *Editor) PendingSubmap() *keys.Keymap { return e.machine.Pending() }

// SetSelection replaces the selection, keeping it on grapheme boundaries
// and at least one grapheme wide.
func (e *Editor) SetSelection(s text.Selection) {
	e.sel = s.EnsureInvariants(e.text)
}

// SetMode replaces the active mode.
func (e *Editor) SetMode(name string) {
	e.stack[len(e.stack)-1] = frame{mode: e.modeNamed(name)}
}

// ResetMode leaves every mode entered on top and makes name the only one.
func (e *Editor) ResetMode(name string) { e.stack = []frame{{mode: e.modeNamed(name)}} }

// Depth is how many modes are entered on top of the first.
func (e *Editor) Depth() int { return len(e.stack) - 1 }

// PushMode enters a mode on top of the current one; PopMode returns.
func (e *Editor) PushMode(name string) { e.stack = append(e.stack, frame{mode: e.modeNamed(name)}) }

// PushOperator enters an Operate mode that runs op on the next motion.
func (e *Editor) PushOperator(mode string, op *Action, c Ctx) {
	e.stack = append(e.stack, frame{mode: e.modeNamed(mode), operator: op, opCtx: c})
}

// LeaveMode returns from a mode a plugin entered.
var LeaveMode = &Action{Name: "leave-mode", Help: "Leave a plugin's mode", Run: func(e *Editor, c Ctx) { e.PopMode() }}

// PluginMode makes a mode for a plugin's keys: motions select as in
// normal mode, counts and registers work, and esc leaves it.
func PluginMode(name string) *Mode {
	k := keys.New(name)
	k.MustBind("esc", LeaveMode)
	return &Mode{Name: name, Keys: k, Motion: Select, Counts: true, RegisterKey: `"`}
}

// HasMode reports whether the editor knows a mode by that name.
func (e *Editor) HasMode(name string) bool {
	_, ok := e.modes[name]
	return ok
}

// PopMode leaves the top mode, unless it is the last one.
func (e *Editor) PopMode() {
	if len(e.stack) > 1 {
		e.stack = e.stack[:len(e.stack)-1]
	}
}

// Apply changes the document. sel is the selection afterwards, or nil to
// map the current one through the changes.
func (e *Editor) Apply(c text.ChangeSet, sel *text.Selection) {
	if c.IsEmpty() && sel == nil {
		return
	}
	if !c.IsEmpty() && e.refused() {
		return
	}
	e.beginChange()
	composed := e.pending.Compose(c)
	e.pending = &composed
	e.text = c.Apply(e.text)
	e.changed(c)
	if sel != nil {
		e.SetSelection(*sel)
	} else {
		e.SetSelection(e.sel.Map(c))
	}
}

// beginChange opens an undo step, remembering the selection to restore on
// undo. Apply opens one when needed; a command opens it earlier when the
// selection it changes first should be forgotten on undo.
func (e *Editor) beginChange() {
	if e.pending != nil {
		return
	}
	e.pendingBefore = e.sel
	e.pendingText = e.text
	empty := text.Identity(e.text.Len())
	e.pending = &empty
}

// Commit records the changes since the last commit as one undo step.
func (e *Editor) Commit() {
	if e.pending == nil {
		return
	}
	e.history.Commit(e.pendingText, *e.pending, e.pendingBefore, e.sel)
	e.pending = nil
}

// Undo steps back count revisions.
func (e *Editor) Undo(count int) {
	if e.refused() {
		return
	}
	e.Commit()
	for i := 0; i < max(count, 1); i++ {
		c, sel, ok := e.history.Undo()
		if !ok {
			e.Message = "Already at oldest change"
			return
		}
		e.text = c.Apply(e.text)
		e.changed(c)
		e.SetSelection(sel)
	}
}

// Earlier jumps back count revisions in the order they were made,
// across undo branches (Helix's earlier).
func (e *Editor) Earlier(count int) { e.travel(count, true) }

// Later jumps forward count revisions in the order they were made.
func (e *Editor) Later(count int) { e.travel(count, false) }

func (e *Editor) travel(count int, earlier bool) {
	if e.refused() {
		return
	}
	e.Commit()
	for i := 0; i < max(count, 1); i++ {
		var steps []text.Step
		var ok bool
		if earlier {
			steps, ok = e.history.Earlier(1)
		} else {
			steps, ok = e.history.Later(1)
		}
		if !e.applySteps(steps, ok, earlier) {
			return
		}
	}
}

// EarlierBy goes back to the text as it was the duration before the
// current revision was made, the revision made closest to then (Helix's
// :earlier 5m).
func (e *Editor) EarlierBy(d time.Duration) {
	if e.refused() {
		return
	}
	e.Commit()
	steps, ok := e.history.EarlierBy(d)
	e.applySteps(steps, ok, true)
}

// LaterBy goes forward to the revision made closest to the duration after
// the current one.
func (e *Editor) LaterBy(d time.Duration) {
	if e.refused() {
		return
	}
	e.Commit()
	steps, ok := e.history.LaterBy(d)
	e.applySteps(steps, ok, false)
}

// applySteps applies the steps of a jump through the history; false says
// there was nowhere to go.
func (e *Editor) applySteps(steps []text.Step, ok, earlier bool) bool {
	if !ok {
		if earlier {
			e.Message = "Already at oldest change"
		} else {
			e.Message = "Already at newest change"
		}
		return false
	}
	for _, s := range steps {
		e.text = s.Changes.Apply(e.text)
		e.changed(s.Changes)
		e.SetSelection(s.Selection)
	}
	return true
}

// Redo steps forward count revisions.
func (e *Editor) Redo(count int) {
	if e.refused() {
		return
	}
	e.Commit()
	for i := 0; i < max(count, 1); i++ {
		c, sel, ok := e.history.Redo()
		if !ok {
			e.Message = "Already at newest change"
			return
		}
		e.text = c.Apply(e.text)
		e.changed(c)
		e.SetSelection(sel)
	}
}

// Await makes the next key's text go to f instead of the keymap.
func (e *Editor) Await(f func(arg string)) { e.awaiting, e.awaitCancel = f, nil }

// AwaitOr is Await with cancel run when the next key types nothing.
func (e *Editor) AwaitOr(f func(arg string), cancel func()) { e.awaiting, e.awaitCancel = f, cancel }

// HandleKey processes one key press.
func (e *Editor) HandleKey(key string) {
	e.Message, e.IsError = "", false
	if r := e.shared.recording; r != nil && len(e.shared.replaying) == 0 && !e.shared.repeating {
		r.keys = append(r.keys, key)
	}
	defer e.recordInsert(key, e.Mode().Insert)()
	if e.prompt != nil {
		e.promptKey(key)
		e.afterCommand()
		return
	}
	if f := e.awaiting; f != nil {
		cancel := e.awaitCancel
		e.awaiting, e.awaitCancel = nil, nil
		if arg := keys.KeyText(key); arg != "" {
			f(arg)
		} else if cancel != nil {
			cancel()
		}
		e.afterCommand()
		return
	}
	if e.feed(key) {
		e.afterCommand()
	}
}

// feed resolves a key against the mode's keymap and runs what it finds.
// It reports false while more keys are needed.
func (e *Editor) feed(key string) bool {
	m := e.Mode()
	res := e.machine.Feed(m.Keys, key, keys.Options{Counts: m.Counts, RegisterKey: m.RegisterKey})
	if m.Insert && len(res.Keys) > 1 && (res.Outcome == keys.Unbound || res.Outcome == keys.Cancelled) {
		// A sequence of typed characters that went nowhere, as "j x" when
		// "j k" is bound: type what came before, then take the last key
		// on its own.
		if s, ok := typedText(res.Keys[:len(res.Keys)-1]); ok {
			e.InsertText(s)
			return e.feed(key)
		}
	}
	switch res.Outcome {
	case keys.Pending:
		return false
	case keys.Cancelled:
		if e.stack[len(e.stack)-1].operator != nil {
			e.PopMode()
		}
	case keys.Unbound:
		switch {
		case m.Insert && len(res.Keys) == 1:
			if s := keys.KeyText(key); s != "" {
				if r, n := utf8.DecodeRuneInString(s); n != len(s) || !e.typePair(r) {
					e.InsertText(s)
				}
			}
		case e.stack[len(e.stack)-1].operator != nil:
			e.PopMode()
		}
	case keys.Run:
		c := Ctx{Count: max(res.Count, 1), HasCount: res.Count > 0, Register: res.Register}
		e.run(res.Command, c)
	}
	return true
}

// typedText is the text keys type when each of them types something.
func typedText(ks []string) (string, bool) {
	var b strings.Builder
	for _, k := range ks {
		s := keys.KeyText(k)
		if s == "" {
			return "", false
		}
		b.WriteString(s)
	}
	return b.String(), true
}

// TypingPending reports whether insert mode waits on keys that type
// text, as "j" when "j k" is bound: FlushPending types them.
func (e *Editor) TypingPending() bool {
	_, ok := typedText(e.machine.Keys())
	return e.Mode().Insert && e.machine.Pending() != nil && ok
}

// FlushPending types the keys insert mode waits on, when they type
// text: the time to finish the sequence ran out.
func (e *Editor) FlushPending() {
	if !e.TypingPending() {
		return
	}
	s, _ := typedText(e.machine.Keys())
	e.machine.Reset()
	e.InsertText(s)
	e.afterCommand()
}

// HandleKeys processes a written key sequence, for tests and macros.
func (e *Editor) HandleKeys(seq string) {
	for _, k := range keys.Sequence(seq) {
		e.HandleKey(k)
	}
}

func (e *Editor) afterCommand() {
	e.revealSelection()
	if e.awaiting == nil && !e.Mode().Insert {
		e.Commit()
	}
}

func (e *Editor) run(cmd keys.Command, c Ctx) {
	switch cmd := cmd.(type) {
	case *Motion:
		if cmd.Jump && !(cmd == GotoLine && !c.HasCount) {
			e.PushJump()
		}
		if cmd.Arg {
			e.Await(func(arg string) { c.Arg = arg; e.applyMotion(cmd, c) })
			return
		}
		e.applyMotion(cmd, c)
	case *Action:
		if e.stack[len(e.stack)-1].operator != nil {
			// An action is no motion: it cancels a pending operator, as
			// "d x" does in Vim.
			e.PopMode()
			return
		}
		if cmd.Arg {
			e.Await(func(arg string) { c.Arg = arg; e.runAction(cmd, c) })
			return
		}
		if cmd.Jump {
			e.PushJump()
		}
		e.runAction(cmd, c)
	default:
		panic(fmt.Sprintf("editor: cannot run %T", cmd))
	}
}

func (e *Editor) runAction(a *Action, c Ctx) {
	e.goals = nil
	a.Run(e, c)
	if a.Repeatable {
		e.lastMotion = func(e *Editor) { e.goals = nil; a.Run(e, c) }
	}
}

// RepeatLastMotion repeats the last repeatable motion count times.
var RepeatLastMotion = &Action{Name: "repeat-last-motion", Help: "Repeat last motion", Run: func(e *Editor, c Ctx) {
	if m := e.lastMotion; m != nil {
		for i := 0; i < max(c.Count, 1); i++ {
			m(e)
		}
		e.lastMotion = m
	}
}}

// InsertText types s at the cursor of every range, as Helix's insert_char
// does: the selection is collapsed to cursors first, then s goes at each.
func (e *Editor) InsertText(s string) {
	t := e.text
	edits := make([]text.Edit, 0, len(e.sel.Ranges))
	for _, r := range e.sel.Ranges {
		pos := r.Cursor(t)
		edits = append(edits, text.Edit{From: pos, To: pos, Text: s})
	}
	e.Apply(text.NewChangeSet(t.Len(), mergeEdits(edits)), nil)
}

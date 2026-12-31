package editor

import (
	"errors"
	"fmt"
	"sort"

	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/text"
)

// Version counts changes to the text, including undo and redo. A result
// computed for one version is stale once it differs.
func (e *Editor) Version() int { return e.version }

// maxLog is how many changes ChangesSince can look back.
const maxLog = 256

func (e *Editor) changed(c text.ChangeSet) {
	e.mapViews(c)
	e.mapDiagnostics(c)
	e.mapFolds(c)
	e.mapBreakpoints(c)
	e.version++
	if len(e.log) == maxLog {
		e.log = append(e.log[:0:0], e.log[1:]...)
	}
	e.log = append(e.log, c)
}

// ChangesSince returns the changes from version to the current one,
// composed, or false if that version is too old to tell.
func (e *Editor) ChangesSince(version int) (text.ChangeSet, bool) {
	n := e.version - version
	if n < 0 || n > len(e.log) {
		return text.ChangeSet{}, false
	}
	cs := text.Identity(e.text.Len())
	if n == 0 {
		return cs, true
	}
	cs = e.log[len(e.log)-n]
	for _, c := range e.log[len(e.log)-n+1:] {
		cs = cs.Compose(c)
	}
	return cs, true
}

// FirstChangeSince is where the text first changed since version, the
// same before and after the changes, -1 when nothing changed; false when
// the version is too old. Text before it is as it was. Composing the
// changes is not needed for this: the earliest first change of any of
// them is it, or lies before it when a later change undoes an earlier
// one.
func (e *Editor) FirstChangeSince(version int) (int, bool) {
	n := e.version - version
	if n < 0 || n > len(e.log) {
		return 0, false
	}
	first := -1
	for _, c := range e.log[len(e.log)-n:] {
		if f := c.FirstChange(); f >= 0 && (first < 0 || f < first) {
			first = f
		}
	}
	return first, true
}

// Modes returns the modes by name.
func (e *Editor) Modes() map[string]*Mode { return e.modes }

// SetModes replaces the modes, as reloading the config does. The active mode
// stays if a mode of that name remains; otherwise the editor returns to
// initial. A partly typed key sequence is dropped.
func (e *Editor) SetModes(modes []*Mode, initial string) {
	e.modes = map[string]*Mode{}
	for _, m := range modes {
		e.modes[m.Name] = m
	}
	name := e.Mode().Name
	if _, ok := e.modes[name]; !ok {
		name = initial
	}
	e.stack = []frame{{mode: e.modeNamed(name)}}
	e.machine.Reset()
	e.awaiting = nil
}

// Execute runs a command as if its keys were pressed.
func (e *Editor) Execute(cmd keys.Command, c Ctx) {
	if c.Count < 1 {
		c.Count = 1
	}
	e.run(cmd, c)
	e.afterCommand()
}

// ExecuteWith runs cmd as Execute does, then gives the keys it waits for
// from answers, the text of each key, in order; those missing it waits
// for as usual. An answer that types nothing cancels as such a key does.
func (e *Editor) ExecuteWith(cmd keys.Command, c Ctx, answers []string) {
	e.Execute(cmd, c)
	for _, a := range answers {
		f, cancel := e.awaiting, e.awaitCancel
		if f == nil {
			return
		}
		e.awaiting, e.awaitCancel = nil, nil
		if a != "" {
			f(a)
		} else if cancel != nil {
			cancel()
		}
		e.afterCommand()
	}
}

// Takes is the number of keys cmd waits for after it runs: one for a
// command with Arg, two for surround-replace (the pair to replace, then
// the new one).
func Takes(cmd keys.Command) int {
	switch cmd := cmd.(type) {
	case *Motion:
		if cmd.Arg {
			return 1
		}
	case *Action:
		if cmd == SurroundReplace {
			return 2
		}
		if cmd.Arg {
			return 1
		}
	}
	return 0
}

// ApplyEdits applies edits made to the current text, such as a plugin's.
// They must be inside the document and must not overlap.
func (e *Editor) ApplyEdits(edits []text.Edit) error {
	edits = append([]text.Edit(nil), edits...)
	sort.SliceStable(edits, func(a, b int) bool { return edits[a].From < edits[b].From })
	n := e.text.Len()
	for i, ed := range edits {
		if ed.From < 0 || ed.From > ed.To || ed.To > n {
			return fmt.Errorf("edit %d..%d is outside the document (0..%d)", ed.From, ed.To, n)
		}
		if i > 0 && ed.From < edits[i-1].To {
			return fmt.Errorf("edits overlap at %d", ed.From)
		}
	}
	if len(edits) > 0 && e.refused() {
		return errors.New(e.Message) // read-only, or a shell command running
	}
	e.Apply(text.NewChangeSet(n, edits), nil)
	return nil
}

// SelectRanges replaces the selection with ranges inside the document; the
// first is primary.
func (e *Editor) SelectRanges(ranges []text.Range) error {
	if len(ranges) == 0 {
		return fmt.Errorf("a selection needs at least one range")
	}
	n := e.text.Len()
	for _, r := range ranges {
		if r.From() < 0 || r.To() > n {
			return fmt.Errorf("range %d..%d is outside the document (0..%d)", r.Anchor, r.Head, n)
		}
	}
	primary := ranges[0]
	sel := text.Selection{Ranges: append([]text.Range(nil), ranges...)}
	sel.Ranges = sortedRanges(sel.Ranges)
	for i, r := range sel.Ranges {
		if r == primary {
			sel.Primary = i
			break
		}
	}
	e.SetSelection(sel.Normalize())
	return nil
}

func sortedRanges(rs []text.Range) []text.Range {
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].From() < rs[b].From() })
	return rs
}

// CommandByName returns a built-in command by its name, as configs name it.
func CommandByName(name string) (keys.Command, bool) {
	c, ok := commandsByName[name]
	return c, ok
}

// CommandNames lists the built-in commands' names.
func CommandNames() []string {
	names := make([]string, 0, len(commandsByName))
	for n := range commandsByName {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

var commandsByName = func() map[string]keys.Command {
	m := map[string]keys.Command{}
	for _, c := range builtinCommands() {
		switch c := c.(type) {
		case *Motion:
			m[c.Name] = c
		case *Action:
			m[c.Name] = c
		}
	}
	return m
}()

func builtinCommands() []keys.Command {
	return []keys.Command{
		MoveCharLeft, MoveCharRight, MoveLineDown, MoveLineUp, MoveVisualLineDown, MoveVisualLineUp,
		MoveNextWordStart, MovePrevWordStart, MoveNextWordEnd,
		MoveNextLongWordStart, MovePrevLongWordStart, MoveNextLongWordEnd,
		FindTillChar, FindNextChar, TillPrevChar, FindPrevChar,
		GotoLineStart, GotoLineEnd, GotoFirstNonWhitespace, GotoFileStart, GotoLastLine, GotoLine,
		JumpBackward, JumpForward, SaveSelection, CopySelectionOnNextLine, CopySelectionOnPrevLine,
		NormalMode, SelectMode, InsertMode, AppendMode, InsertAtLineStart, InsertAtLineEnd,
		OpenBelow, OpenAbove, DeleteSelection, ChangeSelection, Yank, PasteAfter, PasteBefore,
		UndoAction, RedoAction, Earlier, Later, ToggleComments, ToggleLineComments, ToggleBlockComments, ShellPipe, ShellPipeTo, ShellInsertOutput, ShellAppendOutput, ShellKeepPipe, RepeatLastMotion, GotoFileHSplit, GotoFileVSplit, SuspendAction, FilePickerInCurrentDirectory, JumplistPicker, LastPicker, CommandPalette, GlobalSearch, ChangedFilePicker, RecentFilePicker, ToggleBreakpoint, DapLaunch, DapContinue, DapPause, DapNext, DapStepIn, DapStepOut, DapTerminate, DapVariables, DapFrames, DapEval, DapRestart, DapThreads, DapBreakpoints, DapTest, IncomingCalls, OutgoingCalls, Supertypes, Subtypes, RunPrompt, RunAgain, RunStop, Terminal, TerminalPrompt, ShellPrompt, AgentPrompt, AgentPromptSelection, AgentShow, AgentPick, AgentMode, AgentCommands, AgentSessions, AgentSet, AgentCancel, AgentStop, EditBreakpointCondition, EditBreakpointLog, GotoLastAccessedFile, GotoLastModifiedFile, GotoWord, FileExplorer, FileExplorerInCurrentBuffer, FileTree, ExtendLineBelow, ExtendLineAbove, InsertCompletion, CollapseSelection, FlipSelections,
		KeepPrimarySelection, SelectAll, SwitchCase, Replace,
		DeleteCharBackward, InsertNewline, InsertTab, CommandMode,
		Search, RSearch, SearchNext, SearchPrev, ExtendSearchNext, ExtendSearchPrev,
		SearchSelection, SearchSelectionWordBounds, SelectRegex, SplitSelection, SplitSelectionOnNewline,
		RecordMacro, ReplayMacro, RepeatLastInsert, ReplaceWithYanked, ReplaceSelectionsWithClipboard, YankToClipboard,
		YankMainSelectionToClipboard, PasteClipboardAfter, PasteClipboardBefore, InsertRegister,
		GotoNextBuffer, GotoPreviousBuffer, FilePicker, BufferPicker,
		IndentLines, UnindentLines,
		VSplit, HSplit, RotateView, WClose, WOnly, JumpViewLeft, JumpViewDown, JumpViewUp, JumpViewRight,
		GotoColumn, GotoLastModification, GotoNextParagraph, GotoPrevParagraph, Increment, Decrement,
		DeleteCharForward, DeleteWordBackward, DeleteWordForward, KillToLineStart, KillToLineEnd, InsertTabUnit,
		CommitUndoCheckpoint, GotoLineEndNewline, AddNewlineAbove, AddNewlineBelow, KeepSelections, RemoveSelections,
		JoinSelections, JoinSelectionsSpace, RemovePrimarySelection, AlignSelections, TrimSelections,
		RotateSelectionsBackward, RotateSelectionsForward, RotateSelectionContentsBackward, RotateSelectionContentsForward,
		EnsureSelectionsForward, MergeSelections, MergeConsecutiveSelections, ExtendToLineBounds, ShrinkToLineBounds,
		SwitchToLowercase, SwitchToUppercase, DeleteSelectionNoYank, ChangeSelectionNoYank,
		PageUp, PageDown, HalfPageUp, HalfPageDown, PageCursorUp, PageCursorDown, PageCursorHalfUp, PageCursorHalfDown,
		ScrollUp, ScrollDown, GotoWindowTop, GotoWindowCenter, GotoWindowBottom, AlignViewTop, AlignViewCenter, AlignViewBottom, AlignViewMiddle, ToggleFold, OpenAllFolds, CloseAllFolds,
		SwapViewLeft, SwapViewDown, SwapViewUp, SwapViewRight, TransposeView,
		GrowViewWidth, ShrinkViewWidth, GrowViewHeight, ShrinkViewHeight, EqualizeViews, LeaveMode, HSplitNew, VSplitNew,
		GotoDefinition, GotoDeclaration, GotoTypeDefinition, GotoImplementation, GotoReference, Hover, SelectReferences, CodeLens, GotoFile, MatchBrackets, SelectTextobjectInner, SelectTextobjectAround, SurroundAdd, SurroundReplace, SurroundDelete, ExpandSelection, ShrinkSelection, GotoNextFunction, GotoPrevFunction, GotoNextClass, GotoPrevClass, GotoNextTest, GotoPrevTest, SelectNextSibling, SelectPrevSibling, Completion, FormatSelections, RenameSymbol, CodeAction,
		SymbolPicker, WorkspaceSymbolPicker, DiagnosticsPicker, WorkspaceDiagnosticsPicker,
		GotoNextDiag, GotoPrevDiag, GotoFirstDiag, GotoLastDiag,
		GotoNextChange, GotoPrevChange, GotoFirstChange, GotoLastChange,
	}
}

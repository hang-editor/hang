package editor

import (
	"errors"
	"sort"
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// SortSelections sorts the selections' texts and puts them back in
// order, as Helix's :sort; it needs more than one selection.
func (e *Editor) SortSelections(reverse, insensitive bool) error {
	if e.sel.Len() == 1 {
		return errors.New("Sorting requires multiple selections. Hint: split selection first")
	}
	frags := e.sel.Fragments(e.text)
	key := func(s string) string {
		if insensitive {
			return strings.ToLower(s)
		}
		return s
	}
	sort.SliceStable(frags, func(i, j int) bool {
		if reverse {
			return key(frags[i]) > key(frags[j])
		}
		return key(frags[i]) < key(frags[j])
	})
	edits := make([]text.Edit, len(frags))
	for i, r := range e.sel.Ranges {
		edits[i] = text.Edit{From: r.From(), To: r.To(), Text: frags[i]}
	}
	e.Apply(text.NewChangeSet(e.text.Len(), edits), nil)
	e.Commit()
	return nil
}

// InsertAtHeads inserts s at every selection's head, as Helix's
// Transaction::insert (used by :read).
func (e *Editor) InsertAtHeads(s string) {
	edits := make([]text.Edit, 0, e.sel.Len())
	for _, r := range e.sel.Ranges {
		if n := len(edits); n > 0 && edits[n-1].From == r.Head {
			continue
		}
		edits = append(edits, text.Edit{From: r.Head, To: r.Head, Text: s})
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].From < edits[j].From })
	e.Apply(text.NewChangeSet(e.text.Len(), edits), nil)
	e.Commit()
}

// RunShell runs cmd as the shell keys do: kind is "pipe", "pipe-to",
// "insert-output" or "append-output".
func (e *Editor) RunShell(cmd, kind string) {
	b := map[string]shellBehavior{"pipe": shellReplace, "pipe-to": shellIgnore, "insert-output": shellInsert, "append-output": shellAppend}[kind]
	e.runShell(cmd, b)
}

// Shell runs a command in the shell without input, for :sh.
func (e *Editor) Shell(cmd string) (string, error) { return e.shell()(cmd, nil) }

// ClearRegisters empties every register; ClearRegister one, reporting
// whether it held anything.
func (e *Editor) ClearRegisters() { e.shared.registers = map[string][]string{} }

func (e *Editor) ClearRegister(name string) bool {
	_, ok := e.shared.registers[name]
	delete(e.shared.registers, name)
	return ok
}

// YankJoined stores the selections joined by sep in a register, as one
// value.
func (e *Editor) YankJoined(reg, sep string) {
	e.SetRegister(reg, []string{strings.Join(e.sel.Fragments(e.text), sep)})
}

// PasteRegister pastes a register "after", "before" or in place of the
// selections ("replace").
func (e *Editor) PasteRegister(reg, how string) {
	switch how {
	case "after":
		e.pasteFrom(reg, pasteAfter, 1)
	case "before":
		e.pasteFrom(reg, pasteBefore, 1)
	default:
		e.replaceWith(reg, 1)
	}
	e.Commit()
}

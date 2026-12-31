package editor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/text"
)

// Special registers, as in Helix.
const (
	DefaultRegister   = `"`
	MacroRegister     = "@"
	BlackHoleRegister = "_"
	ClipboardRegister = "+"
	PrimaryRegister   = "*" // the primary selection on X11 and Wayland
	IndexRegister     = "#" // the selections' numbers, from 1
	SelectionRegister = "." // the selected text
	PathRegister      = "%" // the file's path
)

// Clipboard is the system clipboard, which the program provides. primary
// chooses the primary selection instead, where there is one.
type Clipboard interface {
	Read(primary bool) (string, error)
	Write(primary bool, s string) error
}

// Shared is what the buffers of one program have in common: registers,
// the macro being recorded, and the system clipboard.
type Shared struct {
	registers map[string][]string
	recording *macro
	replaying map[string]bool
	// lastInsert is the keys of the last insert, from the command that
	// entered insert mode; repeating is set while . replays them.
	lastInsert []string
	repeating  bool
	// Clipboard is the system clipboard; without one, + and * are ordinary
	// registers.
	Clipboard Clipboard
	// Shell runs the shell commands; without one they fail.
	Shell ShellFunc
	// ShellInBackground has the shell commands emitted as ShellRun
	// effects, for the program to run, instead of run at once.
	ShellInBackground bool
	// Complete lists completions for a prompt's input: the rune offset
	// they replace from and the candidates. nil completes nothing.
	Complete func(label, input string) (start int, items []string)
	// AutoPairs makes typing an opener type its closer (autopairs.go).
	AutoPairs bool
	// ReplayKey handles a key of a macro being replayed, so the program
	// carries out each key's effects before the next key; nil hands the
	// keys to the replaying editor.
	ReplayKey func(key string)
	// history is what each prompt submitted, by label, oldest first.
	history map[string][]string
}

// NewSharedState returns empty shared state.
func NewSharedState() *Shared {
	return &Shared{registers: map[string][]string{}, replaying: map[string]bool{}, history: map[string][]string{}}
}

// Shared returns the state this editor shares with other buffers.
func (e *Editor) Shared() *Shared { return e.shared }

// Register returns the values a register holds.
func (e *Editor) Register(name string) []string {
	switch name {
	case BlackHoleRegister:
		return nil
	case IndexRegister:
		out := make([]string, e.sel.Len())
		for i := range out {
			out[i] = strconv.Itoa(i + 1)
		}
		return out
	case SelectionRegister:
		return e.sel.Fragments(e.text)
	case PathRegister:
		if e.Path == "" {
			return nil
		}
		return []string{e.Path}
	case ClipboardRegister, PrimaryRegister:
		if e.shared.Clipboard != nil {
			s, err := e.shared.Clipboard.Read(name == PrimaryRegister)
			if err != nil {
				e.Fail("clipboard: " + err.Error())
				return nil
			}
			// Yanking several selections puts them on the clipboard joined
			// by line breaks; reading back what was written gives them back
			// as several values.
			if last := e.shared.registers[name]; strings.Join(last, "\n") == s {
				return last
			}
			return []string{s}
		}
	}
	return e.shared.registers[name]
}

// SetRegister stores values in a register. The black hole and the
// read-only registers (#, ., %) ignore them.
func (e *Editor) SetRegister(name string, values []string) {
	switch name {
	case BlackHoleRegister, IndexRegister, SelectionRegister, PathRegister:
		return
	case ClipboardRegister, PrimaryRegister:
		if e.shared.Clipboard != nil {
			if err := e.shared.Clipboard.Write(name == PrimaryRegister, strings.Join(values, "\n")); err != nil {
				e.Fail("clipboard: " + err.Error())
			}
		}
	}
	e.shared.registers[name] = values
}

func registerOr(c Ctx, def string) string {
	if c.Register == "" {
		return def
	}
	return c.Register
}

// macro is a recording in progress.
type macro struct {
	register string
	keys     []string
}

var (
	RecordMacro = &Action{Name: "record-macro", Help: "Record macro", Run: func(e *Editor, c Ctx) {
		if m := e.shared.recording; m != nil {
			e.shared.recording = nil
			k := m.keys[:max(len(m.keys)-1, 0)] // drop the key that stopped the recording
			e.SetRegister(m.register, []string{keys.FormatMacro(k)})
			e.Message = fmt.Sprintf("Recorded to register [%s]", m.register)
			return
		}
		reg := registerOr(c, MacroRegister)
		e.shared.recording = &macro{register: reg}
		e.Message = fmt.Sprintf("Recording to register [%s]", reg)
	}}
	ReplayMacro = &Action{Name: "replay-macro", Help: "Replay macro", Run: func(e *Editor, c Ctx) {
		reg := registerOr(c, MacroRegister)
		if e.shared.replaying[reg] {
			e.Fail(fmt.Sprintf("Cannot replay from register [%s] because already replaying from same register", reg))
			return
		}
		values := e.Register(reg)
		if len(values) != 1 {
			e.Fail(fmt.Sprintf("Register [%s] empty", reg))
			return
		}
		ks, err := keys.ParseMacro(values[0])
		if err != nil {
			e.Fail("Invalid macro: " + err.Error())
			return
		}
		e.shared.replaying[reg] = true
		defer delete(e.shared.replaying, reg)
		for i := 0; i < c.Count; i++ {
			for _, k := range ks {
				if f := e.shared.ReplayKey; f != nil {
					f(k)
				} else {
					e.HandleKey(k)
				}
			}
		}
	}}

	ReplaceWithYanked = &Action{Name: "replace-with-yanked", Help: "Replace with yanked text", Run: func(e *Editor, c Ctx) {
		e.replaceWith(registerOr(c, DefaultRegister), c.Count)
		e.exitSelectMode()
	}}
	ReplaceSelectionsWithClipboard = &Action{Name: "clipboard-paste-replace", Help: "Replace selections by clipboard content", Run: func(e *Editor, c Ctx) {
		e.replaceWith(ClipboardRegister, c.Count)
		e.exitSelectMode()
	}}
	YankToClipboard = &Action{Name: "clipboard-yank", Help: "Yank selections to clipboard", Run: func(e *Editor, c Ctx) {
		e.SetRegister(ClipboardRegister, e.sel.Fragments(e.text))
		e.exitSelectMode()
	}}
	YankMainSelectionToClipboard = &Action{Name: "yank-main-selection-to-clipboard", Help: "Yank main selection to clipboard", Run: func(e *Editor, c Ctx) {
		e.SetRegister(ClipboardRegister, []string{e.sel.PrimaryRange().Fragment(e.text)})
		e.exitSelectMode()
	}}
	PasteClipboardAfter  = &Action{Name: "clipboard-paste-after", Help: "Paste clipboard after selections", Run: func(e *Editor, c Ctx) { e.pasteFrom(ClipboardRegister, pasteAfter, c.Count) }}
	PasteClipboardBefore = &Action{Name: "clipboard-paste-before", Help: "Paste clipboard before selections", Run: func(e *Editor, c Ctx) { e.pasteFrom(ClipboardRegister, pasteBefore, c.Count) }}
	InsertRegister       = &Action{Name: "insert-register", Help: "Insert register", Arg: true, Run: func(e *Editor, c Ctx) {
		e.pasteFrom(c.Arg, pasteCursor, c.Count)
	}}
)

// pasted is what pasting a register inserts: its values, with this
// buffer's line break, as the clipboard and other buffers may have others.
func (e *Editor) pasted(reg string) []string {
	values := e.Register(reg)
	if e.LineEnding() != "\r\n" {
		return values
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = e.WithLineEnding(v)
	}
	return out
}

// replaceWith replaces every selection with a register's values.
func (e *Editor) replaceWith(reg string, count int) {
	values := e.pasted(reg)
	if len(values) == 0 {
		return
	}
	edits := make([]text.Edit, 0, e.sel.Len())
	for i, r := range e.sel.Ranges {
		if r.IsEmpty() {
			continue
		}
		v := strings.Repeat(values[min(i, len(values)-1)], count)
		edits = append(edits, text.Edit{From: r.From(), To: r.To(), Text: v})
	}
	e.Apply(text.NewChangeSet(e.text.Len(), edits), nil)
}

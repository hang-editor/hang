package editor

import (
	"unicode"

	"github.com/hang-editor/hang/internal/keys"
)

// prompt is a line of input a command asked for, such as a search pattern.
// It lives in the editor, so macros can replay typing into it.
type prompt struct {
	label  string
	input  []rune
	cursor int // in runes
	submit func(e *Editor, input string)

	// history is the index into the label's history while browsing it,
	// and draft the input from before.
	history int
	draft   []rune
	// The completions of the input, the one tab chose (-1: none) and the
	// offset they replace from.
	items     []string
	selected  int
	itemStart int
	// register is true after ctrl+r, waiting for a register's name.
	register bool
}

// maxHistory is how many lines a prompt's history keeps.
const maxHistory = 100

// CommandLine asks the program to run a line typed after ":".
type CommandLine struct{ Line string }

// RunCommand asks the program to run a command with its arguments, one
// per field the command declares: what keys bound to a command value do.
type RunCommand struct {
	Name string
	Args []string
	// Ctx is the count and register the keys gave.
	Ctx Ctx
	// Asked are the fields asked for already, which stay as answered.
	Asked map[int]bool
}

// OpenPrompt asks for a line of input. submit runs with it on enter;
// nothing runs if the prompt is cancelled.
func (e *Editor) OpenPrompt(label string, submit func(e *Editor, input string)) {
	e.OpenPromptWith(label, "", submit)
}

// OpenPromptWith asks for a line of input that starts as input.
func (e *Editor) OpenPromptWith(label, input string, submit func(e *Editor, input string)) {
	in := []rune(input)
	e.prompt = &prompt{label: label, input: in, cursor: len(in), submit: submit,
		history: len(e.shared.history[label]), selected: -1}
	e.completePrompt()
}

// Prompt returns the open prompt's label and input.
func (e *Editor) Prompt() (label, input string, open bool) {
	if e.prompt == nil {
		return "", "", false
	}
	return e.prompt.label, string(e.prompt.input), true
}

// PromptCursor is the open prompt's cursor, in runes of its input.
func (e *Editor) PromptCursor() int {
	if e.prompt == nil {
		return 0
	}
	return e.prompt.cursor
}

// PromptCompletions are the open prompt's completions and the one tab
// chose, -1 for none.
func (e *Editor) PromptCompletions() ([]string, int) {
	if e.prompt == nil {
		return nil, -1
	}
	return e.prompt.items, e.prompt.selected
}

// PromptHistory is what a prompt submitted before, oldest first.
func (e *Editor) PromptHistory(label string) []string { return e.shared.history[label] }

// PromptInsert adds pasted text to the open prompt, as one line.
func (e *Editor) PromptInsert(s string) {
	if e.prompt == nil {
		return
	}
	rs := []rune(s)
	for i, r := range rs {
		if r == '\n' || r == '\r' {
			rs[i] = ' '
		}
	}
	e.prompt.insert(rs)
	e.completePrompt()
}

func (p *prompt) insert(rs []rune) {
	p.input = append(p.input[:p.cursor], append(rs, p.input[p.cursor:]...)...)
	p.cursor += len(rs)
}

// cut removes the input from i to j.
func (p *prompt) cut(i, j int) {
	p.input = append(p.input[:i], p.input[j:]...)
	p.cursor = i
}

func (p *prompt) set(rs []rune) {
	p.input = append([]rune(nil), rs...)
	p.cursor = len(p.input)
}

// wordLeft and wordRight find the start of the word before the cursor
// and the end of the one after it.
func (p *prompt) wordLeft() int {
	i := p.cursor
	for i > 0 && unicode.IsSpace(p.input[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(p.input[i-1]) {
		i--
	}
	return i
}

func (p *prompt) wordRight() int {
	i := p.cursor
	for i < len(p.input) && unicode.IsSpace(p.input[i]) {
		i++
	}
	for i < len(p.input) && !unicode.IsSpace(p.input[i]) {
		i++
	}
	return i
}

// completePrompt asks for the completions of the input as it is now.
func (e *Editor) completePrompt() {
	p := e.prompt
	p.items, p.selected = nil, -1
	if e.shared.Complete != nil && p.cursor == len(p.input) {
		p.itemStart, p.items = e.shared.Complete(p.label, string(p.input))
	}
}

// cycle fills in the next (d = 1) or previous (d = -1) completion,
// wrapping around and keeping the list.
func (e *Editor) cycle(d int) {
	p := e.prompt
	n := len(p.items)
	if n == 0 {
		return
	}
	switch {
	case p.selected < 0 && d > 0:
		p.selected = 0
	case p.selected < 0:
		p.selected = n - 1
	default:
		p.selected = (p.selected + d + n) % n
	}
	start := min(p.itemStart, len(p.input))
	p.set(append(append([]rune(nil), p.input[:start]...), []rune(p.items[p.selected])...))
}

// remember adds a submitted line to a prompt's history.
func (e *Editor) remember(label, line string) {
	if line == "" {
		return
	}
	h := e.shared.history[label]
	if n := len(h); n > 0 && h[n-1] == line {
		return
	}
	h = append(h, line)
	if len(h) > maxHistory {
		h = h[len(h)-maxHistory:]
	}
	e.shared.history[label] = h
}

func (e *Editor) promptKey(k string) {
	p := e.prompt
	if p.register {
		p.register = false
		if s := keys.KeyText(k); s != "" {
			if v := e.Register(s); len(v) > 0 {
				p.insert([]rune(v[0]))
			}
		}
		e.completePrompt()
		return
	}
	switch k {
	case "esc", "ctrl+c":
		e.prompt = nil
		return
	case "enter":
		e.prompt = nil
		e.remember(p.label, string(p.input))
		p.submit(e, string(p.input))
		return
	case "tab":
		e.cycle(1)
		return
	case "shift+tab":
		e.cycle(-1)
		return
	case "up", "ctrl+p", "down", "ctrl+n":
		h := e.shared.history[p.label]
		if p.history == len(h) {
			p.draft = append([]rune(nil), p.input...)
		}
		if k == "up" || k == "ctrl+p" {
			p.history = max(p.history-1, 0)
		} else {
			p.history = min(p.history+1, len(h))
		}
		if p.history == len(h) {
			p.set(p.draft)
		} else if len(h) > 0 {
			p.set([]rune(h[p.history]))
		}
	case "left", "ctrl+b":
		p.cursor = max(p.cursor-1, 0)
		p.items = nil
		return
	case "right", "ctrl+f":
		p.cursor = min(p.cursor+1, len(p.input))
	case "home", "ctrl+a":
		p.cursor = 0
		p.items = nil
		return
	case "end", "ctrl+e":
		p.cursor = len(p.input)
	case "alt+b":
		p.cursor = p.wordLeft()
		p.items = nil
		return
	case "alt+f":
		p.cursor = p.wordRight()
	case "backspace":
		if len(p.input) == 0 {
			e.prompt = nil
			return
		}
		if p.cursor > 0 {
			p.cut(p.cursor-1, p.cursor)
		}
	case "delete", "ctrl+d":
		if p.cursor < len(p.input) {
			p.input = append(p.input[:p.cursor], p.input[p.cursor+1:]...)
		}
	case "ctrl+w", "alt+backspace":
		p.cut(p.wordLeft(), p.cursor)
	case "alt+d", "alt+delete":
		end := p.wordRight()
		p.input = append(p.input[:p.cursor], p.input[end:]...)
	case "ctrl+u":
		p.cut(0, p.cursor)
	case "ctrl+k":
		p.input = p.input[:p.cursor]
	case "ctrl+r":
		p.register = true
		return
	default:
		if s := keys.KeyText(k); s != "" && s != "\n" {
			p.insert([]rune(s))
		}
	}
	e.completePrompt()
}

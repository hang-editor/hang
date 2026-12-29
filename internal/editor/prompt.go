package editor

import "code.knabel.dev/zirric-lang/hang/internal/keys"

// prompt is a line of input a command asked for, such as a search pattern.
// It lives in the editor, so macros can replay typing into it.
type prompt struct {
	label  string
	input  []rune
	submit func(e *Editor, input string)
}

// CommandLine asks the program to run a line typed after ":".
type CommandLine struct{ Line string }

// OpenPrompt asks for a line of input. submit runs with it on enter;
// nothing runs if the prompt is cancelled.
func (e *Editor) OpenPrompt(label string, submit func(e *Editor, input string)) {
	e.prompt = &prompt{label: label, submit: submit}
}

// OpenPromptWith asks for a line of input that starts as input.
func (e *Editor) OpenPromptWith(label, input string, submit func(e *Editor, input string)) {
	e.prompt = &prompt{label: label, input: []rune(input), submit: submit}
}

// Prompt returns the open prompt's label and input.
func (e *Editor) Prompt() (label, input string, open bool) {
	if e.prompt == nil {
		return "", "", false
	}
	return e.prompt.label, string(e.prompt.input), true
}

// PromptInsert adds pasted text to the open prompt, as one line.
func (e *Editor) PromptInsert(s string) {
	if e.prompt == nil {
		return
	}
	for _, r := range s {
		if r == '\n' || r == '\r' {
			r = ' '
		}
		e.prompt.input = append(e.prompt.input, r)
	}
}

func (e *Editor) promptKey(k string) {
	p := e.prompt
	switch k {
	case "esc", "ctrl+c":
		e.prompt = nil
	case "enter":
		e.prompt = nil
		p.submit(e, string(p.input))
	case "backspace":
		if len(p.input) == 0 {
			e.prompt = nil
		} else {
			p.input = p.input[:len(p.input)-1]
		}
	case "ctrl+u":
		p.input = nil
	default:
		if s := keys.KeyText(k); s != "" && s != "\n" {
			p.input = append(p.input, []rune(s)...)
		}
	}
}

package editor

import (
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// SymbolSpan is a function or type from the language server, for the
// f and t text objects and jumps.
type SymbolSpan struct {
	// Kind is "function" or "type".
	Kind string
	// Name is the symbol's name, which tells tests from other functions.
	Name string
	// From and To span the whole symbol; NameEnd is where its name ends.
	From, To, NameEnd int
}

// SetSymbols replaces the symbols, which are positions in the text of
// version; they follow edits made since.
func (e *Editor) SetSymbols(version int, spans []SymbolSpan) {
	e.symbols, e.symbolsVersion = spans, version
}

// Symbols returns the symbols mapped to the current text.
func (e *Editor) Symbols() []SymbolSpan {
	if e.symbolsVersion == e.version {
		return e.symbols
	}
	cs, ok := e.ChangesSince(e.symbolsVersion)
	if !ok {
		e.symbols = nil
		e.symbolsVersion = e.version
		return nil
	}
	out := make([]SymbolSpan, 0, len(e.symbols))
	for _, s := range e.symbols {
		m := SymbolSpan{Kind: s.Kind, Name: s.Name, From: cs.MapPos(s.From, text.After), To: cs.MapPos(s.To, text.Before),
			NameEnd: cs.MapPos(s.NameEnd, text.Before)}
		if m.From < m.To {
			out = append(out, m)
		}
	}
	e.symbols, e.symbolsVersion = out, e.version
	return out
}

// isTest tells a test from other symbols, by its name, as the languages
// name them: Go's TestX, BenchmarkX, FuzzX and ExampleX, Python's and
// others' test_x and testX, and the callbacks of JavaScript's test, it
// and describe, which servers name after the call.
func (s SymbolSpan) isTest() bool {
	if s.Kind != "function" {
		return false
	}
	for _, p := range []string{"Test", "test", "Benchmark", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(s.Name, p); ok {
			// TestX, test_x, testX; not "tests" or "Testament".
			if rest == "" || rest[0] == '_' || rest[0] == '(' || rest[0] >= 'A' && rest[0] <= 'Z' {
				return true
			}
		}
	}
	for _, p := range []string{"it(", "describe(", "it.", "describe."} {
		if strings.HasPrefix(s.Name, p) {
			return true
		}
	}
	return false
}

// is reports whether a symbol is of kind: "function", "type" or "test".
func (s SymbolSpan) is(kind string) bool {
	if kind == "test" {
		return s.isTest()
	}
	return s.Kind == kind
}

// symbolObject selects the smallest symbol of kind around the cursor:
// whole, or inside its body, the first bracket pair after its name, else
// its lines after the first.
func (e *Editor) symbolObject(r text.Range, kind string, around bool) text.Range {
	t := e.text
	cur := r.Cursor(t)
	var best *SymbolSpan
	for _, s := range e.Symbols() {
		if s.is(kind) && s.From <= cur && cur < s.To && (best == nil || s.To-s.From < best.To-best.From) {
			s := s
			best = &s
		}
	}
	if best == nil {
		return r
	}
	if around {
		return text.Range{Anchor: best.From, Head: best.To}
	}
	for p := max(best.NameEnd, best.From); p < best.To; {
		c, n := t.RuneAt(p)
		if c == '{' {
			if end, ok := matchBracket(t, p); ok && end < best.To {
				return text.Range{Anchor: p + n, Head: end}
			}
			break
		}
		p += n
	}
	line := t.ByteToLine(best.From)
	if start := t.LineStart(line + 1); start < best.To {
		return text.Range{Anchor: start, Head: best.To}
	}
	return text.Range{Anchor: best.From, Head: best.To}
}

// symbolJump is Helix's goto_next_function and friends: it selects the
// count-th symbol of kind starting after (or before) the selection.
func symbolJump(name, help, kind string, forward bool) *Action {
	return &Action{Name: name, Help: help, Jump: true, Repeatable: true, Run: func(e *Editor, c Ctx) {
		t := e.text
		spans := e.Symbols()
		extend := e.Mode().Name == "select"
		e.SetSelection(e.sel.Transform(func(r text.Range) text.Range {
			at := r.From()
			if forward {
				at = r.Cursor(t)
			}
			var found *SymbolSpan
			for n := 0; n < c.Count; n++ {
				var next *SymbolSpan
				for _, s := range spans {
					if !s.is(kind) {
						continue
					}
					if forward && s.From > at && (next == nil || s.From < next.From) ||
						!forward && s.From < at && (next == nil || s.From > next.From) {
						s := s
						next = &s
					}
				}
				if next == nil {
					break
				}
				found, at = next, next.From
			}
			if found == nil {
				return r
			}
			nr := text.Range{Anchor: found.From, Head: found.To}
			if !forward {
				nr = text.Range{Anchor: found.To, Head: found.From}
			}
			if extend {
				return text.Range{Anchor: r.Anchor, Head: nr.Head}
			}
			return nr
		}))
	}}
}

var (
	GotoNextFunction = symbolJump("goto_next_function", "Goto next function", "function", true)
	GotoPrevFunction = symbolJump("goto_prev_function", "Goto previous function", "function", false)
	GotoNextClass    = symbolJump("goto_next_class", "Goto next type definition", "type", true)
	GotoPrevClass    = symbolJump("goto_prev_class", "Goto previous type definition", "type", false)
	GotoNextTest     = symbolJump("goto_next_test", "Goto next test", "test", true)
	GotoPrevTest     = symbolJump("goto_prev_test", "Goto previous test", "test", false)
)

// TestAt names the innermost test function around pos, from the
// document symbols.
func (e *Editor) TestAt(pos int) (string, bool) {
	name, size := "", -1
	for _, s := range e.Symbols() {
		if s.isTest() && s.From <= pos && pos < s.To && (size < 0 || s.To-s.From < size) {
			name, size = s.Name, s.To-s.From
		}
	}
	return name, size >= 0
}

package editor

import (
	"strings"
	"testing"
)

func TestSiblingsInAList(t *testing.T) {
	e := NewHelix("f(alpha, beta, gamma)\n")
	selected := func() string {
		r := e.Selection().PrimaryRange()
		return e.Text().Slice(r.From(), r.To())
	}
	e.HandleKeys("3 l m i a alt+n")
	if selected() != "beta" {
		t.Errorf("alt+n: %q", selected())
	}
	e.HandleKeys("alt+n")
	if selected() != "gamma" {
		t.Errorf("alt+n again: %q", selected())
	}
	e.HandleKeys("alt+n") // the last: it stays
	if selected() != "gamma" {
		t.Errorf("alt+n past the end: %q", selected())
	}
	e.HandleKeys("2 alt+p")
	if selected() != "alpha" {
		t.Errorf("2 alt+p: %q", selected())
	}
}

func TestSiblingSymbols(t *testing.T) {
	src := "type A struct {\n\tf func()\n\tg func()\n}\nfunc one() {}\nfunc two() {}\n"
	e := NewHelix(src)
	span := func(kind, of string) SymbolSpan {
		from := strings.Index(src, of)
		return SymbolSpan{Kind: kind, From: from, To: from + len(of), NameEnd: from + 1}
	}
	e.SetSymbols(e.Version(), []SymbolSpan{
		span("type", "type A struct {\n\tf func()\n\tg func()\n}"),
		span("function", "f func()"), span("function", "g func()"),
		span("function", "func one() {}"), span("function", "func two() {}"),
	})
	selected := func() string {
		r := e.Selection().PrimaryRange()
		return e.Text().Slice(r.From(), r.To())
	}
	// From the type, its siblings are the top-level functions, not its
	// fields.
	e.HandleKeys("alt+n")
	if selected() != "func one() {}" {
		t.Errorf("alt+n from the type: %q", selected())
	}
	e.HandleKeys("alt+n")
	if selected() != "func two() {}" {
		t.Errorf("alt+n again: %q", selected())
	}
	e.HandleKeys("alt+p alt+p")
	if !strings.HasPrefix(selected(), "type A") {
		t.Errorf("back to the type: %q", selected())
	}
	// A field's sibling is the next field, under the same type.
	e.HandleKeys("g g j w alt+n")
	if selected() != "g func()" {
		t.Errorf("alt+n from a field: %q", selected())
	}
	e.HandleKeys("alt+n") // the last field: it stays
	if selected() != "g func()" {
		t.Errorf("alt+n past the last field: %q", selected())
	}
}

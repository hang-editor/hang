package editor

import "testing"

func TestSymbolObjectsAndJumps(t *testing.T) {
	src := "type T struct {\n\tx int\n}\n\nfunc a() {\n\tone()\n}\n\nfunc b(x int) int {\n\treturn x\n}\n"
	e := NewHelix(src)
	at := func(s string) int {
		for i := 0; i+len(s) <= len(src); i++ {
			if src[i:i+len(s)] == s {
				return i
			}
		}
		t.Fatalf("%q not in the text", s)
		return 0
	}
	ta, fa, fb := at("type T"), at("func a"), at("func b")
	e.SetSymbols(e.Version(), []SymbolSpan{
		{Kind: "type", From: ta, To: at("}\n\nfunc a") + 1, NameEnd: ta + 6},
		{Kind: "function", From: fa, To: at("}\n\nfunc b") + 1, NameEnd: fa + 6},
		{Kind: "function", From: fb, To: len(src) - 1, NameEnd: fb + 6},
	})
	selected := func() string {
		r := e.Selection().PrimaryRange()
		return e.Text().Slice(r.From(), r.To())
	}
	e.HandleKeys("] f")
	if selected() != "func a() {\n\tone()\n}" {
		t.Errorf("] f: %q", selected())
	}
	e.HandleKeys("] f")
	if selected() != "func b(x int) int {\n\treturn x\n}" {
		t.Errorf("] f again: %q", selected())
	}
	e.HandleKeys("[ f")
	if selected() != "func a() {\n\tone()\n}" {
		t.Errorf("[ f: %q", selected())
	}
	e.HandleKeys("; m i f")
	if selected() != "\n\tone()\n" {
		t.Errorf("m i f: %q", selected())
	}
	e.HandleKeys("m a f")
	if selected() != "func a() {\n\tone()\n}" {
		t.Errorf("m a f: %q", selected())
	}
	e.HandleKeys("g g ] t")
	if selected() != "t" { // the only type starts at the cursor
		t.Errorf("] t past the last type moves nothing: %q", selected())
	}
	e.HandleKeys("g g m a t")
	if selected() != "type T struct {\n\tx int\n}" {
		t.Errorf("m a t: %q", selected())
	}

	// Symbols follow edits.
	e.HandleKeys("g g O")
	e.InsertText("// new\n")
	e.HandleKeys("esc g g ] f")
	if selected() != "func a() {\n\tone()\n}" {
		t.Errorf("after an edit: %q", selected())
	}
}

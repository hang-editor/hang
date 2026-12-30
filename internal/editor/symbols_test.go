package editor

import (
	"strings"
	"testing"
)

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

func TestTestObjectsAndJumps(t *testing.T) {
	src := "func helper() {}\nfunc TestOne(t *testing.T) {\n\tcheck()\n}\nfunc Testament() {}\nfunc TestTwo(t *testing.T) {\n\tagain()\n}\n"
	e := NewHelix(src)
	span := func(name string) SymbolSpan {
		from := strings.Index(src, "func "+name)
		to := from + strings.Index(src[from:], "}") + 1
		return SymbolSpan{Kind: "function", Name: name, From: from, To: to, NameEnd: from + 5 + len(name)}
	}
	e.SetSymbols(e.Version(), []SymbolSpan{span("helper"), span("TestOne"), span("Testament"), span("TestTwo")})
	selected := func() string {
		r := e.Selection().PrimaryRange()
		return e.Text().Slice(r.From(), r.To())
	}
	e.HandleKeys("] T")
	if !strings.HasPrefix(selected(), "func TestOne") {
		t.Errorf("] T: %q", selected())
	}
	e.HandleKeys("] T") // past Testament, which is no test
	if !strings.HasPrefix(selected(), "func TestTwo") {
		t.Errorf("] T again: %q", selected())
	}
	e.HandleKeys("[ T ; m i T")
	if selected() != "\n\tcheck()\n" {
		t.Errorf("m i T: %q", selected())
	}
	for _, c := range []struct {
		name string
		test bool
	}{
		{"TestX", true}, {"Test", true}, {"test_parse", true}, {"testParse", true},
		{"BenchmarkSort", true}, {"FuzzParse", true}, {"ExampleOpen", true},
		{`it("works") callback`, true}, {`describe("parser") callback`, true},
		{"tests", false}, {"Testament", false}, {"testify", false}, {"helper", false},
	} {
		if got := (SymbolSpan{Kind: "function", Name: c.name}).isTest(); got != c.test {
			t.Errorf("%q is a test: %v, want %v", c.name, got, c.test)
		}
	}
	if (SymbolSpan{Kind: "type", Name: "TestSuite"}).isTest() {
		t.Error("a type is not a test")
	}
}

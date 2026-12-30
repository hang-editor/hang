package syntax

import (
	"slices"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// classes writes each span's class over its text, for readable checks.
func classes(src string, h Highlights) []string {
	var out []string
	for _, s := range h.Spans {
		out = append(out, s.Class.String()+":"+src[s.From:s.To])
	}
	return out
}

func has(t *testing.T, got []string, want ...string) {
	t.Helper()
	all := strings.Join(got, " | ")
	for _, w := range want {
		found := false
		for _, g := range got {
			if g == w {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %q in %s", w, all)
		}
	}
}

func TestGo(t *testing.T) {
	src := "package main\n\n// Hi.\nfunc main() {\n\tx := 42\n\tprintln(\"a\\n\", x)\n}\n"
	l := Lexer("main.go", src)
	if l == nil {
		t.Fatal("no lexer for main.go")
	}
	h, err := Lex(l, src, 7)
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != 7 {
		t.Errorf("version %d", h.Version)
	}
	has(t, classes(src, h), "keyword:package", "comment:// Hi.", "keyword:func", "function:main", "number:42", "function:println", "string:\"a\\n\"")
	for i := 1; i < len(h.Spans); i++ {
		if h.Spans[i].From < h.Spans[i-1].To {
			t.Fatalf("spans overlap: %+v %+v", h.Spans[i-1], h.Spans[i])
		}
	}
}

func TestZirric(t *testing.T) {
	src := "mod user.config\n\nimport hang\n\n// Docs.\n@tests.Test()\nfn configure(config: hang.Config) -> hang.Config {\n\tconst n = 0x2a\n\treturn if n > 1 { \"yes\\t\" } else { 'c' }\n}\n"
	l := Lexer("config.zirr", src)
	if l == nil || l.Config().Name != "Zirric" {
		t.Fatalf("lexer %v", l)
	}
	h, err := Lex(l, src, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := classes(src, h)
	has(t, got, "keyword:mod", "namespace:user.config", "keyword:import", "namespace:hang", "comment:// Docs.",
		"attribute:@tests.Test", "keyword:fn", "function:configure", "type:Config", "keyword:const", "number:0x2a",
		"keyword:return", "keyword:if", "string:\"yes", "escape:\\t", "string:'c'", "operator:->")
	for _, g := range got {
		if strings.HasPrefix(g, "invalid:") {
			t.Errorf("invalid token %q", g)
		}
	}
	if Lexer("Cavefile", "") == nil {
		t.Error("a Cavefile is Zirric")
	}
}

func TestPlainText(t *testing.T) {
	for _, name := range []string{"notes", "notes.txt"} {
		if l := Lexer(name, "just some words"); l != nil {
			t.Errorf("%s got lexer %s", name, l.Config().Name)
		}
	}
}

func TestMapAndIn(t *testing.T) {
	h := Highlights{Version: 1, Spans: []Span{{0, 3, Keyword}, {4, 7, Function}, {8, 10, Number}}}
	// "abc def gh" -> insert "XY" inside "def", delete "gh".
	c := text.NewChangeSet(10, []text.Edit{{From: 5, To: 5, Text: "XY"}, {From: 8, To: 10}})
	m := h.Map(c, 2)
	want := []Span{{0, 3, Keyword}, {4, 9, Function}}
	if m.Version != 2 || len(m.Spans) != len(want) || m.Spans[0] != want[0] || m.Spans[1] != want[1] {
		t.Errorf("mapped %+v", m)
	}
	if got := h.In(3, 8); len(got) != 1 || got[0].Class != Function {
		t.Errorf("In(3, 8) = %+v", got)
	}
	if got := h.In(2, 9); len(got) != 3 {
		t.Errorf("In(2, 9) = %+v", got)
	}
}

func BenchmarkLexLargeGo(b *testing.B) {
	src := strings.Repeat("func f(x int) string {\n\treturn \"x\" + fmt.Sprint(x) // done\n}\n\n", 2000)
	l := Lexer("big.go", src)
	for i := 0; i < b.N; i++ {
		if _, err := Lex(l, src, i); err != nil {
			b.Fatal(err)
		}
	}
}

func TestReplaceAPartOfTheHighlights(t *testing.T) {
	h := Highlights{Spans: []Span{{0, 4, Keyword}, {6, 20, Comment}, {22, 25, String}}}
	part := Highlights{Spans: []Span{{10, 12, Number}}}
	got := h.Replace(8, 14, part).Spans
	want := []Span{{0, 4, Keyword}, {6, 8, Comment}, {10, 12, Number}, {14, 20, Comment}, {22, 25, String}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestLexAtOffsets(t *testing.T) {
	l := Lexer("a.go", "")
	whole, _ := Lex(l, "x := 1\n// c\n", 0)
	part, _ := LexAt(l, "// c\n", 7, 0)
	if got, want := part.Spans, whole.In(7, 12); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDiffsWithoutANameAreRecognized(t *testing.T) {
	for _, s := range []string{
		"diff --git a/x b/x\n+added\n",
		"--- a/x\n+++ b/x\n@@ -1 +1 @@\n",
		"commit 0123456789abcdef0123456789abcdef01234567\nAuthor: someone\n",
	} {
		if l := Lexer("", s); l == nil || l.Config().Name != "Diff" {
			t.Errorf("%q is not seen as a diff", s)
		}
	}
	if l := Lexer("", "package main\n"); l != nil && l.Config().Name == "Diff" {
		t.Error("Go is no diff")
	}
}

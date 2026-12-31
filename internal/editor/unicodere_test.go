package editor

import (
	"regexp"
	"testing"
)

func TestUnicodePattern(t *testing.T) {
	for _, c := range []struct{ pattern, text, want string }{
		{`\w+`, "été 1", "été"},
		{`\d+`, "x ٣٤ y", "٣٤"},
		{`a\sb`, "a\u00a0b", "a\u00a0b"},
		{`[\w-]+`, "--ä-b ", "--ä-b"},
		{`\W+`, "ä, b", ", "},
		{`\\w`, `x\w`, `\w`},
		{`[]\w]+`, "]ä", "]ä"},
		{`[^\s]+`, "  äb ", "äb"},
		{`[[:alpha:]\d]+`, "ab12", "ab12"},
		{`\S+`, " é ", "é"},
	} {
		re, err := regexp.Compile(UnicodePattern(c.pattern))
		if err != nil {
			t.Errorf("%q: %v", c.pattern, err)
			continue
		}
		if got := re.FindString(c.text); got != c.want {
			t.Errorf("%q (%q) on %q: %q, want %q", c.pattern, UnicodePattern(c.pattern), c.text, got, c.want)
		}
	}
}

// Selecting, splitting and searching match accented words whole.
func TestUnicodeWordsInSelectRegex(t *testing.T) {
	e := NewHelix("été ça\n")
	for _, k := range []string{"%", "s", "\\", "w", "+", "enter"} {
		e.HandleKey(k)
	}
	if got := e.Selection().Fragments(e.Text()); len(got) != 2 || got[0] != "été" || got[1] != "ça" {
		t.Errorf("s \\w+: %q", got)
	}
}

func TestHasUpper(t *testing.T) {
	for p, want := range map[string]bool{
		"foo": false, "Foo": true, `foo\S`: false, `\W+`: false, `\p{Lu}x`: false,
		`\P{Lu}X`: true, `\\S`: true, "été": false, "Été": true, `[A-Z]`: true,
	} {
		if got := HasUpper(p); got != want {
			t.Errorf("HasUpper(%q) = %v, want %v", p, got, want)
		}
	}
}

// * searches for an accented word too, which \b around it would never
// match, as Go's \b sees only ASCII letters.
func TestSearchSelectionAccentedWord(t *testing.T) {
	e := NewHelix("été x été\n")
	for _, k := range []string{"e", "*", "n"} {
		e.HandleKey(k)
	}
	if got := e.Selection().PrimaryRange(); got.From() != len("été x ") {
		t.Errorf("* n: %v, register %q, %q", got, e.Register(SearchRegister), e.Message)
	}
}

// A decomposed é (e and a combining accent) is one word with its
// neighbours.
func TestDecomposedWord(t *testing.T) {
	e := NewHelix("x e\u0301te\u0301 y\n")
	for _, k := range []string{"w", "w"} {
		e.HandleKey(k)
	}
	if got := e.Selection().Fragments(e.Text()); len(got) != 1 || got[0] != "e\u0301te\u0301 " {
		t.Errorf("w w: %q", got)
	}
}

// A bad regex is named as typed, without the flags hang adds.
func TestRegexError(t *testing.T) {
	e := NewHelix("one two\n")
	for _, k := range []string{"/", "(", "enter"} {
		e.HandleKey(k)
	}
	if want := `invalid regex "(": missing closing )`; e.Message != want || !e.IsError {
		t.Errorf("message %q, want %q", e.Message, want)
	}
}

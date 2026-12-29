package editor

import (
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

func TestDetectIndent(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"none", "a\nb\n", ""},
		{"tabs", "a {\n\tb\n\t\tc\n}\n", "\t"},
		{"two", "a:\n  b:\n    c\n", "  "},
		{"four", "if x:\n    y\n    if z:\n        w\n", "    "},
		{"tabs win ties", "a\n\tb\nc\n  d\n", "\t"},
		{"blank lines do not reset", "a:\n  b\n\n  c:\n    d\n", "  "},
		{"unsure", "a\n  b\nc\n   d\ne\n    f\n", ""},
	} {
		if got := DetectIndent(text.NewRope(c.text)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := NewHelix("a\nb\n").Indent(); got != DefaultIndent {
		t.Errorf("default indent %q", got)
	}
}

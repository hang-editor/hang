package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestRenderMarkdown(t *testing.T) {
	src := "```go\nfunc F(n int) error\n```\n\n# Title\n\nF returns **an error** when *n* is\nnegative; see [the docs](https://x.org) and `snake_case_name`.\n\n- one\\_two\n- three\n\n> quoted\n\n---\nescaped \\*stars\\* and a * b and some_snake_word."
	lines := renderMarkdown(src, 40)
	var plain []string
	for _, l := range lines {
		plain = append(plain, ansi.Strip(l))
	}
	want := []string{
		"func F(n int) error",
		"",
		"Title",
		"",
		"F returns an error when n is negative; see the docs and snake_case_name.",
		"",
		"• one_two",
		"• three",
		"",
		"│ quoted",
		"",
		strings.Repeat("─", 40),
		"escaped *stars* and a * b and some_snake_word.",
	}
	if strings.Join(plain, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(plain, "\n"), strings.Join(want, "\n"))
	}
	// Styles: the code is colored by Go's lexer, emphasis and code spans
	// are styled.
	if lines[0] == plain[0] {
		t.Error("the Go code is not highlighted")
	}
	if !strings.Contains(lines[4], styleMdBold.Render("an error")) || !strings.Contains(lines[4], styleMdCode.Render("snake_case_name")) {
		t.Errorf("inline styles in %q", lines[4])
	}
}

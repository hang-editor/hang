package app

import (
	"github.com/hang-editor/hang/internal/text"
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// FuzzHover draws any text as a hover box, as servers send it, without
// panicking and within the size asked for.
func FuzzHover(f *testing.F) {
	f.Add("# Title\n\nSome *em* and **strong** `code` [link](http://x).\n\n- one\n- two\n\n```go\nfunc main() {}\n```\n---\n", 40, 12)
	f.Add("**unclosed `tick [bracket](", 10, 3)
	f.Add("日本語のテキスト **太字** ``x``\n> quote", 7, 5)
	f.Fuzz(func(t *testing.T, s string, width, height int) {
		if !utf8.ValidString(s) || len(s) > 4000 || width < 1 || width > 200 || height < 1 || height > 100 {
			t.Skip()
		}
		box := renderHover(text.VisibleControls(s), width, height)
		rows := strings.Split(box, "\n")
		if len(rows) > max(height, 3) {
			t.Fatalf("%d rows, more than %d", len(rows), max(height, 3))
		}
		for i, row := range rows {
			if w := lipgloss.Width(row); w > max(width, 14) {
				t.Fatalf("row %d is %d wide, more than %d: %q", i, w, max(width, 14), row)
			}
		}
	})
}

package text

import (
	"testing"

	"github.com/rivo/uniseg"
)

func TestFit(t *testing.T) {
	for _, c := range []struct {
		s           string
		width       int
		fit, fitEnd string
	}{
		{"short", 10, "short", "short"},
		{"abcdefgh", 5, "abcd…", "…efgh"},
		{"文書文書文書", 7, "文書文…", "…書文書"},
		{"文書文書文書", 6, "文書…", "…文書"}, // a wide letter does not fit in the one column left
		{"cafe\u0301 cafe\u0301", 6, "cafe\u0301 …", "… cafe\u0301"},
		{"abc", 1, "…", "…"},
	} {
		if got := Fit(c.s, c.width); got != c.fit || uniseg.StringWidth(got) > c.width {
			t.Errorf("Fit(%q, %d) = %q, want %q", c.s, c.width, got, c.fit)
		}
		if got := FitEnd(c.s, c.width); got != c.fitEnd || uniseg.StringWidth(got) > c.width {
			t.Errorf("FitEnd(%q, %d) = %q, want %q", c.s, c.width, got, c.fitEnd)
		}
	}
}

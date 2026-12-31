package text

import "testing"

func TestVisibleControls(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ttext\n":   "plain\ttext\n",
		"esc\x1b[2J":      "esc␛[2J",
		"del\x7f":         "del␡",
		"c1\u0085":        "c1�",
		"a\xffb":          "a�b",
		"cut \xc3":        "cut �",
		"ok é \U0001F600": "ok é \U0001F600",
	} {
		if got := VisibleControls(in); got != want {
			t.Errorf("VisibleControls(%q) = %q, want %q", in, got, want)
		}
	}
}

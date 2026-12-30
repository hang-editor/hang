package app

import "testing"

// The screen keeps colors and hyperlinks and shows any other control.
func TestSafeScreen(t *testing.T) {
	for in, want := range map[string]string{
		"plain\nlines":                              "plain\nlines",
		"\x1b[1;38;2;1;2;3mbold\x1b[m":              "\x1b[1;38;2;1;2;3mbold\x1b[m",
		"\x1b[4:3;58:2::1:2:3mcurly\x1b[m":          "\x1b[4:3;58:2::1:2:3mcurly\x1b[m",
		"\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\": "\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\",
		"a\x1b[2Jb":                 "a␛[2Jb",
		"t\x1b]0;title\x07x":        "t␛]0;title␇x",
		"\x1b]52;c;aGk=\x07":        "␛]52;c;aGk=␇",
		"bell\x07 del\x7f c1\u009b": "bell␇ del␡ c1�",
		"\x1b[31mred\x1b[H":         "\x1b[31mred␛[H",
	} {
		if got := safeScreen(in); got != want {
			t.Errorf("safeScreen(%q) = %q, want %q", in, got, want)
		}
	}
}

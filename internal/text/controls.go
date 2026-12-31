package text

import (
	"strings"
	"unicode/utf8"
)

// VisibleControls replaces control characters with pictures of them, as
// ␛ for escape: written as they are, a file's or a server's text could
// move the cursor, clear the screen or set the clipboard. C1 controls,
// which some terminals obey too, become �, as do bytes that are not UTF-8,
// which a terminal would show as nothing or as anything. Line breaks and
// tabs stay.
func VisibleControls(s string) string {
	if !HasControls(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x20:
			b.WriteRune(0x2400 + r)
		case r == 0x7f:
			b.WriteRune('␡')
		case r >= 0x80 && r <= 0x9f:
			b.WriteRune('�')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// HasControls reports whether s has a control character other than a
// line break or a tab, or is not valid UTF-8.
func HasControls(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 && c != '\n' && c != '\t' || c == 0x7f {
			return true
		}
		// C1 controls are encoded as 0xC2 0x80..0x9F.
		if c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
			return true
		}
	}
	return !utf8.ValidString(s)
}

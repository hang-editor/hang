package app

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/hang-editor/hang/internal/text"
)

// cropScreen cuts s to width columns and height rows. Overlays and the
// fixed rows below the windows can be larger than a tiny terminal, and a
// terminal wraps or scrolls what does not fit.
func cropScreen(s string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	cut := len(lines) > height
	if cut {
		lines = lines[:height]
	}
	for i, l := range lines {
		if lipgloss.Width(l) > width {
			lines[i] = ansi.Truncate(l, width, "")
			cut = true
		}
	}
	if !cut {
		return s
	}
	return strings.Join(lines, "\n")
}

// safeScreen is the last guard between the screen and the terminal: it
// keeps colors and styles (SGR, ESC [ … m) and hyperlinks (OSC 8), the
// sequences hang draws with, and shows any other control character as a
// picture, so text that reached the screen without being made visible
// still cannot move the cursor, clear the screen or set the clipboard.
func safeScreen(s string) string {
	if safeAlready(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); {
		if n := allowedSequence(s[i:]); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteString(text.VisibleControls(string(r)))
		i += size
	}
	return b.String()
}

// safeAlready reports whether s has no control character outside the
// sequences safeScreen keeps.
func safeAlready(s string) bool {
	for i := 0; i < len(s); {
		if n := allowedSequence(s[i:]); n > 0 {
			i += n
			continue
		}
		c := s[i]
		if c < 0x20 && c != '\n' && c != '\t' || c == 0x7f ||
			c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f {
			return false
		}
		i++
	}
	return true
}

// allowedSequence returns the length of the SGR or OSC 8 sequence s starts
// with, or 0.
func allowedSequence(s string) int {
	if len(s) < 2 || s[0] != 0x1b {
		return 0
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			c := s[i]
			switch {
			case c >= '0' && c <= '9' || c == ';' || c == ':':
			case c == 'm':
				return i + 1
			default:
				return 0
			}
		}
	case ']':
		if !strings.HasPrefix(s[2:], "8;") {
			return 0
		}
		for i := 4; i < len(s); i++ {
			switch {
			case s[i] == 0x07:
				return i + 1
			case s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\':
				return i + 2
			case s[i] < 0x20:
				return 0
			}
		}
	}
	return 0
}

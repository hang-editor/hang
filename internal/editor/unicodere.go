package editor

import (
	"errors"
	"fmt"
	"regexp/syntax"
	"strings"
)

// Unicode versions of the Perl classes, which Go's regexp matches in
// ASCII only: \w on "été" would find "t". As sets, to go inside a
// character class too.
var unicodeClasses = map[byte]string{
	'w': `\p{L}\p{M}\p{N}\p{Pc}`,
	'd': `\p{Nd}`,
	's': `\s\v\x{85}\p{Z}`,
}

// UnicodePattern rewrites \w, \d and \s in a regex pattern, and \W, \D
// and \S outside character classes, to match in Unicode: letters with
// accents are word characters, as in other editors' searches. Escaped
// backslashes are left alone. \b stays ASCII; Go cannot express it
// otherwise.
func UnicodePattern(p string) string {
	if !strings.Contains(p, `\`) {
		return p
	}
	var b strings.Builder
	inClass := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\' && i+1 < len(p):
			n := p[i+1]
			lower := n | 0x20
			set, ok := unicodeClasses[lower]
			switch {
			case ok && n == lower && inClass:
				b.WriteString(set)
			case ok && n == lower:
				b.WriteString("[" + set + "]")
			case ok && !inClass:
				b.WriteString("[^" + set + "]")
			default:
				b.WriteByte(c)
				b.WriteByte(n)
			}
			i++
		case c == '[' && !inClass:
			inClass = true
			b.WriteByte(c)
			// A ] first, or after ^, is a member, not the end.
			if i+1 < len(p) && p[i+1] == '^' {
				b.WriteByte('^')
				i++
			}
			if i+1 < len(p) && p[i+1] == ']' {
				b.WriteByte(']')
				i++
			}
		case c == '[' && inClass && strings.HasPrefix(p[i:], "[:"):
			// An ASCII class as [:alpha:] inside a class.
			if end := strings.Index(p[i+2:], ":]"); end >= 0 {
				b.WriteString(p[i : i+2+end+2])
				i += 2 + end + 1
				continue
			}
			b.WriteByte(c)
		case c == ']' && inClass:
			inClass = false
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// RegexError says why pattern, as the user typed it, is not a regex,
// without the flags and rewrites hang compiled it with.
func RegexError(pattern string, err error) string {
	var se *syntax.Error
	if errors.As(err, &se) {
		return fmt.Sprintf("invalid regex %q: %s", pattern, se.Code)
	}
	return fmt.Sprintf("invalid regex %q", pattern)
}

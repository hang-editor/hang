package editor

import "strings"

// The pair finders on a textString, for ASCII pairs: an ASCII byte is
// never part of a longer UTF-8 character, so they jump between the
// pair's bytes (strings.IndexAny and friends) rather than read every
// character. They give what the finders give on a text.Rope.

func asciiPair(open, close rune) bool { return open < 0x80 && close < 0x80 && open != close }

func findNthOpenString(s string, open, close byte, pos, n int) (int, bool) {
	if s[pos] == open {
		return pos, true
	}
	set := string([]byte{open, close})
	for i := 0; i < n; i++ {
		skip := 0
		for {
			j := strings.LastIndexAny(s[:pos], set)
			if j < 0 {
				return 0, false
			}
			pos = j
			if s[j] == close {
				skip++
			} else if skip == 0 {
				break
			} else {
				skip--
			}
		}
	}
	return pos, true
}

func findNthCloseString(s string, open, close byte, pos, size, n int) (int, bool) {
	if s[pos] == close {
		return pos, true
	}
	pos += size
	set := string([]byte{open, close})
	for i := 0; i < n; i++ {
		skip := 0
		for {
			j := strings.IndexAny(s[pos:], set)
			if j < 0 {
				return 0, false
			}
			pos += j
			if s[pos] == open {
				skip++
			} else if skip == 0 {
				break
			} else {
				skip--
			}
			pos++
		}
		if i < n-1 {
			pos++ // past the close, one byte
		}
	}
	return pos, true
}

func findNthNextByte(s string, ch byte, pos, n int) (int, bool) {
	for i := 0; i < n; i++ {
		j := strings.IndexByte(s[pos:], ch)
		if j < 0 {
			return 0, false
		}
		pos += j + 1
	}
	return pos - 1, true
}

func findNthPrevByte(s string, ch byte, pos, n int) (int, bool) {
	for i := 0; i < n; i++ {
		j := strings.LastIndexByte(s[:pos], ch)
		if j < 0 {
			return 0, false
		}
		pos = j
	}
	return pos, true
}

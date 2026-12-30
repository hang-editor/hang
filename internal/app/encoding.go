package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

// The encodings hang reads and writes, by their .editorconfig charset
// names. A buffer's text is always UTF-8; its encoding is how its file
// holds it.
const (
	encUTF8    = "utf-8"
	encUTF8BOM = "utf-8-bom"
	encLatin1  = "latin1"
	encUTF16LE = "utf-16le"
	encUTF16BE = "utf-16be"
)

var encodings = []string{encUTF8, encUTF8BOM, encLatin1, encUTF16LE, encUTF16BE}

var (
	bomUTF8    = []byte{0xef, 0xbb, 0xbf}
	bomUTF16LE = []byte{0xff, 0xfe}
	bomUTF16BE = []byte{0xfe, 0xff}
)

// knownEncoding reports whether name is one of encodings.
func knownEncoding(name string) bool {
	for _, e := range encodings {
		if e == name {
			return true
		}
	}
	return false
}

// decode turns a file's bytes into text. charset is .editorconfig's, or
// "" to go by the byte order mark (UTF-8 without one).
func decode(data []byte, charset string) (string, string) {
	charset = strings.ToLower(charset)
	if !knownEncoding(charset) {
		switch {
		case bytes.HasPrefix(data, bomUTF8):
			charset = encUTF8BOM
		case bytes.HasPrefix(data, bomUTF16LE):
			charset = encUTF16LE
		case bytes.HasPrefix(data, bomUTF16BE):
			charset = encUTF16BE
		default:
			charset = encUTF8
		}
	}
	switch charset {
	case encLatin1:
		var b strings.Builder
		for _, c := range data {
			b.WriteRune(rune(c))
		}
		return b.String(), charset
	case encUTF16LE, encUTF16BE:
		var order binary.ByteOrder = binary.LittleEndian
		bom := bomUTF16LE
		if charset == encUTF16BE {
			order, bom = binary.BigEndian, bomUTF16BE
		}
		data = bytes.TrimPrefix(data, bom)
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = order.Uint16(data[2*i:])
		}
		return string(utf16.Decode(units)), charset
	}
	// UTF-8 either way: a byte order mark is not part of the text.
	return string(bytes.TrimPrefix(data, bomUTF8)), charset
}

// encode turns text into the bytes of a file in enc. Latin-1 holds only
// the first 256 characters; others are an error naming the first.
func encode(s, enc string) ([]byte, error) {
	switch enc {
	case encUTF8BOM:
		return append(append([]byte{}, bomUTF8...), s...), nil
	case encLatin1:
		out := make([]byte, 0, len(s))
		line := 1
		for _, r := range s {
			if r > 0xff {
				return nil, fmt.Errorf("latin1 cannot hold %q on line %d: change it, or the encoding with :encoding utf-8", r, line)
			}
			if r == '\n' {
				line++
			}
			out = append(out, byte(r))
		}
		return out, nil
	case encUTF16LE, encUTF16BE:
		var order binary.AppendByteOrder = binary.LittleEndian
		out := append([]byte{}, bomUTF16LE...)
		if enc == encUTF16BE {
			order, out = binary.BigEndian, append([]byte{}, bomUTF16BE...)
		}
		for _, u := range utf16.Encode([]rune(s)) {
			out = order.AppendUint16(out, u)
		}
		return out, nil
	}
	return []byte(s), nil
}

// readText reads a file that is not open as text, in charset (or by its
// byte order mark when that is ""), and reports false for a file that
// cannot be read or looks binary: a NUL byte in its start, unless it is
// UTF-16.
func readText(path, charset string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	s, enc := decode(data, charset)
	if enc != encUTF16LE && enc != encUTF16BE && bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return "", false
	}
	return s, true
}

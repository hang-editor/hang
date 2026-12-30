package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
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

// legacyEncodings are hang's own names (not .editorconfig's, which has
// none for them) for the older single and multi-byte encodings, which
// golang.org/x/text converts.
var legacyEncodings = map[string]encoding.Encoding{
	"windows-1252": charmap.Windows1252,
	"windows-1250": charmap.Windows1250,
	"windows-1251": charmap.Windows1251,
	"iso-8859-2":   charmap.ISO8859_2,
	"iso-8859-15":  charmap.ISO8859_15,
	"koi8-r":       charmap.KOI8R,
	"macintosh":    charmap.Macintosh,
	"shift_jis":    japanese.ShiftJIS,
	"euc-jp":       japanese.EUCJP,
	"euc-kr":       korean.EUCKR,
	"gbk":          simplifiedchinese.GBK,
	"gb18030":      simplifiedchinese.GB18030,
	"big5":         traditionalchinese.Big5,
}

var encodings = func() []string {
	names := []string{encUTF8, encUTF8BOM, encLatin1, encUTF16LE, encUTF16BE}
	legacy := make([]string, 0, len(legacyEncodings))
	for n := range legacyEncodings {
		legacy = append(legacy, n)
	}
	sort.Strings(legacy)
	return append(names, legacy...)
}()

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
	if e, ok := legacyEncodings[charset]; ok {
		// Bytes the encoding has no character for become U+FFFD.
		out, err := e.NewDecoder().Bytes(data)
		if err == nil {
			return string(out), charset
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
	if e, ok := legacyEncodings[enc]; ok {
		out, err := e.NewEncoder().Bytes([]byte(s))
		if err == nil {
			return out, nil
		}
		// Name the first character it cannot hold.
		line := 1
		for _, r := range s {
			if _, err := e.NewEncoder().Bytes([]byte(string(r))); err != nil {
				return nil, fmt.Errorf("%s cannot hold %q on line %d: change it, or the encoding with :encoding utf-8", enc, r, line)
			}
			if r == '\n' {
				line++
			}
		}
		return nil, fmt.Errorf("%s: %w", enc, err)
	}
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
// byte order mark when that is ""), with classic Mac line breaks as line
// feeds as opening it would have them (eol is end_of_line, "" to go by
// the text), and reports false for a file that cannot be read or looks
// binary: a NUL byte in its start, unless it is UTF-16.
func readText(path, charset, eol string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	s, enc := decode(data, charset)
	if enc != encUTF16LE && enc != encUTF16BE && bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return "", false
	}
	s, _ = fromCR(s, eol)
	return s, true
}

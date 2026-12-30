package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncodingsRoundTrip(t *testing.T) {
	const s = "Grüße, ☃ and 𝄞\n"
	for _, enc := range encodings {
		if _, legacy := legacyEncodings[enc]; legacy || enc == encLatin1 {
			continue // tested below: they hold fewer characters
		}
		data, err := encode(s, enc)
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		// Detected by the byte order mark, or given.
		for _, charset := range []string{"", enc} {
			got, detected := decode(data, charset)
			if got != s || detected != enc {
				t.Errorf("%s (charset %q): %q as %s", enc, charset, got, detected)
			}
		}
	}
	data, err := encode("Grüße\n", encLatin1)
	if err != nil || !bytes.Equal(data, []byte("Gr\xfc\xdfe\n")) {
		t.Errorf("latin1: %q %v", data, err)
	}
	if got, _ := decode(data, "latin1"); got != "Grüße\n" {
		t.Errorf("latin1 back: %q", got)
	}
	if _, err := encode("a\n☃", encLatin1); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("latin1 cannot hold ☃: %v", err)
	}
}

func TestFileEncodings(t *testing.T) {
	utf16, _ := encode("hello\n", encUTF16LE)
	dir := writeFiles(t, map[string]string{
		"bom.txt":       "\xef\xbb\xbfbom\n",
		"wide.txt":      string(utf16),
		"old/a.txt":     "caf\xe9\n",
		".editorconfig": "root = true\n[old/*]\ncharset = latin1\n",
	})
	path := func(name string) string { return filepath.Join(dir, name) }
	m, err := Open([]string{path("bom.txt"), path("wide.txt"), path("old/a.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 6)
	texts := map[string]string{}
	for _, b := range m.bufs {
		texts[filepath.Base(b.path)+" "+b.encoding] = b.ed.Text().String()
	}
	if texts["bom.txt utf-8-bom"] != "bom\n" || texts["wide.txt utf-16le"] != "hello\n" || texts["a.txt latin1"] != "café\n" {
		t.Fatalf("decoded: %q", texts)
	}
	if !strings.Contains(frame(m), "utf-8-bom") {
		t.Errorf("the status line names the encoding:\n%s", frame(m))
	}
	// Saving keeps the encoding.
	press(m, "i X esc : w enter")
	if data, _ := os.ReadFile(path("bom.txt")); string(data) != "\xef\xbb\xbfXbom\n" {
		t.Errorf("bom.txt saved as %q", data)
	}
	press(m, ": e n c o d i n g space u t f - 8 enter : w enter")
	if data, _ := os.ReadFile(path("bom.txt")); string(data) != "Xbom\n" {
		t.Errorf("after :encoding utf-8, saved as %q", data)
	}
	press(m, ": b n enter i Y esc : w enter")
	want, _ := encode("Yhello\n", encUTF16LE)
	if data, _ := os.ReadFile(path("wide.txt")); !bytes.Equal(data, want) {
		t.Errorf("wide.txt saved as %q", data)
	}
	// What latin1 cannot hold stops the save.
	press(m, ": b n enter i ☃ esc : w enter")
	if !m.isError || !strings.Contains(m.message, "latin1") {
		t.Errorf("message %q", m.message)
	}
	if data, _ := os.ReadFile(path("old/a.txt")); string(data) != "caf\xe9\n" {
		t.Errorf("a.txt changed: %q", data)
	}
	press(m, ": e n c o d i n g enter")
	if m.message != "latin1" {
		t.Errorf(":encoding says %q", m.message)
	}
}

func TestReplaceAllKeepsEncodings(t *testing.T) {
	utf16, _ := encode("wide foo\n", encUTF16BE)
	dir := writeFiles(t, map[string]string{
		".editorconfig": "root = true\n[old.txt]\ncharset = latin1\n",
		"old.txt":       "caf\xe9 foo\n",
		"wide.txt":      string(utf16),
		"main.txt":      "",
	})
	m, err := Open([]string{filepath.Join(dir, "main.txt")}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	d := drive(t, m)
	d.run(m.Init())
	sized(m, 100, 16)
	d.press(": " + keysOfText("replace-all foo bär") + " enter")
	d.until("the Replace picker", func() bool { return m.picker != nil && m.pickerKind == "replace" })
	if got := strings.Join(m.picker.Matches(), "|"); !strings.Contains(got, "café foo → café bär") || !strings.Contains(got, "wide foo") {
		t.Fatalf("matches %q", got)
	}
	d.press("enter")
	if m.isError {
		t.Fatalf("message %q", m.message)
	}
	d.press(": w a enter")
	if data, _ := os.ReadFile(filepath.Join(dir, "old.txt")); string(data) != "caf\xe9 b\xe4r\n" {
		t.Errorf("old.txt saved as %q", data)
	}
	want, _ := encode("wide bär\n", encUTF16BE)
	if data, _ := os.ReadFile(filepath.Join(dir, "wide.txt")); !bytes.Equal(data, want) {
		t.Errorf("wide.txt saved as %q", data)
	}
}

func TestLegacyEncodings(t *testing.T) {
	for enc, tc := range map[string]struct{ text, bytes string }{
		"windows-1252": {"€ café\n", "\x80 caf\xe9\n"},
		"shift_jis":    {"日本語\n", "\x93\xfa\x96{\x8c\xea\n"},
		"koi8-r":       {"мир\n", "\xcd\xc9\xd2\n"},
	} {
		data, err := encode(tc.text, enc)
		if err != nil || string(data) != tc.bytes {
			t.Errorf("%s: %q %v", enc, data, err)
		}
		if got, detected := decode([]byte(tc.bytes), enc); got != tc.text || detected != enc {
			t.Errorf("%s back: %q as %s", enc, got, detected)
		}
	}
	if _, err := encode("ok\n日本", "windows-1252"); err == nil || err.Error() != "windows-1252 cannot hold '日' on line 2: change it, or the encoding with :encoding utf-8" {
		t.Errorf("unencodable: %v", err)
	}
}

// A file that opened garbled reads again in the encoding named, and
// saves in it.
func TestReopenEncoding(t *testing.T) {
	dir := writeFiles(t, map[string]string{"old.txt": "\x93\xfa\x96{\x8c\xea\n"})
	path := filepath.Join(dir, "old.txt")
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 8)
	if strings.Contains(m.b.ed.Text().String(), "日本語") {
		t.Fatal("read as Shift JIS without being asked")
	}
	press(m, ": "+keysOfText("reopen-encoding shift_jis")+" enter")
	if got := m.b.ed.Text().String(); got != "日本語\n" || m.b.encoding != "shift_jis" {
		t.Fatalf("after :reopen-encoding: %q in %s (%s)", got, m.b.encoding, m.message)
	}
	if m.b.ed.Modified(m.b.saved) {
		t.Error("reading again left the buffer modified")
	}
	// :reload keeps the encoding; writing saves in it.
	press(m, ": "+keysOfText("reload")+" enter A ! esc : "+keysOfText("w")+" enter")
	if data, _ := os.ReadFile(path); string(data) != "\x93\xfa\x96{\x8c\xea!\n" {
		t.Errorf("saved %q (%s)", data, m.message)
	}
	// Unsaved changes are not dropped, and a typo gets a suggestion.
	press(m, "A ? esc : "+keysOfText("reopen-encoding euc-jp")+" enter")
	if !strings.Contains(m.message, "unsaved changes") {
		t.Errorf("modified: %q", m.message)
	}
	press(m, ": "+keysOfText("reopen-encoding shift-jis")+" enter")
	if m.message != "unknown encoding shift-jis (did you mean shift_jis?)" {
		t.Errorf("typo: %q", m.message)
	}
}

// Classic Mac line breaks: lone carriage returns are lines in the buffer
// and carriage returns again in the file.
func TestCRLineEndings(t *testing.T) {
	dir := writeFiles(t, map[string]string{"mac.txt": "one\rtwo\r", "mixed.txt": "a\rb\nc\n"})
	path := filepath.Join(dir, "mac.txt")
	m, err := Open([]string{path}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 60, 8)
	if got := m.b.ed.Text().String(); got != "one\ntwo\n" || !m.b.cr {
		t.Fatalf("read %q (cr %v)", got, m.b.cr)
	}
	if !strings.Contains(frame(m), "CR") {
		t.Errorf("the status line does not say CR:\n%s", frame(m))
	}
	press(m, ": "+keysOfText("line-ending")+" enter")
	if m.message != "cr" {
		t.Errorf(":line-ending: %q", m.message)
	}
	press(m, "o t h r e e esc : "+keysOfText("w")+" enter")
	if data, _ := os.ReadFile(path); string(data) != "one\rthree\rtwo\r" {
		t.Errorf("saved %q (%s)", data, m.message)
	}
	// :line-ending lf changes the file on the next write.
	press(m, ": "+keysOfText("line-ending lf")+" enter")
	if !m.b.ed.Modified(m.b.saved) {
		t.Error("changing the line ending left the buffer unmodified")
	}
	press(m, ": "+keysOfText("w")+" enter")
	if data, _ := os.ReadFile(path); string(data) != "one\nthree\ntwo\n" {
		t.Errorf("saved as lf: %q", data)
	}
	// A file with line feeds keeps its lone carriage returns as text.
	mixed := filepath.Join(dir, "mixed.txt")
	m2, err := Open([]string{mixed}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := m2.b.ed.Text().String(); got != "a\rb\nc\n" || m2.b.cr {
		t.Errorf("mixed: %q (cr %v)", got, m2.b.cr)
	}
}

func TestFromCR(t *testing.T) {
	for _, tc := range []struct {
		in, eol, out string
		cr           bool
	}{
		{"a\rb\r", "", "a\nb\n", true},
		{"a\rb\n", "", "a\rb\n", false},
		{"a\r\nb\rc", "cr", "a\nb\nc", true}, // .editorconfig says so
		{"a\rb\r", "lf", "a\rb\r", false},
		{"plain", "", "plain", false},
	} {
		if out, cr := fromCR(tc.in, tc.eol); out != tc.out || cr != tc.cr {
			t.Errorf("%q (%q): %q %v", tc.in, tc.eol, out, cr)
		}
	}
}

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
		if enc == encLatin1 {
			continue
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

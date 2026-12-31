package app

import (
	"fmt"
	"github.com/hang-editor/hang/internal/editor"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
)

// largeGo is a Go file of n lines.
func largeGo(n int) string {
	var sb strings.Builder
	sb.WriteString("package big\n\n")
	for i := 0; i < n/4; i++ {
		fmt.Fprintf(&sb, "func f%d(x int) int {\n\treturn x + %d // a comment\n}\n\n", i, i)
	}
	return sb.String()
}

// benchKeys measures the design's quality target: a key press to the
// frame written, in a 100,000-line file (under 8 ms).
func benchKeys(b *testing.B, keys ...string) { benchKeysAfter(b, "", keys...) }

// benchKeysAfter is benchKeys after pressing setup in the middle.
func benchKeysAfter(b *testing.B, setup string, keys ...string) {
	dir := b.TempDir()
	path := filepath.Join(dir, "big.go")
	if err := os.WriteFile(path, []byte(largeGo(100_000)), 0o644); err != nil {
		b.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer m.Close()
	sized(m, 120, 40)
	press(m, "5 0 0 0 0 g g") // the middle
	if setup != "" {
		press(m, setup)
	}
	_ = m.View()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = m.Update(keyMsg(keys[i%len(keys)]))
		_ = m.View()
	}
}

func BenchmarkKeyToFrameMove(b *testing.B)  { benchKeys(b, "j", "k") }
func BenchmarkKeyToFrameType(b *testing.B)  { benchKeys(b, "i", "x", "esc", "u") }
func BenchmarkKeyToFrameWord(b *testing.B)  { benchKeys(b, "w", "b") }
func BenchmarkKeyToFramePage(b *testing.B)  { benchKeys(b, "ctrl+d", "ctrl+u") }
func BenchmarkKeyToFrameSplit(b *testing.B) { benchKeys(b, "x", ";") }

// BenchmarkManyCursorsMove moves 25,000 cursors, one on each "comment"
// in the file (10 ms): a grapheme boundary between ASCII characters is
// known without segmenting the line around it (87 ms).
func BenchmarkManyCursorsMove(b *testing.B) {
	benchKeysAfter(b, "% s "+keysOfText("comment")+" enter", "l", "h")
}

// BenchmarkManyCursorsType types and deletes at 25,000 cursors (15 ms):
// the edits are applied in one pass over the text, not one rope edit
// each (70 ms).
func BenchmarkManyCursorsType(b *testing.B) {
	benchKeysAfter(b, "% s "+keysOfText("comment")+" enter i", "a", "backspace")
}

// BenchmarkDiagnosticsPicker lists 20,000 diagnostics, as a linter on
// generated code reports (22 ms): the working folder is asked for once,
// not for each (78 ms).
func BenchmarkDiagnosticsPicker(b *testing.B) {
	path := filepath.Join(b.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x bad y\n", 20000)), 0o644); err != nil {
		b.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer m.Close()
	ds := make([]editor.Diagnostic, 20000)
	for i := range ds {
		ds[i] = editor.Diagnostic{From: i*8 + 2, To: i*8 + 5, Severity: editor.SeverityError, Message: "bad"}
	}
	m.b.ed.SetDiagnostics(ds)
	for b.Loop() {
		if len(m.diagnosticItems(false)) != 20000 {
			b.Fatal("not every diagnostic is listed")
		}
	}
}

// BenchmarkManyDiagnosticsKeys moves and types in a file with 100,000
// diagnostics (1.2 ms): each frame finds those from the window's top on
// once, by where they start, rather than looking through all of them
// for each line shown (4.7 ms).
func BenchmarkManyDiagnosticsKeys(b *testing.B) {
	path := filepath.Join(b.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x bad y\n", 100000)), 0o644); err != nil {
		b.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer m.Close()
	sized(m, 120, 40)
	ds := make([]editor.Diagnostic, 100000)
	for i := range ds {
		ds[i] = editor.Diagnostic{From: i*8 + 2, To: i*8 + 5, Severity: editor.SeverityError, Message: "bad"}
	}
	m.b.ed.SetDiagnostics(ds)
	press(m, "5 0 0 0 0 g")
	keys := []string{"j", "k", "i", "a", "backspace", "esc"}
	for i := 0; b.Loop(); i++ {
		m.Update(keyMsg(keys[i%len(keys)]))
		_ = m.View()
	}
}

// BenchmarkKeyToFrameExpand grows and shrinks the selection by the
// brackets around it (1.6 ms): the scans for each kind of pair jump
// between its characters in the text as a string, rather than read the
// rope a character at a time (57 ms).
func BenchmarkKeyToFrameExpand(b *testing.B) { benchKeysAfter(b, "w", "alt+o", "alt+i") }

// BenchmarkKeyToFrameSearch goes to the next match: found from the
// cursor on (0.4 ms), not among all matches in the file (30 ms).
func BenchmarkKeyToFrameSearch(b *testing.B) {
	benchKeysAfter(b, "/ "+keysOfText("comment")+" enter", "n")
}

// BenchmarkKeyToFrameSearchBack goes to the previous match: found in a
// window before the cursor (1.1 ms), not among all matches in the file
// (30 ms).
func BenchmarkKeyToFrameSearchBack(b *testing.B) {
	benchKeysAfter(b, "/ "+keysOfText("comment")+" enter", "N")
}

// BenchmarkKeyToFrameSearchBackWrap goes to the previous match of the
// one match in the file, wrapping around (32 ms): the text before the
// cursor is read to know it has none, the last match is then found in
// windows from the end, not among all matches in the file (58 ms).
func BenchmarkKeyToFrameSearchBackWrap(b *testing.B) {
	benchKeysAfter(b, "/ "+keysOfText("f24999[(]")+" enter", "N")
}

// BenchmarkLongLineType types at the start of one 2 MB line, as in
// minified JavaScript: only the rows shown are laid out again (about
// 0.5 ms; laying out the whole line cost 50 ms, 250 ms before its
// allocations were cut).
func BenchmarkLongLineType(b *testing.B) {
	path := filepath.Join(b.TempDir(), "min.js")
	line := strings.Repeat("var a=function(b){return b+1};", 2_000_000/31)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o644); err != nil {
		b.Fatal(err)
	}
	m, err := Open([]string{path}, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer m.Close()
	sized(m, 120, 40)
	_ = m.View()
	keys := []string{"i", "x", "esc", "u"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = m.Update(keyMsg(keys[i%len(keys)]))
		_ = m.View()
	}
}

// BenchmarkStartToFirstFrame measures the design's other target: opening
// a file without a config to the first frame (under 50 ms).
func BenchmarkStartToFirstFrame(b *testing.B) {
	path := filepath.Join(b.TempDir(), "main.go")
	if err := os.WriteFile(path, []byte(largeGo(2_000)), 0o644); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < b.N; i++ {
		m, err := Open([]string{path}, Options{})
		if err != nil {
			b.Fatal(err)
		}
		sized(m, 120, 40)
		_ = m.View()
		m.Close()
	}
}

// BenchmarkStartWithConfig measures opening a file with the starter
// config, loaded and run in Zirric, to the first frame (under 150 ms).
func BenchmarkStartWithConfig(b *testing.B) {
	dir := b.TempDir()
	cfg := filepath.Join(dir, "config")
	if err := config.Init(cfg); err != nil {
		b.Fatal(err)
	}
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(largeGo(2_000)), 0o644); err != nil {
		b.Fatal(err)
	}
	// The built-in servers, which the starter config names, none of them
	// able to start: no real server runs in a test.
	servers := lsp.Defaults()
	for i := range servers {
		servers[i].Command = []string{"hang-test-no-such-server"}
	}
	for i := 0; i < b.N; i++ {
		m, err := Open([]string{path}, Options{ConfigDir: cfg, Config: config.Options{RegistryFS: memfs.New()}, Servers: servers})
		if err != nil {
			b.Fatal(err)
		}
		if m.isError {
			b.Fatal(m.message)
		}
		sized(m, 120, 40)
		_ = m.View()
		m.Close()
	}
}

// Typing at the end of a 2 MB line, as in minified files: only what
// follows the change is laid out again.
func BenchmarkTypeAtEndOfLongLine(b *testing.B) {
	for _, wrap := range []bool{true, false} {
		b.Run(map[bool]string{true: "wrap", false: "nowrap"}[wrap], func(b *testing.B) {
			line := strings.Repeat("var a=function(b){return b+1};", 2_000_000/31)
			m := sized(New("min.js", line+"\n", Options{}), 120, 40)
			if !wrap {
				cmdline(m, "set soft-wrap.enable false")
			}
			press(m, "g l i")
			_ = m.View()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = m.Update(keyMsg("x"))
				_ = m.View()
			}
		})
	}
}

// Moving about near the end of a 5 MB line, soft-wrapped: j, k and
// ctrl+d use the layouts drawing kept, and the column is counted from
// close by.
func BenchmarkMoveAtEndOfLongLine(b *testing.B) {
	line := strings.Repeat("var a=function(b){return b+1};", 5_000_000/31)
	for _, keys := range []string{"k j", "ctrl+u ctrl+d", "b w"} {
		b.Run(strings.ReplaceAll(keys, " ", "_"), func(b *testing.B) {
			m := sized(New("min.js", line+"\n", Options{}), 120, 40)
			press(m, "g l k k")
			_ = m.View()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for _, k := range strings.Fields(keys) {
					press(m, k)
					_ = m.View()
				}
			}
		})
	}
}

// Typing half a page before the end of a 5 MB line, soft-wrapped: the
// rows below the cursor are laid out on from those above it.
func BenchmarkTypeNearEndOfLongLine(b *testing.B) {
	line := strings.Repeat("var a=function(b){return b+1};", 5_000_000/31)
	m := sized(New("min.js", line+"\n", Options{}), 120, 40)
	press(m, "g l ctrl+u i")
	_ = m.View()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = m.Update(keyMsg("x"))
		_ = m.View()
	}
}

// BenchmarkSwitchCaseInZirric measures ~ on a selection of about a
// megabyte: a built-in command written in Zirric (hang.zirr), looping
// over the selection's characters.
func BenchmarkSwitchCaseInZirric(b *testing.B) {
	big := strings.Repeat("Hello, World! Grüße. ", 50_000)
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		m, err := Open(nil, Options{ConfigDir: b.TempDir(), Config: config.Options{RegistryFS: memfs.New()}, PluginWait: time.Minute})
		if err != nil {
			b.Fatal(err)
		}
		writable(m.b, func() { _ = m.b.ed.ApplyEdits([]text.Edit{{Text: big}}) })
		d := drive(b, m)
		d.press("%")
		b.StartTimer()
		d.press("~")
		b.StopTimer()
		if got := m.b.ed.Text().String(); !strings.HasPrefix(got, "hELLO, wORLD! gRÜSSE.") && !strings.HasPrefix(got, "hELLO, wORLD! gRÜßE.") {
			b.Fatalf("~: %.40q, %s", got, m.message)
		}
		m.Close()
	}
}

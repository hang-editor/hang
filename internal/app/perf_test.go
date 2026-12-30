package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
func benchKeys(b *testing.B, keys ...string) {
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

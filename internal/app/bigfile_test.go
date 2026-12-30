package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// A jump to the end of a long, soft-wrapped file scrolls at once: it used
// to recount every line above the cursor for each row it scrolled.
func TestJumpToTheEndOfALongFile(t *testing.T) {
	const lines = 20000
	var sb strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	dir := writeFiles(t, map[string]string{"long.txt": sb.String()})
	m, err := Open([]string{filepath.Join(dir, "long.txt")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 20)
	press(m, "g e")
	if !strings.Contains(frame(m), fmt.Sprintf("ine %d", lines-1)) {
		t.Fatalf("the last line is not on screen:\n%s", frame(m))
	}
	press(m, "g g")
	if !strings.Contains(frame(m), "ine 0\n") {
		t.Fatalf("the first line is not on screen:\n%s", frame(m))
	}
}

package syntax

import (
	"strings"
	"testing"
	"time"
)

// Telling a large file's language reads its first lines: a log of
// megabytes opens at once, and a script is still told by its first line.
func TestLexerReadsTheStart(t *testing.T) {
	log := strings.Repeat("2026-12-31 07:00:00 INFO something happened here with id 12345\n", 100_000)
	start := time.Now()
	if l := Lexer("big.log", log); l != nil {
		t.Logf("a log is %s", l.Config().Name)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("telling a 6 MB log's language took %v", took)
	}
	script := "#!/bin/bash\n" + strings.Repeat("echo \"$PWD\"\n", 100_000)
	if l := Lexer("run", script); l == nil || l.Config().Name != "Bash" {
		t.Errorf("a script with a shebang: %v", l)
	}
}

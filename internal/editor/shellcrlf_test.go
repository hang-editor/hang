package editor

import (
	"context"
	"testing"
)

// A program's output goes into a file with CRLF line breaks with CRLF
// line breaks.
func TestShellOutputKeepsCRLF(t *testing.T) {
	e := NewHelix("one\r\ntwo\r\n")
	e.SetLineEnding("")
	e.Shared().Shell = func(_ context.Context, cmd string, input *string) (string, error) { return "a\nb\n", nil }
	e.RunShell("x", "insert-output")
	if got := e.Text().String(); got != "a\r\nbone\r\ntwo\r\n" {
		t.Errorf("got %q", got)
	}
}

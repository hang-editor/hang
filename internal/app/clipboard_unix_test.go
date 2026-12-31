//go:build unix

package app

import (
	"strings"
	"testing"
	"time"
)

// A clipboard tool that hangs is stopped, so yanking and pasting do not
// stop hang with it.
func TestClipboardToolHangs(t *testing.T) {
	defer func(d time.Duration) { clipboardTimeout = d }(clipboardTimeout)
	clipboardTimeout = 200 * time.Millisecond
	c := &commandClipboard{copy: []string{"sleep", "10"}, paste: []string{"sleep", "10"}}
	start := time.Now()
	err := c.Write(false, "text")
	if err == nil || !strings.Contains(err.Error(), "sleep did not finish within 200ms") || !strings.Contains(err.Error(), "keeps the text") {
		t.Errorf("writing: %v", err)
	}
	if _, err := c.Read(false); err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Errorf("reading: %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v", took)
	}
	// A tool that answers is read as before.
	c = &commandClipboard{copy: []string{"cat"}, paste: []string{"echo", "pasted"}}
	if err := c.Write(false, "text"); err != nil {
		t.Errorf("cat: %v", err)
	}
	if s, err := c.Read(false); err != nil || s != "pasted\n" {
		t.Errorf("echo: %q, %v", s, err)
	}
}

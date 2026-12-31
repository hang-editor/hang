package picker

import (
	"strings"
	"testing"
)

// Control characters in a title, labels or the query are drawn as
// pictures, not written to the terminal.
func TestControlCharactersAreShown(t *testing.T) {
	p := New("t\x1b]0;X\x07")
	p.SetItems([]Item{{Label: "sym\x1b]0;T\x07bol"}, {Label: "plain"}})
	p.SetQuery("sym\x1b")
	v, _ := p.View(60, 10)
	if strings.Contains(v, "\x07") || strings.Contains(v, "\x1b]") {
		t.Errorf("the picker writes controls: %q", v)
	}
	if !strings.Contains(v, "␛") {
		t.Errorf("no picture of the escape: %q", v)
	}
}

// A long title of wide letters keeps its end and the box its height.
func TestWideTitle(t *testing.T) {
	p := New("/home/" + strings.Repeat("文書", 20) + "/end")
	p.SetItems([]Item{{Label: "a"}})
	v, _ := p.View(40, 10)
	lines := strings.Split(v, "\n")
	if len(lines) != 10 || !strings.Contains(lines[1], "書/end") {
		t.Errorf("%d lines:\n%s", len(lines), v)
	}
}

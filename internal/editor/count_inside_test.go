package editor

import "testing"

// A count typed after a menu's key counts as one typed before it.
func TestCountAfterMenuKey(t *testing.T) {
	text := ""
	for i := 0; i < 12; i++ {
		text += "line\n"
	}
	for _, seq := range []string{"g 3 g", "g 1 0 g", "1 0 g g"} {
		e := New(text, HelixModes(), "normal")
		e.HandleKeys(seq)
		want := map[string]int{"g 3 g": 2, "g 1 0 g": 9, "1 0 g g": 9}[seq]
		if got := e.text.ByteToLine(e.sel.PrimaryRange().Cursor(e.text)); got != want {
			t.Errorf("%s: line %d, want %d", seq, got, want)
		}
	}
}

package app

import "testing"

func TestCursorDoesNotBlinkByDefault(t *testing.T) {
	m := sized(New("a.txt", "x\n", Options{}), 40, 8)
	if v := m.View(); v.Cursor == nil || v.Cursor.Blink {
		t.Errorf("cursor %+v, want a steady one", v.Cursor)
	}
	press(m, ":") // the prompt's cursor too
	if v := m.View(); v.Cursor == nil || v.Cursor.Blink {
		t.Errorf("prompt cursor %+v", v.Cursor)
	}
	press(m, "esc")
	cmdline(m, "set cursor-blink true")
	if v := m.View(); v.Cursor == nil || !v.Cursor.Blink {
		t.Errorf("cursor-blink true: %+v", v.Cursor)
	}
}

package app

import "testing"

func TestResizeWindows(t *testing.T) {
	m := New("a.txt", "text", Options{})
	sized(m, 81, 20) // two windows of 40 columns and a border
	press(m, "ctrl+w v")
	left, right := m.windows()[0], m.windows()[1]
	if left.w != 40 || right.w != 40 {
		t.Fatalf("widths %d %d", left.w, right.w)
	}
	// The focus is on the new, right window; it is the last, so it takes
	// from its left neighbour.
	press(m, "5 ctrl+w >")
	if right.w != 45 || left.w != 35 {
		t.Errorf("after 5 ctrl+w >: %d %d", left.w, right.w)
	}
	press(m, "ctrl+w <")
	if right.w != 44 {
		t.Errorf("after ctrl+w <: %d", right.w)
	}
	// The proportions stay when the terminal resizes.
	sized(m, 161, 20)
	if right.w <= left.w {
		t.Errorf("after a resize: %d %d", left.w, right.w)
	}
	// Nothing wider than the room, and the neighbour keeps a column.
	press(m, "2 0 0 ctrl+w >")
	if left.w < 1 || left.w+right.w != 160 {
		t.Errorf("growing past the room: %d %d", left.w, right.w)
	}
	press(m, "ctrl+w =")
	if left.w != 80 || right.w != 80 {
		t.Errorf("after ctrl+w =: %d %d", left.w, right.w)
	}
	// Heights need a split stacked: there is none.
	press(m, "ctrl+w +")
	if !m.isError {
		t.Error("growing the height without a stacked split")
	}
	press(m, "esc ctrl+w s 3 ctrl+w +")
	top, bottom := m.windows()[1], m.windows()[2]
	if bottom.h != top.h+6 && bottom.h != top.h+7 {
		t.Errorf("heights %d %d", top.h, bottom.h)
	}
}

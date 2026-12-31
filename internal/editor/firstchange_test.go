package editor

import (
	"math/rand"
	"testing"

	"github.com/hang-editor/hang/internal/text"
)

// FirstChangeSince never lies after where the composed changes first
// change the text, and finds a change whenever they make one.
func TestFirstChangeSince(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 500 {
		e := NewHelix("hello world, one two three\nfour five six\n")
		v := e.Version()
		for range 1 + r.Intn(5) {
			n := e.Text().Len()
			from := r.Intn(n + 1)
			to := min(n, from+r.Intn(4))
			ins := []string{"", "x", "ab", "\n"}[r.Intn(4)]
			if from == to && ins == "" {
				ins = "y"
			}
			e.Apply(text.NewChangeSet(n, []text.Edit{{From: from, To: to, Text: ins}}), nil)
		}
		cs, ok := e.ChangesSince(v)
		got, ok2 := e.FirstChangeSince(v)
		if !ok || !ok2 {
			t.Fatal("version too old")
		}
		want := cs.FirstChange()
		if want >= 0 && (got < 0 || got > want) {
			t.Fatalf("first change %d, composed %d", got, want)
		}
	}
	e := NewHelix("abc\n")
	if got, ok := e.FirstChangeSince(e.Version()); !ok || got != -1 {
		t.Errorf("no change: %d, %v", got, ok)
	}
}

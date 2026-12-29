package editor

import (
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

func TestCommandsHaveUniqueNames(t *testing.T) {
	if got, want := len(CommandNames()), len(builtinCommands()); got != want {
		t.Errorf("%d names for %d commands", got, want)
	}
	if c, ok := CommandByName("move_next_word_start"); !ok || c != MoveNextWordStart {
		t.Error("move_next_word_start not found")
	}
}

func TestPluginEditsAndUndo(t *testing.T) {
	e := NewHelix("one two")
	v := e.Version()
	if err := e.ApplyEdits([]text.Edit{{From: 4, To: 7, Text: "TWO"}, {From: 0, To: 3, Text: "ONE"}}); err != nil {
		t.Fatal(err)
	}
	e.Commit()
	if e.Text().String() != "ONE TWO" || e.Version() == v {
		t.Fatalf("text %q version %d", e.Text().String(), e.Version())
	}
	for _, bad := range [][]text.Edit{{{From: 5, To: 9}}, {{From: 0, To: 3}, {From: 2, To: 4}}, {{From: 3, To: 1}}} {
		if err := e.ApplyEdits(bad); err == nil {
			t.Errorf("%+v should be refused", bad)
		}
	}
	e.HandleKey("u")
	if e.Text().String() != "one two" {
		t.Errorf("undo: %q", e.Text().String())
	}
}

func TestSelectRanges(t *testing.T) {
	e := NewHelix("abcdef")
	if err := e.SelectRanges([]text.Range{{Anchor: 4, Head: 6}, {Anchor: 0, Head: 2}}); err != nil {
		t.Fatal(err)
	}
	sel := e.Selection()
	if sel.Len() != 2 || sel.PrimaryRange() != (text.Range{Anchor: 4, Head: 6}) {
		t.Errorf("selection %+v", sel)
	}
	if err := e.SelectRanges([]text.Range{{Anchor: 0, Head: 7}}); err == nil {
		t.Error("a range past the end should be refused")
	}
}

func TestSetModesKeepsTheActiveMode(t *testing.T) {
	e := NewHelix("abc")
	e.HandleKeys("i")
	modes := HelixModes()
	modes[0].Keys.Rebind("Q", PluginAction("plugin", "test", "the plugin"))
	e.SetModes(modes, "normal")
	if e.Mode().Name != "insert" {
		t.Errorf("mode %s", e.Mode().Name)
	}
	e.HandleKeys("esc Q")
	effs := e.TakeEffects()
	if len(effs) != 1 || !strings.Contains(effs[0].(CallPlugin).Plugin.(string), "plugin") {
		t.Errorf("effects %+v", effs)
	}
}

func TestChangesSince(t *testing.T) {
	e := NewHelix("one two")
	before := e.Text()
	v := e.Version()
	e.HandleKeys("w d i x y esc u U")
	cs, ok := e.ChangesSince(v)
	if !ok {
		t.Fatal("no changes")
	}
	if got := cs.Apply(before).String(); got != e.Text().String() {
		t.Errorf("composed changes give %q, text is %q", got, e.Text().String())
	}
	if _, ok := e.ChangesSince(v - 1); ok {
		t.Error("a version before the editor existed")
	}
	for i := 0; i < maxLog+1; i++ {
		e.InsertText("z")
	}
	if _, ok := e.ChangesSince(v); ok {
		t.Error("a version older than the log")
	}
}

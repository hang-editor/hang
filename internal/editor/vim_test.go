package editor

import (
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/keys"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// The Vim test preset proves the engine runs operator-then-motion with the
// same motions as Helix. It is not the planned Vim preset, only enough of
// one to test the order.

var currentLine = &Motion{Name: "current_line", Linewise: true, Move: func(in MotionInput) (text.Range, bool) {
	return text.Point(in.Range.Cursor(in.Text)), true
}}

func vimModes() []*Mode {
	normal := keys.New("normal")
	for _, b := range []struct {
		key string
		m   *Motion
	}{{"h", MoveCharLeft}, {"l", MoveCharRight}, {"j", MoveLineDown}, {"k", MoveLineUp},
		{"w", MoveNextWordStart}, {"b", MovePrevWordStart}, {"e", MoveNextWordEnd},
		{"f", FindNextChar}, {"t", FindTillChar}, {"$", GotoLineEnd}, {"0", GotoLineStart}} {
		normal.MustBind(b.key, b.m)
	}
	normal.MustBind("x", &Action{Name: "delete_char", Run: func(e *Editor, c Ctx) { e.deleteSelection(c, true) }})
	normal.MustBind("i", InsertMode)
	normal.MustBind("u", UndoAction)
	normal.MustBind("d", &Action{Name: "delete_operator", Run: func(e *Editor, c Ctx) {
		e.PushOperator("operator", DeleteSelection, c)
	}})
	normal.MustBind("c", &Action{Name: "change_operator", Run: func(e *Editor, c Ctx) {
		e.PushOperator("operator", &Action{Name: "change", Run: func(e *Editor, c Ctx) {
			e.deleteSelection(c, true)
			e.SetMode("insert")
		}}, c)
	}})

	operator := keys.New("operator")
	operator.Parent = normal
	operator.MustBind("d", currentLine)
	operator.MustBind("c", currentLine)

	insert := keys.New("insert")
	insert.MustBind("esc", NormalMode)
	insert.MustBind("backspace", DeleteCharBackward)

	return []*Mode{
		{Name: "normal", Keys: normal, Motion: Caret, Counts: true},
		{Name: "select", Keys: normal, Motion: Extend},
		{Name: "operator", Keys: operator, Motion: Operate, Counts: true},
		{Name: "insert", Keys: insert, Insert: true, Cursor: Bar},
	}
}

func TestVimOperatorThenMotion(t *testing.T) {
	const doc = "one two three\nfour five\n"
	for _, c := range []struct {
		keys, want string
	}{
		{"w", "one ^two three\nfour five\n"},
		{"e", "on^e two three\nfour five\n"},
		{"w w b", "one ^two three\nfour five\n"},
		{"d w", "^two three\nfour five\n"},
		{"d e", "^ two three\nfour five\n"},
		{"2 d w", "^three\nfour five\n"},
		{"d 2 w", "^three\nfour five\n"},
		{"w d b", "^two three\nfour five\n"},
		{"d f w", "^o three\nfour five\n"},
		{"d t w", "^wo three\nfour five\n"},
		// Vim would pull the caret back onto the space; resting on the line
		// break is Helix's rule, and the Vim preset will clamp it.
		{"w d $", "one ^\nfour five\n"},
		{"d d", "^four five\n"},
		{"d j", "^"},
		{"j d k", "^"},
		{"d esc", "^one two three\nfour five\n"},
		{"d esc w", "one ^two three\nfour five\n"},
		{"d x", "^one two three\nfour five\n"},
		{"x x", "^e two three\nfour five\n"},
		// Vim's "c w" acts like "c e"; that exception belongs to the preset.
		{"c w X esc", "X^two three\nfour five\n"},
		{"c e X esc", "X^ two three\nfour five\n"},
		{"d w u", "^one two three\nfour five\n"},
	} {
		e := New(doc, vimModes(), "normal")
		e.HandleKeys(c.keys)
		if e.Mode().Name != "normal" {
			t.Errorf("%q: left in mode %s", c.keys, e.Mode().Name)
		}
		if got := markCursors(e.Text(), e.Selection()); got != c.want {
			t.Errorf("%q\n got  %q\n want %q", c.keys, got, c.want)
		}
	}
}

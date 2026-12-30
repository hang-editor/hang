package app

import (
	"strings"
	"testing"
)

// TestTutorExercises does every exercise of the tutor with the keys it
// gives, from the exercise line's first character, so the tutor cannot
// teach keys that do something else.
func TestTutorExercises(t *testing.T) {
	for _, c := range []struct{ line, keys, want string }{
		{"Thhe cow jumped over the moon.", "l d", "The cow jumped over the moon."},
		{"The cow over the moon.", "w w a " + keysOfText("jumped ") + " esc", "The cow jumped over the moon."},
		{"The cow jumped over the moon", "g l a . esc", "The cow jumped over the moon."},
		{"The cow cow jumped over the moon.", "w w d", "The cow jumped over the moon."},
		{"The cow jumped over the sun.", "f s m i w c " + keysOfText("moon") + " esc", "The cow jumped over the moon."},
		{"delete me", "x d", ""},
		{"Copy me", "w y p", "Copy Copy me"},
		{"the moon and the moon", "/ " + keysOfText("moon") + " enter n d", "the moon and the "},
		{"cow cow cow", "% s " + keysOfText("cow") + " enter c " + keysOfText("dog") + " esc", "dog dog dog"},
	} {
		if !strings.Contains(tutorText, "\n"+c.line+"\n") {
			t.Errorf("the tutor has no exercise line %q", c.line)
			continue
		}
		// The exercise line between others, as in the tutor.
		m := New("", "above\n"+c.line+"\nbelow\n", Options{})
		sized(m, 80, 10)
		press(m, "j g h "+c.keys)
		got := strings.Split(m.b.ed.Text().String(), "\n")
		if c.want == "" {
			if len(got) != 3 || got[1] != "below" {
				t.Errorf("%q with %s: %q", c.line, c.keys, got)
			}
			continue
		}
		if got[1] != c.want {
			t.Errorf("%q with %s: %q, want %q", c.line, c.keys, got[1], c.want)
		}
	}
}

func TestTutorCommand(t *testing.T) {
	m := New("a.txt", "x", Options{})
	sized(m, 80, 10)
	press(m, ": t u t o r enter")
	if m.b.title != "[tutor]" || !strings.HasPrefix(m.b.ed.Text().String(), "hang tutor") || m.b.path != "" {
		t.Fatalf("buffer %q", m.b.name())
	}
}

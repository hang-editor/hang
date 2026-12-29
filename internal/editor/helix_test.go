package editor

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"code.knabel.dev/zirric-lang/hang/internal/keys"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// helixCase is one key sequence and what Helix 25.07.1 made of it, recorded
// by tools/helix-oracle. See that script for how extents and cursors are
// written.
type helixCase struct {
	Name    string `json:"name"`
	Text    string `json:"text"`
	Keys    string `json:"keys"`
	Extents string `json:"extents"`
	Cursors string `json:"cursors"`
}

// markExtents writes "|" at both ends of every range, as Helix's `ms|` does.
func markExtents(t text.Rope, sel text.Selection) string {
	var marks []int
	for _, r := range sel.Ranges {
		marks = append(marks, r.From(), r.To())
	}
	return insertMarks(t, marks, "|")
}

// markCursors writes "^" before every cursor, as `; i^` does.
func markCursors(t text.Rope, sel text.Selection) string {
	seen := map[int]bool{}
	var marks []int
	for _, r := range sel.Ranges {
		if c := r.Cursor(t); !seen[c] {
			seen[c] = true
			marks = append(marks, c)
		}
	}
	return insertMarks(t, marks, "^")
}

func insertMarks(t text.Rope, marks []int, mark string) string {
	sort.Ints(marks)
	s := t.String()
	var b strings.Builder
	last := 0
	for _, m := range marks {
		b.WriteString(s[last:m])
		b.WriteString(mark)
		last = m
	}
	b.WriteString(s[last:])
	return b.String()
}

func TestMatchesHelix(t *testing.T) {
	data, err := os.ReadFile("testdata/helix_expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []helixCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			e := NewHelix(c.Text)
			feedWithPrompts(e, c.Keys+" esc")
			if got := markExtents(e.Text(), e.Selection()); got != c.Extents {
				t.Errorf("keys %q on %q\nextents got  %q\n        want %q", c.Keys, c.Text, got, c.Extents)
			}
			if got := markCursors(e.Text(), e.Selection()); got != c.Cursors {
				t.Errorf("keys %q on %q\ncursors got  %q\n        want %q", c.Keys, c.Text, got, c.Cursors)
			}
		})
	}
}

// feedWithPrompts types keys, answering the prompts commands open the way
// the program's prompt line does.
func feedWithPrompts(e *Editor, seq string) {
	var prompt *OpenPrompt
	var input []rune
	for _, k := range keys.Sequence(seq) {
		if prompt != nil {
			switch k {
			case "enter":
				p := prompt
				prompt = nil
				p.Submit(e, string(input))
				e.Commit()
			case "esc":
				prompt = nil
			case "backspace":
				if len(input) > 0 {
					input = input[:len(input)-1]
				}
			default:
				input = append(input, []rune(keys.KeyText(k))...)
			}
			continue
		}
		e.HandleKey(k)
		for _, eff := range e.TakeEffects() {
			if p, ok := eff.(OpenPrompt); ok {
				prompt, input = &p, nil
			}
		}
	}
}

package editor

import (
	"sync"

	"encoding/json"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/diff"
	"github.com/hang-editor/hang/internal/shell"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/text"
)

// helixCase is one key sequence and what Helix 25.07.1 made of it, recorded
// by tools/helix-oracle. See that script for how extents and cursors are
// written.
type helixCase struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Keys string `json:"keys"`
	// Base is the text committed to git, for change navigation.
	Base *string `json:"base"`
	// Autopairs runs the case with Helix's auto-pairs, which the others
	// leave off.
	Autopairs bool   `json:"autopairs"`
	Extents   string `json:"extents"`
	Cursors   string `json:"cursors"`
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
			e.Shared().Shell = shell.Runner(shell.Default)
			e.Shared().AutoPairs = c.Autopairs
			// Helix's keys where hang's differ.
			_ = e.Modes()["normal"].Keys.Rebind("X", ExtendToLineBounds)
			if c.Base != nil {
				e.SetDiff(diff.Compare(*c.Base, c.Text))
			}
			for _, k := range strings.Fields(c.Keys + " esc") {
				e.HandleKey(k)
				runCommandLines(e)
			}
			if got := markExtents(e.Text(), e.Selection()); got != c.Extents {
				t.Errorf("keys %q on %q\nextents got  %q\n        want %q", c.Keys, c.Text, got, c.Extents)
			}
			if got := markCursors(e.Text(), e.Selection()); got != c.Cursors {
				t.Errorf("keys %q on %q\ncursors got  %q\n        want %q", c.Keys, c.Text, got, c.Cursors)
			}
		})
	}
}

// runCommandLines runs the typable commands the oracle cases use, which
// the app otherwise runs.
func runCommandLines(e *Editor) {
	for _, eff := range e.TakeEffects() {
		if b, ok := eff.(CallBuiltin); ok {
			runBuiltin(e, b)
			continue
		}
		cl, ok := eff.(CommandLine)
		if !ok {
			continue
		}
		f := strings.Fields(cl.Line)
		// Helix's text area in the oracle's 120 columns, beside its gutter.
		if len(f) == 3 && f[0] == "set" && f[1] == "soft-wrap.enable" {
			if f[2] == "true" {
				e.SetSoftWrap(113)
			} else {
				e.SetSoftWrap(0)
			}
		}
		if len(f) > 0 && f[0] == "reflow" {
			w := DefaultTextWidth
			if len(f) > 1 {
				w, _ = strconv.Atoi(f[1])
			}
			e.ReflowSelections(w)
		}
	}
}

// X is x upwards (hang's own): it selects the line, then grows by the
// lines above, the cursor on top; a count grows by more.
func TestExtendLineAbove(t *testing.T) {
	for _, c := range []struct{ keys, extents, cursors string }{
		{"j j X", "one\ntwo\n|three\n|four\n", "one\ntwo\n^three\nfour\n"},
		{"j j X X", "one\n|two\nthree\n|four\n", "one\n^two\nthree\nfour\n"},
		{"j j X 2 X", "|one\ntwo\nthree\n|four\n", "^one\ntwo\nthree\nfour\n"},
		{"j j X X X X", "|one\ntwo\nthree\n|four\n", "^one\ntwo\nthree\nfour\n"},
		{"j j x X", "one\n|two\nthree\n|four\n", "one\n^two\nthree\nfour\n"},
	} {
		e := NewHelix("one\ntwo\nthree\nfour\n")
		for _, k := range strings.Fields(c.keys) {
			e.HandleKey(k)
		}
		if got := markExtents(e.Text(), e.Selection()); got != c.extents {
			t.Errorf("%q: extents %q, want %q", c.keys, got, c.extents)
		}
		if got := markCursors(e.Text(), e.Selection()); got != c.cursors {
			t.Errorf("%q: cursors %q, want %q", c.keys, got, c.cursors)
		}
	}
}

// builtinHost runs hang's default config, for the built-in commands
// written in Zirric.
var builtinHost = sync.OnceValues(func() (*config.Host, error) {
	h, _, err := config.LoadDefault(config.Options{RegistryFS: memfs.New()})
	return h, err
})

// runBuiltin carries out a built-in command written in Zirric as the app
// does: it calls hang.builtinCommands and applies the edits and
// selections the command answers with.
func runBuiltin(e *Editor, b CallBuiltin) {
	h, err := builtinHost()
	if err != nil {
		panic(err)
	}
	p := h.Builtin(b.Name)
	if p == nil {
		panic("no built-in command " + b.Name)
	}
	r := <-h.Call(p, config.Snapshot{Text: e.Text(), Selection: e.Selection(), Mode: e.Mode().Name, Count: b.Ctx.Count, HasCount: b.Ctx.HasCount, Register: b.Ctx.Register, Answer: config.Arguments{}})
	if r.Err != nil {
		panic(r.Err)
	}
	for _, eff := range r.Effects {
		switch eff := eff.(type) {
		case config.Edit:
			if err := e.ApplyEdits(eff.Edits); err != nil {
				panic(err)
			}
		case config.Select:
			if err := e.SelectRanges(eff.Ranges); err != nil {
				panic(err)
			}
		}
	}
	if !e.Mode().Insert {
		e.Commit()
	}
}

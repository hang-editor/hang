package lsp

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"

	"typefox.dev/lsp"

	"code.knabel.dev/zirric-lang/hang/internal/text"
)

func TestPositions(t *testing.T) {
	s := "aé😀b\nx\n"
	r := text.NewRope(s)
	for _, c := range []struct {
		off       int
		u8, u16   uint32
		line      uint32
		roundTrip bool
	}{
		{0, 0, 0, 0, true},
		{1, 1, 1, 0, true},      // after a
		{3, 3, 2, 0, true},      // after é (2 bytes, 1 unit)
		{7, 7, 4, 0, true},      // after 😀 (4 bytes, 2 units)
		{8, 8, 5, 0, true},      // after b
		{9, 0, 0, 1, true},      // start of line 1
		{len(s), 0, 0, 2, true}, // the empty last line
	} {
		p8, p16 := Position(r, c.off, lsp.UTF8), Position(r, c.off, lsp.UTF16)
		if p8.Line != c.line || p8.Character != c.u8 || p16.Line != c.line || p16.Character != c.u16 {
			t.Errorf("offset %d: utf-8 %v, utf-16 %v", c.off, p8, p16)
		}
		if Offset(r, p8, lsp.UTF8) != c.off || Offset(r, p16, lsp.UTF16) != c.off {
			t.Errorf("offset %d does not round-trip", c.off)
		}
	}
	// Positions past a line's end or the text are clamped.
	if got := Offset(r, lsp.Position{Line: 0, Character: 99}, lsp.UTF16); got != 8 {
		t.Errorf("past the line end: %d", got)
	}
	if got := Offset(r, lsp.Position{Line: 9}, lsp.UTF8); got != len(s) {
		t.Errorf("past the text: %d", got)
	}
}

// applyEvents applies didChange events the way a server does.
func applyEvents(s string, events []lsp.TextDocumentContentChangeEvent, enc lsp.PositionEncodingKind) string {
	for _, e := range events {
		r := text.NewRope(s)
		from, to := Offset(r, e.Range.Start, enc), Offset(r, e.Range.End, enc)
		s = s[:from] + e.Text + s[to:]
	}
	return s
}

func TestContentChangesRebuildTheText(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	pieces := []string{"a", "é", "😀", "\n", "xy", ""}
	random := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(pieces[rnd.Intn(len(pieces))])
		}
		return b.String()
	}
	for i := 0; i < 500; i++ {
		old := text.NewRope(random(rnd.Intn(15)))
		// Random disjoint edits on grapheme-safe boundaries (rune starts).
		var bounds []int
		for p, _ := range old.String() {
			bounds = append(bounds, p)
		}
		bounds = append(bounds, old.Len())
		var edits []text.Edit
		at := 0
		for at < len(bounds) && rnd.Intn(3) > 0 {
			from := bounds[at+rnd.Intn(len(bounds)-at)]
			k := at
			for k < len(bounds) && bounds[k] < from {
				k++
			}
			to := bounds[k+rnd.Intn(len(bounds)-k)]
			edits = append(edits, text.Edit{From: from, To: to, Text: random(rnd.Intn(3))})
			for at = k; at < len(bounds) && bounds[at] <= to; at++ {
			}
		}
		cs := text.NewChangeSet(old.Len(), edits)
		want := cs.Apply(old).String()
		for _, enc := range []lsp.PositionEncodingKind{lsp.UTF8, lsp.UTF16} {
			if got := applyEvents(old.String(), ContentChanges(old, cs, enc), enc); got != want {
				t.Fatalf("%s: %q with %v gave %q, want %q", enc, old.String(), edits, got, want)
			}
		}
	}
	_ = utf16.Encode
}

func TestRootAndURI(t *testing.T) {
	dir := t.TempDir()
	if got := Path(URI(dir + "/a b.go")); got != dir+"/a b.go" {
		t.Errorf("round trip: %q", got)
	}
	if !strings.HasPrefix(URI("/x/a b"), "file:///x/a%20b") {
		t.Errorf("escaping: %s", URI("/x/a b"))
	}
	if Path("https://example.com/x") != "" {
		t.Error("only file URIs have paths")
	}
}

func TestNormalizeCapabilities(t *testing.T) {
	raw := []byte(`{"capabilities":{"hoverProvider":true,"definitionProvider":false,"textDocumentSync":2,
		"completionProvider":{"triggerCharacters":["."]},"renameProvider":{"prepareProvider":true},
		"workspace":{"workspaceFolders":{"supported":true,"changeNotifications":true}}},"serverInfo":{"name":"x"}}`)
	res, sync, openClose, err := parseInitializeResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Capabilities
	if c.HoverProvider == nil || c.DefinitionProvider != nil || sync != lsp.Incremental || !openClose {
		t.Errorf("hover %v, definition %v, sync %v, openClose %v", c.HoverProvider, c.DefinitionProvider, sync, openClose)
	}
	if c.CompletionProvider == nil || len(c.CompletionProvider.TriggerCharacters) != 1 || c.RenameProvider == nil {
		t.Errorf("options kept: %+v", c)
	}
}

func TestHoverContents(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{`"plain"`, "plain"},
		{`{"kind":"markdown","value":"*md*"}`, "*md*"},
		{`{"language":"go","value":"func F()"}`, "```go\nfunc F()\n```"},
		{`["a",{"language":"go","value":"b"}]`, "a\n\n```go\nb\n```"},
	} {
		if got := hoverContents([]byte(c.raw)); got != c.want {
			t.Errorf("%s: %q", c.raw, got)
		}
	}
	locs, err := parseLocations([]byte(`{"uri":"file:///a","range":{"start":{"line":1,"character":2},"end":{"line":1,"character":3}}}`))
	if err != nil || len(locs) != 1 || locs[0].Range.Start.Line != 1 {
		t.Errorf("single location: %+v %v", locs, err)
	}
}

package lsp

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"

	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/text"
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

func TestSnippet(t *testing.T) {
	for _, c := range []struct {
		in, out  string
		from, to int
	}{
		{"plain", "plain", 5, 5},
		{"f($1)$0", "f()", 2, 2},
		{"func ${1:name}() {\n\t$0\n}", "func name() {\n\t\n}", 5, 9},
		{"${2:b} ${1:a${3:c}}", "b ac", 2, 4},
		{`a\$b \} ${1|one,two|}`, "a$b } one", 6, 9},
		{"${TM_FILENAME:file}.$0", "file.", 5, 5},
		{"x$0y", "xy", 1, 1},
	} {
		out, from, to := Snippet(c.in)
		if out != c.out || from != c.from || to != c.to {
			t.Errorf("%q: %q %d..%d, want %q %d..%d", c.in, out, from, to, c.out, c.from, c.to)
		}
	}
}

func TestParseCompletions(t *testing.T) {
	r := `{"start":{"line":0,"character":1},"end":{"line":0,"character":3}}`
	got, err := parseCompletions([]byte(`{"isIncomplete":true,"itemDefaults":{"insertTextFormat":2,"editRange":{"insert":` + r + `,"replace":` + r + `}},"items":[
		{"label":"a"},
		{"label":"b","insertText":"bee","insertTextFormat":1,"sortText":"0"},
		{"label":"c","textEdit":{"range":` + r + `,"newText":"see"},"tags":[1]},
		{"label":"d","textEditText":"dee"}]}`))
	if err != nil || !got.Incomplete || len(got.Items) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	a, b, c, d := got.Items[0], got.Items[1], got.Items[2], got.Items[3]
	if !a.Snippet || a.Insert != "a" || a.Edit == nil || a.Replace == nil || a.SortText != "a" {
		t.Errorf("defaults: %+v", a)
	}
	if b.Snippet || b.Insert != "bee" || b.SortText != "0" {
		t.Errorf("insert text: %+v", b)
	}
	if c.Insert != "see" || c.Edit.Start.Character != 1 || c.Replace != nil || !c.Deprecated {
		t.Errorf("text edit: %+v", c)
	}
	if d.Insert != "dee" {
		t.Errorf("textEditText: %+v", d)
	}
	if l, err := parseCompletions([]byte(`[{"label":"x"}]`)); err != nil || len(l.Items) != 1 || l.Incomplete {
		t.Errorf("array: %+v %v", l, err)
	}
}

func TestParseSignature(t *testing.T) {
	s, err := parseSignature([]byte(`{"signatures":[{"label":"f(x int)","parameters":[{"label":"x int"}]},
		{"label":"g(é, y)","parameters":[{"label":[2,3]},{"label":[5,6]}],"activeParameter":1}],"activeSignature":1,"activeParameter":0}`))
	if err != nil || s.Label != "g(é, y)" || s.Label[s.ParamFrom:s.ParamTo] != "y" || s.Count != 2 {
		t.Errorf("%+v %v", s, err)
	}
	s, _ = parseSignature([]byte(`{"signatures":[{"label":"f(x int)","parameters":[{"label":"x int"}]}],"activeParameter":0}`))
	if s.Label[s.ParamFrom:s.ParamTo] != "x int" {
		t.Errorf("string label: %+v", s)
	}
	if s, err := parseSignature([]byte(`null`)); s != nil || err != nil {
		t.Errorf("null: %+v %v", s, err)
	}
}

func TestParseWorkspaceEdit(t *testing.T) {
	r := `{"start":{"line":0,"character":0},"end":{"line":0,"character":1}}`
	we, err := ParseWorkspaceEdit([]byte(`{"changes":{"file:///b":[{"range":` + r + `,"newText":"x"}],"file:///a":[]},
		"documentChanges":[{"kind":"create","uri":"file:///n","options":{"overwrite":true}},
		{"textDocument":{"uri":"file:///n","version":null},"edits":[{"range":` + r + `,"newText":"y","annotationId":"q"}]},
		{"kind":"rename","oldUri":"file:///n","newUri":"file:///m"},{"kind":"delete","uri":"file:///m","options":{"recursive":true}}]}`))
	if err != nil || len(we.Changes) != 4 {
		t.Fatalf("document changes win: %+v %v", we, err)
	}
	c := we.Changes
	if c[0].Kind != "create" || !c[0].Overwrite || c[1].URI != "file:///n" || c[1].Version != nil || c[1].Edits[0].NewText != "y" ||
		c[2].URI != "file:///n" || c[2].NewURI != "file:///m" || c[3].Kind != "delete" || !c[3].Recursive {
		t.Errorf("%+v", c)
	}
	we, _ = ParseWorkspaceEdit([]byte(`{"changes":{"file:///b":[{"range":` + r + `,"newText":"x"}],"file:///a":[]}}`))
	if len(we.Changes) != 2 || we.Changes[0].URI != "file:///a" {
		t.Errorf("changes in uri order: %+v", we)
	}
	a, err := parseAction([]byte(`{"title":"t","command":"do","arguments":[1]}`))
	if err != nil || a.Command == nil || a.Command.Command != "do" || len(a.Command.Arguments) != 1 {
		t.Errorf("bare command: %+v %v", a, err)
	}
	a, _ = parseAction([]byte(`{"title":"t","kind":"quickfix","disabled":{"reason":"no"},"command":{"title":"c","command":"x"},"edit":{"changes":{}}}`))
	if a.Disabled != "no" || a.Command.Command != "x" || a.Edit == nil {
		t.Errorf("code action: %+v", a)
	}
}

func TestParseSymbols(t *testing.T) {
	r := `{"start":{"line":1,"character":2},"end":{"line":1,"character":3}}`
	syms, err := parseSymbols([]byte(`[{"name":"F","kind":12,"range":`+r+`,"selectionRange":`+r+`,"children":[{"name":"x","kind":13,"range":`+r+`,"selectionRange":`+r+`}]}]`), "file:///a")
	if err != nil || len(syms) != 2 || syms[1].Container != "F" || syms[1].Location.URI != "file:///a" || KindName(syms[0].Kind) != "function" {
		t.Errorf("document symbols: %+v %v", syms, err)
	}
	syms, err = parseSymbols([]byte(`[{"name":"G","kind":5,"containerName":"p","location":{"uri":"file:///b","range":`+r+`}},{"name":"H","kind":5,"location":{"uri":"file:///c"}}]`), "")
	if err != nil || len(syms) != 2 || syms[0].Container != "p" || syms[0].Location.Range.Start.Line != 1 || syms[1].Location.URI != "file:///c" {
		t.Errorf("symbol information: %+v %v", syms, err)
	}
}

func TestDecodeTokens(t *testing.T) {
	legend := lsp.SemanticTokensLegend{TokenTypes: []string{"a", "b"}, TokenModifiers: []string{"x", "y"}}
	got := DecodeTokens([]uint32{1, 2, 3, 0, 0, 0, 4, 1, 1, 2, 2, 1, 5, 7, 3}, legend)
	want := []Token{{1, 2, 3, "a", nil}, {1, 6, 1, "b", []string{"y"}}, {3, 1, 5, "", []string{"x", "y"}}}
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i].Line != want[i].Line || got[i].Char != want[i].Char || got[i].Len != want[i].Len || got[i].Type != want[i].Type ||
			strings.Join(got[i].Modifiers, ",") != strings.Join(want[i].Modifiers, ",") {
			t.Errorf("token %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSettingsSection(t *testing.T) {
	c := ServerConfig{Name: "gopls", Settings: map[string]any{"a": map[string]any{"b": 1}, "c": true}}
	if c.Section("gopls") == nil || c.Section("") == nil || c.Section("gopls.a.b") != 1 || c.Section("a.b") != 1 ||
		c.Section("c") != true || c.Section("a.x") != nil || c.Section("c.d") != nil || (ServerConfig{}).Section("x") != nil {
		t.Error("sections")
	}
}

func TestParseHints(t *testing.T) {
	hints, err := parseHints(json.RawMessage(`[
		{"position": {"line": 1, "character": 2}, "label": ": int", "kind": 1},
		{"position": {"line": 0, "character": 5}, "label": [{"value": "n"}, {"value": ":", "tooltip": "x"}], "kind": 2, "paddingRight": true},
		{"position": {"line": 0, "character": 0}, "label": "a\nb", "paddingLeft": true}
	]`))
	if err != nil || len(hints) != 3 {
		t.Fatal(hints, err)
	}
	if h := hints[0]; h.Label != ": int" || h.Kind != 1 || h.Position.Line != 1 || h.Position.Character != 2 {
		t.Errorf("string label: %+v", h)
	}
	if h := hints[1]; h.Label != "n:" || !h.PadRight || h.PadLeft {
		t.Errorf("label parts: %+v", h)
	}
	if h := hints[2]; h.Label != "a b" || !h.PadLeft {
		t.Errorf("line breaks: %+v", h)
	}
	if hints, err := parseHints(json.RawMessage(`null`)); err != nil || hints != nil {
		t.Errorf("null: %v %v", hints, err)
	}
}

func TestSnippetStops(t *testing.T) {
	text, stops := SnippetStops("for ${1:i} in ${2:list} { ${1:i} }$0")
	if text != "for i in list { i }" {
		t.Fatalf("text %q", text)
	}
	want := [][]Span{{{4, 5}, {16, 17}}, {{9, 13}}, {{19, 19}}}
	if fmt.Sprint(stops) != fmt.Sprint(want) {
		t.Errorf("stops %v, want %v", stops, want)
	}
	// Without $0 the end is the last stop; numbers are visited in order.
	_, stops = SnippetStops("f(${2:b}, $1)")
	if fmt.Sprint(stops) != fmt.Sprint([][]Span{{{5, 5}}, {{2, 3}}, {{6, 6}}}) {
		t.Errorf("stops %v", stops)
	}
}

func TestGlobMatch(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"**/*.go", "/a/b/c.go", true},
		{"**/*.go", "/a/b/c.gox", false},
		{"**/*.{go,mod}", "/a/go.mod", true},
		{"*.go", "/deep/x.go", true},
		{"/a/*.go", "/a/b/c.go", false},
		{"/a/**", "/a/b/c.go", true},
		{"**/[!x]*.go", "/a/y.go", true},
		{"**/[!x]*.go", "/a/x.go", false},
		{"**/file?.txt", "/a/file1.txt", true},
	} {
		if got := globMatch(c.glob, c.path, false); got != c.want {
			t.Errorf("%s on %s: %v", c.glob, c.path, got)
		}
	}
	if !globMatch("**/*.GO", "/a/b.go", true) || globMatch("**/*.GO", "/a/b.go", false) {
		t.Error("ignoreCase")
	}
}

func TestApplyTokenEdits(t *testing.T) {
	type edit = struct {
		Start       int      `json:"start"`
		DeleteCount int      `json:"deleteCount"`
		Data        []uint32 `json:"data"`
	}
	prev := []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	got, err := applyTokenEdits(prev, []edit{{Start: 8, DeleteCount: 1, Data: []uint32{80, 81}}, {Start: 2, DeleteCount: 3}, {Start: 10, Data: []uint32{10}}})
	want := []uint32{0, 1, 5, 6, 7, 80, 81, 9, 10}
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v %v", got, err)
	}
	if _, err := applyTokenEdits(prev, []edit{{Start: 9, DeleteCount: 5}}); err == nil {
		t.Error("an edit past the end is an error")
	}
	if _, err := applyTokenEdits(prev, []edit{{Start: 1, DeleteCount: 3}, {Start: 2, DeleteCount: 1}}); err == nil {
		t.Error("overlapping edits are an error")
	}
}

// A UTF-8 column inside a character goes to its start, so edits from a
// server that counts wrongly cannot split it.
func TestOffsetInsideACharacter(t *testing.T) {
	r := text.NewRope("aé日\nb")
	for col, want := range []int{0, 1, 1, 3, 3, 3, 6, 6} {
		if got := Offset(r, lsp.Position{Line: 0, Character: uint32(col)}, lsp.UTF8); got != want {
			t.Errorf("column %d: offset %d, want %d", col, got, want)
		}
	}
}

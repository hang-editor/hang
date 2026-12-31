package lsp_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/lsp/lsptest"
	"github.com/hang-editor/hang/internal/text"
)

func TestMain(m *testing.M) {
	lsptest.Main()
	os.Exit(m.Run())
}

func next[T any](t *testing.T, events <-chan any) T {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev := <-events:
			if v, ok := ev.(T); ok {
				return v
			}
		case <-timeout:
			var zero T
			t.Fatalf("no %T event", zero)
			return zero
		}
	}
}

func TestClient(t *testing.T) {
	for _, opts := range [][]string{nil, {lsptest.UTF16}, {lsptest.Full}, {lsptest.SyncNumber}} {
		t.Run(strings.Join(opts, ","), func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			events := make(chan any, 64)
			// The start context ends right away: the connection must not.
			startCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			c, err := hlsp.Start(startCtx, lsptest.Config(".txt", opts...), dir, events)
			cancel()
			if err != nil {
				t.Fatal(err)
			}
			want := lsp.UTF8
			if len(opts) > 0 && opts[0] == lsptest.UTF16 {
				want = lsp.UTF16
			}
			if c.Encoding != want || !c.OpenClose || c.Sync == lsp.None {
				t.Fatalf("negotiated %s, openClose %v, sync %v", c.Encoding, c.OpenClose, c.Sync)
			}

			uri := hlsp.URI(filepath.Join(dir, "a.txt"))
			old := text.NewRope("é😀 bad\nmeh\n")
			c.DidOpen(uri, "fake", 1, old.String())
			d := next[hlsp.Diagnostics](t, events)
			if d.URI != uri || d.Version != 1 || len(d.Items) != 2 {
				t.Fatalf("diagnostics %+v", d)
			}
			if got := hlsp.Offset(old, d.Items[0].Range.Start, c.Encoding); got != 7 {
				t.Errorf("bad starts at byte %d", got)
			}

			// An edit before the diagnostic: the server's copy follows.
			cs := text.NewChangeSet(old.Len(), []text.Edit{{From: 0, To: 2, Text: "ü😀"}, {From: 11, To: 11, Text: "bad "}})
			now := cs.Apply(old)
			c.DidChange(uri, 2, hlsp.ContentChanges(old, cs, c.Encoding), now)
			var mirror string
			if err := c.Call(ctx, "fake/text", uri, &mirror); err != nil || mirror != now.String() {
				t.Fatalf("server copy %q (%v), want %q", mirror, err, now.String())
			}
			d = next[hlsp.Diagnostics](t, events)
			if d.Version != 2 || len(d.Items) != 3 {
				t.Fatalf("after the change: %+v", d)
			}

			// A bare sync kind says nothing about saves: no didSave then.
			c.DidSave(uri, now.String())
			if len(opts) == 0 || opts[0] != lsptest.SyncNumber {
				if msg := next[hlsp.Message](t, events); !msg.Log || msg.Text != "saved "+now.String() {
					t.Errorf("save: %+v", msg)
				}
			}
			c.Call(ctx, "fake/say", "hello", nil)
			if msg := next[hlsp.Message](t, events); msg.Log || msg.Text != "hello" || msg.Type != lsp.Warning {
				t.Errorf("showMessage: %+v", msg)
			}
			c.DidClose(uri)
			if msg := next[hlsp.Message](t, events); msg.Text != "closed" {
				t.Errorf("close: %+v", msg)
			}

			c.Close(ctx)
			select {
			case <-c.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the server should exit after shutdown and exit")
			}
			if ex := next[hlsp.Exited](t, events); ex.Err != nil {
				t.Errorf("clean exit: %v", ex.Err)
			}
		})
	}
}

func TestCrash(t *testing.T) {
	events := make(chan any, 16)
	c, err := hlsp.Start(context.Background(), lsptest.Config(".txt"), t.TempDir(), events)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.Call(ctx, "fake/crash", nil, nil)
	if ex := next[hlsp.Exited](t, events); ex.Err == nil {
		t.Error("a crash is an error")
	}
	// Sending to a dead server does not block.
	c.DidOpen("file:///x", "fake", 1, "x")
	c.Close(context.Background())
}

func TestMissingCommand(t *testing.T) {
	cfg := hlsp.ServerConfig{Name: "none", Command: []string{"hang-no-such-server"}}
	if cfg.Installed() {
		t.Fatal("not installed")
	}
	if _, err := hlsp.Start(context.Background(), cfg, t.TempDir(), make(chan any, 1)); err == nil {
		t.Error("starting a missing server fails")
	}
}

func TestRoot(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mod", "pkg"), 0o755)
	os.WriteFile(filepath.Join(dir, "mod", "go.mod"), []byte("module x\n"), 0o644)
	got := hlsp.Root(filepath.Join(dir, "mod", "pkg", "a.go"), []string{"go.mod"})
	if want, _ := filepath.EvalSymlinks(filepath.Join(dir, "mod")); got != filepath.Join(dir, "mod") && got != want {
		t.Errorf("root %s", got)
	}
}

func TestRequests(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	events := make(chan any, 64)
	c, err := hlsp.Start(ctx, lsptest.Config(".txt"), dir, events)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	a, b := hlsp.URI(filepath.Join(dir, "a.txt")), hlsp.URI(filepath.Join(dir, "b.txt"))
	c.DidOpen(a, "fake", 1, "use thing\n")
	c.DidOpen(b, "fake", 1, "thing here\nthing again\n")
	if c.Supports(hlsp.DocumentDiagnostic) {
		t.Error("a server that publishes diagnostics is not pulled from")
	}
	if !c.Supports(hlsp.Hover) || c.Supports(hlsp.TypeDefinition) {
		t.Fatal("hover is offered as true, type definition not at all")
	}
	at := lsp.Position{Line: 0, Character: 5}
	hover, err := c.HoverText(ctx, a, at)
	if err != nil || !strings.Contains(hover, "The word **thing**") {
		t.Errorf("hover %q %v", hover, err)
	}
	defs, err := c.Locations(ctx, hlsp.Definition, a, at)
	if err != nil || len(defs) != 1 || defs[0].URI != a || defs[0].Range.Start.Character != 4 {
		t.Errorf("definition from a link: %+v %v", defs, err)
	}
	refs, err := c.Locations(ctx, hlsp.References, a, at)
	if err != nil || len(refs) != 3 || refs[1].URI != b || refs[2].Range.Start.Line != 1 {
		t.Errorf("references %+v %v", refs, err)
	}
	if decl, err := c.Locations(ctx, hlsp.Declaration, a, at); err != nil || decl != nil {
		t.Errorf("a null answer is no location: %+v %v", decl, err)
	}
	if _, err := c.Locations(ctx, hlsp.TypeDefinition, a, at); err != hlsp.ErrUnsupported {
		t.Errorf("unsupported: %v", err)
	}
}

// An edit at many places goes to the server as the whole text, which it
// reads faster than it applies thousands of changes; a few go one by one.
func TestDidChangeManyEdits(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	startCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	c, err := hlsp.Start(startCtx, lsptest.Config(".txt"), dir, make(chan any, 64))
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	uri := hlsp.URI(filepath.Join(dir, "a.txt"))
	old := text.NewRope(strings.Repeat("ab\n", 3000))
	c.DidOpen(uri, "fake", 1, old.String())
	for i, n := range []int{3, hlsp.MaxIncremental + 1} {
		var edits []text.Edit
		for k := range n {
			edits = append(edits, text.Edit{From: k * 3, To: k*3 + 1, Text: "x"})
		}
		cs := text.NewChangeSet(old.Len(), edits)
		now := cs.Apply(old)
		c.DidChange(uri, int32(2+i), hlsp.ContentChanges(old, cs, c.Encoding), now)
		var mirror string
		var count int
		if err := c.Call(ctx, "fake/text", uri, &mirror); err != nil || mirror != now.String() {
			t.Fatalf("%d edits: the server's copy differs (%v)", n, err)
		}
		if err := c.Call(ctx, "fake/changes", nil, &count); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{true: n, false: 1}[n <= hlsp.MaxIncremental]; count != want {
			t.Errorf("%d edits went as %d changes, want %d", n, count, want)
		}
		old = now
	}
}

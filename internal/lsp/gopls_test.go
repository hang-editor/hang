package lsp_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/text"
)

// TestGopls runs against a real gopls when HANG_TEST_GOPLS is set.
func TestGopls(t *testing.T) {
	if os.Getenv("HANG_TEST_GOPLS") == "" {
		t.Skip("set HANG_TEST_GOPLS=1 to test against gopls")
	}
	cfg := hlsp.Defaults()[0]
	if !cfg.Installed() {
		t.Skip("gopls is not installed")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.22\n"), 0o644)
	src := "package x\n\nfunc F() int { return \"no\" }\n\nfunc G(n int) { x := F(); G(x) }\n"
	path := filepath.Join(dir, "x.go")
	os.WriteFile(path, []byte(src), 0o644)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	events := make(chan any, 64)
	c, err := hlsp.Start(ctx, cfg, dir, events)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	t.Logf("encoding %s, sync %v", c.Encoding, c.Sync)
	c.DidOpen(hlsp.URI(path), "go", 1, src)
	for {
		select {
		case ev := <-events:
			if d, ok := ev.(hlsp.Diagnostics); ok && len(d.Items) > 0 {
				t.Logf("%s: %s", d.Items[0].Range, *d.Items[0].Message.String)
				// gopls registers file watchers once initialized.
				for _, name := range []string{"go.mod", "other.go"} {
					if !c.Watches(hlsp.FileChange{Path: filepath.Join(dir, name), Type: lsp.Changed}) {
						t.Errorf("gopls watches no %s", name)
					}
				}
				if !c.Supports(hlsp.SemanticTokens) {
					t.Log("gopls offers no semantic tokens")
					return
				}
				tokens, err := c.SemanticTokens(ctx, hlsp.URI(path))
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%d semantic tokens, first %+v", len(tokens), tokens)
				// After an edit the tokens come as a delta; they must equal a
				// full answer for the same text.
				src2 := src + "\nfunc H() { G(1) }\n"
				c.DidChange(hlsp.URI(path), 2, []lsp.TextDocumentContentChangeEvent{{Text: src2}}, text.NewRope(src2))
				delta, err := c.SemanticTokens(ctx, hlsp.URI(path))
				c.DidClose(hlsp.URI(path))
				c.DidOpen(hlsp.URI(path), "go", 3, src2)
				full, err2 := c.SemanticTokens(ctx, hlsp.URI(path))
				if err != nil || err2 != nil || len(delta) <= len(tokens) || fmt.Sprint(delta) != fmt.Sprint(full) {
					t.Errorf("delta tokens %d %v, full %d %v", len(delta), err, len(full), err2)
				}
				c.DidChange(hlsp.URI(path), 4, []lsp.TextDocumentContentChangeEvent{{Text: src}}, text.NewRope(src))
				hints, err := c.InlayHints(ctx, hlsp.URI(path), lsp.Range{End: lsp.Position{Line: 5}})
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("inlay hints %+v", hints)
				uses, err := c.Highlights(ctx, hlsp.URI(path), lsp.Position{Line: 4, Character: 16})
				if err != nil || len(uses) != 2 {
					t.Errorf("highlights of x: %v %v", uses, err)
				}
				chains, err := c.SelectionRanges(ctx, hlsp.URI(path), []lsp.Position{{Line: 4, Character: 16}})
				if err != nil || len(chains) != 1 || len(chains[0]) < 3 {
					t.Errorf("selection ranges: %v %v", chains, err)
				}
				t.Logf("selection ranges around x: %v", chains)
				// F is called by G; G calls F and itself.
				items, err := c.PrepareCalls(ctx, hlsp.URI(path), lsp.Position{Line: 2, Character: 5})
				if err != nil || len(items) != 1 || items[0].Name != "F" {
					t.Fatalf("prepare calls: %+v %v", items, err)
				}
				in, err := c.IncomingCalls(ctx, items[0])
				if err != nil || len(in) != 1 || in[0].Item.Name != "G" || len(in[0].Ranges) != 1 {
					t.Errorf("incoming calls of F: %+v %v", in, err)
				}
				gs, _ := c.PrepareCalls(ctx, hlsp.URI(path), lsp.Position{Line: 4, Character: 5})
				if len(gs) == 1 {
					out, err := c.OutgoingCalls(ctx, gs[0])
					if err != nil || len(out) != 2 {
						t.Errorf("outgoing calls of G: %+v %v", out, err)
					}
				}
				syms, err := c.DocumentSymbols(ctx, hlsp.URI(path))
				if err != nil || len(syms) != 2 || syms[1].Range.Start.Character != 0 || syms[1].Range.End.Character != 32 {
					t.Errorf("symbols with whole ranges: %+v %v", syms, err)
				}
				if len(hints) < 2 {
					t.Error("gopls should hint the type of x and the parameter n")
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("no diagnostics from gopls")
		}
	}
}

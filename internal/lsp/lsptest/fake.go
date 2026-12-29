// Package lsptest is a fake language server for tests. A test binary that
// calls Main in its TestMain runs as the server when started with Config's
// command, so tests exercise real processes and pipes.
package lsptest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf16"

	"golang.org/x/exp/jsonrpc2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

const envVar = "HANG_FAKE_LSP"

// Options change the fake's behaviour, through its environment.
const (
	// UTF16 makes the fake choose UTF-16 positions instead of UTF-8.
	UTF16 = "HANG_FAKE_LSP_UTF16=1"
	// Full makes the fake ask for whole documents on every change.
	Full = "HANG_FAKE_LSP_FULL=1"
	// SyncNumber makes the fake send textDocumentSync as a bare number.
	SyncNumber = "HANG_FAKE_LSP_SYNC_NUMBER=1"
)

// Config returns a server config that runs the fake for files ending in
// ext.
func Config(ext string, options ...string) hlsp.ServerConfig {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return hlsp.ServerConfig{Name: "fake", Command: []string{exe, "-test.run=^$"},
		Env: append([]string{envVar + "=1"}, options...), Files: map[string]string{ext: "fake"}}
}

// Main runs the fake server and exits when the environment asks for it;
// otherwise it returns at once.
func Main() {
	if os.Getenv(envVar) == "" {
		return
	}
	f := &fake{docs: map[string]string{}, utf16: os.Getenv("HANG_FAKE_LSP_UTF16") != ""}
	conn, err := jsonrpc2.Dial(context.Background(), stdio{}, f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	conn.Wait()
	os.Exit(0)
}

type stdio struct{}

func (stdio) Dial(context.Context) (io.ReadWriteCloser, error) { return stdio{}, nil }
func (stdio) Read(b []byte) (int, error)                       { return os.Stdin.Read(b) }
func (stdio) Write(b []byte) (int, error)                      { return os.Stdout.Write(b) }
func (stdio) Close() error                                     { return nil }

type fake struct {
	mu    sync.Mutex
	conn  *jsonrpc2.Connection
	docs  map[string]string
	utf16 bool
}

func (f *fake) Bind(_ context.Context, conn *jsonrpc2.Connection) (jsonrpc2.ConnectionOptions, error) {
	f.conn = conn
	return jsonrpc2.ConnectionOptions{Handler: jsonrpc2.HandlerFunc(f.handle)}, nil
}

func (f *fake) handle(ctx context.Context, req *jsonrpc2.Request) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch req.Method {
	case "initialize":
		enc := lsp.UTF8
		if f.utf16 {
			enc = lsp.UTF16
		}
		change := lsp.Incremental
		if os.Getenv("HANG_FAKE_LSP_FULL") != "" {
			change = lsp.Full
		}
		var sync any = map[string]any{"openClose": true, "change": change, "save": map[string]any{"includeText": true}}
		if os.Getenv("HANG_FAKE_LSP_SYNC_NUMBER") != "" {
			sync = change
		}
		return map[string]any{"capabilities": map[string]any{"positionEncoding": enc, "textDocumentSync": sync},
			"serverInfo": map[string]any{"name": "fake"}}, nil
	case "initialized":
	case "textDocument/didOpen":
		var p lsp.DidOpenTextDocumentParams
		json.Unmarshal(req.Params, &p)
		f.docs[string(p.TextDocument.URI)] = p.TextDocument.Text
		f.publish(ctx, string(p.TextDocument.URI), p.TextDocument.Version)
	case "textDocument/didChange":
		var p lsp.DidChangeTextDocumentParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				f.docs[uri] = c.Text
				continue
			}
			s := f.docs[uri]
			from, to := f.offset(s, c.Range.Start), f.offset(s, c.Range.End)
			f.docs[uri] = s[:from] + c.Text + s[to:]
		}
		f.publish(ctx, uri, p.TextDocument.Version)
	case "textDocument/didSave":
		var p lsp.DidSaveTextDocumentParams
		json.Unmarshal(req.Params, &p)
		text := "<none>"
		if p.Text != nil {
			text = *p.Text
		}
		f.conn.Notify(ctx, "window/logMessage", map[string]any{"type": lsp.Info, "message": "saved " + text})
	case "textDocument/didClose":
		var p lsp.DidCloseTextDocumentParams
		json.Unmarshal(req.Params, &p)
		delete(f.docs, string(p.TextDocument.URI))
		f.conn.Notify(ctx, "window/logMessage", map[string]any{"type": lsp.Info, "message": "closed"})
	case "fake/text": // the fake's copy of a document, to compare
		var uri string
		json.Unmarshal(req.Params, &uri)
		return f.docs[uri], nil
	case "fake/say":
		var msg string
		json.Unmarshal(req.Params, &msg)
		f.conn.Notify(ctx, "window/showMessage", map[string]any{"type": lsp.Warning, "message": msg})
	case "fake/crash":
		os.Exit(3)
	case "shutdown":
		return json.RawMessage("null"), nil
	case "exit":
		os.Exit(0)
	default:
		if req.IsCall() {
			return nil, jsonrpc2.ErrMethodNotFound
		}
	}
	return nil, nil
}

// publish reports "bad" as errors and "meh" as warnings.
func (f *fake) publish(ctx context.Context, uri string, version int32) {
	s := f.docs[uri]
	diags := []lsp.Diagnostic{}
	for _, w := range []struct {
		word string
		sev  lsp.DiagnosticSeverity
	}{{"bad", lsp.SeverityError}, {"meh", lsp.SeverityWarning}} {
		for i := 0; ; {
			j := strings.Index(s[i:], w.word)
			if j < 0 {
				break
			}
			from := i + j
			diags = append(diags, lsp.Diagnostic{Range: lsp.Range{Start: f.position(s, from), End: f.position(s, from+len(w.word))},
				Severity: w.sev, Source: "fake", Message: lsp.DiagnosticMessageFromString(w.word + " word")})
			i = from + len(w.word)
		}
	}
	f.conn.Notify(ctx, "textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: lsp.DocumentURI(uri), Version: version, Diagnostics: diags})
}

func (f *fake) position(s string, off int) lsp.Position {
	line := strings.Count(s[:off], "\n")
	start := strings.LastIndexByte(s[:off], '\n') + 1
	col := off - start
	if f.utf16 {
		col = len(utf16.Encode([]rune(s[start:off])))
	}
	return lsp.Position{Line: uint32(line), Character: uint32(col)}
}

func (f *fake) offset(s string, p lsp.Position) int {
	start := 0
	for i := uint32(0); i < p.Line; i++ {
		j := strings.IndexByte(s[start:], '\n')
		if j < 0 {
			return len(s)
		}
		start += j + 1
	}
	end := strings.IndexByte(s[start:], '\n')
	if end < 0 {
		end = len(s)
	} else {
		end += start
	}
	if !f.utf16 {
		return min(start+int(p.Character), end)
	}
	units := 0
	for i, r := range s[start:end] {
		if units >= int(p.Character) {
			return start + i
		}
		units += len(utf16.Encode([]rune{r}))
	}
	return end
}

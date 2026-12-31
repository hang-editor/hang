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
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"golang.org/x/exp/jsonrpc2"
	"typefox.dev/lsp"

	hlsp "github.com/hang-editor/hang/internal/lsp"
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
	f := &fake{docs: map[string]string{}, versions: map[string]int32{}, utf16: os.Getenv("HANG_FAKE_LSP_UTF16") != ""}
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
	mu sync.Mutex
	// lastChanges counts the changes of the last didChange.
	lastChanges int
	// runSingle: "fn x" lines get rust-analyzer's run lens, which only
	// clients that run it themselves get.
	runSingle bool
	// showRefs is set when the client carries out
	// rust-analyzer.showReferences: "fn x" lines get a references lens.
	showRefs bool
	// debugLens is set when the client announces fake.debug: "fn x"
	// lines get a "⚙ Debug" lens running it.
	debugLens bool
	conn      *jsonrpc2.Connection
	docs      map[string]string
	// tokenRequests counts semantic token requests.
	tokenRequests int
	// deltaRequests counts the delta ones; sentTokens are the last tokens
	// sent for each document, with their result id.
	deltaRequests int
	sentTokens    map[string]sentTokens
	resultIDs     int
	// pulls counts diagnostic requests; diagSuffix ends their messages.
	pulls      int
	wsPulls    int
	answers    []string
	diagSuffix string
	// provided counts fake/contentRefresh calls, which change the
	// documents of the fake: scheme.
	provided int
	// fileOps records file operation messages.
	fileOps []string
	// saves records willSave, willSaveWaitUntil and didSave in order.
	saves []string
	// hintType is the type the hints of := show.
	hintType string
	versions map[string]int32
	utf16    bool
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
		var ip struct {
			Capabilities struct {
				Experimental struct {
					Commands struct{ Commands []string } `json:"commands"`
				} `json:"experimental"`
			} `json:"capabilities"`
		}
		json.Unmarshal(req.Params, &ip)
		f.runSingle = os.Getenv("HANG_FAKE_LSP_RUNNABLES") != "" && slices.Contains(ip.Capabilities.Experimental.Commands.Commands, "rust-analyzer.runSingle")
		f.debugLens = os.Getenv("HANG_FAKE_LSP_RUNNABLES") != "" && slices.Contains(ip.Capabilities.Experimental.Commands.Commands, "fake.debug")
		f.showRefs = os.Getenv("HANG_FAKE_LSP_RUNNABLES") != "" && slices.Contains(ip.Capabilities.Experimental.Commands.Commands, "rust-analyzer.showReferences")
		enc := lsp.UTF8
		if f.utf16 {
			enc = lsp.UTF16
		}
		change := lsp.Incremental
		if os.Getenv("HANG_FAKE_LSP_FULL") != "" {
			change = lsp.Full
		}
		var sync any = map[string]any{"openClose": true, "change": change, "save": map[string]any{"includeText": true},
			"willSave": true, "willSaveWaitUntil": true}
		if os.Getenv("HANG_FAKE_LSP_SYNC_NUMBER") != "" {
			sync = change
		}
		return map[string]any{"capabilities": map[string]any{"positionEncoding": enc, "textDocumentSync": sync,
			"hoverProvider": true, "definitionProvider": map[string]any{}, "referencesProvider": true, "declarationProvider": true,
			"completionProvider":              map[string]any{"triggerCharacters": []string{"."}, "resolveProvider": true},
			"documentFormattingProvider":      true,
			"signatureHelpProvider":           map[string]any{"triggerCharacters": []string{"("}, "retriggerCharacters": []string{","}},
			"documentRangeFormattingProvider": map[string]any{"rangesSupport": true},
			"renameProvider":                  map[string]any{"prepareProvider": true},
			"documentSymbolProvider":          true,
			"semanticTokensProvider":          tokenProvider(),
			"workspaceSymbolProvider":         map[string]any{"resolveProvider": true},
			"workspace": map[string]any{"fileOperations": fileOps(),
				"textDocumentContent": map[string]any{"schemes": []string{"fake"}}},
			"inlayHintProvider":                true,
			"documentHighlightProvider":        true,
			"selectionRangeProvider":           true,
			"diagnosticProvider":               diagProvider(),
			"documentLinkProvider":             map[string]any{"resolveProvider": true},
			"codeLensProvider":                 map[string]any{"resolveProvider": true},
			"experimental":                     f.experimental(),
			"inlineCompletionProvider":         os.Getenv("HANG_FAKE_LSP_INLINE") != "",
			"callHierarchyProvider":            true,
			"linkedEditingRangeProvider":       true,
			"colorProvider":                    true,
			"documentOnTypeFormattingProvider": map[string]any{"firstTriggerCharacter": ";", "moreTriggerCharacter": []string{"\n"}},
			"typeHierarchyProvider":            map[string]any{},
			"monikerProvider":                  true,
			"foldingRangeProvider":             true,
			"codeActionProvider":               map[string]any{"resolveProvider": true},
			"executeCommandProvider":           map[string]any{"commands": []string{"fake.makeFile", "fake.run", "fake.hello", "fake.withArgs"}}},
			"serverInfo": map[string]any{"name": "fake"}}, nil
	case "initialized":
		if os.Getenv("HANG_FAKE_LSP_COPILOT") != "" {
			f.conn.Notify(ctx, "didChangeStatus", map[string]any{"kind": "Error", "message": "You are not signed into GitHub.", "busy": false})
		}
	case "textDocument/didFocus":
		var p struct {
			TextDocument *struct{ URI string } `json:"textDocument"`
		}
		json.Unmarshal(req.Params, &p)
		name := "none"
		if p.TextDocument != nil {
			name = filepath.Base(p.TextDocument.URI)
		}
		f.fileOps = append(f.fileOps, "focus "+name)
	case "signIn":
		return map[string]any{"userCode": "ABCD-EFGH", "command": map[string]any{"command": "github.copilot.finishDeviceFlow", "arguments": []any{}, "title": "Sign in"}}, nil
	case "signOut":
		f.fileOps = append(f.fileOps, "signed out")
		f.conn.Notify(ctx, "didChangeStatus", map[string]any{"kind": "Error", "message": "You are not signed into GitHub."})
		return map[string]any{"status": "NotSignedIn"}, nil
	case "textDocument/didOpen":
		var p lsp.DidOpenTextDocumentParams
		json.Unmarshal(req.Params, &p)
		f.docs[string(p.TextDocument.URI)] = p.TextDocument.Text
		f.versions[string(p.TextDocument.URI)] = p.TextDocument.Version
		f.publish(ctx, string(p.TextDocument.URI), p.TextDocument.Version)
	case "textDocument/didChange":
		var p lsp.DidChangeTextDocumentParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		f.lastChanges = len(p.ContentChanges)
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				f.docs[uri] = c.Text
				continue
			}
			s := f.docs[uri]
			from, to := f.offset(s, c.Range.Start), f.offset(s, c.Range.End)
			f.docs[uri] = s[:from] + c.Text + s[to:]
		}
		f.versions[uri] = p.TextDocument.Version
		f.publish(ctx, uri, p.TextDocument.Version)
	case "textDocument/willSave":
		var p lsp.WillSaveTextDocumentParams
		json.Unmarshal(req.Params, &p)
		f.saves = append(f.saves, fmt.Sprintf("willSave %d %s", p.Reason, f.docs[string(p.TextDocument.URI)]))
	case "textDocument/willSaveWaitUntil": // TODO becomes DONE; "slow" takes 3s
		var p lsp.WillSaveTextDocumentParams
		json.Unmarshal(req.Params, &p)
		s := f.docs[string(p.TextDocument.URI)]
		f.saves = append(f.saves, "willSaveWaitUntil")
		if strings.Contains(s, "slow") {
			f.mu.Unlock()
			time.Sleep(3 * time.Second)
			f.mu.Lock()
		}
		edits := []lsp.TextEdit{}
		for i := 0; ; {
			j := strings.Index(s[i:], "TODO")
			if j < 0 {
				break
			}
			edits = append(edits, lsp.TextEdit{Range: lsp.Range{Start: f.position(s, i+j), End: f.position(s, i+j+4)}, NewText: "DONE"})
			i += j + 4
		}
		return edits, nil
	case "textDocument/diagnostic": // ids are the document versions
		var p lsp.DocumentDiagnosticParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		f.pulls++
		id := fmt.Sprintf("%d-%s", f.versions[uri], f.diagSuffix)
		report := map[string]any{"kind": "full", "resultId": id, "items": f.diagnose(uri)}
		if p.PreviousResultID == id {
			report = map[string]any{"kind": "unchanged", "resultId": id}
		}
		if far, diags := f.far(uri); far != "" {
			report["relatedDocuments"] = map[string]any{far: map[string]any{"kind": "full", "items": diags}}
		}
		return report, nil
	case "workspace/diagnostic": // the open documents, and unopened.fake next to them
		var p lsp.WorkspaceDiagnosticParams
		json.Unmarshal(req.Params, &p)
		f.wsPulls++
		previous := map[string]string{}
		for _, r := range p.PreviousResultIds {
			previous[string(r.URI)] = r.Value
		}
		items := []map[string]any{}
		dir := ""
		for uri := range f.docs {
			dir = uri[:strings.LastIndex(uri, "/")+1]
			items = append(items, map[string]any{"kind": "full", "uri": uri, "version": f.versions[uri],
				"resultId": fmt.Sprintf("%d-%s", f.versions[uri], f.diagSuffix), "items": f.diagnose(uri)})
		}
		if dir != "" {
			far := dir + "unopened.fake"
			if previous[far] == "u1" {
				items = append(items, map[string]any{"kind": "unchanged", "uri": far, "resultId": "u1"})
			} else {
				items = append(items, map[string]any{"kind": "full", "uri": far, "resultId": "u1", "items": []lsp.Diagnostic{{
					Range: lsp.Range{Start: lsp.Position{Line: 2}}, Severity: lsp.SeverityWarning, Message: lsp.DiagnosticMessageFromString("unopened problem")}}})
			}
		}
		return map[string]any{"items": items}, nil
	case "fake/wsPulls":
		return f.wsPulls, nil
	case "fake/pulls":
		return f.pulls, nil
	case "fake/diagRefresh": // changes the messages and asks to pull again
		f.diagSuffix = "again"
		f.mu.Unlock()
		err := f.conn.Call(ctx, "workspace/diagnostic/refresh", nil).Await(ctx, nil)
		f.mu.Lock()
		return true, err
	case "workspace/willRenameFiles": // renames the old base name in open documents
		var p lsp.RenameFilesParams
		json.Unmarshal(req.Params, &p)
		f.fileOps = append(f.fileOps, "willRename "+filepath.Base(p.Files[0].OldURI)+" "+filepath.Base(p.Files[0].NewURI))
		base := func(u string) string { return strings.TrimSuffix(filepath.Base(u), filepath.Ext(u)) }
		old, nu := base(p.Files[0].OldURI), base(p.Files[0].NewURI)
		changes := map[string][]lsp.TextEdit{}
		for _, l := range f.occurrencesAll(old) {
			changes[string(l.URI)] = append(changes[string(l.URI)], lsp.TextEdit{Range: l.Range, NewText: nu})
		}
		return map[string]any{"changes": changes}, nil
	case "workspace/willCreateFiles", "workspace/willDeleteFiles":
		// creating x.fake puts "uses x" atop the open documents; deleting
		// it drops their uses of x
		var p struct {
			Files []struct {
				URI string `json:"uri"`
			} `json:"files"`
		}
		json.Unmarshal(req.Params, &p)
		u := p.Files[0].URI
		base := strings.TrimSuffix(filepath.Base(u), filepath.Ext(u))
		create := req.Method == "workspace/willCreateFiles"
		f.fileOps = append(f.fileOps, strings.TrimSuffix(strings.TrimPrefix(req.Method, "workspace/"), "Files")+" "+filepath.Base(u))
		changes := map[string][]lsp.TextEdit{}
		for doc, text := range f.docs {
			if doc == u {
				continue
			}
			if create {
				changes[doc] = []lsp.TextEdit{{NewText: "uses " + base + "\n"}}
				continue
			}
			for i, l := range strings.Split(text, "\n") {
				if l == "uses "+base {
					changes[doc] = append(changes[doc], lsp.TextEdit{Range: lsp.Range{Start: lsp.Position{Line: uint32(i)}, End: lsp.Position{Line: uint32(i + 1)}}})
				}
			}
		}
		return map[string]any{"changes": changes}, nil
	case "workspace/didRenameFiles", "workspace/didCreateFiles", "workspace/didDeleteFiles":
		var p struct {
			Files []map[string]string `json:"files"`
		}
		json.Unmarshal(req.Params, &p)
		entry := strings.TrimPrefix(req.Method, "workspace/")
		for _, k := range []string{"oldUri", "newUri", "uri"} {
			if u, ok := p.Files[0][k]; ok {
				entry += " " + filepath.Base(u)
			}
		}
		f.fileOps = append(f.fileOps, entry)
	case "fake/watch": // registers *.fake everywhere and changes of *.cfg below the folder in params
		var base string
		json.Unmarshal(req.Params, &base)
		reg := map[string]any{"registrations": []map[string]any{{"id": "w", "method": "workspace/didChangeWatchedFiles",
			"registerOptions": map[string]any{"watchers": []map[string]any{
				{"globPattern": "**/*.fake"},
				{"globPattern": map[string]any{"baseUri": map[string]any{"uri": base, "name": "root"}, "pattern": "*.cfg"}, "kind": 2},
			}}}}}
		f.mu.Unlock()
		err := f.conn.Call(ctx, "client/registerCapability", reg).Await(ctx, nil)
		f.mu.Lock()
		return true, err
	case "fake/unwatch":
		f.mu.Unlock()
		err := f.conn.Call(ctx, "client/unregisterCapability", map[string]any{"unregisterations": []map[string]any{{"id": "w", "method": "workspace/didChangeWatchedFiles"}}}).Await(ctx, nil)
		f.mu.Lock()
		return true, err
	case "workspace/didChangeWatchedFiles":
		var p lsp.DidChangeWatchedFilesParams
		json.Unmarshal(req.Params, &p)
		for _, e := range p.Changes {
			f.fileOps = append(f.fileOps, fmt.Sprintf("watched %v %s", e.Type, filepath.Base(string(e.URI))))
		}
	case "textDocument/documentLink": // "name" links to name next to the document; see:x resolves later
		var p lsp.DocumentLinkParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		s := f.docs[uri]
		dir := uri[:strings.LastIndex(uri, "/")+1]
		links := []map[string]any{}
		for i := 0; ; {
			j := strings.IndexByte(s[i:], '"')
			if j < 0 {
				break
			}
			k := strings.IndexByte(s[i+j+1:], '"')
			if k < 0 {
				break
			}
			from, to := i+j+1, i+j+1+k
			links = append(links, map[string]any{"range": lsp.Range{Start: f.position(s, from), End: f.position(s, to)}, "target": dir + s[from:to]})
			i = to + 1
		}
		for i := 0; ; {
			j := strings.Index(s[i:], "see:")
			if j < 0 {
				break
			}
			from := i + j
			to := from + 4
			for to < len(s) && s[to] != ' ' && s[to] != '\n' {
				to++
			}
			links = append(links, map[string]any{"range": lsp.Range{Start: f.position(s, from), End: f.position(s, to)}, "data": dir + s[from+4:to] + ".fake#L2,3"})
			i = to
		}
		return links, nil
	case "textDocument/codeLens": // "func x" lines get "run x" (resolved later) and "refs"
		var p lsp.CodeLensParams
		json.Unmarshal(req.Params, &p)
		s := f.docs[string(p.TextDocument.URI)]
		lenses := []map[string]any{}
		off := 0
		for _, line := range strings.SplitAfter(s, "\n") {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "fn "); ok && f.runSingle {
				rng := lsp.Range{Start: f.position(s, off), End: f.position(s, off+len(strings.TrimRight(line, "\n")))}
				runnable := fakeRunnable(name)
				lenses = append(lenses, map[string]any{"range": rng, "command": map[string]any{
					"title": "▶ Run Test", "command": "rust-analyzer.runSingle", "arguments": []any{runnable}}})
			}
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "fn "); ok && f.debugLens {
				rng := lsp.Range{Start: f.position(s, off), End: f.position(s, off+len(strings.TrimRight(line, "\n")))}
				lenses = append(lenses, map[string]any{"range": rng, "command": map[string]any{
					"title": "⚙ Debug", "command": "fake.debug", "arguments": []any{name}}})
			}
			if _, ok := strings.CutPrefix(strings.TrimSpace(line), "fn "); ok && f.showRefs {
				// rust-analyzer's references lens: the places are the
				// document's first and last line.
				rng := lsp.Range{Start: f.position(s, off), End: f.position(s, off+len(strings.TrimRight(line, "\n")))}
				last := f.position(s, len(strings.TrimRight(s, "\n")))
				last.Character = 0
				locs := []any{
					map[string]any{"uri": p.TextDocument.URI, "range": lsp.Range{}},
					map[string]any{"uri": p.TextDocument.URI, "range": lsp.Range{Start: last, End: last}},
				}
				lenses = append(lenses, map[string]any{"range": rng, "command": map[string]any{
					"title": "2 references", "command": "rust-analyzer.showReferences", "arguments": []any{p.TextDocument.URI, rng.Start, locs}}})
			}
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "func "); ok {
				name = strings.Fields(name + " ")[0]
				rng := lsp.Range{Start: f.position(s, off), End: f.position(s, off+len(strings.TrimRight(line, "\n")))}
				lenses = append(lenses, map[string]any{"range": rng, "data": name},
					map[string]any{"range": rng, "command": map[string]any{"title": "refs", "command": ""}})
			}
			off += len(line)
		}
		return lenses, nil
	case "textDocument/prepareCallHierarchy", "textDocument/prepareTypeHierarchy":
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		prefix := "func "
		if strings.HasSuffix(req.Method, "TypeHierarchy") {
			prefix = "type "
		}
		if it := f.defined(prefix, word); it != nil {
			return []any{it}, nil
		}
		return []any{}, nil
	case "callHierarchy/incomingCalls": // callers of x are the funcs whose bodies have x(
		var p struct{ Item struct{ Name string } }
		json.Unmarshal(req.Params, &p)
		calls := []any{}
		for _, l := range f.occurrencesAll(p.Item.Name + "(") {
			uri := string(l.URI)
			s := f.docs[uri]
			at := f.offset(s, l.Range.Start)
			start := strings.LastIndex(s[:at], "func ")
			if start < 0 {
				continue
			}
			caller := strings.Fields(s[start+5:])[0]
			calls = append(calls, map[string]any{"from": f.defined("func ", caller), "fromRanges": []lsp.Range{l.Range}})
		}
		return calls, nil
	case "callHierarchy/outgoingCalls": // the x( in the body of a func
		var p struct{ Item struct{ Name string } }
		json.Unmarshal(req.Params, &p)
		calls := []any{}
		for uri, s := range f.docs {
			i := strings.Index(s, "func "+p.Item.Name+"\n")
			if i < 0 {
				continue
			}
			body := s[i+len("func "+p.Item.Name):]
			if j := strings.Index(body, "func "); j >= 0 {
				body = body[:j]
			}
			base := len(s) - len(s[i+len("func "+p.Item.Name):])
			for k := 0; ; {
				j := strings.IndexByte(body[k:], '(')
				if j < 0 {
					break
				}
				end := k + j
				from := end
				for from > 0 && isWord(body[from-1]) {
					from--
				}
				if it := f.defined("func ", body[from:end]); it != nil {
					calls = append(calls, map[string]any{"to": it, "fromRanges": []lsp.Range{{Start: f.position(s, base+from), End: f.position(s, base+end)}}})
				}
				k = end + 1
			}
			_ = uri
		}
		return calls, nil
	case "typeHierarchy/supertypes", "typeHierarchy/subtypes": // "type a: b" makes b a supertype of a
		var p struct{ Item struct{ Name string } }
		json.Unmarshal(req.Params, &p)
		out := []any{}
		for _, s := range f.docs {
			for _, line := range strings.Split(s, "\n") {
				sub, super, ok := strings.Cut(strings.TrimPrefix(line, "type "), ":")
				if !strings.HasPrefix(line, "type ") || !ok {
					continue
				}
				sub, super = strings.TrimSpace(sub), strings.TrimSpace(super)
				if req.Method == "typeHierarchy/supertypes" && sub == p.Item.Name {
					out = append(out, f.defined("type ", super))
				} else if req.Method == "typeHierarchy/subtypes" && super == p.Item.Name {
					out = append(out, f.defined("type ", sub))
				}
			}
		}
		return out, nil
	case "textDocument/colorPresentation": // rgb(…) over the color, or #RRGGBB
		var p lsp.ColorPresentationParams
		json.Unmarshal(req.Params, &p)
		ch := func(v float64) int { return int(v*255 + 0.5) }
		rgb := fmt.Sprintf("rgb(%d, %d, %d)", ch(p.Color.Red), ch(p.Color.Green), ch(p.Color.Blue))
		return []lsp.ColorPresentation{
			{Label: rgb, TextEdit: &lsp.TextEdit{Range: p.Range, NewText: rgb}},
			{Label: fmt.Sprintf("#%02X%02X%02X", ch(p.Color.Red), ch(p.Color.Green), ch(p.Color.Blue))},
		}, nil
	case "textDocument/documentColor": // #rrggbb
		var p lsp.DocumentColorParams
		json.Unmarshal(req.Params, &p)
		s := f.docs[string(p.TextDocument.URI)]
		out := []lsp.ColorInformation{}
		for i := 0; ; {
			j := strings.IndexByte(s[i:], '#')
			if j < 0 || i+j+7 > len(s) {
				break
			}
			from := i + j
			var r, g, b int
			if n, _ := fmt.Sscanf(s[from+1:from+7], "%02x%02x%02x", &r, &g, &b); n == 3 {
				out = append(out, lsp.ColorInformation{Range: lsp.Range{Start: f.position(s, from), End: f.position(s, from+7)},
					Color: lsp.Color{Red: float64(r) / 255, Green: float64(g) / 255, Blue: float64(b) / 255, Alpha: 1}})
			}
			i = from + 1
		}
		return out, nil
	case "textDocument/onTypeFormatting": // ";" trims the spaces before it; a new line gets the indent of "{" lines plus a tab
		var p lsp.DocumentOnTypeFormattingParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		s := f.docs[uri]
		off := f.offset(s, p.Position)
		f.fileOps = append(f.fileOps, fmt.Sprintf("onType %q", p.Ch))
		switch p.Ch {
		case ";":
			end := off - 1
			from := end
			for from > 0 && s[from-1] == ' ' {
				from--
			}
			if from == end {
				return []any{}, nil
			}
			return []lsp.TextEdit{{Range: lsp.Range{Start: f.position(s, from), End: f.position(s, end)}}}, nil
		case "\n":
			prev := s[:off-1]
			if !strings.HasSuffix(strings.TrimRight(prev, " "), "{") {
				return []any{}, nil
			}
			return []lsp.TextEdit{{Range: lsp.Range{Start: f.position(s, off), End: f.position(s, off)}, NewText: "\t"}}, nil
		}
		return []any{}, nil
	case "textDocument/linkedEditingRange": // the names of <x> and </x>; names are letters
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		s := f.docs[uri]
		word, from, _ := f.wordAt(uri, p.Position)
		if word == "" || from == 0 || s[from-1] != '<' && !strings.HasSuffix(s[:from], "</") {
			return nil, nil
		}
		open := strings.Index(s, "<"+word+">")
		closing := strings.Index(s, "</"+word+">")
		if open < 0 || closing < 0 {
			return nil, nil
		}
		return map[string]any{"ranges": []lsp.Range{
			{Start: f.position(s, open+1), End: f.position(s, open+1+len(word))},
			{Start: f.position(s, closing+2), End: f.position(s, closing+2+len(word))},
		}, "wordPattern": "[a-z]+"}, nil
	case "textDocument/inlineCompletion": // the line so far, then "inline_done()"
		var p struct {
			TextDocument struct {
				URI     string `json:"uri"`
				Version int32  `json:"version"`
			} `json:"textDocument"`
			Position lsp.Position `json:"position"`
		}
		json.Unmarshal(req.Params, &p)
		s := f.docs[p.TextDocument.URI]
		off := f.offset(s, p.Position)
		start := strings.LastIndex(s[:off], "\n") + 1
		rng := lsp.Range{Start: f.position(s, start), End: p.Position}
		return map[string]any{"items": []any{map[string]any{"insertText": s[start:off] + "inline_done()\n\tnext()",
			"range": rng, "command": map[string]any{"title": "accepted", "command": "fake.acceptInline", "arguments": []any{"id-1"}}}}}, nil
	case "experimental/runnables": // every "fn x" of the document
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		out := []any{}
		for _, line := range strings.Split(f.docs[string(p.TextDocument.URI)], "\n") {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "fn "); ok {
				out = append(out, fakeRunnable(name))
			}
		}
		return out, nil
	case "codeLens/resolve":
		var l map[string]any
		json.Unmarshal(req.Params, &l)
		l["command"] = map[string]any{"title": fmt.Sprintf("run %v", l["data"]), "command": "fake.run", "arguments": []any{l["data"]}}
		return l, nil
	case "documentLink/resolve":
		var l map[string]any
		json.Unmarshal(req.Params, &l)
		l["target"] = l["data"]
		return l, nil
	case "fake/fileOps":
		return f.fileOps, nil
	case "fake/changes": // how many changes the last didChange had
		return f.lastChanges, nil
	case "fake/saves":
		return f.saves, nil
	case "textDocument/didSave":
		var p lsp.DidSaveTextDocumentParams
		json.Unmarshal(req.Params, &p)
		f.saves = append(f.saves, "didSave")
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
	case "textDocument/hover":
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		if word == "" {
			return json.RawMessage("null"), nil
		}
		return map[string]any{"contents": map[string]any{"kind": "markdown",
			"value": fmt.Sprintf("```fake\n%s\n```\n\nThe word **%s**.", word, word)}}, nil
	case "textDocument/definition":
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		if word == "external" { // defined in a document only the server has
			rng := lsp.Range{Start: lsp.Position{Line: 1, Character: 5}, End: lsp.Position{Line: 1, Character: 13}}
			return []lsp.Location{{URI: "fake:lib/external", Range: rng}}, nil
		}
		locs := f.occurrences(string(p.TextDocument.URI), word)
		if len(locs) == 0 {
			return json.RawMessage("null"), nil
		}
		l := locs[0]
		return []map[string]any{{"targetUri": l.URI, "targetRange": l.Range, "targetSelectionRange": l.Range}}, nil
	case "textDocument/references":
		var p lsp.ReferenceParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		return f.occurrences(string(p.TextDocument.URI), word), nil
	case "textDocument/selectionRange": // the word, its line, the document
		var p lsp.SelectionRangeParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		s := f.docs[uri]
		var out []any
		for _, pos := range p.Positions {
			_, from, to := f.wordAt(uri, pos)
			whole := map[string]any{"range": lsp.Range{End: f.position(s, len(s))}}
			line := map[string]any{"range": lsp.Range{Start: lsp.Position{Line: pos.Line},
				End: f.position(s, f.offset(s, lsp.Position{Line: pos.Line + 1})-1)}, "parent": whole}
			out = append(out, map[string]any{"range": lsp.Range{Start: f.position(s, from), End: f.position(s, to)}, "parent": line})
		}
		return out, nil
	case "textDocument/foldingRange": // from a line ending in { to before its }
		var p lsp.FoldingRangeParams
		json.Unmarshal(req.Params, &p)
		lines := strings.Split(f.docs[string(p.TextDocument.URI)], "\n")
		out := []map[string]any{}
		var open []int
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "}") && len(open) > 0 {
				start := open[len(open)-1]
				open = open[:len(open)-1]
				if i-1 > start {
					out = append(out, map[string]any{"startLine": start, "endLine": i - 1})
				}
			}
			if strings.HasSuffix(t, "{") {
				open = append(open, i)
			}
		}
		return out, nil
	case "textDocument/moniker": // the word, exported from "fake"
		var p lsp.TextDocumentPositionParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		if word == "" {
			return []any{}, nil
		}
		return []map[string]any{{"scheme": "fake", "identifier": "pkg." + word, "unique": "project", "kind": "export"}}, nil
	case "textDocument/documentHighlight": // the word's uses in this document
		var p lsp.DocumentHighlightParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		word, _, _ := f.wordAt(uri, p.Position)
		out := []map[string]any{}
		for _, l := range f.occurrences(uri, word) {
			if string(l.URI) == uri {
				out = append(out, map[string]any{"range": l.Range, "kind": 1})
			}
		}
		return out, nil
	case "textDocument/completion":
		var p lsp.CompletionParams
		json.Unmarshal(req.Params, &p)
		return f.complete(string(p.TextDocument.URI), p), nil
	case "completionItem/resolve": // documents the item and the data it came with
		var it map[string]any
		json.Unmarshal(req.Params, &it)
		it["documentation"] = map[string]any{"kind": "markdown", "value": fmt.Sprintf("Docs for %v (%v).", it["label"], it["data"])}
		if it["label"] == "lazy" {
			it["additionalTextEdits"] = []map[string]any{{"range": lsp.Range{}, "newText": "lazy import\n"}}
		}
		return it, nil
	case "textDocument/signatureHelp":
		var p lsp.SignatureHelpParams
		json.Unmarshal(req.Params, &p)
		return f.signature(string(p.TextDocument.URI), p.Position), nil
	case "textDocument/semanticTokens/range":
		var p lsp.SemanticTokensRangeParams
		json.Unmarshal(req.Params, &p)
		f.fileOps = append(f.fileOps, fmt.Sprintf("tokens %d-%d", p.Range.Start.Line, p.Range.End.Line))
		return map[string]any{"data": f.tokensIn(string(p.TextDocument.URI), int(p.Range.Start.Line), int(p.Range.End.Line))}, nil
	case "textDocument/semanticTokens/full":
		var p lsp.SemanticTokensParams
		json.Unmarshal(req.Params, &p)
		f.tokenRequests++
		uri := string(p.TextDocument.URI)
		return map[string]any{"data": f.tokens(uri), "resultId": f.remember(uri, f.tokens(uri))}, nil
	case "textDocument/semanticTokens/full/delta": // one edit between the common prefix and suffix
		var p lsp.SemanticTokensDeltaParams
		json.Unmarshal(req.Params, &p)
		f.tokenRequests++
		f.deltaRequests++
		uri := string(p.TextDocument.URI)
		now := f.tokens(uri)
		last, ok := f.sentTokens[uri]
		if !ok || last.id != p.PreviousResultID {
			return map[string]any{"data": now, "resultId": f.remember(uri, now)}, nil
		}
		a, b := last.data, now
		pre := 0
		for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
			pre++
		}
		suf := 0
		for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
			suf++
		}
		edits := []map[string]any{}
		if pre < len(a)-suf || pre < len(b)-suf {
			edits = append(edits, map[string]any{"start": pre, "deleteCount": len(a) - suf - pre, "data": b[pre : len(b)-suf]})
		}
		return map[string]any{"edits": edits, "resultId": f.remember(uri, now)}, nil
	case "fake/deltaRequests":
		return f.deltaRequests, nil
	case "fake/ask": // asks the user, and keeps the answer for fake/answers
		var text string
		json.Unmarshal(req.Params, &text)
		f.mu.Unlock()
		var answer *lsp.MessageActionItem
		err := f.conn.Call(ctx, "window/showMessageRequest", map[string]any{"type": 3, "message": text,
			"actions": []map[string]any{{"title": "Yes"}, {"title": "No"}}}).Await(ctx, &answer)
		f.mu.Lock()
		if err != nil {
			return nil, err
		}
		if answer == nil {
			f.answers = append(f.answers, text+": none")
		} else {
			f.answers = append(f.answers, text+": "+answer.Title)
		}
		return true, nil
	case "fake/answers":
		return f.answers, nil
	case "fake/progress": // starts work and reports half of it done
		f.mu.Unlock()
		err := f.conn.Call(ctx, "window/workDoneProgress/create", map[string]any{"token": "w1"}).Await(ctx, nil)
		f.mu.Lock()
		if err != nil {
			return nil, err
		}
		f.conn.Notify(ctx, "$/progress", map[string]any{"token": "w1", "value": map[string]any{"kind": "begin", "title": "Indexing"}})
		f.conn.Notify(ctx, "$/progress", map[string]any{"token": "w1", "value": map[string]any{"kind": "report", "message": "a.fake", "percentage": 50}})
		return nil, nil
	case "fake/progressEnd":
		f.conn.Notify(ctx, "$/progress", map[string]any{"token": "w1", "value": map[string]any{"kind": "end"}})
		return nil, nil
	case "fake/showDocument": // asks the client to show what the params say
		f.mu.Unlock()
		var res lsp.ShowDocumentResult
		err := f.conn.Call(ctx, "window/showDocument", req.Params).Await(ctx, &res)
		f.mu.Lock()
		return res.Success, err
	case "fake/tokenRequests":
		return f.tokenRequests, nil
	case "fake/refresh": // asks the client for tokens again
		f.mu.Unlock()
		err := f.conn.Call(ctx, "workspace/semanticTokens/refresh", nil).Await(ctx, nil)
		f.mu.Lock()
		return nil, err
	case "fake/hintRefresh": // changes the type hints and asks for them again
		f.hintType = "num"
		f.mu.Unlock()
		err := f.conn.Call(ctx, "workspace/inlayHint/refresh", nil).Await(ctx, nil)
		f.mu.Lock()
		return nil, err
	case "textDocument/inlayHint":
		var p lsp.InlayHintParams
		json.Unmarshal(req.Params, &p)
		return f.hints(string(p.TextDocument.URI)), nil
	case "textDocument/documentSymbol":
		var p lsp.DocumentSymbolParams
		json.Unmarshal(req.Params, &p)
		return f.documentSymbols(string(p.TextDocument.URI)), nil
	case "workspaceSymbol/resolve":
		var sym map[string]any
		json.Unmarshal(req.Params, &sym)
		loc, _ := sym["location"].(map[string]any)
		if loc == nil || sym["data"] == nil {
			return nil, fmt.Errorf("nothing to resolve")
		}
		loc["range"] = sym["data"]
		f.fileOps = append(f.fileOps, "resolved "+fmt.Sprint(sym["name"]))
		return sym, nil
	case "workspace/symbol":
		var p lsp.WorkspaceSymbolParams
		json.Unmarshal(req.Params, &p)
		return f.workspaceSymbols(p.Query), nil
	case "textDocument/prepareRename":
		var p lsp.PrepareRenameParams
		json.Unmarshal(req.Params, &p)
		uri := string(p.TextDocument.URI)
		word, from, to := f.wordAt(uri, p.Position)
		if word == "" {
			return json.RawMessage("null"), nil
		}
		s := f.docs[uri]
		return map[string]any{"range": lsp.Range{Start: f.position(s, from), End: f.position(s, to)}, "placeholder": word}, nil
	case "textDocument/rename":
		var p lsp.RenameParams
		json.Unmarshal(req.Params, &p)
		word, _, _ := f.wordAt(string(p.TextDocument.URI), p.Position)
		if p.NewName == "" {
			return nil, fmt.Errorf("the new name is empty")
		}
		byURI := map[string][]lsp.TextEdit{}
		var order []string
		for _, l := range f.occurrences(string(p.TextDocument.URI), word) {
			u := string(l.URI)
			if byURI[u] == nil {
				order = append(order, u)
			}
			byURI[u] = append(byURI[u], lsp.TextEdit{Range: l.Range, NewText: p.NewName})
		}
		var changes []map[string]any
		for _, u := range order {
			changes = append(changes, map[string]any{"textDocument": map[string]any{"uri": u, "version": f.versions[u]}, "edits": byURI[u]})
		}
		return map[string]any{"documentChanges": changes}, nil
	case "textDocument/codeAction":
		var p lsp.CodeActionParams
		json.Unmarshal(req.Params, &p)
		return f.codeActions(p), nil
	case "codeAction/resolve":
		var a map[string]any
		json.Unmarshal(req.Params, &a)
		a["edit"] = map[string]any{"changes": map[string]any{a["data"].(string): []lsp.TextEdit{{NewText: "// header\n"}}}}
		return a, nil
	case "workspace/executeCommand":
		var p lsp.ExecuteCommandParams
		json.Unmarshal(req.Params, &p)
		if !strings.Contains(string(req.Params), `"arguments"`) { // as Copilot's server
			return nil, fmt.Errorf("Schema validation failed: arguments is required")
		}
		if p.Command == "fake.withArgs" { // as gopls's commands, which take one
			if len(p.Arguments) == 0 {
				return nil, fmt.Errorf("DecodeArgs: expected 1 input arguments, got 0 JSON arguments")
			}
			var parts []string
			for _, a := range p.Arguments {
				parts = append(parts, string(a))
			}
			f.fileOps = append(f.fileOps, "args "+strings.Join(parts, " "))
			return map[string]any{"passed": len(p.Arguments), "failed": 0}, nil
		}
		if p.Command == "fake.hello" { // a workspace command
			f.fileOps = append(f.fileOps, "hello")
			return map[string]any{}, nil
		}
		if p.Command == "github.copilot.finishDeviceFlow" {
			f.fileOps = append(f.fileOps, "finished sign-in")
			f.conn.Notify(ctx, "didChangeStatus", map[string]any{"kind": "Normal", "message": ""})
			return map[string]any{"status": "OK", "user": "octocat"}, nil
		}
		if p.Command == "fake.acceptInline" { // an inline completion
			f.fileOps = append(f.fileOps, "accepted inline")
			return nil, nil
		}
		if p.Command == "fake.run" { // a code lens
			var name string
			json.Unmarshal(p.Arguments[0], &name)
			f.fileOps = append(f.fileOps, "ran "+name)
			// As gopls's tests: the work goes on after the answer, on the
			// client's token.
			var t struct {
				WorkDoneToken string `json:"workDoneToken"`
			}
			json.Unmarshal(req.Params, &t)
			if name == "four" { // zirric lsp's tests: no progress, the result after the answer
				go func() {
					time.Sleep(300 * time.Millisecond)
					f.conn.Notify(context.Background(), "window/showMessage", map[string]any{"type": 3, "message": "Tests: 3 passed."})
				}()
				return json.RawMessage("null"), nil
			}
			if t.WorkDoneToken != "" {
				progress := func(v map[string]any) {
					f.conn.Notify(context.Background(), "$/progress", map[string]any{"token": t.WorkDoneToken, "value": v})
				}
				progress(map[string]any{"kind": "begin", "title": "Running tests"})
				progress(map[string]any{"kind": "report", "message": "=== RUN " + name + "\n--- PASS\nok  " + name + "\n"})
				if name == "three" { // gopls's failed tests: all before an error answer
					f.conn.Notify(context.Background(), "window/showMessage", map[string]any{"type": 3, "message": "1 / 2 tests failed\n--- FAIL: three\n"})
					progress(map[string]any{"kind": "end", "message": "failed"})
					return nil, fmt.Errorf("fake.run command failed")
				}
				go func() {
					time.Sleep(50 * time.Millisecond)
					if name == "two" { // gopls tells the result
						f.conn.Notify(context.Background(), "window/showMessage", map[string]any{"type": 3, "message": "all tests passed"})
					}
					progress(map[string]any{"kind": "end"})
				}()
			}
			return true, nil
		}
		var uri string
		json.Unmarshal(p.Arguments[0], &uri)
		made := strings.TrimSuffix(uri, ".fake") + "-made.fake"
		edit := map[string]any{"documentChanges": []map[string]any{
			{"kind": "create", "uri": made},
			{"textDocument": map[string]any{"uri": made, "version": nil}, "edits": []lsp.TextEdit{{NewText: "made\n"}}},
		}}
		f.mu.Unlock() // the answer comes while this request waits
		var res lsp.ApplyWorkspaceEditResult
		err := f.conn.Call(ctx, "workspace/applyEdit", map[string]any{"label": "make", "edit": edit}).Await(ctx, &res)
		f.mu.Lock()
		if err != nil || !res.Applied {
			return nil, fmt.Errorf("not applied: %v %s", err, res.FailureReason)
		}
		return json.RawMessage("null"), nil
	case "textDocument/formatting":
		var p lsp.DocumentFormattingParams
		json.Unmarshal(req.Params, &p)
		return f.format(string(p.TextDocument.URI), nil, p.Options), nil
	case "textDocument/rangeFormatting":
		var p lsp.DocumentRangeFormattingParams
		json.Unmarshal(req.Params, &p)
		return f.format(string(p.TextDocument.URI), &p.Range, p.Options), nil
	case "textDocument/rangesFormatting": // each range as rangeFormatting would
		var p lsp.DocumentRangesFormattingParams
		json.Unmarshal(req.Params, &p)
		f.fileOps = append(f.fileOps, fmt.Sprintf("rangesFormatting %d", len(p.Ranges)))
		var all []lsp.TextEdit
		for i := range p.Ranges {
			all = append(all, f.format(string(p.TextDocument.URI), &p.Ranges[i], p.Options)...)
		}
		return all, nil
	case "workspace/didChangeConfiguration":
		var p struct {
			Settings json.RawMessage `json:"settings"`
		}
		json.Unmarshal(req.Params, &p)
		f.fileOps = append(f.fileOps, "didChangeConfiguration "+string(p.Settings))
	case "workspace/textDocumentContent":
		var p lsp.TextDocumentContentParams
		json.Unmarshal(req.Params, &p)
		if !strings.HasPrefix(string(p.URI), "fake:") {
			return nil, fmt.Errorf("not mine: %s", p.URI)
		}
		return lsp.TextDocumentContentResult{Text: fmt.Sprintf("// version %d\nfunc external\n", f.provided)}, nil
	case "fake/contentRefresh": // changes the provided documents and says so
		f.provided++
		f.mu.Unlock()
		err := f.conn.Call(ctx, "workspace/textDocumentContent/refresh", map[string]any{"uri": "fake:lib/external"}).Await(ctx, nil)
		f.mu.Lock()
		return true, err
	case "textDocument/declaration":
		return json.RawMessage("null"), nil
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
// diagnose finds the problems in a document: "bad" is an error, "meh" a
// warning (says the suffix, "word" or what fake/diagRefresh set).
func (f *fake) diagnose(uri string) []lsp.Diagnostic {
	s := f.docs[uri]
	suffix := f.diagSuffix
	if suffix == "" {
		suffix = "word"
	}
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
				Severity: w.sev, Source: "fake", Message: lsp.DiagnosticMessageFromString(w.word + " " + suffix)})
			i = from + len(w.word)
		}
	}
	return diags
}

// far is the report for a file that is not open, when uri mentions it.
func (f *fake) far(uri string) (string, []lsp.Diagnostic) {
	if !strings.Contains(f.docs[uri], "elsewhere") {
		return "", nil
	}
	return uri[:strings.LastIndex(uri, "/")+1] + "elsewhere.fake", []lsp.Diagnostic{{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 2}},
		Severity: lsp.SeverityError, Message: lsp.DiagnosticMessageFromString("far away")}}
}

// pull is set when the server is asked for diagnostics instead of
// publishing them (HANG_FAKE_LSP_PULL).
var pull = os.Getenv("HANG_FAKE_LSP_PULL") != ""

func (f *fake) publish(ctx context.Context, uri string, version int32) {
	if pull {
		return
	}
	f.conn.Notify(ctx, "textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: lsp.DocumentURI(uri), Version: version, Diagnostics: f.diagnose(uri)})
	if far, diags := f.far(uri); far != "" {
		f.conn.Notify(ctx, "textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: lsp.DocumentURI(far), Diagnostics: diags})
	}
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

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// wordAt returns the word at a position and its byte range.
func (f *fake) wordAt(uri string, p lsp.Position) (string, int, int) {
	s := f.docs[uri]
	off := f.offset(s, p)
	from, to := off, off
	for from > 0 && isWord(s[from-1]) {
		from--
	}
	for to < len(s) && isWord(s[to]) {
		to++
	}
	return s[from:to], from, to
}

// occurrences finds a word in the open documents, uri's first.
func (f *fake) occurrences(uri, word string) []lsp.Location {
	if word == "" {
		return nil
	}
	uris := []string{uri}
	var others []string
	for u := range f.docs {
		if u != uri {
			others = append(others, u)
		}
	}
	sort.Strings(others)
	var out []lsp.Location
	for _, u := range append(uris, others...) {
		s := f.docs[u]
		for i := 0; ; {
			j := strings.Index(s[i:], word)
			if j < 0 {
				break
			}
			from, to := i+j, i+j+len(word)
			if (from == 0 || !isWord(s[from-1])) && (to == len(s) || !isWord(s[to])) {
				out = append(out, lsp.Location{URI: lsp.DocumentURI(u), Range: lsp.Range{Start: f.position(s, from), End: f.position(s, to)}})
			}
			i = to
		}
	}
	return out
}

// complete offers the words of the open documents, and after "." the
// members "length" and "lower". Three special items: "snip" is a snippet,
// "edit" replaces the word with a text edit, "imp" adds a line at the top.
func (f *fake) complete(uri string, p lsp.CompletionParams) any {
	s := f.docs[uri]
	off := f.offset(s, p.Position)
	if p.Context.TriggerCharacter == "." || off > 0 && s[off-1] == '.' {
		return []map[string]any{{"label": "length", "kind": 2}, {"label": "lower", "kind": 2}}
	}
	from := off
	for from > 0 && isWord(s[from-1]) {
		from--
	}
	typed := s[from:off]
	seen := map[string]bool{typed: true}
	var words []string
	for _, d := range f.docs {
		for _, w := range strings.FieldsFunc(d, func(r rune) bool { return r > 127 || !isWord(byte(r)) }) {
			if !seen[w] {
				seen[w] = true
				words = append(words, w)
			}
		}
	}
	sort.Strings(words)
	items := []map[string]any{}
	for _, w := range words {
		items = append(items, map[string]any{"label": w, "kind": 6})
	}
	word := lsp.Range{Start: f.position(s, from), End: f.position(s, off)}
	items = append(items,
		map[string]any{"label": "snip", "kind": 15, "insertTextFormat": 2, "insertText": "snip(${1:arg})$0"},
		map[string]any{"label": "invoke", "kind": 3, "commitCharacters": []string{"("}},
		map[string]any{"label": "edit", "kind": 3, "detail": "a text edit", "textEdit": map[string]any{"range": word, "newText": "edited"}},
		map[string]any{"label": "imp", "kind": 9, "additionalTextEdits": []map[string]any{{"range": lsp.Range{}, "newText": "import\n"}}},
		map[string]any{"label": "lazy", "kind": 9, "data": "own"},
		map[string]any{"label": "loop", "kind": 15, "insertTextFormat": 2, "insertText": "for ${1:i} in ${2:list} { ${1:i} }$0"},
	)
	return map[string]any{"isIncomplete": false, "items": items, "itemDefaults": map[string]any{"data": "defaults", "commitCharacters": []string{".", ";"}}}
}

// format collapses runs of spaces inside lines and indents lines that
// start with "  " by one unit, line by line, only in rng when given.
func (f *fake) format(uri string, rng *lsp.Range, opts lsp.FormattingOptions) []lsp.TextEdit {
	unit := "\t"
	if opts.InsertSpaces {
		unit = strings.Repeat(" ", int(opts.TabSize))
	}
	edits := []lsp.TextEdit{}
	for i, line := range strings.Split(f.docs[uri], "\n") {
		if rng != nil && (uint32(i) < rng.Start.Line || uint32(i) > rng.End.Line ||
			uint32(i) == rng.End.Line && rng.End.Character == 0 && rng.End.Line > rng.Start.Line) {
			continue
		}
		body := strings.TrimLeft(line, " \t")
		indent := ""
		if len(body) < len(line) {
			indent = unit
		}
		want := indent + strings.Join(strings.Fields(body), " ")
		if want != line {
			edits = append(edits, lsp.TextEdit{Range: lsp.Range{Start: lsp.Position{Line: uint32(i)},
				End: lsp.Position{Line: uint32(i), Character: uint32(len(line))}}, NewText: want})
		}
	}
	return edits
}

// signature describes the call the cursor is in, on its line: every
// function takes "a int, b int", given as label offsets.
func (f *fake) signature(uri string, p lsp.Position) any {
	s := f.docs[uri]
	off := f.offset(s, p)
	lineStart := strings.LastIndex(s[:off], "\n") + 1
	depth, commas := 0, 0
	for i := off - 1; i >= lineStart; i-- {
		switch s[i] {
		case ')':
			depth++
		case ',':
			if depth == 0 {
				commas++
			}
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			from := i
			for from > lineStart && isWord(s[from-1]) {
				from--
			}
			name := s[from:i]
			label := name + "(a int, b int)"
			n := len(name) + 1
			return map[string]any{"signatures": []map[string]any{{"label": label,
				"documentation": "Calls " + name + ".\n\nMore.",
				"parameters":    []map[string]any{{"label": []int{n, n + 5}}, {"label": "b int"}}}},
				"activeParameter": commas}
		}
	}
	return json.RawMessage("null")
}

// codeActions offers: upper-casing the word at the range, a header added
// on resolve, a command that makes a file, a fix for a "bad" diagnostic
// and a disabled action.
func (f *fake) codeActions(p lsp.CodeActionParams) any {
	uri := string(p.TextDocument.URI)
	word, from, to := f.wordAt(uri, p.Range.Start)
	s := f.docs[uri]
	actions := []map[string]any{}
	if word != "" {
		actions = append(actions, map[string]any{"title": "Upper-case " + word, "kind": "refactor.rewrite",
			"edit": map[string]any{"changes": map[string]any{uri: []lsp.TextEdit{{Range: lsp.Range{Start: f.position(s, from), End: f.position(s, to)}, NewText: strings.ToUpper(word)}}}}})
	}
	for _, d := range p.Context.Diagnostics {
		if d.Message.String != nil && *d.Message.String == "bad word" {
			actions = append(actions, map[string]any{"title": "Replace bad with good", "kind": "quickfix", "isPreferred": true,
				"diagnostics": []lsp.Diagnostic{d},
				"edit":        map[string]any{"changes": map[string]any{uri: []lsp.TextEdit{{Range: d.Range, NewText: "good"}}}}})
		}
	}
	actions = append(actions,
		map[string]any{"title": "Add a header", "kind": "source", "data": uri},
		map[string]any{"title": "Make a file", "command": "fake.makeFile", "arguments": []string{uri}},
		map[string]any{"title": "Cannot do this", "disabled": map[string]any{"reason": "not today"}},
	)
	return actions
}

// documentSymbols: "func NAME" lines are functions, "var NAME" lines
// below them their children.
func (f *fake) documentSymbols(uri string) any {
	s := f.docs[uri]
	out := []map[string]any{}
	off := 0
	for _, line := range strings.SplitAfter(s, "\n") {
		body := strings.TrimSpace(line)
		for _, kw := range []struct {
			word string
			kind lsp.SymbolKind
		}{{"func ", lsp.Function}, {"var ", lsp.Variable}} {
			if !strings.HasPrefix(body, kw.word) {
				continue
			}
			name := strings.Fields(body)[1]
			at := off + strings.Index(line, name)
			r := lsp.Range{Start: f.position(s, at), End: f.position(s, at+len(name))}
			whole := r
			// A function with a body spans its lines to the "}" that
			// starts a line.
			if kw.kind == lsp.Function && strings.Contains(line, "{") {
				if end := strings.Index(s[off:], "\n}"); end >= 0 {
					whole = lsp.Range{Start: f.position(s, off), End: f.position(s, off+end+2)}
				}
			}
			sym := map[string]any{"name": name, "kind": kw.kind, "range": whole, "selectionRange": r, "children": []map[string]any{}}
			if kw.kind == lsp.Variable && len(out) > 0 {
				parent := out[len(out)-1]
				parent["children"] = append(parent["children"].([]map[string]any), sym)
			} else {
				out = append(out, sym)
			}
		}
		off += len(line)
	}
	return out
}

// workspaceSymbols finds the functions of all documents whose name
// contains the query.
func (f *fake) workspaceSymbols(query string) any {
	out := []map[string]any{}
	uris := make([]string, 0, len(f.docs))
	for u := range f.docs {
		uris = append(uris, u)
	}
	sort.Strings(uris)
	for _, u := range uris {
		s := f.docs[u]
		for i := 0; ; {
			j := strings.Index(s[i:], "func ")
			if j < 0 {
				break
			}
			from := i + j + 5
			to := from
			for to < len(s) && isWord(s[to]) {
				to++
			}
			rng := lsp.Range{Start: f.position(s, from), End: f.position(s, to)}
			name := s[from:to]
			switch {
			case !strings.Contains(strings.ToLower(name), strings.ToLower(query)):
			case strings.HasPrefix(name, "lazy"): // its range comes with workspaceSymbol/resolve
				out = append(out, map[string]any{"name": name, "kind": lsp.Function, "containerName": "fake",
					"location": map[string]any{"uri": u}, "data": rng})
			default:
				out = append(out, map[string]any{"name": name, "kind": lsp.Function, "containerName": "fake",
					"location": map[string]any{"uri": u, "range": rng}})
			}
			i = to
		}
	}
	return out
}

// tokens classifies "func" and "var"/"const" as keywords and the names
// after them as functions, variables and read-only variables.
func (f *fake) tokens(uri string) []uint32 { return f.tokensIn(uri, 0, -1) }

// tokensIn are the tokens of the lines from first to before end (-1: all).
func (f *fake) tokensIn(uri string, first, end int) []uint32 {
	s := f.docs[uri]
	var data []uint32
	var prevLine, prevChar uint32
	emit := func(from, to int, typ, mods uint32) {
		start, end_ := f.position(s, from), f.position(s, to)
		if int(start.Line) < first || end >= 0 && int(start.Line) >= end {
			return
		}
		end := end_
		dl, dc := start.Line-prevLine, start.Character
		if dl == 0 {
			dc = start.Character - prevChar
		}
		data = append(data, dl, dc, end.Character-start.Character, typ, mods)
		prevLine, prevChar = start.Line, start.Character
	}
	off := 0
	for _, line := range strings.SplitAfter(s, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			var typ, mods uint32
			switch fields[0] {
			case "func":
				typ = 1
			case "var":
				typ = 2
			case "const":
				typ, mods = 2, 2
			default:
				off += len(line)
				continue
			}
			kw := off + strings.Index(line, fields[0])
			emit(kw, kw+len(fields[0]), 0, 0)
			name := kw + len(fields[0]) + strings.Index(line[kw-off+len(fields[0]):], fields[1])
			emit(name, name+len(fields[1]), typ, mods)
		}
		off += len(line)
	}
	return data
}

// hints shows ": int" before each " :=" and a parameter name "n:" after
// each "call(", given as label parts.
func (f *fake) hints(uri string) []map[string]any {
	typ := f.hintType
	if typ == "" {
		typ = "int"
	}
	var out []map[string]any
	for line, s := range strings.Split(f.docs[uri], "\n") {
		for i := 0; i < len(s); i++ {
			switch {
			case strings.HasPrefix(s[i:], " :="):
				out = append(out, map[string]any{"position": map[string]any{"line": line, "character": i},
					"label": ": " + typ, "kind": 1})
			case strings.HasPrefix(s[i:], "call("):
				out = append(out, map[string]any{"position": map[string]any{"line": line, "character": i + 5},
					"label": []map[string]any{{"value": "n"}, {"value": ":"}}, "kind": 2, "paddingRight": true})
			}
		}
	}
	return out
}

func diagProvider() any {
	if !pull {
		return nil
	}
	return map[string]any{"interFileDependencies": true, "workspaceDiagnostics": true}
}

func fileOps() map[string]any {
	fake := map[string]any{"filters": []map[string]any{{"scheme": "file", "pattern": map[string]any{"glob": "**/*.fake"}}}}
	return map[string]any{"willRename": fake, "willCreate": fake, "willDelete": fake, "didRename": fake, "didCreate": fake, "didDelete": fake}
}

// occurrencesAll finds a word in every open document.
func (f *fake) occurrencesAll(word string) []lsp.Location {
	var out []lsp.Location
	for u := range f.docs {
		for _, l := range f.occurrences(u, word) {
			if string(l.URI) == u {
				out = append(out, l)
			}
		}
	}
	return out
}

// defined finds the line "<prefix><name>" in the open documents and returns
// a hierarchy item for it, or nil.
func (f *fake) defined(prefix, name string) map[string]any {
	if name == "" {
		return nil
	}
	for uri, s := range f.docs {
		for off, line := range lineOffsets(s) {
			rest, ok := strings.CutPrefix(line, prefix)
			if !ok || (rest != name && !strings.HasPrefix(rest, name+":") && !strings.HasPrefix(rest, name+" ")) {
				continue
			}
			from := off + len(prefix)
			rng := lsp.Range{Start: f.position(s, off), End: f.position(s, off+len(line))}
			sel := lsp.Range{Start: f.position(s, from), End: f.position(s, from+len(name))}
			kind := lsp.Function
			if prefix == "type " {
				kind = lsp.Class
			}
			return map[string]any{"name": name, "kind": kind, "detail": strings.TrimSpace(prefix), "uri": uri, "range": rng, "selectionRange": sel}
		}
	}
	return nil
}

// lineOffsets maps the offset of each line to its text.
func lineOffsets(s string) map[int]string {
	out := map[int]string{}
	off := 0
	for _, line := range strings.SplitAfter(s, "\n") {
		out[off] = strings.TrimSuffix(line, "\n")
		off += len(line)
	}
	return out
}

type sentTokens struct {
	id   string
	data []uint32
}

// remember keeps the tokens sent for uri under a new result id.
func (f *fake) remember(uri string, data []uint32) string {
	if f.sentTokens == nil {
		f.sentTokens = map[string]sentTokens{}
	}
	f.resultIDs++
	id := fmt.Sprintf("r%d", f.resultIDs)
	f.sentTokens[uri] = sentTokens{id, data}
	return id
}

// tokenProvider answers full (with deltas) and range requests;
// HANG_FAKE_LSP_TOKENS=range leaves out full ones.
func tokenProvider() map[string]any {
	p := map[string]any{"range": true,
		"legend": map[string]any{"tokenTypes": []string{"keyword", "function", "variable"}, "tokenModifiers": []string{"static", "readonly"}}}
	if os.Getenv("HANG_FAKE_LSP_TOKENS") != "range" {
		p["full"] = map[string]any{"delta": true}
	}
	return p
}

// experimental are the fake's rust-analyzer extensions, with
// HANG_FAKE_LSP_RUNNABLES set.
func (f *fake) experimental() any {
	if os.Getenv("HANG_FAKE_LSP_RUNNABLES") == "" {
		return nil
	}
	return map[string]any{"runnables": map[string]any{"kinds": []string{"cargo", "shell"}}}
}

// fakeRunnable is a rust-analyzer Runnable for the test x, which echoes
// its cargo command instead of running cargo.
func fakeRunnable(name string) map[string]any {
	return map[string]any{"label": "test " + name, "kind": "cargo", "args": map[string]any{
		"overrideCargo": "echo", "cwd": os.Getenv("HANG_FAKE_LSP_RUNNABLES"), "environment": map[string]string{"FAKE_RUN": "yes"},
		"cargoArgs": []string{"test", "--package", "it's"}, "executableArgs": []string{name, "--exact"}}}
}

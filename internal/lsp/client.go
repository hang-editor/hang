package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/exp/jsonrpc2"
	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/text"
)

// Events a client delivers, in the order the server sent them.
type (
	// Diagnostics replaces the diagnostics of a document. Version is the
	// document version they were computed for, or 0 if the server did not
	// say.
	Diagnostics struct {
		Client  *Client
		URI     string
		Version int32
		Items   []lsp.Diagnostic
	}
	// Message is a message for the user (window/showMessage) or the log
	// (window/logMessage).
	Message struct {
		Client *Client
		Type   lsp.MessageType
		Text   string
		Log    bool
	}
	// Ask is a message with actions to choose from
	// (window/showMessageRequest); the program answers on Reply with the
	// chosen action's index, or -1 for none.
	Ask struct {
		Client  *Client
		Type    lsp.MessageType
		Text    string
		Actions []string
		Reply   chan<- int
	}
	// Progress reports work the server does: Kind is "begin" (with a
	// Title), "report" or "end". Token tells works apart.
	Progress struct {
		Client                      *Client
		Token, Kind, Title, Message string
		Percentage                  *uint32
	}
	// ShowDocument asks to show a file, or an external URI; the program
	// answers on Reply whether it did.
	ShowDocument struct {
		Client              *Client
		URI                 string
		External, TakeFocus bool
		Selection           *lsp.Range
		Reply               chan<- bool
	}
	// Refresh asks for the semantic tokens, inlay hints and diagnostics of
	// the server's documents again.
	Refresh struct{ Client *Client }
	// Exited reports that the server process ended.
	Exited struct {
		Client *Client
		Err    error
	}
)

// Client is one running language server.
type Client struct {
	Config ServerConfig
	// settingsMu guards Config.Settings, which UpdateSettings replaces
	// while the server may ask for them.
	settingsMu sync.Mutex
	Root       string
	// Encoding is the position encoding the server chose.
	Encoding lsp.PositionEncodingKind
	// Caps are what the server offers.
	Caps lsp.ServerCapabilities
	// watchers are the file watchers the server registered, by id.
	watchMu  sync.Mutex
	watchers map[string][]watcher
	// tokens are the last semantic tokens of each document, to ask for
	// changes only (semanticTokens/full/delta).
	tokensMu sync.Mutex
	tokens   map[string]tokenResult
	// Sync is how the server wants document changes: none, full or
	// incremental; OpenClose whether it wants didOpen and didClose.
	Sync      lsp.TextDocumentSyncKind
	OpenClose bool

	cmd    *exec.Cmd
	conn   *jsonrpc2.Connection
	events chan<- any
	queue  chan notification
	done   chan struct{} // closed when the process has ended
	stderr *tailBuffer

	closeOnce sync.Once
}

type notification struct {
	method string
	params any
}

// Start runs a server in root and initializes it. Events go to events
// until the server exits.
func Start(ctx context.Context, cfg ServerConfig, root string, events chan<- any) (*Client, error) {
	if len(cfg.Command) == 0 {
		return nil, errors.New("no command")
	}
	c := &Client{Config: cfg, Root: root, events: events, queue: make(chan notification, 4096),
		done: make(chan struct{}), stderr: &tailBuffer{max: 4096}}
	cmd := exec.Command(cfg.Command[0], cfg.Command[1:]...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), cfg.Env...)
	cmd.Stderr = c.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c.cmd = cmd
	rwc := &pipes{r: stdout, w: stdin}
	// The connection lives on after ctx, which only bounds starting.
	conn, err := jsonrpc2.Dial(context.WithoutCancel(ctx), dialer{rwc}, jsonrpc2.ConnectionOptions{Handler: c.handler()})
	if err != nil {
		cmd.Process.Kill()
		return nil, err
	}
	c.conn = conn
	go func() {
		err := cmd.Wait()
		close(c.done)
		conn.Close()
		if err != nil && c.stderr.Len() > 0 {
			err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(c.stderr.Bytes()))
		}
		c.send(Exited{c, err})
	}()
	go c.sendLoop()

	if err := c.initialize(ctx); err != nil {
		c.kill()
		return nil, fmt.Errorf("%s: initialize: %w", cfg.Name, err)
	}
	return c, nil
}

func (c *Client) initialize(ctx context.Context) error {
	params := lsp.ParamInitialize{
		XInitializeParams: lsp.XInitializeParams{
			ProcessID:    int32(os.Getpid()),
			ClientInfo:   &lsp.ClientInfo{Name: "hang"},
			RootURI:      lsp.DocumentURI(URI(c.Root)),
			Capabilities: capabilities(c.Config.Commands),
		},
		WorkspaceFoldersInitializeParams: lsp.WorkspaceFoldersInitializeParams{
			WorkspaceFolders: []lsp.WorkspaceFolder{{URI: URI(c.Root), Name: filepath.Base(c.Root)}},
		},
	}
	if opts := initOptions(c.Config); opts != nil {
		params.InitializationOptions = opts
	}
	var raw json.RawMessage
	if err := lsp.Call(ctx, c.conn, "initialize", &params, &raw); err != nil {
		return err
	}
	res, sync, openClose, err := parseInitializeResult(raw)
	if err != nil {
		return err
	}
	c.Caps, c.Sync, c.OpenClose = res.Capabilities, sync, openClose
	c.Encoding = lsp.UTF16
	if pe := res.Capabilities.PositionEncoding; pe != nil && *pe == lsp.UTF8 {
		c.Encoding = lsp.UTF8
	}
	return c.conn.Notify(ctx, "initialized", &lsp.InitializedParams{})
}

// capabilities are what hang advertises: only what it does, with extra
// commands it carries out.
func capabilities(extra []string) lsp.ClientCapabilities {
	return lsp.ClientCapabilities{
		General: &lsp.GeneralClientCapabilities{PositionEncodings: []lsp.PositionEncodingKind{lsp.UTF8, lsp.UTF16}},
		// Commands hang carries out itself when a lens or action names
		// them (rust-analyzer shows its run lenses only to such clients).
		Experimental: map[string]any{"commands": map[string]any{"commands": append(slices.Clone(ClientCommands), extra...)}},
		TextDocument: lsp.TextDocumentClientCapabilities{
			Synchronization:    &lsp.TextDocumentSyncClientCapabilities{DidSave: true, WillSave: true, WillSaveWaitUntil: true},
			PublishDiagnostics: lsp.PublishDiagnosticsClientCapabilities{VersionSupport: true},
			DocumentHighlight:  &lsp.DocumentHighlightClientCapabilities{},
			SelectionRange:     &lsp.SelectionRangeClientCapabilities{},
			DocumentLink:       &lsp.DocumentLinkClientCapabilities{},
			CodeLens:           &lsp.CodeLensClientCapabilities{},
			CallHierarchy:      &lsp.CallHierarchyClientCapabilities{},
			LinkedEditingRange: &lsp.LinkedEditingRangeClientCapabilities{},
			OnTypeFormatting:   &lsp.DocumentOnTypeFormattingClientCapabilities{},
			ColorProvider:      &lsp.DocumentColorClientCapabilities{},
			TypeHierarchy:      &lsp.TypeHierarchyClientCapabilities{},
			Moniker:            &lsp.MonikerClientCapabilities{},
			FoldingRange:       &lsp.FoldingRangeClientCapabilities{LineFoldingOnly: true},
			Diagnostic:         &lsp.DiagnosticClientCapabilities{RelatedDocumentSupport: true},
			Hover:              &lsp.HoverClientCapabilities{ContentFormat: []lsp.MarkupKind{lsp.Markdown, lsp.PlainText}},
			Definition:         &lsp.DefinitionClientCapabilities{LinkSupport: true},
			Declaration:        &lsp.DeclarationClientCapabilities{LinkSupport: true},
			TypeDefinition:     &lsp.TypeDefinitionClientCapabilities{LinkSupport: true},
			Implementation:     &lsp.ImplementationClientCapabilities{LinkSupport: true},
			References:         &lsp.ReferenceClientCapabilities{},
			Formatting:         &lsp.DocumentFormattingClientCapabilities{},
			Rename:             &lsp.RenameClientCapabilities{PrepareSupport: true},
			InlayHint:          &lsp.InlayHintClientCapabilities{},
			SemanticTokens: lsp.SemanticTokensClientCapabilities{
				Requests: lsp.ClientSemanticTokensRequestOptions{Full: &lsp.ClientSemanticTokensRequestOptionsFull{
					ClientSemanticTokensRequestFullDelta: &lsp.ClientSemanticTokensRequestFullDelta{Delta: true}},
					Range: &lsp.ClientSemanticTokensRequestOptionsRange{Bool: &yes}},
				TokenTypes: TokenTypes, TokenModifiers: TokenModifiers, Formats: []lsp.TokenFormat{"relative"},
				AugmentsSyntaxTokens: true},
			DocumentSymbol: lsp.DocumentSymbolClientCapabilities{HierarchicalDocumentSymbolSupport: true},
			CodeAction: lsp.CodeActionClientCapabilities{IsPreferredSupport: true, DisabledSupport: true, DataSupport: true,
				ResolveSupport: &lsp.ClientCodeActionResolveOptions{Properties: []string{"edit"}},
				CodeActionLiteralSupport: lsp.ClientCodeActionLiteralOptions{CodeActionKind: lsp.ClientCodeActionKindOptions{
					ValueSet: []lsp.CodeActionKind{lsp.Empty, lsp.QuickFix, lsp.Refactor, lsp.RefactorExtract, lsp.RefactorInline,
						lsp.RefactorRewrite, lsp.Source, lsp.SourceOrganizeImports, lsp.SourceFixAll}}}},
			SignatureHelp: &lsp.SignatureHelpClientCapabilities{SignatureInformation: &lsp.ClientSignatureInformationOptions{
				DocumentationFormat:    []lsp.MarkupKind{lsp.Markdown, lsp.PlainText},
				ParameterInformation:   &lsp.ClientSignatureParameterInformationOptions{LabelOffsetSupport: true},
				ActiveParameterSupport: true}},
			RangeFormatting:  &lsp.DocumentRangeFormattingClientCapabilities{RangesSupport: true},
			InlineCompletion: &lsp.InlineCompletionClientCapabilities{},
			Completion: lsp.CompletionClientCapabilities{
				CompletionItem: lsp.ClientCompletionItemOptions{SnippetSupport: true,
					DocumentationFormat: []lsp.MarkupKind{lsp.Markdown, lsp.PlainText},
					ResolveSupport:      &lsp.ClientCompletionItemResolveOptions{Properties: []string{"documentation", "detail", "additionalTextEdits"}}, DeprecatedSupport: true,
					InsertReplaceSupport: true, LabelDetailsSupport: false, CommitCharactersSupport: true},
				CompletionList: &lsp.CompletionListCapabilities{ItemDefaults: []string{"editRange", "insertTextFormat", "data", "commitCharacters"}},
			},
		},
		Window: lsp.WindowClientCapabilities{WorkDoneProgress: true,
			ShowMessage:  &lsp.ShowMessageRequestClientCapabilities{MessageActionItem: &lsp.ClientShowMessageActionItemOptions{}},
			ShowDocument: &lsp.ShowDocumentClientCapabilities{Support: true}},
		Workspace: lsp.WorkspaceClientCapabilities{WorkspaceFolders: true, Configuration: true, ApplyEdit: true,
			WorkspaceEdit: &lsp.WorkspaceEditClientCapabilities{DocumentChanges: true,
				ResourceOperations: []lsp.ResourceOperationKind{lsp.Create, lsp.Rename, lsp.Delete}},
			ExecuteCommand: &lsp.ExecuteCommandClientCapabilities{},
			DidChangeWatchedFiles: lsp.DidChangeWatchedFilesClientCapabilities{DynamicRegistration: true,
				RelativePatternSupport: true},
			FileOperations: &lsp.FileOperationClientCapabilities{DidCreate: true, WillCreate: true, DidRename: true,
				WillRename: true, DidDelete: true, WillDelete: true},
			Symbol: &lsp.WorkspaceSymbolClientCapabilities{
				ResolveSupport: &lsp.ClientSymbolResolveOptions{Properties: []string{"location.range"}}},
			SemanticTokens:      &lsp.SemanticTokensWorkspaceClientCapabilities{RefreshSupport: true},
			InlayHint:           &lsp.InlayHintWorkspaceClientCapabilities{RefreshSupport: true},
			TextDocumentContent: &lsp.TextDocumentContentClientCapabilities{},
			Diagnostics:         &lsp.DiagnosticWorkspaceClientCapabilities{RefreshSupport: true},
			CodeLens:            &lsp.CodeLensWorkspaceClientCapabilities{RefreshSupport: true},
			FoldingRange:        &lsp.FoldingRangeWorkspaceClientCapabilities{RefreshSupport: true}},
	}
}

// parseInitializeResult reads the result of initialize, normalized for
// typefox.dev/lsp's types (see normalize).
func parseInitializeResult(raw json.RawMessage) (lsp.InitializeResult, lsp.TextDocumentSyncKind, bool, error) {
	res, err := decodeCapabilities(raw)
	if err != nil {
		return res, 0, false, err
	}
	if o := res.Capabilities.TextDocumentSync; o != nil {
		return res, o.Change, o.OpenClose, nil
	}
	return res, 0, false, nil
}

// notify queues a notification; they are sent in order, without blocking
// the caller on the server.
func (c *Client) notify(method string, params any) {
	select {
	case c.queue <- notification{method, params}:
	case <-c.done:
	}
}

func (c *Client) sendLoop() {
	for {
		select {
		case n := <-c.queue:
			if n.method == "" { // a flush marker
				close(n.params.(chan struct{}))
				continue
			}
			c.conn.Notify(context.Background(), n.method, n.params)
		case <-c.done:
			return
		}
	}
}

// flush waits until queued notifications have been written.
func (c *Client) flush(ctx context.Context) {
	ch := make(chan struct{})
	select {
	case c.queue <- notification{"", ch}:
	case <-c.done:
		return
	case <-ctx.Done():
		return
	}
	select {
	case <-ch:
	case <-c.done:
	case <-ctx.Done():
	}
}

func (c *Client) send(ev any) {
	select {
	case c.events <- ev:
	case <-time.After(5 * time.Second): // nobody listens any more
	}
}

// DidOpen opens a document on the server.
func (c *Client) DidOpen(uri, languageID string, version int32, text string) {
	c.forgetTokens(uri)
	if !c.OpenClose {
		return
	}
	c.notify("textDocument/didOpen", &lsp.DidOpenTextDocumentParams{
		TextDocument: lsp.TextDocumentItem{URI: lsp.DocumentURI(uri), LanguageID: lsp.LanguageKind(languageID), Version: version, Text: text}})
}

// MaxIncremental is the most changes DidChange sends one by one.
const MaxIncremental = 1000

// DidChange sends changes, or the whole text when the server wants it,
// changes is nil, or there are more than MaxIncremental of them: a server
// applies each change to its copy of the text, which for an edit at many
// cursors would take it far longer than reading the text anew.
func (c *Client) DidChange(uri string, version int32, changes []lsp.TextDocumentContentChangeEvent, text text.Rope) {
	if c.Sync == lsp.None {
		return
	}
	if c.Sync == lsp.Full || changes == nil || len(changes) > MaxIncremental {
		changes = []lsp.TextDocumentContentChangeEvent{{Text: text.String()}}
	}
	c.notify("textDocument/didChange", &lsp.DidChangeTextDocumentParams{
		TextDocument:   lsp.VersionedTextDocumentIdentifier{TextDocumentIdentifier: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Version: version},
		ContentChanges: changes})
}

// DidSave tells the server a document was saved.
func (c *Client) DidSave(uri, text string) {
	o := c.Caps.TextDocumentSync
	if o == nil || o.Save == nil {
		return
	}
	p := &lsp.DidSaveTextDocumentParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}
	if o.Save.IncludeText {
		p.Text = &text
	}
	c.notify("textDocument/didSave", p)
}

// WillSave tells the server a document is about to be saved by hand.
func (c *Client) WillSave(uri string) {
	if o := c.Caps.TextDocumentSync; o == nil || !o.WillSave {
		return
	}
	c.notify("textDocument/willSave", &lsp.WillSaveTextDocumentParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Reason: lsp.Manual})
}

// WillSaveWaitUntil asks for edits to make before a document is saved.
const WillSaveWaitUntil = "textDocument/willSaveWaitUntil"

// SaveEdits asks the server for the edits to make before saving.
func (c *Client) SaveEdits(ctx context.Context, uri string) ([]lsp.TextEdit, error) {
	if !c.Supports(WillSaveWaitUntil) {
		return nil, ErrUnsupported
	}
	var edits []lsp.TextEdit
	err := c.Call(ctx, WillSaveWaitUntil, &lsp.WillSaveTextDocumentParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Reason: lsp.Manual}, &edits)
	return edits, err
}

// DidClose closes a document on the server.
func (c *Client) DidClose(uri string) {
	c.forgetTokens(uri)
	if !c.OpenClose {
		return
	}
	c.notify("textDocument/didClose", &lsp.DidCloseTextDocumentParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}})
}

// Done is closed when the server process has ended.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close shuts the server down politely, and kills it if it does not exit
// in time.
func (c *Client) Close(ctx context.Context) {
	c.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		c.flush(ctx)
		if err := lsp.Call(ctx, c.conn, "shutdown", nil, nil); err == nil {
			c.conn.Notify(ctx, "exit", nil)
		}
		select {
		case <-c.done:
		case <-ctx.Done():
			c.kill()
		}
	})
}

func (c *Client) kill() {
	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
}

// pipes joins the server's stdout and stdin into one stream.
type pipes struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (p *pipes) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipes) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipes) Close() error {
	err := p.w.Close()
	if e := p.r.Close(); err == nil {
		err = e
	}
	return err
}

type dialer struct{ rwc io.ReadWriteCloser }

func (d dialer) Dial(context.Context) (io.ReadWriteCloser, error) { return d.rwc, nil }

// tailBuffer keeps the last bytes written to it, for error messages.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) Bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]byte(nil), t.buf...)
}

func (t *tailBuffer) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.buf)
}

// Call sends a request and waits for its answer.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	c.flush(ctx) // requests see the notifications sent before them
	return lsp.Call(ctx, c.conn, method, params, result)
}

func ptr[T any](v T) *T { return &v }

// yes is true, for capabilities that take a *bool.
var yes = true

// handler answers the protocol's messages, and the ones servers add, such
// as GitHub Copilot's didChangeStatus.
func (c *Client) handler() jsonrpc2.Handler {
	std := lsp.ClientHandler(&handler{c})
	return jsonrpc2.HandlerFunc(func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		if strings.HasSuffix(req.Method, "didChangeStatus") {
			st := Status{}
			if err := json.Unmarshal(req.Params, &st); err == nil {
				st.Client = c
				c.send(st)
			}
			return nil, nil
		}
		return std(ctx, req)
	})
}

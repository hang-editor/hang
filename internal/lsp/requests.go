package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"typefox.dev/lsp"
)

// Location is a range in a document.
type Location struct {
	URI   string
	Range lsp.Range
}

// Location requests: they answer a position with places in the code.
const (
	Definition     = "textDocument/definition"
	Declaration    = "textDocument/declaration"
	TypeDefinition = "textDocument/typeDefinition"
	Implementation = "textDocument/implementation"
	References     = "textDocument/references"
	Hover          = "textDocument/hover"
	// Runnables is rust-analyzer's request for what can run at a place.
	Runnables = "experimental/runnables"
	// InlineCompletion is LSP 3.18's, which GitHub Copilot answers.
	InlineCompletion = "textDocument/inlineCompletion"
)

// ErrUnsupported is returned for a request the server does not offer.
var ErrUnsupported = errors.New("not supported by the server")

// Supports reports whether the server offers a request.
func (c *Client) Supports(method string) bool {
	caps := c.Caps
	switch method {
	case InlineCompletion:
		return caps.InlineCompletionProvider != nil
	case Runnables:
		ex, _ := caps.Experimental.(map[string]any)
		return ex["runnables"] != nil
	case Definition:
		return caps.DefinitionProvider != nil
	case Declaration:
		return caps.DeclarationProvider != nil
	case TypeDefinition:
		return caps.TypeDefinitionProvider != nil
	case Implementation:
		return caps.ImplementationProvider != nil
	case References:
		return caps.ReferencesProvider != nil
	case Hover:
		return caps.HoverProvider != nil
	case DocumentHighlight:
		return caps.DocumentHighlightProvider != nil
	case WillSaveWaitUntil:
		return caps.TextDocumentSync != nil && caps.TextDocumentSync.WillSaveWaitUntil
	case PrepareCallHierarchy:
		return caps.CallHierarchyProvider != nil
	case PrepareTypeHierarchy:
		return caps.TypeHierarchyProvider != nil
	case Moniker:
		return caps.MonikerProvider != nil
	case FoldingRange:
		return caps.FoldingRangeProvider != nil
	case DocumentColor:
		return caps.ColorProvider != nil
	case LinkedEditingRange:
		return caps.LinkedEditingRangeProvider != nil
	case CodeLens:
		return caps.CodeLensProvider != nil
	case DocumentLink:
		return caps.DocumentLinkProvider != nil
	case DocumentDiagnostic:
		return caps.DiagnosticProvider != nil
	case SelectionRange:
		return caps.SelectionRangeProvider != nil
	case Completion:
		return caps.CompletionProvider != nil
	case SemanticTokens:
		p := caps.SemanticTokensProvider
		return p != nil && p.Full != nil
	case SemanticTokensRange:
		p := caps.SemanticTokensProvider
		return p != nil && p.Range != nil && (p.Range.Bool == nil || *p.Range.Bool)
	case InlayHint:
		return caps.InlayHintProvider != nil
	case DocumentSymbol:
		return caps.DocumentSymbolProvider != nil
	case WorkspaceSymbol:
		return caps.WorkspaceSymbolProvider != nil
	case Rename:
		return caps.RenameProvider != nil
	case CodeAction:
		return caps.CodeActionProvider != nil
	case SignatureHelp:
		return caps.SignatureHelpProvider != nil
	case Formatting:
		return caps.DocumentFormattingProvider != nil
	case RangeFormatting:
		return caps.DocumentRangeFormattingProvider != nil
	case RangesFormatting:
		p := caps.DocumentRangeFormattingProvider
		return p != nil && p.RangesSupport
	}
	return false
}

func positionParams(uri string, pos lsp.Position) lsp.TextDocumentPositionParams {
	return lsp.TextDocumentPositionParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Position: pos}
}

// Locations asks one of the location requests.
func (c *Client) Locations(ctx context.Context, method, uri string, pos lsp.Position) ([]Location, error) {
	if !c.Supports(method) {
		return nil, ErrUnsupported
	}
	var params any = positionParams(uri, pos)
	if method == References {
		params = &lsp.ReferenceParams{TextDocumentPositionParams: positionParams(uri, pos),
			Context: lsp.ReferenceContext{IncludeDeclaration: true}}
	}
	var raw json.RawMessage
	if err := c.Call(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	return parseLocations(raw)
}

// parseLocations reads Location | Location[] | LocationLink[] | null. A
// link's target selection range is where to go.
func parseLocations(raw json.RawMessage) ([]Location, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, nil
	}
	type item struct {
		URI                  string     `json:"uri"`
		Range                *lsp.Range `json:"range"`
		TargetURI            string     `json:"targetUri"`
		TargetRange          *lsp.Range `json:"targetRange"`
		TargetSelectionRange *lsp.Range `json:"targetSelectionRange"`
	}
	var items []item
	if strings.HasPrefix(s, "{") {
		var one item
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, err
		}
		items = []item{one}
	} else if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]Location, 0, len(items))
	for _, it := range items {
		switch {
		case it.URI != "" && it.Range != nil:
			out = append(out, Location{it.URI, *it.Range})
		case it.TargetURI != "" && it.TargetSelectionRange != nil:
			out = append(out, Location{it.TargetURI, *it.TargetSelectionRange})
		case it.TargetURI != "" && it.TargetRange != nil:
			out = append(out, Location{it.TargetURI, *it.TargetRange})
		}
	}
	return out, nil
}

// HoverText asks for the documentation at a position, as text (markdown or
// plain); "" when there is none.
func (c *Client) HoverText(ctx context.Context, uri string, pos lsp.Position) (string, error) {
	if !c.Supports(Hover) {
		return "", ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, Hover, positionParams(uri, pos), &raw); err != nil {
		return "", err
	}
	var res struct {
		Contents json.RawMessage `json:"contents"`
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return "", nil
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", err
	}
	return hoverContents(res.Contents), nil
}

// hoverContents reads MarkupContent | MarkedString | MarkedString[]. A
// MarkedString with a language becomes a fenced block.
func hoverContents(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	type marked struct {
		Kind     string `json:"kind"`
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	text := func(m marked) string {
		if m.Language != "" {
			return "```" + m.Language + "\n" + m.Value + "\n```"
		}
		return m.Value
	}
	var one marked
	if json.Unmarshal(raw, &one) == nil && one.Value != "" {
		return text(one)
	}
	var many []json.RawMessage
	if json.Unmarshal(raw, &many) != nil {
		return ""
	}
	var parts []string
	for _, m := range many {
		if part := hoverContents(m); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "\n\n")
}

// DocumentHighlight asks for the uses of the symbol at a position in its
// document.
const DocumentHighlight = "textDocument/documentHighlight"

// Highlights returns the ranges of the symbol's uses in the document.
func (c *Client) Highlights(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Range, error) {
	if !c.Supports(DocumentHighlight) {
		return nil, ErrUnsupported
	}
	var res []struct {
		Range lsp.Range `json:"range"`
	}
	params := &lsp.DocumentHighlightParams{TextDocumentPositionParams: lsp.TextDocumentPositionParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Position: pos}}
	if err := c.Call(ctx, DocumentHighlight, params, &res); err != nil {
		return nil, err
	}
	out := make([]lsp.Range, len(res))
	for i, h := range res {
		out[i] = h.Range
	}
	return out, nil
}

// SelectionRange asks for the ranges around positions, from the smallest.
const SelectionRange = "textDocument/selectionRange"

// SelectionRanges returns, for each position, the ranges that contain it,
// from the innermost to the outermost.
func (c *Client) SelectionRanges(ctx context.Context, uri string, positions []lsp.Position) ([][]lsp.Range, error) {
	if !c.Supports(SelectionRange) {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	params := &lsp.SelectionRangeParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Positions: positions}
	if err := c.Call(ctx, SelectionRange, params, &raw); err != nil {
		return nil, err
	}
	return parseSelectionRanges(raw)
}

func parseSelectionRanges(raw json.RawMessage) ([][]lsp.Range, error) {
	type node struct {
		Range  lsp.Range       `json:"range"`
		Parent json.RawMessage `json:"parent"`
	}
	var roots []json.RawMessage
	if err := json.Unmarshal(raw, &roots); err != nil {
		return nil, err
	}
	out := make([][]lsp.Range, len(roots))
	for i, r := range roots {
		for depth := 0; len(r) > 0 && string(r) != "null" && depth < 1000; depth++ {
			var n node
			if err := json.Unmarshal(r, &n); err != nil {
				return nil, err
			}
			out[i] = append(out[i], n.Range)
			r = n.Parent
		}
	}
	return out, nil
}

// DocumentDiagnostic asks for a document's diagnostics (pull diagnostics).
const DocumentDiagnostic = "textDocument/diagnostic"

// Report is a document's pulled diagnostics.
type Report struct {
	// ResultID is passed to the next request, so the server can answer
	// that nothing changed.
	ResultID string
	// Unchanged means the last report still holds; Items is empty.
	Unchanged bool
	Items     []lsp.Diagnostic
	// Related are reports for other documents, by URI; nil items mean
	// unchanged.
	Related map[string][]lsp.Diagnostic
}

// Diagnose asks the server for a document's diagnostics.
func (c *Client) Diagnose(ctx context.Context, uri, previous string) (Report, error) {
	if !c.Supports(DocumentDiagnostic) {
		return Report{}, ErrUnsupported
	}
	p := &lsp.DocumentDiagnosticParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, PreviousResultID: previous}
	if o := c.Caps.DiagnosticProvider; o != nil && o.DiagnosticOptions != nil {
		p.Identifier = o.DiagnosticOptions.Identifier
	} else if o != nil && o.DiagnosticRegistrationOptions != nil {
		p.Identifier = o.DiagnosticRegistrationOptions.Identifier
	}
	var raw json.RawMessage
	if err := c.Call(ctx, DocumentDiagnostic, p, &raw); err != nil {
		return Report{}, err
	}
	return parseReport(raw)
}

func parseReport(raw json.RawMessage) (Report, error) {
	type report struct {
		Kind     string           `json:"kind"`
		ResultID string           `json:"resultId"`
		Items    []lsp.Diagnostic `json:"items"`
	}
	var r struct {
		report
		Related map[string]report `json:"relatedDocuments"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Report{}, err
	}
	out := Report{ResultID: r.ResultID, Unchanged: r.Kind == "unchanged", Items: r.Items}
	for uri, rel := range r.Related {
		if out.Related == nil {
			out.Related = map[string][]lsp.Diagnostic{}
		}
		items := rel.Items
		if rel.Kind != "unchanged" && items == nil {
			items = []lsp.Diagnostic{}
		}
		out.Related[uri] = items
	}
	return out, nil
}

// DocumentLink asks for the links in a document, such as imports.
const DocumentLink = "textDocument/documentLink"

// Link is a range of a document that points somewhere.
type Link struct {
	Range lsp.Range
	// Target is a URI, or "" until the link is resolved.
	Target string
	raw    json.RawMessage
}

// DocumentLinks asks for a document's links.
func (c *Client) DocumentLinks(ctx context.Context, uri string) ([]Link, error) {
	if !c.Supports(DocumentLink) {
		return nil, ErrUnsupported
	}
	var raws []json.RawMessage
	if err := c.Call(ctx, DocumentLink, &lsp.DocumentLinkParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &raws); err != nil {
		return nil, err
	}
	links := make([]Link, 0, len(raws))
	for _, raw := range raws {
		l, err := parseLink(raw)
		if err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, nil
}

// ResolveLink fills in a link's target, when the server can.
func (c *Client) ResolveLink(ctx context.Context, l Link) (Link, error) {
	if l.Target != "" || c.Caps.DocumentLinkProvider == nil || !c.Caps.DocumentLinkProvider.ResolveProvider {
		return l, nil
	}
	var raw json.RawMessage
	if err := c.Call(ctx, "documentLink/resolve", l.raw, &raw); err != nil {
		return l, err
	}
	return parseLink(raw)
}

func parseLink(raw json.RawMessage) (Link, error) {
	var l struct {
		Range  lsp.Range `json:"range"`
		Target string    `json:"target"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return Link{}, err
	}
	return Link{Range: l.Range, Target: l.Target, raw: raw}, nil
}

// CodeLens asks for the commands shown above parts of a document, such as
// "run test".
const CodeLens = "textDocument/codeLens"

// Lens is a command shown at a range; Command is nil until resolved.
type Lens struct {
	Range   lsp.Range
	Command *Command
	raw     json.RawMessage
}

// CodeLenses asks for a document's lenses.
func (c *Client) CodeLenses(ctx context.Context, uri string) ([]Lens, error) {
	if !c.Supports(CodeLens) {
		return nil, ErrUnsupported
	}
	var raws []json.RawMessage
	if err := c.Call(ctx, CodeLens, &lsp.CodeLensParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &raws); err != nil {
		return nil, err
	}
	out := make([]Lens, 0, len(raws))
	for _, raw := range raws {
		l, err := parseLens(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// ResolveLens fills in a lens's command, when the server can.
func (c *Client) ResolveLens(ctx context.Context, l Lens) (Lens, error) {
	if l.Command != nil || c.Caps.CodeLensProvider == nil || !c.Caps.CodeLensProvider.ResolveProvider {
		return l, nil
	}
	var raw json.RawMessage
	if err := c.Call(ctx, "codeLens/resolve", l.raw, &raw); err != nil {
		return l, err
	}
	return parseLens(raw)
}

func parseLens(raw json.RawMessage) (Lens, error) {
	var l struct {
		Range   lsp.Range `json:"range"`
		Command *Command  `json:"command"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return Lens{}, err
	}
	return Lens{Range: l.Range, Command: l.Command, raw: raw}, nil
}

// LinkedEditingRange asks for the ranges that change together with the
// one at a position, such as a tag's closing name.
const LinkedEditingRange = "textDocument/linkedEditingRange"

// LinkedRanges asks for the linked ranges at pos and the pattern their
// text must match ("" for any).
func (c *Client) LinkedRanges(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Range, string, error) {
	if !c.Supports(LinkedEditingRange) {
		return nil, "", ErrUnsupported
	}
	var res *lsp.LinkedEditingRanges
	err := c.Call(ctx, LinkedEditingRange, &lsp.LinkedEditingRangeParams{TextDocumentPositionParams: lsp.TextDocumentPositionParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Position: pos}}, &res)
	if err != nil || res == nil {
		return nil, "", err
	}
	return res.Ranges, res.WordPattern, nil
}

// DocumentColor asks for the colors written in a document.
const DocumentColor = "textDocument/documentColor"

// ColorPresentation asks how a color could be written instead.
const ColorPresentation = "textDocument/colorPresentation"

// ColorPresentations lists the ways the color at info could be written.
func (c *Client) ColorPresentations(ctx context.Context, uri string, info lsp.ColorInformation) ([]lsp.ColorPresentation, error) {
	if !c.Supports(DocumentColor) {
		return nil, ErrUnsupported
	}
	var out []lsp.ColorPresentation
	err := c.Call(ctx, ColorPresentation, &lsp.ColorPresentationParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Color: info.Color, Range: info.Range}, &out)
	return out, err
}

// Colors asks for a document's color literals.
func (c *Client) Colors(ctx context.Context, uri string) ([]lsp.ColorInformation, error) {
	if !c.Supports(DocumentColor) {
		return nil, ErrUnsupported
	}
	var out []lsp.ColorInformation
	err := c.Call(ctx, DocumentColor, &lsp.DocumentColorParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &out)
	return out, err
}

// WorkspaceDiagnostic asks for the diagnostics of the whole workspace.
const WorkspaceDiagnostic = "workspace/diagnostic"

// WorkspaceReport is the pulled report of one document of the workspace.
type WorkspaceReport struct {
	URI      string
	Version  int32 // the open document's version it is for, or 0
	ResultID string
	// Unchanged means the last report still holds; Items is empty.
	Unchanged bool
	Items     []lsp.Diagnostic
}

// PullsWorkspace tells whether the server reports on the whole workspace.
func (c *Client) PullsWorkspace() bool {
	switch o := c.Caps.DiagnosticProvider; {
	case o == nil:
		return false
	case o.DiagnosticOptions != nil:
		return o.DiagnosticOptions.WorkspaceDiagnostics
	case o.DiagnosticRegistrationOptions != nil:
		return o.DiagnosticRegistrationOptions.WorkspaceDiagnostics
	}
	return false
}

// DiagnoseWorkspace asks for the diagnostics of every document the server
// knows, passing the result ids of the last reports by URI.
func (c *Client) DiagnoseWorkspace(ctx context.Context, previous map[string]string) ([]WorkspaceReport, error) {
	if !c.PullsWorkspace() {
		return nil, ErrUnsupported
	}
	p := &lsp.WorkspaceDiagnosticParams{PreviousResultIds: []lsp.PreviousResultID{}}
	if o := c.Caps.DiagnosticProvider; o.DiagnosticOptions != nil {
		p.Identifier = o.DiagnosticOptions.Identifier
	} else if o.DiagnosticRegistrationOptions != nil {
		p.Identifier = o.DiagnosticRegistrationOptions.Identifier
	}
	for uri, id := range previous {
		p.PreviousResultIds = append(p.PreviousResultIds, lsp.PreviousResultID{URI: lsp.DocumentURI(uri), Value: id})
	}
	var res struct {
		Items []struct {
			Kind     string           `json:"kind"`
			URI      string           `json:"uri"`
			Version  *int32           `json:"version"`
			ResultID string           `json:"resultId"`
			Items    []lsp.Diagnostic `json:"items"`
		} `json:"items"`
	}
	if err := c.Call(ctx, WorkspaceDiagnostic, p, &res); err != nil {
		return nil, err
	}
	out := make([]WorkspaceReport, 0, len(res.Items))
	for _, it := range res.Items {
		r := WorkspaceReport{URI: it.URI, ResultID: it.ResultID, Unchanged: it.Kind == "unchanged", Items: it.Items}
		if it.Version != nil {
			r.Version = *it.Version
		}
		if !r.Unchanged && r.Items == nil {
			r.Items = []lsp.Diagnostic{}
		}
		out = append(out, r)
	}
	return out, nil
}

// RunnablesAt asks rust-analyzer what can run at pos (experimental/
// runnables): each a Runnable of its LSP extensions, kept as sent.
func (c *Client) RunnablesAt(ctx context.Context, uri string, pos lsp.Position) ([]json.RawMessage, error) {
	var out []json.RawMessage
	err := c.Call(ctx, Runnables, map[string]any{"textDocument": map[string]any{"uri": uri}, "position": pos}, &out)
	return out, err
}

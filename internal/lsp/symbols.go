package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// Symbol requests.
const (
	DocumentSymbol  = "textDocument/documentSymbol"
	WorkspaceSymbol = "workspace/symbol"
	// WorkspaceSymbolResolve fills in a workspace symbol's range.
	WorkspaceSymbolResolve = "workspaceSymbol/resolve"
)

// Symbol is a named thing in the code and where it is.
type Symbol struct {
	Name, Detail, Container string
	Kind                    lsp.SymbolKind
	Location                Location
	// Range is the whole symbol, such as a function with its body; the
	// location's range is its name when the server tells them apart.
	Range lsp.Range
	// Unresolved is true for a workspace symbol whose location has no
	// range yet: ResolveWorkspaceSymbol asks for it, with Raw.
	Unresolved bool
	Raw        json.RawMessage
	// Depth is how deep a document symbol is nested: symbols come in tree
	// order, each followed by its children.
	Depth int
}

// ResolveWorkspaceSymbol asks for the range of a workspace symbol that
// came without one.
func (c *Client) ResolveWorkspaceSymbol(ctx context.Context, s Symbol) (Symbol, error) {
	p := c.Caps.WorkspaceSymbolProvider
	if p == nil || !p.ResolveProvider {
		return s, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, WorkspaceSymbolResolve, s.Raw, &raw); err != nil {
		return s, err
	}
	syms, err := parseSymbols(json.RawMessage("["+string(raw)+"]"), "")
	if err != nil || len(syms) == 0 {
		return s, err
	}
	return syms[0], nil
}

var symbolKinds = []string{"", "file", "module", "namespace", "package", "class", "method", "property", "field",
	"constructor", "enum", "interface", "function", "variable", "constant", "string", "number", "boolean", "array",
	"object", "key", "null", "enum_member", "struct", "event", "operator", "type_param"}

// KindName names a symbol kind as Helix shows it.
func KindName(k lsp.SymbolKind) string {
	if int(k) < len(symbolKinds) {
		return symbolKinds[k]
	}
	return ""
}

// DocumentSymbols lists a document's symbols, nested ones after their
// parent with the parent as container.
func (c *Client) DocumentSymbols(ctx context.Context, uri string) ([]Symbol, error) {
	if c.Caps.DocumentSymbolProvider == nil {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, DocumentSymbol, &lsp.DocumentSymbolParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &raw); err != nil {
		return nil, err
	}
	return parseSymbols(raw, uri)
}

// WorkspaceSymbols searches the workspace's symbols.
func (c *Client) WorkspaceSymbols(ctx context.Context, query string) ([]Symbol, error) {
	if c.Caps.WorkspaceSymbolProvider == nil {
		return nil, ErrUnsupported
	}
	var raw json.RawMessage
	if err := c.Call(ctx, WorkspaceSymbol, &lsp.WorkspaceSymbolParams{Query: query}, &raw); err != nil {
		return nil, err
	}
	return parseSymbols(raw, "")
}

// parseSymbols reads DocumentSymbol[] (in uri), SymbolInformation[] or
// WorkspaceSymbol[] (whose location may lack a range).
func parseSymbols(raw json.RawMessage, uri string) ([]Symbol, error) {
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	type item struct {
		Name           string         `json:"name"`
		Detail         string         `json:"detail"`
		Kind           lsp.SymbolKind `json:"kind"`
		Container      string         `json:"containerName"`
		SelectionRange *lsp.Range     `json:"selectionRange"`
		Range          *lsp.Range     `json:"range"`
		Location       *struct {
			URI   string     `json:"uri"`
			Range *lsp.Range `json:"range"`
		} `json:"location"`
		Children []json.RawMessage `json:"children"`
	}
	var out []Symbol
	var walk func(raws []json.RawMessage, container string, depth int) error
	walk = func(raws []json.RawMessage, container string, depth int) error {
		for _, r := range raws {
			var it item
			if err := json.Unmarshal(r, &it); err != nil {
				return err
			}
			s := Symbol{Name: it.Name, Detail: it.Detail, Kind: it.Kind, Container: it.Container, Depth: depth}
			switch {
			case it.Location != nil:
				s.Location.URI = it.Location.URI
				if it.Location.Range != nil {
					s.Location.Range = *it.Location.Range
				} else {
					s.Unresolved, s.Raw = true, r
				}
			case it.SelectionRange != nil:
				s.Location = Location{uri, *it.SelectionRange}
			case it.Range != nil:
				s.Location = Location{uri, *it.Range}
			}
			s.Range = s.Location.Range
			if it.Range != nil {
				s.Range = *it.Range
			}
			if s.Container == "" {
				s.Container = container
			}
			out = append(out, s)
			if err := walk(it.Children, it.Name, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	var top []json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, err
	}
	return out, walk(top, "", 0)
}

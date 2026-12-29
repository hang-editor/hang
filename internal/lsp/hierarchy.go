package lsp

import (
	"context"
	"encoding/json"

	"typefox.dev/lsp"
)

// Call and type hierarchy methods.
const (
	PrepareCallHierarchy = "textDocument/prepareCallHierarchy"
	PrepareTypeHierarchy = "textDocument/prepareTypeHierarchy"
)

// HierarchyItem is a function or type in a call or type hierarchy.
type HierarchyItem struct {
	Name           string         `json:"name"`
	Kind           lsp.SymbolKind `json:"kind"`
	Detail         string         `json:"detail"`
	URI            string         `json:"uri"`
	Range          lsp.Range      `json:"range"`
	SelectionRange lsp.Range      `json:"selectionRange"`
	raw            json.RawMessage
}

// Call is an item that calls or is called, with the ranges of the calls:
// in the caller's document for incoming calls, and in the asked item's
// document for outgoing ones.
type Call struct {
	Item   HierarchyItem
	Ranges []lsp.Range
}

func (c *Client) prepare(ctx context.Context, method, uri string, pos lsp.Position) ([]HierarchyItem, error) {
	if !c.Supports(method) {
		return nil, ErrUnsupported
	}
	var raws []json.RawMessage
	err := c.Call(ctx, method, &lsp.TextDocumentPositionParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Position: pos}, &raws)
	if err != nil {
		return nil, err
	}
	return parseItems(raws)
}

// PrepareCalls finds the functions at a position, to ask about their calls.
func (c *Client) PrepareCalls(ctx context.Context, uri string, pos lsp.Position) ([]HierarchyItem, error) {
	return c.prepare(ctx, PrepareCallHierarchy, uri, pos)
}

// PrepareTypes finds the types at a position, to ask about their
// supertypes and subtypes.
func (c *Client) PrepareTypes(ctx context.Context, uri string, pos lsp.Position) ([]HierarchyItem, error) {
	return c.prepare(ctx, PrepareTypeHierarchy, uri, pos)
}

// IncomingCalls asks who calls item.
func (c *Client) IncomingCalls(ctx context.Context, item HierarchyItem) ([]Call, error) {
	return c.calls(ctx, "callHierarchy/incomingCalls", "from", item)
}

// OutgoingCalls asks what item calls.
func (c *Client) OutgoingCalls(ctx context.Context, item HierarchyItem) ([]Call, error) {
	return c.calls(ctx, "callHierarchy/outgoingCalls", "to", item)
}

func (c *Client) calls(ctx context.Context, method, field string, item HierarchyItem) ([]Call, error) {
	var raws []map[string]json.RawMessage
	if err := c.Call(ctx, method, map[string]json.RawMessage{"item": item.raw}, &raws); err != nil {
		return nil, err
	}
	out := make([]Call, 0, len(raws))
	for _, r := range raws {
		items, err := parseItems([]json.RawMessage{r[field]})
		if err != nil {
			return nil, err
		}
		var ranges []lsp.Range
		json.Unmarshal(r["fromRanges"], &ranges)
		out = append(out, Call{Item: items[0], Ranges: ranges})
	}
	return out, nil
}

// Supertypes asks for the types item extends or implements.
func (c *Client) Supertypes(ctx context.Context, item HierarchyItem) ([]HierarchyItem, error) {
	return c.types(ctx, "typeHierarchy/supertypes", item)
}

// Subtypes asks for the types that extend or implement item.
func (c *Client) Subtypes(ctx context.Context, item HierarchyItem) ([]HierarchyItem, error) {
	return c.types(ctx, "typeHierarchy/subtypes", item)
}

func (c *Client) types(ctx context.Context, method string, item HierarchyItem) ([]HierarchyItem, error) {
	var raws []json.RawMessage
	if err := c.Call(ctx, method, map[string]json.RawMessage{"item": item.raw}, &raws); err != nil {
		return nil, err
	}
	return parseItems(raws)
}

func parseItems(raws []json.RawMessage) ([]HierarchyItem, error) {
	out := make([]HierarchyItem, 0, len(raws))
	for _, raw := range raws {
		var it HierarchyItem
		if err := json.Unmarshal(raw, &it); err != nil {
			return nil, err
		}
		it.raw = raw
		out = append(out, it)
	}
	return out, nil
}

package lsp

import (
	"context"

	"typefox.dev/lsp"
)

// Moniker is the request for the symbol's names across indexes.
const Moniker = "textDocument/moniker"

// Monikers asks for the monikers of the symbol at a position: names that
// identify it beyond this project, such as in an LSIF index.
func (c *Client) Monikers(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Moniker, error) {
	if !c.Supports(Moniker) {
		return nil, ErrUnsupported
	}
	var out []lsp.Moniker
	err := c.Call(ctx, Moniker, &lsp.MonikerParams{TextDocumentPositionParams: lsp.TextDocumentPositionParams{
		TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}, Position: pos}}, &out)
	return out, err
}

// FoldingRange is the request for the ranges a document can fold.
const FoldingRange = "textDocument/foldingRange"

// Fold is a range of lines the server says can fold: Start stays shown,
// the lines after it up to End hide.
type Fold struct{ Start, End int }

// FoldingRanges asks for the ranges of lines a document can fold. Ranges
// without lines to hide are left out.
func (c *Client) FoldingRanges(ctx context.Context, uri string) ([]Fold, error) {
	if !c.Supports(FoldingRange) {
		return nil, ErrUnsupported
	}
	var raw []lsp.FoldingRange
	if err := c.Call(ctx, FoldingRange, &lsp.FoldingRangeParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &raw); err != nil {
		return nil, err
	}
	out := make([]Fold, 0, len(raw))
	for _, r := range raw {
		if r.StartLine == nil || r.EndLine == nil || *r.EndLine <= *r.StartLine {
			continue
		}
		out = append(out, Fold{int(*r.StartLine), int(*r.EndLine)})
	}
	return out, nil
}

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

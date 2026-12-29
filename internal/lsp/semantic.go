package lsp

import (
	"context"
	"encoding/json"
	"strings"

	"typefox.dev/lsp"
)

// SemanticTokens asks for the classes of the names in a document.
const SemanticTokens = "textDocument/semanticTokens/full"

// TokenTypes and TokenModifiers are the standard ones, which hang knows.
var (
	TokenTypes = []string{"namespace", "type", "class", "enum", "interface", "struct", "typeParameter", "parameter",
		"variable", "property", "enumMember", "event", "function", "method", "macro", "keyword", "modifier", "comment",
		"string", "number", "regexp", "operator", "decorator", "label"}
	TokenModifiers = []string{"declaration", "definition", "readonly", "static", "deprecated", "abstract", "async",
		"modification", "documentation", "defaultLibrary"}
)

// Token is a classified range of a line, in the client's position
// encoding. Tokens do not span lines.
type Token struct {
	Line, Char, Len uint32
	Type            string
	Modifiers       []string
}

// SemanticTokens returns the tokens of a whole document.
func (c *Client) SemanticTokens(ctx context.Context, uri string) ([]Token, error) {
	p := c.Caps.SemanticTokensProvider
	if p == nil || p.Full == nil {
		return nil, ErrUnsupported
	}
	var res struct {
		Data []uint32 `json:"data"`
	}
	var raw json.RawMessage
	if err := c.Call(ctx, SemanticTokens, &lsp.SemanticTokensParams{TextDocument: lsp.TextDocumentIdentifier{URI: lsp.DocumentURI(uri)}}, &raw); err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return DecodeTokens(res.Data, p.Legend), nil
}

// DecodeTokens reads the relative encoding: five numbers per token, its
// line and start relative to the previous one, its length, type and
// modifier bits, with names from the legend.
func DecodeTokens(data []uint32, legend lsp.SemanticTokensLegend) []Token {
	out := make([]Token, 0, len(data)/5)
	var line, char uint32
	for i := 0; i+4 < len(data); i += 5 {
		if data[i] > 0 {
			line += data[i]
			char = data[i+1]
		} else {
			char += data[i+1]
		}
		t := Token{Line: line, Char: char, Len: data[i+2]}
		if n := int(data[i+3]); n < len(legend.TokenTypes) {
			t.Type = legend.TokenTypes[n]
		}
		for bit, name := range legend.TokenModifiers {
			if bit < 32 && data[i+4]&(1<<bit) != 0 {
				t.Modifiers = append(t.Modifiers, name)
			}
		}
		out = append(out, t)
	}
	return out
}

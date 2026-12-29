package lsp

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf16"

	"typefox.dev/lsp"
)

// SignatureHelp asks about the call around the cursor.
const SignatureHelp = "textDocument/signatureHelp"

// Signature is the active signature of a call.
type Signature struct {
	Label string
	// ParamFrom and ParamTo are the byte range of the active parameter in
	// Label; equal when none is known.
	ParamFrom, ParamTo int
	Doc                string
	// Count is how many signatures the server offers.
	Count int
}

// SignatureTriggers returns the characters that start signature help and
// those that update it while it is shown.
func (c *Client) SignatureTriggers() (trigger, retrigger []string) {
	if p := c.Caps.SignatureHelpProvider; p != nil {
		return p.TriggerCharacters, p.RetriggerCharacters
	}
	return nil, nil
}

// Signature asks for signature help. trigger is the character that
// triggered it, "" for a change of content; retrigger is set while help is
// already shown. It returns nil when there is no call around the cursor.
func (c *Client) Signature(ctx context.Context, uri string, pos lsp.Position, trigger string, retrigger bool) (*Signature, error) {
	if c.Caps.SignatureHelpProvider == nil {
		return nil, ErrUnsupported
	}
	sc := &lsp.SignatureHelpContext{TriggerKind: lsp.SigContentChange, IsRetrigger: retrigger}
	if trigger != "" {
		sc.TriggerKind, sc.TriggerCharacter = lsp.SigTriggerCharacter, trigger
	}
	var raw json.RawMessage
	params := &lsp.SignatureHelpParams{TextDocumentPositionParams: positionParams(uri, pos), Context: sc}
	if err := c.Call(ctx, SignatureHelp, params, &raw); err != nil {
		return nil, err
	}
	return parseSignature(raw)
}

func parseSignature(raw json.RawMessage) (*Signature, error) {
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	type param struct {
		Label json.RawMessage `json:"label"`
	}
	type sig struct {
		Label         string          `json:"label"`
		Documentation json.RawMessage `json:"documentation"`
		Parameters    []param         `json:"parameters"`
		Active        *uint32         `json:"activeParameter"`
	}
	var help struct {
		Signatures []sig   `json:"signatures"`
		ActiveSig  *uint32 `json:"activeSignature"`
		ActiveParm *uint32 `json:"activeParameter"`
	}
	if err := json.Unmarshal(raw, &help); err != nil {
		return nil, err
	}
	if len(help.Signatures) == 0 {
		return nil, nil
	}
	i := 0
	if help.ActiveSig != nil && int(*help.ActiveSig) < len(help.Signatures) {
		i = int(*help.ActiveSig)
	}
	s := help.Signatures[i]
	out := &Signature{Label: s.Label, Count: len(help.Signatures)}
	if len(s.Documentation) > 0 {
		out.Doc = hoverContents(s.Documentation)
	}
	active := help.ActiveParm
	if s.Active != nil {
		active = s.Active
	}
	if active == nil || int(*active) >= len(s.Parameters) {
		return out, nil
	}
	label := s.Parameters[*active].Label
	var name string
	var offsets [2]int
	switch {
	case json.Unmarshal(label, &name) == nil:
		if j := strings.Index(s.Label, name); j >= 0 && name != "" {
			out.ParamFrom, out.ParamTo = j, j+len(name)
		}
	case json.Unmarshal(label, &offsets) == nil:
		// Offsets count UTF-16 code units of the label.
		out.ParamFrom, out.ParamTo = utf16Byte(s.Label, offsets[0]), utf16Byte(s.Label, offsets[1])
	}
	return out, nil
}

// utf16Byte converts a UTF-16 offset in s to a byte offset.
func utf16Byte(s string, n int) int {
	units := 0
	for i, r := range s {
		if units >= n {
			return i
		}
		units += len(utf16.Encode([]rune{r}))
	}
	return len(s)
}

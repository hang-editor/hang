package app

import (
	"context"
	"sort"

	tea "charm.land/bubbletea/v2"
	"typefox.dev/lsp"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/syntax"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

type lspTokens struct {
	b       *buffer
	version int
	base    text.Rope
	enc     lsp.PositionEncodingKind
	tokens  []hlsp.Token
	err     error
}

// tokenClasses maps the standard token types to hang's classes.
var tokenClasses = map[string]syntax.Class{
	"namespace": syntax.Namespace, "type": syntax.Type, "class": syntax.Type, "enum": syntax.Type,
	"interface": syntax.Type, "struct": syntax.Type, "typeParameter": syntax.Type,
	"parameter": syntax.Variable, "variable": syntax.Variable, "property": syntax.Variable, "event": syntax.Variable,
	"enumMember": syntax.Constant, "function": syntax.Function, "method": syntax.Function, "macro": syntax.Function,
	"keyword": syntax.Keyword, "modifier": syntax.Keyword, "comment": syntax.Comment, "string": syntax.String,
	"regexp": syntax.String, "number": syntax.Number, "operator": syntax.Operator, "decorator": syntax.Attribute,
	"label": syntax.Constant,
}

// tokenClass is a token's class: read-only variables are constants.
func tokenClass(t hlsp.Token) syntax.Class {
	c := tokenClasses[t.Type]
	if c == syntax.Variable {
		for _, m := range t.Modifiers {
			if m == "readonly" {
				return syntax.Constant
			}
		}
	}
	return c
}

// syncSemantic moves the shown buffer's server classes along with edits
// and asks for new ones, one request at a time.
func (m *Model) syncSemantic() tea.Cmd {
	b := m.b
	if b == nil {
		return nil
	}
	b.sem = b.mapHighlights(b.sem)
	v := b.ed.Version()
	if b.semBusy || b.semAsked == v {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.SemanticTokens) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	b.semBusy, b.semAsked = true, v
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		tokens, err := c.SemanticTokens(ctx, uri)
		return lspTokens{b, v, t, c.Encoding, tokens, err}
	}
}

func (m *Model) lspTokens(msg lspTokens) {
	b := msg.b
	b.semBusy = false
	if msg.err != nil {
		return // keep the old classes; the next edit asks again
	}
	spans := make([]syntax.Span, 0, len(msg.tokens))
	for _, t := range msg.tokens {
		class := tokenClass(t)
		if class == syntax.None {
			continue
		}
		from := hlsp.Offset(msg.base, lsp.Position{Line: t.Line, Character: t.Char}, msg.enc)
		to := hlsp.Offset(msg.base, lsp.Position{Line: t.Line, Character: t.Char + t.Len}, msg.enc)
		if from < to {
			spans = append(spans, syntax.Span{From: from, To: to, Class: class})
		}
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	kept := spans[:0]
	for _, s := range spans {
		if len(kept) > 0 && s.From < kept[len(kept)-1].To {
			continue // overlapping: the first one counts
		}
		kept = append(kept, s)
	}
	b.sem = b.mapHighlights(syntax.Highlights{Version: msg.version, Spans: kept})
}

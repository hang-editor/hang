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
	// lines is the first and the end line of a range request; tokens
	// outside are dropped, earlier tokens outside are kept.
	lines *[2]int
}

// rangeTokensLines is the length from which a document's visible lines
// are asked for first, when the server answers range requests.
const rangeTokensLines = 1000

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
	var d *document
	for _, doc := range b.docs {
		c := doc.srv.client
		if doc.open && c != nil && (c.Supports(hlsp.SemanticTokens) || c.Supports(hlsp.SemanticTokensRange)) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	c, uri, t := d.srv.client, d.uri, b.ed.Text()
	full, ranged := c.Supports(hlsp.SemanticTokens), c.Supports(hlsp.SemanticTokensRange)
	var cmds []tea.Cmd
	// The visible lines first: of a long document, or of every document
	// when the server only answers for ranges (then again as they scroll).
	if ranged && !b.semRangeBusy && (!full || t.LenLines() >= rangeTokensLines) {
		from, to := m.visibleLines(b)
		if key := [3]int{v, from, to}; b.semRange != key && (!full || b.semAsked != v) {
			m.syncDocuments()
			b.semRangeBusy, b.semRange = true, key
			rng := lsp.Range{Start: lsp.Position{Line: uint32(from)}, End: lsp.Position{Line: uint32(to)}}
			lines := [2]int{from, to}
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
				defer cancel()
				tokens, err := c.SemanticTokensIn(ctx, uri, rng)
				return lspTokens{b, v, t, c.Encoding, tokens, err, &lines}
			})
		}
	}
	if full && !b.semBusy && b.semAsked != v {
		m.syncDocuments()
		b.semBusy, b.semAsked = true, v
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			defer cancel()
			tokens, err := c.SemanticTokens(ctx, uri)
			return lspTokens{b, v, t, c.Encoding, tokens, err, nil}
		})
	}
	return tea.Batch(cmds...)
}

// visibleLines is the first line and the end line the windows showing b
// can show, at least one screen from the top of the first.
func (m *Model) visibleLines(b *buffer) (int, int) {
	from, to := -1, 0
	for _, w := range m.windows() {
		if w.b != b {
			continue
		}
		if from < 0 || w.top < from {
			from = w.top
		}
		to = max(to, w.top+m.textHeight())
	}
	if from < 0 {
		from, to = 0, m.textHeight()
	}
	return from, min(to, b.ed.Text().LenLines())
}

func (m *Model) lspTokens(msg lspTokens) {
	b := msg.b
	if msg.lines != nil {
		b.semRangeBusy = false
	} else {
		b.semBusy = false
	}
	if msg.err != nil {
		return // keep the old classes; the next edit asks again
	}
	// A range answer counts only for the text it was asked about, and
	// only if no answer for the whole text came for it meanwhile.
	var lo, hi int
	if msg.lines != nil {
		if msg.version != b.ed.Version() || b.semFull == msg.version {
			return
		}
		lo, hi = msg.base.LineStart(msg.lines[0]), msg.base.Len()
		if msg.lines[1] < msg.base.LenLines() {
			hi = msg.base.LineStart(msg.lines[1])
		}
	}
	spans := make([]syntax.Span, 0, len(msg.tokens))
	for _, t := range msg.tokens {
		class := tokenClass(t)
		if class == syntax.None {
			continue
		}
		from := hlsp.Offset(msg.base, lsp.Position{Line: t.Line, Character: t.Char}, msg.enc)
		to := hlsp.Offset(msg.base, lsp.Position{Line: t.Line, Character: t.Char + t.Len}, msg.enc)
		if from < to && (msg.lines == nil || from >= lo && to <= hi) {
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
	if msg.lines != nil { // the earlier classes outside the range stay
		b.sem = b.mapHighlights(b.sem)
		for _, s := range b.sem.Spans {
			if s.To <= lo || s.From >= hi {
				kept = append(kept, s)
			}
		}
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].From < kept[j].From })
		b.sem = syntax.Highlights{Version: msg.version, Spans: kept}
		return
	}
	b.semFull = msg.version
	b.sem = b.mapHighlights(syntax.Highlights{Version: msg.version, Spans: kept})
}

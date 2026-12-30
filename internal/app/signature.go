package app

import (
	"context"
	"github.com/hang-editor/hang/internal/text"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	hlsp "github.com/hang-editor/hang/internal/lsp"
)

// signature is the signature help shown above the cursor in insert mode.
type signature struct {
	b   *buffer
	sig *hlsp.Signature
}

type lspSignature struct {
	seq int
	b   *buffer
	sig *hlsp.Signature
	err error
}

// signatureAfterKey asks for signature help when a trigger character was
// typed, and again on every change while help is shown, as Helix does.
func (m *Model) signatureAfterKey(typed string, changed bool) tea.Cmd {
	if !m.b.ed.Mode().Insert {
		m.sig = nil
		return nil
	}
	if !changed {
		return nil
	}
	for _, d := range m.b.docs {
		if !d.open || d.srv.client == nil {
			continue
		}
		trigger, retrigger := d.srv.client.SignatureTriggers()
		for _, tc := range append(trigger, retrigger...) {
			if tc == typed && (m.sig != nil || contains(trigger, tc)) {
				return m.signatureHelp(d, typed)
			}
		}
		if m.sig != nil && d.srv.client.Supports(hlsp.SignatureHelp) {
			return m.signatureHelp(d, "")
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (m *Model) signatureHelp(d *document, trigger string) tea.Cmd {
	m.syncDocuments()
	m.sigSeq++
	seq, b, c, uri, retrigger := m.sigSeq, m.b, d.srv.client, d.uri, m.sig != nil
	t := b.ed.Text()
	pos := hlsp.Position(t, b.ed.Selection().PrimaryRange().Cursor(t), c.Encoding)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		sig, err := c.Signature(ctx, uri, pos, trigger, retrigger)
		return lspSignature{seq, b, sig, err}
	}
}

func (m *Model) lspSignature(msg lspSignature) {
	if msg.seq != m.sigSeq || msg.b != m.b || !m.b.ed.Mode().Insert {
		return
	}
	if msg.err != nil || msg.sig == nil {
		m.sig = nil // errors are quiet: the help is a hint
		return
	}
	m.sig = &signature{msg.b, msg.sig}
}

var styleSigParam lipgloss.Style

// signatureLayer draws the signature above the cursor, or below when there
// is no room, with the active parameter marked.
func (m *Model) signatureLayer(cur *tea.Cursor) *lipgloss.Layer {
	if m.sig == nil || m.sig.b != m.b || cur == nil || !m.b.ed.Mode().Insert {
		return nil
	}
	s := m.sig.sig
	label := text.VisibleControls(s.Label)
	if s.ParamTo > s.ParamFrom && s.ParamTo <= len(s.Label) {
		l := s.Label
		label = text.VisibleControls(l[:s.ParamFrom]) + styleSigParam.Render(text.VisibleControls(l[s.ParamFrom:s.ParamTo])) + text.VisibleControls(l[s.ParamTo:])
	}
	body := label
	if doc := strings.TrimSpace(s.Doc); doc != "" {
		first, _, _ := strings.Cut(doc, "\n\n")
		body += "\n\n" + text.VisibleControls(first)
	}
	box := renderHover(body, min(m.width-2, 80), 8)
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x := max(min(cur.X-utf8.RuneCountInString(s.Label[:s.ParamFrom])-2, m.width-bw), 0)
	y := cur.Y - bh
	if y < 0 {
		y = cur.Y + 1
	}
	return lipgloss.NewLayer(box).X(x).Y(y).Z(2)
}

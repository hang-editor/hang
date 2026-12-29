package app

import (
	"context"

	tea "charm.land/bubbletea/v2"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

type lspFolds struct {
	b       *buffer
	version int
	folds   []hlsp.Fold
	err     error
}

// syncFolds asks the shown buffer's server which ranges can fold, after
// edits, one request at a time; z a folds them.
func (m *Model) syncFolds() tea.Cmd {
	b := m.b
	if b == nil || b.foldsBusy || b.foldsAsked == b.ed.Version() {
		return nil
	}
	var d *document
	for _, doc := range b.docs {
		if doc.open && doc.srv.client != nil && doc.srv.client.Supports(hlsp.FoldingRange) {
			d = doc
			break
		}
	}
	if d == nil {
		return nil
	}
	m.syncDocuments()
	v := b.ed.Version()
	b.foldsBusy, b.foldsAsked = true, v
	c, uri := d.srv.client, d.uri
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		folds, err := c.FoldingRanges(ctx, uri)
		return lspFolds{b, v, folds, err}
	}
}

func (m *Model) lspFolds(msg lspFolds) {
	b := msg.b
	b.foldsBusy = false
	if msg.err != nil || msg.version != b.ed.Version() {
		return // keep the ranges the editor moved along; the next sync asks again
	}
	ranges := make([][2]int, len(msg.folds))
	for i, f := range msg.folds {
		ranges[i] = [2]int{f.Start, f.End}
	}
	b.ed.SetFoldRanges(ranges)
}

package app

import (
	"context"

	tea "charm.land/bubbletea/v2"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

type lspPulled struct {
	d       *document
	version int32
	report  hlsp.Report
	err     error
}

// syncPull asks servers with pull diagnostics for the diagnostics of each
// open document whose text they have not reported on, one request per
// document at a time.
func (m *Model) syncPull() tea.Cmd {
	var cmds []tea.Cmd
	for _, b := range m.bufs {
		for _, d := range b.docs {
			c := d.srv.client
			if !d.open || c == nil || d.pulling || d.pulled == d.version || !c.Supports(hlsp.DocumentDiagnostic) {
				continue
			}
			d.pulling, d.pulled = true, d.version
			d, version, previous := d, d.version, d.resultID
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
				defer cancel()
				r, err := c.Diagnose(ctx, d.uri, previous)
				return lspPulled{d, version, r, err}
			})
		}
	}
	return tea.Batch(cmds...)
}

// lspPulled places a report like published diagnostics.
func (m *Model) lspPulled(msg lspPulled) {
	d := msg.d
	d.pulling = false
	if msg.err != nil || d.srv.client == nil {
		return // the next change asks again
	}
	c := d.srv.client
	if msg.report.ResultID != "" {
		d.resultID = msg.report.ResultID
	}
	if !msg.report.Unchanged {
		m.diagnostics(hlsp.Diagnostics{Client: c, URI: d.uri, Version: msg.version, Items: msg.report.Items})
	}
	for uri, items := range msg.report.Related {
		if items != nil {
			m.diagnostics(hlsp.Diagnostics{Client: c, URI: uri, Items: items})
		}
	}
}

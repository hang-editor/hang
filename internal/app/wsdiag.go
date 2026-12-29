package app

import (
	"context"

	tea "charm.land/bubbletea/v2"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

type lspWorkspaceDiags struct {
	client  *hlsp.Client
	reports []hlsp.WorkspaceReport
	err     error
}

// pullWorkspace asks every server that reports on the whole workspace for
// its diagnostics (workspace/diagnostic), passing the result ids of the
// last reports so unchanged documents cost nothing.
func (m *Model) pullWorkspace() tea.Cmd {
	m.syncDocuments()
	var cmds []tea.Cmd
	m.eachClient(func(c *hlsp.Client) {
		if !c.PullsWorkspace() {
			return
		}
		previous := map[string]string{}
		for uri, id := range m.wsResults[c] {
			previous[uri] = id
		}
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			defer cancel()
			reports, err := c.DiagnoseWorkspace(ctx, previous)
			return lspWorkspaceDiags{c, reports, err}
		})
	})
	if len(cmds) > 0 && m.picker != nil {
		m.picker.Loading = true
	}
	return tea.Batch(cmds...)
}

// lspWorkspaceDiags places the reports like published diagnostics and
// refreshes the workspace diagnostics picker.
func (m *Model) lspWorkspaceDiags(msg lspWorkspaceDiags) {
	if m.picker != nil && m.pickerKind == "workspace_diagnostics" {
		m.picker.Loading = false
	}
	if msg.err != nil {
		m.fail("workspace diagnostics: " + oneLine(msg.err.Error()))
		return
	}
	if m.wsResults == nil {
		m.wsResults = map[*hlsp.Client]map[string]string{}
	}
	ids := m.wsResults[msg.client]
	if ids == nil {
		ids = map[string]string{}
		m.wsResults[msg.client] = ids
	}
	for _, r := range msg.reports {
		if r.ResultID != "" {
			ids[r.URI] = r.ResultID
		}
		if !r.Unchanged {
			m.diagnostics(hlsp.Diagnostics{Client: msg.client, URI: r.URI, Version: r.Version, Items: r.Items})
		}
	}
	if m.picker != nil && m.pickerKind == "workspace_diagnostics" {
		m.picker.SetItems(m.diagnosticItems(true))
	}
}

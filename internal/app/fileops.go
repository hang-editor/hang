package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	hlsp "code.knabel.dev/zirric-lang/hang/internal/lsp"
)

// newFiles are the files a write would create: b's (under args[0] when
// given), or, for b nil, those of every modified buffer.
func (m *Model) newFiles(b *buffer, args []string) []string {
	var paths []string
	add := func(p string) {
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if _, err := os.Stat(p); os.IsNotExist(err) {
			paths = append(paths, p)
		}
	}
	if b != nil {
		if len(args) > 0 {
			add(args[0])
		} else {
			add(b.path)
		}
		return paths
	}
	for _, mb := range m.modified() {
		add(mb.path)
	}
	return paths
}

type lspWillFiles struct {
	edits []clientEdit
	errs  []string
	then  func() tea.Cmd
}

// willCreate lets the servers that ask edit other files before paths are
// created (workspace/willCreateFiles), then runs then.
func (m *Model) willCreate(paths []string, then func() tea.Cmd) tea.Cmd {
	return m.willFiles(func(ctx context.Context, c *hlsp.Client, path string) (*hlsp.WorkspaceEdit, error) {
		return c.WillCreate(ctx, path)
	}, paths, then)
}

// willFiles asks every server about each path, then applies their edits
// and runs then; a failing server does not stop the operation.
func (m *Model) willFiles(ask func(context.Context, *hlsp.Client, string) (*hlsp.WorkspaceEdit, error), paths []string, then func() tea.Cmd) tea.Cmd {
	var clients []*hlsp.Client
	m.eachClient(func(c *hlsp.Client) { clients = append(clients, c) })
	if len(paths) == 0 || len(clients) == 0 {
		return then()
	}
	m.syncDocuments()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		msg := lspWillFiles{then: then}
		for _, c := range clients {
			for _, p := range paths {
				we, err := ask(ctx, c, p)
				if err != nil {
					msg.errs = append(msg.errs, err.Error())
				} else if we != nil {
					msg.edits = append(msg.edits, clientEdit{c, we})
				}
			}
		}
		return msg
	}
}

func (m *Model) lspWillFiles(msg lspWillFiles) tea.Cmd {
	problems := msg.errs
	for _, e := range msg.edits {
		if err := m.applyWorkspaceEdit(e.c, *e.we); err != nil {
			problems = append(problems, err.Error())
		}
	}
	cmd := msg.then()
	if len(problems) > 0 {
		m.saveNote = "" // the problems say more
		note := oneLine(strings.Join(problems, "; "))
		if m.isError {
			m.fail(m.message + "; " + note)
		} else if m.message != "" {
			m.fail(m.message + ", but first: " + note)
		} else {
			m.fail(note)
		}
	}
	return cmd
}

// deleteCommand deletes the shown buffer's file and closes the buffer;
// unsaved changes keep it unless forced.
// Servers that ask first get to edit other files
// (workspace/willDeleteFiles), and hear about it afterwards.
func (m *Model) deleteCommand(force bool) tea.Cmd {
	b := m.b
	if b.path == "" {
		m.fail("the buffer has no file")
		return nil
	}
	if !force && b.ed.Modified(b.saved) {
		m.fail("unsaved changes, use :delete! to discard them")
		return nil
	}
	path, _ := filepath.Abs(b.path)
	if _, err := os.Stat(path); err != nil {
		m.fail(displayPath(path) + " is not on disk")
		return nil
	}
	return m.willFiles(func(ctx context.Context, c *hlsp.Client, p string) (*hlsp.WorkspaceEdit, error) {
		return c.WillDelete(ctx, p, false)
	}, []string{path}, func() tea.Cmd {
		if err := m.deleteFile(path, hlsp.DocumentChange{}); err != nil {
			m.fail("delete: " + err.Error())
			return nil
		}
		m.message = "deleted " + displayPath(path)
		return nil
	})
}

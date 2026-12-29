package lsp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"typefox.dev/lsp"
)

// File operations a server can ask to hear about.
const (
	WillCreateFiles = "workspace/willCreateFiles"
	DidCreateFiles  = "workspace/didCreateFiles"
	WillRenameFiles = "workspace/willRenameFiles"
	DidRenameFiles  = "workspace/didRenameFiles"
	WillDeleteFiles = "workspace/willDeleteFiles"
	DidDeleteFiles  = "workspace/didDeleteFiles"
)

func (c *Client) fileOperation(method string) *lsp.FileOperationRegistrationOptions {
	w := c.Caps.Workspace
	if w == nil || w.FileOperations == nil {
		return nil
	}
	o := w.FileOperations
	switch method {
	case WillCreateFiles:
		return o.WillCreate
	case DidCreateFiles:
		return o.DidCreate
	case WillRenameFiles:
		return o.WillRename
	case DidRenameFiles:
		return o.DidRename
	case WillDeleteFiles:
		return o.WillDelete
	case DidDeleteFiles:
		return o.DidDelete
	}
	return nil
}

// Wants tells whether the server asked for method about the file or
// folder at path.
func (c *Client) Wants(method, path string, dir bool) bool {
	o := c.fileOperation(method)
	if o == nil {
		return false
	}
	slashed := filepath.ToSlash(path)
	for _, f := range o.Filters {
		if f.Scheme != "" && f.Scheme != "file" {
			continue
		}
		if m := f.Pattern.Matches; m != nil && (*m == lsp.FolderPattern) != dir {
			continue
		}
		ignoreCase := f.Pattern.Options != nil && f.Pattern.Options.IgnoreCase
		if globMatch(f.Pattern.Glob, slashed, ignoreCase) {
			return true
		}
	}
	return false
}

// WillRename asks for the edits to make before a file is renamed, such as
// fixed imports. It returns nil when there are none.
func (c *Client) WillRename(ctx context.Context, from, to string, dir bool) (*WorkspaceEdit, error) {
	if !c.Wants(WillRenameFiles, from, dir) {
		return nil, nil
	}
	return c.fileEdit(ctx, WillRenameFiles, &lsp.RenameFilesParams{Files: []lsp.FileRename{{OldURI: URI(from), NewURI: URI(to)}}})
}

// WillCreate asks for the edits to make before a file is created.
func (c *Client) WillCreate(ctx context.Context, path string) (*WorkspaceEdit, error) {
	if !c.Wants(WillCreateFiles, path, false) {
		return nil, nil
	}
	return c.fileEdit(ctx, WillCreateFiles, &lsp.CreateFilesParams{Files: []lsp.FileCreate{{URI: URI(path)}}})
}

// WillDelete asks for the edits to make before a file is deleted.
func (c *Client) WillDelete(ctx context.Context, path string, dir bool) (*WorkspaceEdit, error) {
	if !c.Wants(WillDeleteFiles, path, dir) {
		return nil, nil
	}
	return c.fileEdit(ctx, WillDeleteFiles, &lsp.DeleteFilesParams{Files: []lsp.FileDelete{{URI: URI(path)}}})
}

func (c *Client) fileEdit(ctx context.Context, method string, params any) (*WorkspaceEdit, error) {
	var raw json.RawMessage
	if err := c.Call(ctx, method, params, &raw); err != nil {
		return nil, err
	}
	if s := strings.TrimSpace(string(raw)); s == "" || s == "null" {
		return nil, nil
	}
	we, err := ParseWorkspaceEdit(raw)
	if err != nil {
		return nil, err
	}
	return &we, nil
}

// DidRename tells the server a file was renamed, if it asked.
func (c *Client) DidRename(from, to string, dir bool) {
	if c.Wants(DidRenameFiles, from, dir) {
		c.notify(DidRenameFiles, &lsp.RenameFilesParams{Files: []lsp.FileRename{{OldURI: URI(from), NewURI: URI(to)}}})
	}
}

// DidCreate tells the server a file was created, if it asked.
func (c *Client) DidCreate(path string) {
	if c.Wants(DidCreateFiles, path, false) {
		c.notify(DidCreateFiles, &lsp.CreateFilesParams{Files: []lsp.FileCreate{{URI: URI(path)}}})
	}
}

// DidDelete tells the server a file or folder was deleted, if it asked.
func (c *Client) DidDelete(path string, dir bool) {
	if c.Wants(DidDeleteFiles, path, dir) {
		c.notify(DidDeleteFiles, &lsp.DeleteFilesParams{Files: []lsp.FileDelete{{URI: URI(path)}}})
	}
}

var (
	globMu    sync.Mutex
	globCache = map[string]*regexp.Regexp{}
)

// globMatch matches an LSP glob pattern: * and ? within a path segment,
// ** across segments, {a,b} alternatives and [...] ranges. A pattern
// without a slash matches the file name anywhere, as clients commonly do.
func globMatch(glob, path string, ignoreCase bool) bool {
	key := glob
	if ignoreCase {
		key = "(?i)" + glob
	}
	globMu.Lock()
	re, ok := globCache[key]
	if !ok {
		var b strings.Builder
		if ignoreCase {
			b.WriteString("(?i)")
		}
		b.WriteString("^")
		if !strings.Contains(glob, "/") {
			b.WriteString("(?:.*/)?")
		}
		depth := 0
		for i := 0; i < len(glob); i++ {
			switch c := glob[i]; {
			case c == '*' && i+1 < len(glob) && glob[i+1] == '*':
				i++
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			case c == '*':
				b.WriteString("[^/]*")
			case c == '?':
				b.WriteString("[^/]")
			case c == '{':
				depth++
				b.WriteString("(?:")
			case c == '}' && depth > 0:
				depth--
				b.WriteString(")")
			case c == ',' && depth > 0:
				b.WriteString("|")
			case c == '[':
				j := strings.IndexByte(glob[i:], ']')
				if j < 0 {
					b.WriteString(`\[`)
					continue
				}
				class := glob[i+1 : i+j]
				if strings.HasPrefix(class, "!") {
					class = "^" + class[1:]
				}
				b.WriteString("[" + class + "]")
				i += j
			default:
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		b.WriteString("$")
		re, _ = regexp.Compile(b.String())
		globCache[key] = re
	}
	globMu.Unlock()
	return re != nil && re.MatchString(path)
}

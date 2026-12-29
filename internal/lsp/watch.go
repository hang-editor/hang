package lsp

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"typefox.dev/lsp"
)

// DidChangeWatchedFiles tells servers about files that changed on disk.
const DidChangeWatchedFiles = "workspace/didChangeWatchedFiles"

// watcher is one file system watcher a server registered.
type watcher struct {
	base string // a folder for relative patterns, or ""
	glob string
	kind uint32 // lsp.WatchCreate, WatchChange and WatchDelete bits
}

// FileChange is a file that was created, changed or deleted.
type FileChange struct {
	Path string
	Type lsp.FileChangeType
}

// register records the watchers of a workspace/didChangeWatchedFiles
// registration; other registrations are ignored.
func (c *Client) register(r lsp.Registration) {
	if r.Method != DidChangeWatchedFiles {
		return
	}
	raw, err := json.Marshal(r.RegisterOptions)
	if err != nil {
		return
	}
	var opts struct {
		Watchers []struct {
			GlobPattern json.RawMessage `json:"globPattern"`
			Kind        *uint32         `json:"kind"`
		} `json:"watchers"`
	}
	if json.Unmarshal(raw, &opts) != nil {
		return
	}
	var ws []watcher
	for _, w := range opts.Watchers {
		kind := lsp.WatchCreate | lsp.WatchChange | lsp.WatchDelete
		if w.Kind != nil {
			kind = *w.Kind
		}
		var glob string
		if json.Unmarshal(w.GlobPattern, &glob) == nil {
			ws = append(ws, watcher{glob: glob, kind: kind})
			continue
		}
		var rel struct {
			BaseURI json.RawMessage `json:"baseUri"`
			Pattern string          `json:"pattern"`
		}
		if json.Unmarshal(w.GlobPattern, &rel) != nil {
			continue
		}
		var base string
		if json.Unmarshal(rel.BaseURI, &base) != nil { // a workspace folder
			var folder struct {
				URI string `json:"uri"`
			}
			json.Unmarshal(rel.BaseURI, &folder)
			base = folder.URI
		}
		if p := Path(base); p != "" {
			ws = append(ws, watcher{base: p, glob: rel.Pattern, kind: kind})
		}
	}
	c.watchMu.Lock()
	if c.watchers == nil {
		c.watchers = map[string][]watcher{}
	}
	c.watchers[r.ID] = ws
	c.watchMu.Unlock()
}

func (c *Client) unregister(id string) {
	c.watchMu.Lock()
	delete(c.watchers, id)
	c.watchMu.Unlock()
}

// Watches tells whether the server registered a watcher for a change.
func (c *Client) Watches(ch FileChange) bool {
	bit := map[lsp.FileChangeType]uint32{lsp.Created: lsp.WatchCreate, lsp.Changed: lsp.WatchChange, lsp.Deleted: lsp.WatchDelete}[ch.Type]
	path := filepath.ToSlash(ch.Path)
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	for _, ws := range c.watchers {
		for _, w := range ws {
			if w.kind&bit == 0 {
				continue
			}
			p := path
			if w.base != "" {
				base := strings.TrimSuffix(filepath.ToSlash(w.base), "/") + "/"
				if !strings.HasPrefix(path, base) {
					continue
				}
				p = strings.TrimPrefix(path, base)
				if !strings.Contains(w.glob, "/") {
					p = "/" + p // a bare pattern matches in any folder below the base
				}
			}
			if globMatch(w.glob, p, false) {
				return true
			}
		}
	}
	return false
}

// FilesChanged tells the server about the changes it watches, if any.
func (c *Client) FilesChanged(changes ...FileChange) {
	var events []lsp.FileEvent
	for _, ch := range changes {
		if c.Watches(ch) {
			events = append(events, lsp.FileEvent{URI: lsp.DocumentURI(URI(ch.Path)), Type: ch.Type})
		}
	}
	if len(events) > 0 {
		c.notify(DidChangeWatchedFiles, &lsp.DidChangeWatchedFilesParams{Changes: events})
	}
}

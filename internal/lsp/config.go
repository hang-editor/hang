// Package lsp is hang's language server client: starting servers, the
// lifecycle, document sync and the messages servers send. It builds on the
// protocol types and dispatch of typefox.dev/lsp.
package lsp

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"typefox.dev/lsp"
)

// ServerConfig says how to run a language server and which files it serves.
type ServerConfig struct {
	Name    string
	Command []string
	// Env is added to hang's environment for the server.
	Env []string
	// Files maps file extensions (".go") or file names ("go.mod") to the
	// language id sent to the server. "*" serves every other file, and
	// "!.env" or "!name" leaves files out: a server for all languages,
	// such as GitHub Copilot's. An empty id is detected (DetectLanguageID).
	Files map[string]string
	// RootMarkers are the files whose folder is the workspace root, found
	// by walking up from the file.
	RootMarkers []string
	// AutoFormat formats documents with the server before they are
	// written, as Helix's auto-format.
	AutoFormat bool
	// Settings are sent as initialization options and answer
	// workspace/configuration: a section is looked up by its dotted path,
	// where a first part naming the server is skipped.
	Settings map[string]any
}

// Section returns the settings below a dotted section name, or all of
// them for "", or nil.
func (c ServerConfig) Section(section string) any {
	var cur any = c.Settings
	if c.Settings == nil {
		return nil
	}
	parts := strings.Split(section, ".")
	if parts[0] == c.Name {
		parts = parts[1:]
	}
	for _, p := range parts {
		if p == "" {
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		if cur, ok = m[p]; !ok {
			return nil
		}
	}
	return cur
}

// LanguageID returns the language id of path, if the server serves it;
// "" when it is to be detected.
func (c ServerConfig) LanguageID(path string) (string, bool) {
	base, ext := filepath.Base(path), filepath.Ext(path)
	if _, out := c.Files["!"+base]; out {
		return "", false
	}
	if _, out := c.Files["!"+ext]; out && ext != "" {
		return "", false
	}
	if id, ok := c.Files[base]; ok {
		return id, true
	}
	if id, ok := c.Files[ext]; ok && ext != "" {
		return id, true
	}
	id, ok := c.Files["*"]
	return id, ok
}

// Global reports whether the server serves every file ("*") but those
// it leaves out.
func (c ServerConfig) Global() bool {
	_, ok := c.Files["*"]
	return ok
}

// DetectLanguageID is the language id of path for a server that serves
// every file: what another of servers names it, else a common id for its
// extension, else "plaintext".
func DetectLanguageID(path string, servers []ServerConfig) string {
	for _, s := range servers {
		if s.Global() {
			continue
		}
		if id, ok := s.LanguageID(path); ok && id != "" {
			return id
		}
	}
	base, ext := filepath.Base(path), strings.ToLower(filepath.Ext(path))
	if id, ok := commonIDs[base]; ok {
		return id
	}
	if id, ok := commonIDs[ext]; ok {
		return id
	}
	return "plaintext"
}

// commonIDs are the language ids of LSP's specification for common
// extensions and file names.
var commonIDs = map[string]string{
	".go": "go", "go.mod": "go.mod", ".rs": "rust", ".py": "python", ".js": "javascript", ".mjs": "javascript",
	".cjs": "javascript", ".jsx": "javascriptreact", ".ts": "typescript", ".tsx": "typescriptreact",
	".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".hpp": "cpp", ".cs": "csharp", ".java": "java",
	".kt": "kotlin", ".swift": "swift", ".rb": "ruby", ".php": "php", ".lua": "lua", ".zig": "zig",
	".sh": "shellscript", ".bash": "shellscript", ".zsh": "shellscript", ".fish": "fish",
	".json": "json", ".jsonc": "jsonc", ".yaml": "yaml", ".yml": "yaml", ".toml": "toml", ".xml": "xml",
	".html": "html", ".css": "css", ".scss": "scss", ".md": "markdown", ".typ": "typst", ".tex": "latex",
	".sql": "sql", ".zirr": "zirric", "Cavefile": "zirric", "Dockerfile": "dockerfile", "Makefile": "makefile",
	".dart": "dart", ".ex": "elixir", ".exs": "elixir", ".erl": "erlang", ".hs": "haskell", ".ml": "ocaml",
	".scala": "scala", ".vue": "vue", ".svelte": "svelte", ".nix": "nix", ".proto": "proto3",
}

// Installed reports whether the server's command can be found.
func (c ServerConfig) Installed() bool {
	if len(c.Command) == 0 {
		return false
	}
	_, err := exec.LookPath(c.Command[0])
	return err == nil
}

// Root returns the workspace root of path: the nearest folder above it with
// one of the markers, else the working directory if path is inside it, else
// path's folder.
func Root(path string, markers []string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Dir(path)
	}
	for dir := filepath.Dir(abs); ; {
		for _, m := range markers {
			if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, abs); err == nil && !strings.HasPrefix(rel, "..") {
			return wd
		}
	}
	return filepath.Dir(abs)
}

// URI returns the file URI of a path.
func URI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}

// Path returns the path of a file URI, or "" for other URIs.
func Path(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	return filepath.FromSlash(u.Path)
}

// Defaults are the servers hang knows without configuration. Only those
// installed are started.
func Defaults() []ServerConfig {
	return []ServerConfig{
		{Name: "gopls", Command: []string{"gopls"}, Files: map[string]string{".go": "go", "go.mod": "go.mod", "go.work": "go.work"},
			RootMarkers: []string{"go.work", "go.mod", ".git"}, AutoFormat: true,
			Settings: map[string]any{"semanticTokens": true, "hints": map[string]any{
				"assignVariableTypes": true, "compositeLiteralFields": true, "compositeLiteralTypes": true, "constantValues": true,
				"functionTypeParameters": true, "parameterNames": true, "rangeVariableTypes": true}}},
		{Name: "zirric", Command: []string{"zirric", "lsp"}, Files: map[string]string{".zirr": "zirric"},
			RootMarkers: []string{"Cavefile", ".git"}, AutoFormat: true},
		{Name: "lithia", Command: []string{"lithia", "lsp", "stdio"}, Files: map[string]string{".lithia": "lithia"},
			RootMarkers: []string{"Potfile", ".git"}},
		{Name: "rust-analyzer", Command: []string{"rust-analyzer"}, Files: map[string]string{".rs": "rust"},
			RootMarkers: []string{"Cargo.toml", ".git"}, AutoFormat: true},
		{Name: "typescript-language-server", Command: []string{"typescript-language-server", "--stdio"},
			Files: map[string]string{".ts": "typescript", ".tsx": "typescriptreact", ".js": "javascript", ".jsx": "javascriptreact",
				".mjs": "javascript", ".cjs": "javascript"},
			RootMarkers: []string{"package.json", "tsconfig.json", ".git"}},
		{Name: "pyright", Command: []string{"pyright-langserver", "--stdio"}, Files: map[string]string{".py": "python"},
			RootMarkers: []string{"pyproject.toml", "setup.py", ".git"}},
		{Name: "clangd", Command: []string{"clangd"},
			Files:       map[string]string{".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".hpp": "cpp"},
			RootMarkers: []string{"compile_commands.json", ".clangd", ".git"}},
		// GitHub Copilot, for every file but those that hold secrets; its
		// suggestions join the completion menu (:copilot-sign-in).
		{Name: "copilot", Command: []string{"copilot-language-server", "--stdio"},
			Files: map[string]string{"*": "", "!.env": "", "!.envrc": ""}, RootMarkers: []string{".git"}},
	}
}

// DidChangeConfiguration is sent when a server's settings change.
const DidChangeConfiguration = "workspace/didChangeConfiguration"

// UpdateSettings replaces the server's settings and tells it, with the
// whole settings as the notification's payload (as most clients do; a
// server that pulls asks workspace/configuration again).
func (c *Client) UpdateSettings(settings map[string]any) {
	c.settingsMu.Lock()
	c.Config.Settings = settings
	c.settingsMu.Unlock()
	var payload any = settings
	if payload == nil || len(settings) == 0 {
		payload = map[string]any{}
	}
	c.notify(DidChangeConfiguration, &lsp.DidChangeConfigurationParams{Settings: payload})
}

// initOptions are the initialization options sent to a server: its
// settings, and what its program needs besides. GitHub Copilot's server
// wants to know the editor (editorInfo, editorPluginInfo).
func initOptions(c ServerConfig) map[string]any {
	if len(c.Command) == 0 || strings.TrimSuffix(filepath.Base(c.Command[0]), ".exe") != "copilot-language-server" {
		return c.Settings
	}
	opts := map[string]any{}
	for k, v := range c.Settings {
		opts[k] = v
	}
	opts["editorInfo"] = map[string]any{"name": "hang", "version": "0.1.0"}
	opts["editorPluginInfo"] = map[string]any{"name": "hang", "version": "0.1.0"}
	return opts
}

// Package lsp is hang's language server client: starting servers, the
// lifecycle, document sync and the messages servers send. It builds on the
// protocol types and dispatch of typefox.dev/lsp.
package lsp

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"typefox.dev/lsp"

	"github.com/hang-editor/hang/internal/proc"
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
	// by walking up from the file; a marker may be a pattern, as *.sln.
	RootMarkers []string
	// AutoFormat formats documents with the server before they are
	// written, as Helix's auto-format.
	AutoFormat bool
	// Settings are sent as initialization options and answer
	// workspace/configuration: a section is looked up by its dotted path,
	// where a first part naming the server is skipped.
	Settings map[string]any
	// Commands are commands of lenses and code actions that hang carries
	// out besides ClientCommands, announced with them (a config's debug
	// commands).
	Commands []string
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
	_, err := proc.LookPath(c.Command[0])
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
			if strings.ContainsAny(m, "*?[") { // a pattern, as *.sln
				if found, _ := filepath.Glob(filepath.Join(dir, m)); len(found) > 0 {
					return dir
				}
			} else if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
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
		{Name: "zirric", Command: []string{"zirric", "lsp"}, Files: map[string]string{".zirr": "zirric", "Cavefile": "zirric"},
			RootMarkers: []string{"Cavefile", ".git"}, AutoFormat: true,
			// "⚙ Debug test" and "⚙ Debug tests" lenses, which hang's
			// zirric debugger carries out (zirric.debugTest).
			Settings: map[string]any{"debugLenses": true}},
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
		// From here on, from langserver.org's list, with the commands
		// Helix uses; one server per kind of file.
		{Name: "bash-language-server", Command: []string{"bash-language-server", "start"},
			Files: map[string]string{".sh": "shellscript", ".bash": "shellscript", ".zsh": "shellscript",
				".bashrc": "shellscript", ".bash_profile": "shellscript", ".zshrc": "shellscript", ".profile": "shellscript"},
			RootMarkers: []string{".git"}},
		{Name: "clojure-lsp", Command: []string{"clojure-lsp"},
			Files:       map[string]string{".clj": "clojure", ".cljs": "clojure", ".cljc": "clojure", ".edn": "clojure"},
			RootMarkers: []string{"deps.edn", "project.clj", "bb.edn", ".git"}},
		{Name: "csharp-ls", Command: []string{"csharp-ls"}, Files: map[string]string{".cs": "csharp", ".csx": "csharp"},
			RootMarkers: []string{"*.sln", "*.csproj", ".git"}},
		{Name: "dart", Command: []string{"dart", "language-server", "--client-id=hang"}, Files: map[string]string{".dart": "dart"},
			RootMarkers: []string{"pubspec.yaml", ".git"}, AutoFormat: true},
		{Name: "docker-langserver", Command: []string{"docker-langserver", "--stdio"},
			Files:       map[string]string{"Dockerfile": "dockerfile", "Containerfile": "dockerfile", ".dockerfile": "dockerfile"},
			RootMarkers: []string{".git"}},
		{Name: "elixir-ls", Command: []string{"elixir-ls"}, Files: map[string]string{".ex": "elixir", ".exs": "elixir"},
			RootMarkers: []string{"mix.exs", ".git"}, Settings: map[string]any{"elixirLS": map[string]any{"dialyzerEnabled": false}}},
		{Name: "elm-language-server", Command: []string{"elm-language-server"}, Files: map[string]string{".elm": "elm"},
			RootMarkers: []string{"elm.json", ".git"}},
		{Name: "erlang_ls", Command: []string{"erlang_ls"}, Files: map[string]string{".erl": "erlang", ".hrl": "erlang"},
			RootMarkers: []string{"rebar.config", ".git"}},
		{Name: "gleam", Command: []string{"gleam", "lsp"}, Files: map[string]string{".gleam": "gleam"},
			RootMarkers: []string{"gleam.toml", ".git"}, AutoFormat: true},
		{Name: "haskell-language-server", Command: []string{"haskell-language-server-wrapper", "--lsp"},
			Files:       map[string]string{".hs": "haskell", ".lhs": "lhaskell", ".cabal": "cabal"},
			RootMarkers: []string{"hie.yaml", "cabal.project", "stack.yaml", "Setup.hs", ".git"}},
		{Name: "jdtls", Command: []string{"jdtls"}, Files: map[string]string{".java": "java"},
			RootMarkers: []string{"pom.xml", "build.gradle", "build.gradle.kts", ".git"}},
		{Name: "vscode-json-language-server", Command: []string{"vscode-json-language-server", "--stdio"},
			Files:       map[string]string{".json": "json", ".jsonc": "jsonc"},
			RootMarkers: []string{".git"}, Settings: map[string]any{"provideFormatter": true, "json": map[string]any{"validate": map[string]any{"enable": true}}}},
		{Name: "kotlin-language-server", Command: []string{"kotlin-language-server"}, Files: map[string]string{".kt": "kotlin", ".kts": "kotlin"},
			RootMarkers: []string{"settings.gradle", "settings.gradle.kts", ".git"}},
		{Name: "texlab", Command: []string{"texlab"},
			Files:       map[string]string{".tex": "latex", ".sty": "latex", ".cls": "latex", ".bib": "bibtex"},
			RootMarkers: []string{".latexmkrc", "latexmkrc", ".git"}},
		{Name: "lua-language-server", Command: []string{"lua-language-server"}, Files: map[string]string{".lua": "lua", ".rockspec": "lua"},
			RootMarkers: []string{".luarc.json", ".luacheckrc", ".stylua.toml", "selene.toml", ".git"}},
		{Name: "marksman", Command: []string{"marksman", "server"}, Files: map[string]string{".md": "markdown", ".markdown": "markdown"},
			RootMarkers: []string{".marksman.toml", ".git"}},
		{Name: "ocamllsp", Command: []string{"ocamllsp"}, Files: map[string]string{".ml": "ocaml", ".mli": "ocaml.interface"},
			RootMarkers: []string{"dune-project", "dune-workspace", ".git"}},
		{Name: "zls", Command: []string{"zls"}, Files: map[string]string{".zig": "zig", ".zon": "zig"},
			RootMarkers: []string{"build.zig", ".git"}, AutoFormat: true},
		{Name: "yaml-language-server", Command: []string{"yaml-language-server", "--stdio"}, Files: map[string]string{".yaml": "yaml", ".yml": "yaml"},
			RootMarkers: []string{".git"}},
		{Name: "terraform-ls", Command: []string{"terraform-ls", "serve"},
			Files:       map[string]string{".tf": "terraform", ".tfvars": "terraform-vars", ".hcl": "hcl"},
			RootMarkers: []string{".terraform", ".git"}},
		{Name: "ruby-lsp", Command: []string{"ruby-lsp"},
			Files:       map[string]string{".rb": "ruby", ".rake": "ruby", ".gemspec": "ruby", "Gemfile": "ruby", "Rakefile": "ruby"},
			RootMarkers: []string{"Gemfile", ".git"}},
		{Name: "metals", Command: []string{"metals"}, Files: map[string]string{".scala": "scala", ".sbt": "scala", ".sc": "scala"},
			RootMarkers: []string{"build.sbt", "build.sc", "build.mill", ".scala-build", ".git"}},
		{Name: "sourcekit-lsp", Command: []string{"sourcekit-lsp"}, Files: map[string]string{".swift": "swift"},
			RootMarkers: []string{"Package.swift", ".git"}},
		{Name: "vscode-css-language-server", Command: []string{"vscode-css-language-server", "--stdio"},
			Files:       map[string]string{".css": "css", ".scss": "scss", ".less": "less"},
			RootMarkers: []string{"package.json", ".git"}, Settings: map[string]any{"provideFormatter": true, "css": map[string]any{"validate": map[string]any{"enable": true}}}},
		{Name: "vscode-html-language-server", Command: []string{"vscode-html-language-server", "--stdio"},
			Files:       map[string]string{".html": "html", ".htm": "html", ".xhtml": "html"},
			RootMarkers: []string{"package.json", ".git"}, Settings: map[string]any{"provideFormatter": true}},
		{Name: "taplo", Command: []string{"taplo", "lsp", "stdio"}, Files: map[string]string{".toml": "toml"},
			RootMarkers: []string{".git"}},
		{Name: "nil", Command: []string{"nil"}, Files: map[string]string{".nix": "nix"},
			RootMarkers: []string{"flake.nix", ".git"}},
		{Name: "purescript-language-server", Command: []string{"purescript-language-server", "--stdio"}, Files: map[string]string{".purs": "purescript"},
			RootMarkers: []string{"spago.yaml", "spago.dhall", "bower.json", ".git"}},
		{Name: "fsautocomplete", Command: []string{"fsautocomplete"}, Files: map[string]string{".fs": "fsharp", ".fsi": "fsharp", ".fsx": "fsharp"},
			RootMarkers: []string{"*.fsproj", "*.sln", ".git"}, Settings: map[string]any{"AutomaticWorkspaceInit": true}},
		{Name: "serve-d", Command: []string{"serve-d"}, Files: map[string]string{".d": "d", ".di": "d"},
			RootMarkers: []string{"dub.json", "dub.sdl", ".git"}},
		{Name: "crystalline", Command: []string{"crystalline", "--stdio"}, Files: map[string]string{".cr": "crystal"},
			RootMarkers: []string{"shard.yml", ".git"}},
		{Name: "perlnavigator", Command: []string{"perlnavigator", "--stdio"}, Files: map[string]string{".pl": "perl", ".pm": "perl", ".t": "perl"},
			RootMarkers: []string{"cpanfile", "Makefile.PL", ".git"}},
		{Name: "intelephense", Command: []string{"intelephense", "--stdio"}, Files: map[string]string{".php": "php", ".phtml": "php"},
			RootMarkers: []string{"composer.json", ".git"}},
		{Name: "vala-language-server", Command: []string{"vala-language-server"}, Files: map[string]string{".vala": "vala", ".vapi": "vala"},
			RootMarkers: []string{"meson.build", ".git"}},
		{Name: "v-analyzer", Command: []string{"v-analyzer"}, Files: map[string]string{".v": "v", ".vsh": "v", "v.mod": "v"},
			RootMarkers: []string{"v.mod", ".git"}},
		{Name: "millet", Command: []string{"millet-ls"}, Files: map[string]string{".sml": "sml", ".sig": "sml", ".fun": "sml"},
			RootMarkers: []string{"millet.toml", ".git"}},
		{Name: "fennel-ls", Command: []string{"fennel-ls"}, Files: map[string]string{".fnl": "fennel"},
			RootMarkers: []string{"flsproject.fnl", ".git"}},
		{Name: "jsonnet-language-server", Command: []string{"jsonnet-language-server", "-t", "--lint"},
			Files:       map[string]string{".jsonnet": "jsonnet", ".libsonnet": "jsonnet"},
			RootMarkers: []string{"jsonnetfile.json", ".git"}},
		{Name: "ada_language_server", Command: []string{"ada_language_server"}, Files: map[string]string{".adb": "ada", ".ads": "ada"},
			RootMarkers: []string{"alire.toml", "*.gpr", ".git"}},
		{Name: "glsl_analyzer", Command: []string{"glsl_analyzer"},
			Files: map[string]string{".glsl": "glsl", ".vert": "glsl", ".frag": "glsl", ".geom": "glsl", ".comp": "glsl",
				".tesc": "glsl", ".tese": "glsl"},
			RootMarkers: []string{".git"}},
		{Name: "ols", Command: []string{"ols"}, Files: map[string]string{".odin": "odin"},
			RootMarkers: []string{"ols.json", ".git"}},
		{Name: "svls", Command: []string{"svls"}, Files: map[string]string{".sv": "systemverilog", ".svh": "systemverilog"},
			RootMarkers: []string{".svls.toml", ".git"}},
		{Name: "vim-language-server", Command: []string{"vim-language-server", "--stdio"},
			Files: map[string]string{".vim": "vim", ".vimrc": "vim", "vimrc": "vim"}, RootMarkers: []string{".git"}},
		{Name: "graphql-lsp", Command: []string{"graphql-lsp", "server", "-m", "stream"},
			Files:       map[string]string{".graphql": "graphql", ".gql": "graphql"},
			RootMarkers: []string{".graphqlrc", ".graphqlrc.yml", "graphql.config.js", "package.json", ".git"}},
		{Name: "nextflow-lsp", Command: []string{"nextflow-lsp"}, Files: map[string]string{".nf": "nextflow", "nextflow.config": "nextflow"},
			RootMarkers: []string{"nextflow.config", ".git"}},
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

package lsp

import "testing"

func TestGlobalServers(t *testing.T) {
	g := ServerConfig{Name: "copilot", Command: []string{"/usr/bin/copilot-language-server", "--stdio"},
		Files: map[string]string{"*": "", "!.env": "", "!go.sum": "", ".typ": "typst"}}
	for path, want := range map[string]string{"a.go": "", "x/b.typ": "typst", "README": ""} {
		if id, ok := g.LanguageID(path); !ok || id != want {
			t.Errorf("%s: %q %v", path, id, ok)
		}
	}
	for _, path := range []string{"x/.env", "go.sum"} {
		if _, ok := g.LanguageID(path); ok {
			t.Errorf("%s should be left out", path)
		}
	}
	if !g.Global() || (ServerConfig{Files: map[string]string{".go": "go"}}).Global() {
		t.Error("Global")
	}

	servers := []ServerConfig{g, {Name: "gopls", Files: map[string]string{".go": "golang"}}}
	for path, want := range map[string]string{"a.go": "golang", "a.py": "python", "Makefile": "makefile", "a.xyz": "plaintext"} {
		if got := DetectLanguageID(path, servers); got != want {
			t.Errorf("detect %s: %q, want %q", path, got, want)
		}
	}

	opts := initOptions(ServerConfig{Command: g.Command, Settings: map[string]any{"telemetry": "off"}})
	if opts["editorInfo"] == nil || opts["editorPluginInfo"] == nil || opts["telemetry"] != "off" {
		t.Errorf("copilot options %v", opts)
	}
	if o := initOptions(ServerConfig{Command: []string{"gopls"}, Settings: map[string]any{"a": 1}}); len(o) != 1 {
		t.Errorf("other servers get their settings only: %v", o)
	}
}

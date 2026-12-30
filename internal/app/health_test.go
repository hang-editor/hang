package app

import (
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/hang-editor/hang/internal/config"
	"strings"
	"testing"

	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/dap"
	hlsp "github.com/hang-editor/hang/internal/lsp"
)

func TestHealth(t *testing.T) {
	opts := Options{
		Servers: []hlsp.ServerConfig{
			{Name: "missing-ls", Command: []string{"hang-test-no-such-server"}, Files: map[string]string{".py": "python"}, RootMarkers: []string{".git"}},
			{Name: "sh-ls", Command: []string{"sh", "-c", "exit"}, Files: map[string]string{".go": "go", "go.mod": "go.mod"}, RootMarkers: []string{"go.mod"}, AutoFormat: true},
			{Name: "every", Command: []string{"sh"}, Files: map[string]string{"*": "", "!.env": ""}},
		},
		Debuggers: []Debugger{
			{Config: dap.Config{Name: "sh-dap", Command: []string{"sh"}}, Files: []string{".go"}},
			{Config: dap.Config{Name: "checked", Command: []string{"sh"}}, Files: []string{".py"}, Check: []string{"sh", "-c", "exit 1"}, Missing: "pip install it"},
		},
		Agents:    []agent.Config{{Name: "sh-agent", Command: []string{"sh"}}, {Name: "gone", Command: []string{"hang-test-no-such-agent"}}},
		Overrides: Overrides{Unserve: []string{"every"}},
	}
	var out strings.Builder
	if err := Health(&out, opts, ""); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"config     none", "git ", "shell ",
		"sh-ls", "✗ missing: hang-test-no-such-server",
		`but sh -c "exit 1" fails; install it with pip install it`,
		"1 of 2 language servers and 1 of 2 debuggers are installed, and 1 of 2 agents.",
		"Agents", "sh-agent", "✗ missing: hang-test-no-such-agent",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "every") {
		t.Errorf("an unserved server is listed:\n%s", got)
	}
	if strings.Index(got, "sh-ls") > strings.Index(got, "missing-ls") {
		t.Errorf("installed servers come first:\n%s", got)
	}

	// A language: the servers and debuggers for it, in detail, those for
	// every file included unless they leave it out.
	opts.Overrides = Overrides{}
	out.Reset()
	if err := Health(&out, opts, "go"); err != nil {
		t.Fatal(err)
	}
	got = out.String()
	for _, want := range []string{"sh-ls", "every", "root markers  go.mod", "formats       before writing", "sh-dap", "2 of 2 language servers and 1 of 1 debuggers"} {
		if !strings.Contains(got, want) {
			t.Errorf("go: missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "missing-ls") || strings.Contains(got, "clipboard") {
		t.Errorf("go: too much:\n%s", got)
	}
	out.Reset()
	if err := Health(&out, opts, "env"); err == nil {
		t.Errorf("env: only a server for every file that leaves it out, yet no error:\n%s", out.String())
	}
}

// A config that does not load is named with its error, and that hang
// goes on with its defaults.
func TestHealthBrokenConfig(t *testing.T) {
	dir := configDir(t, "fn configure(config: hang.Config) -> hang.Config { return nope }\n")
	var out strings.Builder
	if err := Health(&out, Options{ConfigDir: dir, Config: config.Options{RegistryFS: memfs.New()}}, ""); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "nope") || !strings.Contains(got, "hang uses its defaults until it loads") {
		t.Errorf("health:\n%s", got)
	}
}

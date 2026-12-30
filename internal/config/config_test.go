package config

import (
	"fmt"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/keys"
	"github.com/hang-editor/hang/internal/lsp"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"

	"github.com/hang-editor/hang/internal/text"
)

// write creates a config folder from file contents.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, dir string) (*Host, *Config, error) {
	t.Helper()
	h, cfg, err := Load(dir, Options{RegistryFS: memfs.New()})
	if h != nil {
		t.Cleanup(h.Close)
	}
	return h, cfg, err
}

const cavefile = "mod user.config\n\nimport cave\n\n@cave.Package()\ndata Config {}\n"

func withConfig(body string) map[string]string {
	return map[string]string{"Cavefile": cavefile, "config.zirr": "mod user.config\n\n" + imports(body) + "\n" + body}
}

// imports are a test config's imports: hang.commands when it uses it.
func imports(body string) string {
	if strings.Contains(body, "commands.") {
		return "import hang\nimport hang.commands\nimport strings\n"
	}
	return "import hang\nimport strings\n"
}

func snapshot(s string) Snapshot {
	t, sel := text.MustParseMarkup(s)
	return Snapshot{Text: text.NewRope(t), Selection: sel, Mode: "normal", Count: 1}
}

func call(t *testing.T, h *Host, p *Plugin, s Snapshot) Result {
	t.Helper()
	select {
	case r := <-h.Call(p, s):
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("plugin did not answer")
		return Result{}
	}
}

func TestInitLoadsAndRuns(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hang")
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir); err == nil {
		t.Error("Init should not overwrite a config")
	}
	start := time.Now()
	h, cfg, err := Load(dir, Options{RegistryFS: memfs.New(), Servers: lsp.Defaults()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	t.Logf("loaded in %v", time.Since(start))
	if g := cfg.Servers[0]; g.Name != "gopls" || g.Settings["staticcheck"] != true || len(cfg.Servers) != len(lsp.Defaults()) {
		t.Errorf("the template turns on staticcheck: %+v", cfg.Servers)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "Cavefile")); !strings.Contains(string(data), `@cave.Git("`+APIURL+`")`) {
		t.Errorf("the starter Cavefile:\n%s", data)
	}
	if cfg.Options["scrolloff"] != "3" || cfg.Options["soft-wrap.enable"] != "true" {
		t.Errorf("the template's options: %+v", cfg.Options)
	}
	// hang.builtins' two server commands, then the three examples.
	if len(cfg.Bindings) != 5 || cfg.Bindings[0].ClientCommand == nil {
		t.Fatalf("bindings: %+v", cfg.Bindings)
	}
	// The examples must not hide hang's own keys, which a new user would
	// lose without knowing.
	for _, b := range cfg.Bindings {
		if what := defaultBinding(b.Mode, b.Keys); what != "" {
			t.Errorf("the template binds %q in %s, which is hang's %s", b.Keys, b.Mode, what)
		}
	}
	if b := cfg.Bindings[2]; b.Mode != "normal" || b.Keys != "space n" || b.Command != "buffer-next" {
		t.Errorf("first binding: %+v", b)
	}
	if commit := cfg.Bindings[3]; commit.Keys != "space v" || commit.Command != "commit" || len(commit.Args) != 0 {
		t.Fatalf("second binding: %+v", commit)
	}
	up := cfg.Bindings[4]
	if up.Plugin == nil || up.Help != "Uppercase selections" {
		t.Fatalf("third binding: %+v", up)
	}
	r := call(t, h, up.Plugin, snapshot("#[one|]# two #(thr|)#ee"))
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	want := []Effect{Edit{Edits: []text.Edit{{From: 0, To: 3, Text: "ONE"}, {From: 8, To: 11, Text: "THR"}}}}
	if !reflect.DeepEqual(r.Effects, want) {
		t.Errorf("effects %+v", r.Effects)
	}
}

func TestNoConfig(t *testing.T) {
	if _, _, err := load(t, t.TempDir()); err != ErrNoConfig {
		t.Errorf("err = %v", err)
	}
}

func TestEffects(t *testing.T) {
	h, cfg, err := load(t, write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.Config([hang.Binding("normal", "Z", "", effects), hang.Unbind("insert", "esc")], config.servers, config.theme, config.options, config.agents)
}

fn effects(ctx: hang.Context) -> [hang.Effect] {
	const first = ctx.selections()[0]
	return [
		hang.Notify(ctx.mode + " " + ctx.text(first) + " " + strings.repeat("I", ctx.count)),
		hang.Select([hang.Span(4, 2)]),
		hang.Run(commands.DeleteSelection()),
	]
}
`)))
	if err != nil {
		t.Fatal(err)
	}
	if b := own(cfg)[1]; !b.Unbind || b.Mode != "insert" || b.Keys != "esc" {
		t.Errorf("unbind: %+v", b)
	}
	s := snapshot("#[ab|]#cdef")
	s.Count = 3
	r := call(t, h, own(cfg)[0].Plugin, s)
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	want := []Effect{Notify{"normal ab III"}, Select{[]text.Range{{Anchor: 4, Head: 2}}}, Run{Command: "delete-selection"}}
	if !reflect.DeepEqual(r.Effects, want) {
		t.Errorf("effects %+v", r.Effects)
	}
}

func TestPluginFailures(t *testing.T) {
	h, cfg, err := load(t, write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.Config([
		hang.Binding("normal", "a", "", fn(ctx) { panic("plugin bug") }),
		hang.Binding("normal", "b", "", fn(ctx) { return 42 }),
		hang.Binding("normal", "c", "", fn(ctx) { return [hang.Edit([hang.Change(3, 1, "x")])] }),
		hang.Binding("normal", "d", "", fn(ctx) { return [hang.Edit([hang.Change(0, 2, "x"), hang.Change(1, 3, "y")])] }),
		hang.Binding("normal", "e", "", fn(ctx) { return [hang.Notify("fine")] }),
		hang.Binding("normal", "f", "", fn(ctx) {
			for true { const busy = 1 }
			return []
		}),
	], config.servers, config.theme, config.options, config.agents)
}
`)))
	if err != nil {
		t.Fatal(err)
	}
	s := snapshot("#[x|]#yz")
	for i, want := range []string{"plugin bug", "not a list", "backwards", "overlap"} {
		r := call(t, h, own(cfg)[i].Plugin, s)
		if r.Err == nil || !strings.Contains(r.Err.Error(), want) {
			t.Errorf("binding %s: err = %v, want %q", own(cfg)[i].Keys, r.Err, want)
		}
	}
	if r := call(t, h, own(cfg)[4].Plugin, s); r.Err != nil {
		t.Errorf("a plugin works after another one failed: %v", r.Err)
	}
	// An endless loop cannot be stopped, but it must not block the caller.
	ch := h.Call(own(cfg)[5].Plugin, s)
	select {
	case r := <-ch:
		t.Fatalf("an endless loop answered: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLoadErrors(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"syntax", withConfig("fn configure(config: hang.Config) -> hang.Config {\n\treturn config +\n}\n"), "config.zirr:"},
		{"no configure", withConfig("fn other() {}\n"), "no fn configure"},
		{"wrong return type", withConfig("fn configure(config: hang.Config) -> hang.Config { return 1 }\n"), "wrong return type"},
		// Without type hints, only the conversion at run time catches it.
		{"wrong result", withConfig("fn configure(config) { return 1 }\n"), "not a hang.Config"},
		{"configure panics", withConfig("fn configure(config) { panic(\"nope\") }\n"), "nope"},
		{"option list mixed", withConfig("fn configure(config: hang.Config) -> hang.Config { return hang.apply(config, [hang.Options([\"rulers\": [80, \"120\"]])]) }\n"), "mixes"},
		{"unknown import", withConfig("import nothing.here\n\nfn configure(config: hang.Config) -> hang.Config { return config }\n"), "nothing.here"},
		{"major version", map[string]string{
			"Cavefile":    "mod user.config\n\nimport cave\n\n@cave.Package()\ndata Config {\n\t@cave.Git(\"https://github.com/hang-editor/hang\")\n\t@cave.Version(\"v9.0.0\")\n\thang\n}\n",
			"config.zirr": "mod user.config\n\nimport hang\n\nfn configure(config: hang.Config) -> hang.Config { return config }\n",
		}, "use @cave.Version(\"v0."},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := load(t, write(t, c.files))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestPluginsAsSubfolder(t *testing.T) {
	files := withConfig(`import surround

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Binding("normal", "S", "Surround", surround.parens)])
}
`)
	files["surround/surround.zirr"] = `mod user.config.surround

import hang

// Wraps every selection in parentheses.
fn parens(ctx: hang.Context) -> [hang.Effect] {
	return hang.replaceEach(ctx, fn(s) { "(" + s + ")" })
}
`
	h, cfg, err := load(t, write(t, files))
	if err != nil {
		t.Fatal(err)
	}
	r := call(t, h, own(cfg)[0].Plugin, snapshot("#[ab|]#c"))
	if want := []Effect{Edit{[]text.Edit{{From: 0, To: 2, Text: "(ab)"}}}}; r.Err != nil || !reflect.DeepEqual(r.Effects, want) {
		t.Errorf("effects %+v, err %v", r.Effects, r.Err)
	}
}

func TestServers(t *testing.T) {
	defaults := []lsp.ServerConfig{
		{Name: "gopls", Command: []string{"gopls"}, Files: map[string]string{".go": "go"}, RootMarkers: []string{"go.mod"},
			AutoFormat: true, Settings: map[string]any{"semanticTokens": true}, Env: []string{"X=1"}},
		{Name: "clangd", Command: []string{"clangd"}, Files: map[string]string{".c": "c"}},
	}
	dir := write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	for s <- config.servers {
		if s.name == "gopls" {
			s.settings["staticcheck"] = true
			s.settings["analyses"] = ["unusedparams": false]
			s.files["go.mod"] = "go.mod"
			s.autoFormat = false
		}
	}
	const zls = hang.LanguageServer("zls", ["zls", "--stdio"], [".zig": "zig"], ["build.zig"], true, [:])
	return hang.apply(config, [zls, hang.Unserve("clangd")])
}
`))
	h, cfg, err := Load(dir, Options{RegistryFS: memfs.New(), Servers: defaults})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if len(cfg.Servers) != 2 || cfg.Servers[0].Name != "gopls" || cfg.Servers[1].Name != "zls" {
		t.Fatalf("servers %+v", cfg.Servers)
	}
	g, z := cfg.Servers[0], cfg.Servers[1]
	if g.AutoFormat || g.Files["go.mod"] != "go.mod" || g.Settings["staticcheck"] != true || g.Settings["semanticTokens"] != true ||
		g.Settings["analyses"].(map[string]any)["unusedparams"] != false || len(g.Env) != 1 {
		t.Errorf("gopls changed in place: %+v", g)
	}
	if strings.Join(z.Command, " ") != "zls --stdio" || z.Files[".zig"] != "zig" || !z.AutoFormat || z.Settings != nil || z.RootMarkers[0] != "build.zig" {
		t.Errorf("zls added: %+v", z)
	}

	// Without changes, the defaults come back as they were.
	_, cfg, err = Load(write(t, withConfig("fn configure(config: hang.Config) -> hang.Config { return config }\n")), Options{RegistryFS: memfs.New(), Servers: defaults})
	if err != nil || len(cfg.Servers) != 2 || cfg.Servers[0].Settings["semanticTokens"] != true || cfg.Servers[1].Settings != nil {
		t.Errorf("unchanged: %+v %v", cfg, err)
	}

	// Mistakes name the server.
	_, _, err = Load(write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.LanguageServer("bad", [], [:], [], false, [:])])
}
`)), Options{RegistryFS: memfs.New(), Servers: defaults})
	if err == nil || !strings.Contains(err.Error(), "servers[2] (bad): command") {
		t.Errorf("empty command: %v", err)
	}
}

func TestServerHelpers(t *testing.T) {
	defaults := []lsp.ServerConfig{
		{Name: "gopls", Command: []string{"gopls"}, Files: map[string]string{".go": "go"}, RootMarkers: []string{"go.mod"},
			AutoFormat: true, Settings: map[string]any{"semanticTokens": true}, Env: []string{"X=1"}},
	}
	h, cfg, err := Load(write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Settings("gopls", ["staticcheck": true]),
		hang.AutoFormat("gopls", false),
		hang.server("lua", ["lua-language-server"], [".lua": "lua"]),
	])
}
`)), Options{RegistryFS: memfs.New(), Servers: defaults})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	g, l := cfg.Servers[0], cfg.Servers[1]
	if g.AutoFormat || g.Settings["staticcheck"] != true || g.Settings["semanticTokens"] != true || len(g.Env) != 1 || g.RootMarkers[0] != "go.mod" {
		t.Errorf("gopls: %+v", g)
	}
	if l.Name != "lua" || l.AutoFormat || len(l.Settings) != 0 || strings.Join(l.RootMarkers, ",") != ".git" || l.Files[".lua"] != "lua" {
		t.Errorf("lua: %+v", l)
	}

	// Naming no server is a config error that says which.
	_, _, err = Load(write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Settings("gpls", ["staticcheck": true])])
}
`)), Options{RegistryFS: memfs.New(), Servers: defaults})
	if err == nil || !strings.Contains(err.Error(), "no language server is named gpls") {
		t.Errorf("unknown server: %v", err)
	}
	// So is removing none, which would leave the server running.
	_, _, err = Load(write(t, withConfig(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Unserve("gpls")])
}
`)), Options{RegistryFS: memfs.New(), Servers: defaults})
	if err == nil || !strings.Contains(err.Error(), "no language server is named gpls") {
		t.Errorf("unserving an unknown server: %v", err)
	}
}

func TestOptionLists(t *testing.T) {
	_, cfg, err := load(t, write(t, withConfig("fn configure(config: hang.Config) -> hang.Config { return hang.apply(config, [hang.Options([\"rulers\": [80, 120]])]) }\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Options["rulers"]; got != "80,120" {
		t.Errorf("rulers %q", got)
	}
	_, cfg, err = load(t, write(t, withConfig("fn configure(config: hang.Config) -> hang.Config { return hang.apply(config, [hang.Options([\"statusline.right\": [\"diagnostics\", \"position\"]])]) }\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Options["statusline.right"]; got != "diagnostics,position" {
		t.Errorf("statusline.right %q", got)
	}
}

// defaultBinding describes what keys do in mode by default, "" for nothing.
func defaultBinding(mode, seq string) string {
	for _, m := range editor.HelixModes() {
		if m.Name != mode {
			continue
		}
		k := m.Keys
		for i, key := range keys.Sequence(seq) {
			b, ok := k.Lookup(key)
			if !ok {
				return ""
			}
			if b.Submap == nil {
				if i == len(keys.Sequence(seq))-1 {
					if a, ok := b.Command.(*editor.Action); ok {
						return a.Name
					}
					return fmt.Sprint(b.Command)
				}
				return "" // the keys go past a command
			}
			k = b.Submap
		}
		return "menu " + k.Name
	}
	return ""
}

// Without a config, hang uses the API's defaults: its server commands.
func TestLoadDefault(t *testing.T) {
	h, cfg, err := LoadDefault(Options{RegistryFS: memfs.New()})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var names []string
	for _, b := range cfg.Bindings {
		if b.ClientCommand != nil {
			names = append(names, b.ClientCommand.Command)
		}
	}
	if strings.Join(names, " ") != "zirric.debugTest rust-analyzer.debugSingle" {
		t.Errorf("client commands %q", names)
	}
}

// own are the config's bindings without those of hang.builtins.
func own(cfg *Config) []Bind {
	var out []Bind
	for _, b := range cfg.Bindings {
		if c := b.ClientCommand; c != nil && (c.Command == "zirric.debugTest" || c.Command == "rust-analyzer.debugSingle") {
			continue
		}
		out = append(out, b)
	}
	return out
}

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/memfs"

	"code.knabel.dev/zirric-lang/hang/internal/text"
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
	return map[string]string{"Cavefile": cavefile, "config.zirr": "mod user.config\n\nimport hang\nimport strings\n\n" + body}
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
	h, cfg, err := load(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("loaded in %v", time.Since(start))
	if len(cfg.Bindings) != 2 {
		t.Fatalf("bindings: %+v", cfg.Bindings)
	}
	if b := cfg.Bindings[0]; b.Mode != "normal" || b.Keys != "space w" || b.Command != "move_next_word_start" {
		t.Errorf("first binding: %+v", b)
	}
	up := cfg.Bindings[1]
	if up.Plugin == nil || up.Help != "Uppercase selections" {
		t.Fatalf("second binding: %+v", up)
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
	return hang.Config([hang.Binding("normal", "Z", "", effects), hang.Unbind("insert", "esc")])
}

fn effects(ctx: hang.Context) -> [hang.Effect] {
	const first = ctx.selections()[0]
	return [
		hang.Notify(ctx.mode + " " + ctx.text(first) + " " + strings.repeat("I", ctx.count)),
		hang.Select([hang.Span(4, 2)]),
		hang.Run("delete_selection"),
	]
}
`)))
	if err != nil {
		t.Fatal(err)
	}
	if b := cfg.Bindings[1]; !b.Unbind || b.Mode != "insert" || b.Keys != "esc" {
		t.Errorf("unbind: %+v", b)
	}
	s := snapshot("#[ab|]#cdef")
	s.Count = 3
	r := call(t, h, cfg.Bindings[0].Plugin, s)
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	want := []Effect{Notify{"normal ab III"}, Select{[]text.Range{{Anchor: 4, Head: 2}}}, Run{"delete_selection"}}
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
	])
}
`)))
	if err != nil {
		t.Fatal(err)
	}
	s := snapshot("#[x|]#yz")
	for i, want := range []string{"plugin bug", "not a list", "backwards", "overlap"} {
		r := call(t, h, cfg.Bindings[i].Plugin, s)
		if r.Err == nil || !strings.Contains(r.Err.Error(), want) {
			t.Errorf("binding %s: err = %v, want %q", cfg.Bindings[i].Keys, r.Err, want)
		}
	}
	if r := call(t, h, cfg.Bindings[4].Plugin, s); r.Err != nil {
		t.Errorf("a plugin works after another one failed: %v", r.Err)
	}
	// An endless loop cannot be stopped, but it must not block the caller.
	ch := h.Call(cfg.Bindings[5].Plugin, s)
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
		{"unknown import", withConfig("import nothing.here\n\nfn configure(config: hang.Config) -> hang.Config { return config }\n"), "nothing.here"},
		{"major version", map[string]string{
			"Cavefile":    "mod user.config\n\nimport cave\n\n@cave.Package()\ndata Config {\n\t@cave.Git(\"https://code.knabel.dev/zirric-lang/hang-api\")\n\t@cave.Version(\"v9.0.0\")\n\thang\n}\n",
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
	return hang.bind(config, hang.Binding("normal", "S", "Surround", surround.parens))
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
	r := call(t, h, cfg.Bindings[0].Plugin, snapshot("#[ab|]#c"))
	if want := []Effect{Edit{[]text.Edit{{From: 0, To: 2, Text: "(ab)"}}}}; r.Err != nil || !reflect.DeepEqual(r.Effects, want) {
		t.Errorf("effects %+v, err %v", r.Effects, r.Err)
	}
}

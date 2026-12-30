package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-git/go-billy/v5/memfs"

	"github.com/hang-editor/hang/internal/lsp"
)

var zirricBlock = regexp.MustCompile("(?s)```zirric\n(.*?)```")

// TestDocsExamples loads every config the docs show: each Zirric
// block with a configure function, with the other definitions of its
// page, and the plugin modules it declares as subfolders.
func TestDocsExamples(t *testing.T) {
	pages, err := filepath.Glob("../../docs/pages/*.md")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no pages: %v", err)
	}
	const header = "mod user.config\n\nimport hang\nimport strings\n\n"
	checked := 0
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		var configs, helpers []string
		modules := map[string]string{}
		for _, m := range zirricBlock.FindAllStringSubmatch(string(data), -1) {
			block := m[1]
			first, _, _ := strings.Cut(block, "\n")
			switch {
			case strings.HasSuffix(first, "._t"): // tests run with zirric test
			case strings.HasPrefix(first, "mod user.config."):
				mod := strings.TrimPrefix(first, "mod user.config.")
				dir := filepath.Join(strings.Split(mod, ".")...)
				modules[filepath.Join(dir, filepath.Base(dir)+".zirr")] = block
			case first == "mod user.config":
				configs = append(configs, block)
			case strings.Contains(block, "fn configure("):
				configs = append(configs, header+block)
			default:
				helpers = append(helpers, block)
			}
		}
		for i, cfg := range configs {
			if !strings.HasPrefix(cfg, header) || len(helpers) == 0 {
				// a whole file stands alone
			} else {
				cfg += "\n" + strings.Join(helpers, "\n")
			}
			if strings.HasPrefix(cfg, header) && strings.Contains(cfg, "commands.") {
				cfg = strings.Replace(cfg, "import hang\n", "import hang\nimport hang.commands\n", 1)
			}
			files := map[string]string{"Cavefile": cavefile, "config.zirr": cfg}
			for path, mod := range modules {
				files[path] = mod
			}
			h, loaded, err := Load(write(t, files), Options{RegistryFS: memfs.New(), Servers: lsp.Defaults()})
			if h != nil {
				h.Close()
			}
			if err != nil {
				t.Errorf("%s, config %d: %v\n%s", filepath.Base(page), i+1, err, cfg)
			}
			// Examples bind keys hang leaves free, so copying one hides
			// nothing; hang.Unbind is meant to.
			for _, b := range loaded.Bindings {
				if what := defaultBinding(b.Mode, b.Keys); what != "" && !b.Unbind && b.Event == "" {
					t.Errorf("%s, config %d binds %q in %s, which is hang's %s", filepath.Base(page), i+1, b.Keys, b.Mode, what)
				}
			}
			checked++
		}
	}
	if checked < 6 {
		t.Errorf("only %d configs checked", checked)
	}
}

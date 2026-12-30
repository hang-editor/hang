package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	hangapi "github.com/hang-editor/hang"
)

func TestConfigEdit(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	dir := filepath.Join(t.TempDir(), "hang")

	// The first time, the project is created.
	path, created, err := configEdit(dir)
	if err != nil || !created || path != "config.zirr" {
		t.Fatalf("first: %q %v %v", path, created, err)
	}
	here, _ := os.Getwd()
	if real, _ := filepath.EvalSymlinks(dir); here != real && here != dir {
		t.Errorf("working directory %q, want %q", here, dir)
	}
	for _, f := range []string{"Cavefile", "config.zirr"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}

	// Then it is kept as it is.
	if err := os.WriteFile(filepath.Join(dir, "config.zirr"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, created, err = configEdit(dir)
	if err != nil || created || path != "config.zirr" {
		t.Fatalf("again: %q %v %v", path, created, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "config.zirr")); string(data) != "mine" {
		t.Errorf("the config was overwritten: %q", data)
	}
}

// hang --version prints the hang API's version, which each release is
// tagged with.
func TestVersion(t *testing.T) {
	if got := version(); got != "hang "+hangapi.Version || hangapi.Version == "" {
		t.Errorf("version %q", got)
	}
}

func TestParseOverrides(t *testing.T) {
	env := map[string]string{"HANG_SET": "scrolloff=5 mouse=false", "HANG_UNSERVE": "gopls, copilot", "HANG_THEME": "ansi"}
	o, rest, err := parseOverrides(func(k string) string { return env[k] },
		[]string{"a.txt", "--set", "rulers=80,120", "--unserve=clangd", "--theme", "tokyonight-day", "b=c.txt", "--set=scrolloff=7"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rest, " "); got != "a.txt b=c.txt" {
		t.Errorf("rest %q", got)
	}
	if got := strings.Join(o.Set, " "); got != "scrolloff=5 mouse=false rulers=80,120 scrolloff=7" {
		t.Errorf("set %q", got)
	}
	if got := strings.Join(o.Unserve, " "); got != "gopls copilot clangd" {
		t.Errorf("unserve %q", got)
	}
	if o.Theme != "tokyonight-day" {
		t.Errorf("theme %q", o.Theme)
	}
	for _, bad := range [][]string{{"--set"}, {"--set", "scrolloff"}, {"--theme"}} {
		if _, _, err := parseOverrides(func(string) string { return "" }, bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

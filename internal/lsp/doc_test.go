package lsp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestServerTableIsCurrent checks the manual lists the built-in servers
// as Defaults has them (go run ./tools/docgen).
func TestServerTableIsCurrent(t *testing.T) {
	page, err := os.ReadFile("../../manual/docs/language-servers.md")
	if err != nil {
		t.Fatal(err)
	}
	want, ok := WithServerTable(string(page))
	if !ok {
		t.Fatal("manual/docs/language-servers.md lacks the server table's marker lines")
	}
	if want != string(page) {
		t.Error("manual/docs/language-servers.md's server table is out of date: run go run ./tools/docgen")
	}
}

// TestDefaultsOneServerPerFile keeps the built-in servers from competing:
// each name is unique and only one serves a kind of file (Copilot's
// every file aside).
func TestDefaultsOneServerPerFile(t *testing.T) {
	names, files := map[string]bool{}, map[string]string{}
	for _, s := range Defaults() {
		if names[s.Name] {
			t.Errorf("%s is listed twice", s.Name)
		}
		names[s.Name] = true
		if len(s.Command) == 0 || len(s.RootMarkers) == 0 {
			t.Errorf("%s lacks a command or root markers", s.Name)
		}
		for f := range s.Files {
			if f == "*" || f[0] == '!' {
				continue
			}
			if other, ok := files[f]; ok {
				t.Errorf("%s is served by both %s and %s", f, other, s.Name)
			}
			files[f] = s.Name
		}
	}
}

func TestRootMarkerPatterns(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "app", "src"), 0o755)
	os.WriteFile(filepath.Join(dir, "app", "App.csproj"), nil, 0o644)
	file := filepath.Join(dir, "app", "src", "Main.cs")
	if got := Root(file, []string{"*.sln", "*.csproj"}); got != filepath.Join(dir, "app") {
		t.Errorf("root %s", got)
	}
}

// zirric lsp serves a package's Cavefile as well as its modules.
func TestZirricServesCavefiles(t *testing.T) {
	for _, s := range Defaults() {
		if s.Name != "zirric" {
			continue
		}
		for _, path := range []string{"/p/config.zirr", "/p/Cavefile"} {
			if id, ok := s.LanguageID(path); !ok || id != "zirric" {
				t.Errorf("%s: %q %v", path, id, ok)
			}
		}
		return
	}
	t.Fatal("no zirric server")
}

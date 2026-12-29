package editorconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobs(t *testing.T) {
	for _, c := range []struct {
		glob string
		yes  []string
		no   []string
	}{
		{"*", []string{"a.go", "sub/a.go"}, nil},
		{"*.go", []string{"a.go", "x/y/b.go"}, []string{"a.goo", "go"}},
		{"*.{js,ts}", []string{"a.js", "d/b.ts"}, []string{"a.go"}},
		{"Makefile", []string{"Makefile", "sub/Makefile"}, []string{"Makefile.am"}},
		{"lib/**.js", []string{"lib/a.js", "lib/x/y.js"}, []string{"a.js", "other/lib/a.js"}},
		{"/root.txt", []string{"root.txt"}, []string{"sub/root.txt"}},
		{"src/*.c", []string{"src/a.c"}, []string{"src/x/a.c", "a.c"}},
		{"file?.txt", []string{"file1.txt"}, []string{"file12.txt", "file/.txt"}},
		{"[ab].md", []string{"a.md", "b.md"}, []string{"c.md"}},
		{"[!ab].md", []string{"c.md"}, []string{"a.md"}},
		{"v{1..3}.txt", []string{"v1.txt", "v3.txt"}, []string{"v4.txt", "v0.txt"}},
		{"{single}.txt", []string{"{single}.txt"}, []string{"single.txt"}},
		{"{a,{b,c}d}", []string{"a", "bd", "cd"}, []string{"b"}},
		{`\*.txt`, []string{"*.txt"}, []string{"a.txt"}},
	} {
		re, ranges := compileGlob(c.glob)
		s := section{re: re, ranges: ranges}
		for _, p := range c.yes {
			if !s.match(p) {
				t.Errorf("%q should match %q (%v)", c.glob, p, re)
			}
		}
		for _, p := range c.no {
			if s.match(p) {
				t.Errorf("%q should not match %q (%v)", c.glob, p, re)
			}
		}
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFor(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".editorconfig"), "root = true\n\n[*]\nindent_style = space\nindent_size = 2\ninsert_final_newline = true\n\n[*.go]\nindent_style = TAB\n\n[Makefile]\nindent_style = tab\n")
	write(t, filepath.Join(dir, "sub", ".editorconfig"), "# nearer wins\n[*.md]\nindent_size = 4\ntrim_trailing_whitespace = true\n[*.txt]\ninsert_final_newline = unset\n")
	// A file above the root must be ignored.
	write(t, filepath.Join(filepath.Dir(dir), ".editorconfig"), "[*]\nindent_size = 8\n")

	get := func(rel string) Properties {
		p, err := For(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := get("a.py"); p.IndentUnit("") != "  " || p["tab_width"] != "2" {
		t.Errorf("a.py: %v", p)
	}
	if p := get("main.go"); p.IndentUnit("    ") != "\t" || p["indent_size"] != "2" {
		t.Errorf("main.go: %v", p)
	}
	if p := get("sub/README.md"); p.IndentUnit("") != "    " {
		t.Errorf("README.md: %v", p)
	}
	if v, ok := get("sub/README.md").Bool("trim_trailing_whitespace"); !v || !ok {
		t.Error("trim_trailing_whitespace")
	}
	if _, ok := get("sub/notes.txt").Bool("insert_final_newline"); ok {
		t.Error("unset removes a property")
	}
	if v, _ := get("x.txt").Bool("insert_final_newline"); !v {
		t.Error("insert_final_newline")
	}

	none := t.TempDir()
	write(t, filepath.Join(none, ".editorconfig"), "root=true\n")
	if p, err := For(filepath.Join(none, "f")); err != nil || len(p) != 0 || p.IndentUnit("\t") != "" {
		t.Errorf("no sections: %v %v", p, err)
	}
}

func TestIndentUnitDefaults(t *testing.T) {
	if got := (Properties{"indent_style": "space"}).IndentUnit("  "); got != "  " {
		t.Errorf("space without size keeps detected spaces: %q", got)
	}
	if got := (Properties{"indent_style": "space"}).IndentUnit("\t"); got != "    " {
		t.Errorf("space without size, detected tabs: %q", got)
	}
	if got := (Properties{"indent_style": "space", "indent_size": "tab", "tab_width": "3"}).IndentUnit(""); got != "   " {
		t.Errorf("indent_size = tab: %q", got)
	}
}

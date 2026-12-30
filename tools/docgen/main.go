// Command docgen writes the docs' generated pages, keys.md from hang's
// default keymaps and commands.md from its command table, and
// commands/commands.zirr, the built-in commands as types: go run ./tools/docgen
// (from the repository root).
package main

import (
	"flag"
	"fmt"
	"github.com/hang-editor/hang/internal/lsp"
	"os"
	"path/filepath"

	"github.com/hang-editor/hang/internal/app"
	"github.com/hang-editor/hang/internal/editor"
)

func main() {
	dir := flag.String("o", "docs/pages", "the folder of the docs' pages")
	flag.Parse()
	pages := map[string]string{
		"keys.md":     editor.KeymapDoc(editor.HelixModes()),
		"commands.md": app.CommandsDoc(),
	}
	servers := filepath.Join(*dir, "language-servers.md")
	page, err := os.ReadFile(servers)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
	table, ok := lsp.WithServerTable(string(page))
	if !ok {
		fmt.Fprintln(os.Stderr, "docgen: language-servers.md lacks the server table's marker lines")
		os.Exit(1)
	}
	pages["language-servers.md"] = table
	if err := os.WriteFile("commands/commands.zirr", []byte(app.CommandTypes()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
	for name, page := range pages {
		if err := os.WriteFile(filepath.Join(*dir, name), []byte(page), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "docgen:", err)
			os.Exit(1)
		}
	}
}

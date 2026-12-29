// Command docgen writes the manual's generated pages, keys.md from hang's
// default keymaps and commands.md from its command table:
// go run ./tools/docgen (from the repository root).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"code.knabel.dev/zirric-lang/hang/internal/app"
	"code.knabel.dev/zirric-lang/hang/internal/editor"
)

func main() {
	dir := flag.String("o", "manual/docs", "the folder of the manual's pages")
	flag.Parse()
	pages := map[string]string{
		"keys.md":     editor.KeymapDoc(editor.HelixModes()),
		"commands.md": app.CommandsDoc(),
	}
	for name, page := range pages {
		if err := os.WriteFile(filepath.Join(*dir, name), []byte(page), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "docgen:", err)
			os.Exit(1)
		}
	}
}

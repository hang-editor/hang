// Command hang is a modal terminal editor.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/app"
	"code.knabel.dev/zirric-lang/hang/internal/config"
	"code.knabel.dev/zirric-lang/hang/internal/lsp"
	"code.knabel.dev/zirric-lang/hang/internal/recovery"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hang:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  hang [files...]      edit files
  hang config init     create the config in %s`

func run(args []string) error {
	if len(args) == 2 && args[0] == "config" && args[1] == "init" {
		dir := config.Dir()
		if err := config.Init(dir); err != nil {
			return err
		}
		fmt.Println("created", dir)
		return nil
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return fmt.Errorf(usage, config.Dir())
		}
	}
	m, err := app.Open(args, app.Options{ConfigDir: config.Dir(), RecoveryDir: recovery.Dir(), Servers: lsp.Defaults()})
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m).Run()
	return err
}

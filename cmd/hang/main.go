// Command hang is a modal terminal editor.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/app"
	"code.knabel.dev/zirric-lang/hang/internal/config"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hang:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  hang [file]          edit a file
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
	if len(args) > 1 || (len(args) == 1 && (args[0] == "-h" || args[0] == "--help")) {
		return fmt.Errorf(usage, config.Dir())
	}
	opts := app.Options{ConfigDir: config.Dir()}
	var m *app.Model
	if len(args) == 1 {
		var err error
		if m, err = app.Open(args[0], opts); err != nil {
			return err
		}
	} else {
		m = app.New("", "", opts)
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

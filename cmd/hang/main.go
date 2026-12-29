// Command hang is a modal terminal editor.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"code.knabel.dev/zirric-lang/hang/internal/app"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hang:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: hang [file]")
	}
	var m *app.Model
	if len(args) == 1 {
		var err error
		if m, err = app.Open(args[0]); err != nil {
			return err
		}
	} else {
		m = app.New("", "")
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

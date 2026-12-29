// Command hang is a modal terminal editor.
package main

import (
	"fmt"
	"os"
	"time"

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
  hang <directory>     work in a directory, starting with its file picker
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
	// Like Helix, a lone directory becomes the working directory, and the
	// file picker opens on it.
	if len(args) == 1 {
		if info, err := os.Stat(args[0]); err == nil && info.IsDir() {
			if err := os.Chdir(args[0]); err != nil {
				return err
			}
			args = []string{"."}
		}
	}
	m, err := app.Open(args, app.Options{ConfigDir: config.Dir(), RecoveryDir: recovery.Dir(), Servers: lsp.Defaults(), DiskPoll: time.Second, Theme: os.Getenv("HANG_THEME")})
	if err != nil {
		return err
	}
	defer m.Close()
	_, err = tea.NewProgram(m).Run()
	if err == nil && m.ExitCode() != 0 {
		os.Exit(m.ExitCode()) // :cquit
	}
	return err
}

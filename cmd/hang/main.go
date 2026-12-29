// Command hang is a modal terminal editor.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
  hang config init     create the config in %[1]s
  hang config edit     edit the config project in %[1]s, creating it if needed`

func run(args []string) error {
	if len(args) == 2 && args[0] == "config" && args[1] == "init" {
		dir := config.Dir()
		if err := config.Init(dir); err != nil {
			return err
		}
		fmt.Println("created", dir)
		return nil
	}
	if len(args) == 2 && args[0] == "config" && args[1] == "edit" {
		path, created, err := configEdit(config.Dir())
		if err != nil {
			return err
		}
		if created {
			fmt.Println("created", config.Dir())
		}
		args = []string{path}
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

// configEdit prepares hang config edit: it creates the config project in
// dir unless it has one, makes dir the working directory, so that the
// pickers, search and the Zirric language server see the project, and
// returns the config file to open.
func configEdit(dir string) (path string, created bool, err error) {
	if _, err := os.Stat(filepath.Join(dir, "Cavefile")); errors.Is(err, os.ErrNotExist) {
		if err := config.Init(dir); err != nil {
			return "", false, err
		}
		created = true
	} else if err != nil {
		return "", false, err
	}
	if err := os.Chdir(dir); err != nil {
		return "", created, err
	}
	return "config.zirr", created, nil
}

// Command hang is a modal terminal editor.
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/term"
	"io"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	hangapi "github.com/hang-editor/hang"

	"github.com/hang-editor/hang/internal/app"
	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/recovery"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hang:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  hang [files...]      edit files; file:line or file:line:column opens there
  hang <directory>     work in a directory, starting with its file picker
  ... | hang [files]   read what is piped in into a buffer without a file
  hang --restore       reopen the files open when hang last quit here
  hang --tutor         learn hang's keys in a short course
  hang --version       print hang's version, which is its config API's too
  hang config init     create the config in %[1]s
  hang config edit     edit the config project in %[1]s, creating it if needed
  hang mcp             let an agent read the running hang (an MCP server on
                       standard input and output, for the agent to start)`

// version is what hang --version prints: hang's version, the hang API's
// (hang.zirr's const version), as each release is tagged.
func version() string { return "hang " + hangapi.Version }

func run(args []string) error {
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-V") {
		fmt.Println(version())
		return nil
	}
	if len(args) == 1 && args[0] == "mcp" {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		return app.ServeMCPBridge(context.Background(), os.Stdin, os.Stdout, app.MCPSocketDir(), dir)
	}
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
	tutor, restore := false, false
	for i := 0; i < len(args); i++ {
		if args[i] == "--restore" || args[i] == "-r" {
			restore = true
			args = append(args[:i:i], args[i+1:]...)
			i--
		}
	}
	for i, a := range args {
		if a == "-h" || a == "--help" {
			return fmt.Errorf(usage, config.Dir())
		}
		if a == "--tutor" {
			tutor = true
			args = append(args[:i:i], args[i+1:]...)
			break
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
	piped, err := readPiped()
	if err != nil {
		return err
	}
	m, err := app.Open(args, app.Options{Piped: piped, ConfigDir: config.Dir(), RecoveryDir: recovery.Dir(), StateDir: stateDir(), Restore: restore, Debuggers: app.DefaultDebuggers(), Servers: lsp.Defaults(), DiskPoll: time.Second, Theme: os.Getenv("HANG_THEME"), MCPSocket: app.MCPSocket(os.Getpid())})
	if err != nil {
		return err
	}
	defer m.Close()
	if tutor {
		m.Tutor()
	}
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

// stateDir is hang's folder for what it remembers between runs, beside
// the recovery files: $XDG_STATE_HOME/hang or ~/.local/state/hang.
func stateDir() string {
	if d := recovery.Dir(); d != "" {
		return filepath.Dir(d)
	}
	return ""
}

// readPiped reads what is piped into hang, as in git diff | hang, or ""
// when the standard input is a terminal. Bubble Tea then reads the keys
// from the terminal itself.
func readPiped() (string, error) {
	if term.IsTerminal(os.Stdin.Fd()) {
		return "", nil
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("reading what was piped in: %w", err)
	}
	return string(data), nil
}

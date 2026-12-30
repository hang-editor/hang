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
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	hangapi "github.com/hang-editor/hang"

	"github.com/hang-editor/hang/internal/agent"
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
  hang config health [language]
                       which tools hang uses are installed or missing: language
                       servers, debuggers, clipboard, git; for a language
                       (go, .py, Cavefile) those serving it, in detail
  hang mcp             let an agent read the running hang (an MCP server on
                       standard input and output, for the agent to start)

These override the config, as do HANG_SET, HANG_UNSERVE and HANG_THEME (flags win over those):
  --set name=value     set an option, as :set does; repeat for more
  --unserve name       do not run a language server, such as copilot
  --theme name         use a built-in theme`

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
	agent.Version = hangapi.Version
	overrides, args, err := parseOverrides(os.Getenv, args)
	if err != nil {
		return err
	}
	if len(args) >= 2 && args[0] == "config" && args[1] == "health" && len(args) <= 3 {
		language := ""
		if len(args) == 3 {
			language = args[2]
		}
		return app.Health(os.Stdout, app.Options{ConfigDir: config.Dir(), Debuggers: app.DefaultDebuggers(), Servers: lsp.Defaults(), Agents: app.DefaultAgents(), Overrides: overrides}, language)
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
	m, err := app.Open(args, app.Options{Piped: piped, ConfigDir: config.Dir(), RecoveryDir: recovery.Dir(), StateDir: stateDir(), Restore: restore, Debuggers: app.DefaultDebuggers(), Servers: lsp.Defaults(), Agents: app.DefaultAgents(), DiskPoll: time.Second, Overrides: overrides, MCPSocket: app.MCPSocket(os.Getpid()), Self: self()})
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

// parseOverrides takes the flags that override the config off the start
// of args, after those from the environment: HANG_SET holds name=value
// pairs separated by spaces, HANG_UNSERVE names separated by spaces or
// commas, HANG_THEME a theme. Flags come later, so they win.
func parseOverrides(getenv func(string) string, args []string) (app.Overrides, []string, error) {
	o := app.Overrides{Theme: getenv("HANG_THEME"), Set: strings.Fields(getenv("HANG_SET"))}
	names := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
	}
	o.Unserve = names(getenv("HANG_UNSERVE"))
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		flag, value, inline := strings.Cut(a, "=")
		switch flag {
		case "--set", "--unserve", "--theme":
		default:
			rest = append(rest, a)
			continue
		}
		if !inline {
			if i+1 >= len(args) {
				return o, nil, fmt.Errorf("%s needs a value", flag)
			}
			i++
			value = args[i]
		}
		switch flag {
		case "--set":
			if !strings.Contains(value, "=") {
				return o, nil, fmt.Errorf("--set %s: write name=value", value)
			}
			o.Set = append(o.Set, value)
		case "--unserve":
			o.Unserve = append(o.Unserve, names(value)...)
		case "--theme":
			o.Theme = value
		}
	}
	return o, rest, nil
}

// self is the command that runs this hang, for the agents it starts to
// read it with hang mcp; "" when it cannot be told.
func self() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

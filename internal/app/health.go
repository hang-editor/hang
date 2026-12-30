package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	hlsp "github.com/hang-editor/hang/internal/lsp"
	"github.com/hang-editor/hang/internal/shell"
)

// Health writes which tools hang uses are installed and which are
// missing: the config, the clipboard, git and the shell, then the
// language servers and debuggers, as the config and its overrides leave
// them. With a language (an id such as "go", or an extension or file
// name such as ".go" or "go.mod") it lists only those serving it, in
// more detail. It reports problems; it fails only for a language no
// server or debugger serves.
func Health(w io.Writer, opts Options, language string) error {
	m := New("", "", opts)
	defer m.host.Close()
	servers, debuggers := m.serverConfigs, m.debuggers()
	if language != "" {
		servers = slices.DeleteFunc(slices.Clone(servers), func(s hlsp.ServerConfig) bool { return !serves(s, language) })
		debuggers = slices.DeleteFunc(debuggers, func(d Debugger) bool { return !debugs(d, language) })
		if !slices.ContainsFunc(servers, func(s hlsp.ServerConfig) bool { _, all := s.Files["*"]; return !all }) && len(debuggers) == 0 {
			return fmt.Errorf("no language server or debugger is for %q; hang config health lists them all", language)
		}
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if language == "" {
		fmt.Fprintf(tw, "config\t%s\n", m.healthConfig())
		fmt.Fprintf(tw, "clipboard\t%s\n", healthClipboard())
		fmt.Fprintf(tw, "git\t%s\n", mark(found("git", "missing: no diff signs, blame or :commit")))
		fmt.Fprintf(tw, "shell\t%s\n", mark(found(shell.Default[0], "missing: :run, :pipe and :terminal cannot start")))
		fmt.Fprintln(tw)
	}

	// Installed ones first, so the missing ones do not hide them.
	sort.SliceStable(servers, func(i, j int) bool { return servers[i].Installed() && !servers[j].Installed() })
	have := 0
	fmt.Fprintln(tw, "Language servers")
	for _, s := range servers {
		status := found(s.Command[0], "missing: "+s.Command[0])
		if s.Installed() {
			have++
			status = "✓ " + status
		} else {
			status = "✗ " + status
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", s.Name, serverLanguages(s), status)
		if language != "" {
			fmt.Fprintf(tw, "  \tcommand\t%s\n", strings.Join(s.Command, " "))
			fmt.Fprintf(tw, "  \troot markers\t%s\n", strings.Join(s.RootMarkers, ", "))
			if s.AutoFormat {
				fmt.Fprintf(tw, "  \tformats\tbefore writing\n")
			}
		}
	}
	if len(servers) == 0 {
		fmt.Fprintln(tw, "  none")
	}
	haveDebug := 0
	fmt.Fprintln(tw, "Debuggers")
	for _, d := range debuggers {
		status := debuggerHealth(d)
		if strings.HasPrefix(status, "✓") {
			haveDebug++
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", d.Name, strings.Join(d.Files, " "), status)
		if language != "" {
			fmt.Fprintf(tw, "  \tcommand\t%s\n", strings.Join(d.Command, " "))
			if d.TestLaunch != nil {
				fmt.Fprintf(tw, "  \ttests\t:debug-test runs single tests\n")
			}
		}
	}
	if len(debuggers) == 0 {
		fmt.Fprintln(tw, "  none")
	}
	haveAgents := 0
	if language == "" {
		fmt.Fprintln(tw, "Agents")
		for _, a := range m.agents {
			status := "✗ missing: " + a.Command[0]
			if a.Installed() {
				haveAgents++
				status = "✓ " + found(a.Command[0], a.Command[0])
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", a.Name, strings.Join(a.Command, " "), status)
		}
		if len(m.agents) == 0 {
			fmt.Fprintln(tw, "  none")
		}
	}
	fmt.Fprintf(tw, "\n%d of %d language servers and %d of %d debuggers are installed", have, len(servers), haveDebug, len(debuggers))
	if language == "" {
		fmt.Fprintf(tw, ", and %d of %d agents", haveAgents, len(m.agents))
	}
	fmt.Fprintln(tw, ".")
	return tw.Flush()
}

// healthConfig says where the config is and whether it loads.
func (m *Model) healthConfig() string {
	switch {
	case m.opts.ConfigDir == "":
		return "none"
	case m.configErr != nil:
		return "✗ " + m.opts.ConfigDir + ": " + oneLine(m.configErr.Error()) + " (hang uses its defaults until it loads)"
	}
	if _, err := os.Stat(m.opts.ConfigDir); err != nil {
		return "none at " + m.opts.ConfigDir + " (hang config init makes one)"
	}
	return "✓ " + m.opts.ConfigDir
}

// healthClipboard names the clipboard tool hang uses.
func healthClipboard() string {
	if c, ok := systemClipboard().(*commandClipboard); ok {
		return "✓ " + strings.Join(c.copy, " ")
	}
	return "✗ none found: + and * are kept inside hang (install wl-clipboard, xclip or xsel)"
}

// mark marks a found program's path ✓, anything else ✗.
func mark(s string) string {
	if strings.HasPrefix(s, "missing") {
		return "✗ " + s
	}
	return "✓ " + s
}

// found is the path a program is found at, or missing.
func found(program, missing string) string {
	if path, err := exec.LookPath(program); err == nil {
		return path
	}
	return missing
}

// debuggerHealth says whether a debugger is installed, running its check
// when it has one.
func debuggerHealth(d Debugger) string {
	d, ok := d.installed()
	if !ok {
		return "✗ missing: " + d.Command[0]
	}
	path := found(d.Command[0], d.Command[0])
	if len(d.Check) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, d.Check[0], d.Check[1:]...).Run(); err != nil {
			return "✗ " + path + ", but " + quoted(d.Check) + " fails; install it with " + d.Missing
		}
	}
	return "✓ " + path
}

// serverLanguages are the language ids a server is for, or "every file".
func serverLanguages(s hlsp.ServerConfig) string {
	var ids []string
	for key, id := range s.Files {
		switch {
		case key == "*":
			return "every file"
		case strings.HasPrefix(key, "!"):
		case id == "":
			ids = append(ids, key)
		case !slices.Contains(ids, id):
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, " ")
}

// serves tells whether a server is for a language: its id, or an
// extension or file name it serves. A server for every file serves it
// unless it leaves it out.
func serves(s hlsp.ServerConfig, language string) bool {
	for key, id := range s.Files {
		if key == language || id == language || key == "."+language {
			return true
		}
	}
	_, all := s.Files["*"]
	_, out := s.Files["!"+language]
	_, outExt := s.Files["!."+language]
	return all && !out && !outExt
}

// quoted is a command as a shell would take it.
func quoted(argv []string) string {
	var parts []string
	for _, a := range argv {
		if strings.ContainsAny(a, " \t\"'") {
			a = strconv.Quote(a)
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// debugs tells whether a debugger is for a language's extension.
func debugs(d Debugger, language string) bool {
	return slices.Contains(d.Files, language) || slices.Contains(d.Files, "."+language)
}

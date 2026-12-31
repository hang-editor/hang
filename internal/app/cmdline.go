package app

import (
	"github.com/hang-editor/hang/internal/cmdargs"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/syntax"
)

// argKind is what a typable command's arguments are, for completion.
type argKind int

const (
	argNone argKind = iota
	argFile
	argOption
	argTheme
	argEncoding
	argLanguage
	// argWorkspaceCommand is the name of a command the buffer's servers
	// offer, then its arguments.
	argWorkspaceCommand
	// argAgentPrompt is a prompt for the agent, which may start with one
	// of its slash commands.
	argAgentPrompt
	// argAgentSetting is one of the agent's settings, then its value.
	argAgentSetting
	// argCommand is a command line: a command's name, then what it takes.
	argCommand
)

// typableCommands are the commands runCommand and typedCommand know, by
// every name they answer to (commandAliases add more).
var typableCommands = map[string]argKind{
	"w": argFile, "write": argFile, "write!": argFile, "write-buffer-close": argFile, "write-buffer-close!": argFile, "wq": argFile, "x": argFile,
	"write-quit": argFile, "write-quit!": argFile,
	"o": argFile, "open": argFile, "e": argFile, "edit": argFile,
	"vs": argFile, "vsplit": argFile, "sp": argFile, "hsplit": argFile,
	"move": argFile, "mv": argFile, "read": argFile, "change-current-directory": argFile,
	"set-option": argOption, "get-option": argOption, "toggle-option": argOption,
	"theme": argTheme, "set-language": argLanguage,

	"format": argNone, "fmt": argNone, "q": argNone, "quit": argNone, "q!": argNone, "quit!": argNone,
	"qa": argNone, "quit-all": argNone, "qa!": argNone, "quit-all!": argNone,
	"incoming-calls": argNone, "outgoing-calls": argNone, "supertypes": argNone, "subtypes": argNone, "lsp-moniker": argNone,
	"reload": argNone, "rl": argNone, "reload-all": argNone, "rla": argNone,
	"lsp-restart": argNone, "lsp-info": argNone, "inlay-hints": argNone,
	"recover": argNone, "recover-discard": argNone,
	"bn": argNone, "buffer-next": argNone, "bp": argNone, "buffer-previous": argNone,
	"delete": argNone, "rm": argNone, "delete!": argNone, "rm!": argNone,
	"bc": argNone, "buffer-close": argNone, "bc!": argNone, "buffer-close!": argNone,
	"wa": argNone, "write-all": argNone, "write-all!": argNone,
	"wqa": argNone, "xa": argNone, "write-quit-all": argNone, "write-quit-all!": argNone,
	"config-reload": argNone, "config-error": argNone, "config-open": argNone,
	"new": argNone, "vsplit-new": argNone, "hsplit-new": argNone,
	"buffer-close-others": argNone, "buffer-close-others!": argNone,
	"buffer-close-all": argNone, "buffer-close-all!": argNone,
	"cquit": argNone, "cquit!": argNone, "earlier": argNone, "later": argNone, "goto": argNone,
	"echo": argNone, "noop": argNone, "redraw": argNone, "show-directory": argNone,
	"update": argNone, "character-info": argNone, "jumplist-clear": argNone, "session-restore": argNone, "reopen-encoding": argEncoding, "debug-start": argFile, "debug-continue": argNone, "debug-next": argNone, "debug-step-in": argNone, "debug-step-out": argNone, "debug-pause": argNone, "debug-stop": argNone, "debug-variables": argNone, "debug-frames": argNone, "debug-eval": argNone, "debug-restart": argNone, "debug-threads": argNone, "debug-breakpoints": argNone, "debug-test": argNone, "debug-exceptions": argNone, "debug-watch": argNone, "debug-unwatch": argNone, "debug-condition": argNone, "debug-log": argNone, "debug-hits": argNone, "highlight-name": argNone, "reflow": argNone, "reset-diff-change": argNone, "stage-hunk": argNone, "unstage-hunk": argNone, "commit": argNone, "terminal": argNone,
	"lsp-stop": argNone, "color-presentation": argNone, "replace-all": argNone, "replace": argNone, "sort": argNone, "pipe": argNone, "pipe-to": argNone,
	"insert-output": argNone, "append-output": argNone, "run-shell-command": argNone,
	"run": argNone, "prompt": argCommand, "agent": argAgentPrompt, "agent-cancel": argNone, "agent-pick": argNone, "agent-mode": argNone, "agent-commands": argNone, "agent-sessions": argNone, "agent-set": argAgentSetting, "agent-selection": argAgentPrompt, "agent-stop": argNone, "run-stop": argNone, "run-input": argNone, "run-eof": argNone, "rust-runnables": argNone,
	"lsp-workspace-command": argWorkspaceCommand, "lsp-log": argNone, "log-open": argNone, "tutor": argNone,
	"copilot-sign-in": argNone, "copilot-sign-out": argNone,
	"clear-register": argNone, "yank-join": argNone,
	"clipboard-yank": argNone, "primary-clipboard-yank": argNone,
	"clipboard-yank-join": argNone, "primary-clipboard-yank-join": argNone,
	"clipboard-paste-after": argNone, "clipboard-paste-before": argNone, "clipboard-paste-replace": argNone,
	"primary-clipboard-paste-after": argNone, "primary-clipboard-paste-before": argNone,
	"primary-clipboard-paste-replace": argNone, "show-clipboard-provider": argNone,
	"yank-diagnostic": argNone, "line-ending": argNone, "indent-style": argNone, "encoding": argEncoding,
}

// isCommand reports whether : takes name: a typable command, an alias
// of one, or a command keys run.
func isCommand(name string) bool {
	if _, ok := typableCommands[name]; ok {
		return true
	}
	if _, ok := commandAliases[name]; ok {
		return true
	}
	_, ok := editor.CommandByName(name)
	return ok
}

// commandNames lists every name : takes, the config's own commands
// included, sorted.
func (m *Model) commandNames() []string {
	names := commandNames()
	for n := range m.pluginCommands {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// commandNames lists every name : takes, sorted: the typable commands,
// their aliases and the commands keys run.
func commandNames() []string {
	names := make([]string, 0, len(typableCommands)+len(commandAliases))
	for n := range typableCommands {
		names = append(names, n)
	}
	for n := range commandAliases {
		names = append(names, n)
	}
	for _, n := range editor.CommandNames() {
		if _, ok := typableCommands[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// completeCommandLine completes the ":" prompt: command names, then
// what the command takes.
func (m *Model) completeCommandLine(label, input string) (int, []string) {
	if label != ":" {
		return 0, nil
	}
	space := strings.LastIndexByte(input, ' ')
	if space < 0 {
		return 0, matching(m.commandNames(), input)
	}
	fields := strings.Fields(input)
	if len(fields) == 0 { // only spaces so far: the command name is still to come
		return utf8.RuneCountInString(input), m.commandNames()
	}
	name := fields[0]
	if c, ok := commandAliases[name]; ok {
		name = c
	}
	arg := input[space+1:]
	start := utf8.RuneCountInString(input[:space+1])
	nth := len(fields) - 1 // the argument being typed, from 1
	if arg != "" {
		nth--
	}
	switch typableCommands[name] {
	case argFile:
		return start, completeFiles(arg, m.listDir)
	case argOption:
		if nth == 0 {
			return start, matching(OptionNames(), arg)
		}
		if o, ok := options[fields[1]]; ok && o.isBool && name == "set-option" {
			return start, matching([]string{"false", "true"}, arg)
		}
		if o, ok := options[fields[1]]; ok && len(o.values) > 0 && name == "set-option" {
			return start, matching(o.values, arg)
		}
	case argTheme:
		names := make([]string, 0, len(themes))
		for n := range themes {
			names = append(names, n)
		}
		sort.Strings(names)
		return start, matching(names, arg)
	case argEncoding:
		return start, matching(encodings, arg)
	case argLanguage:
		return start, matching(append([]string{"text"}, syntax.LanguageNames()...), arg)
	case argWorkspaceCommand:
		if nth == 0 {
			return start, matching(m.workspaceCommandNames(), arg)
		}
	case argCommand:
		if nth == 0 {
			return start, matching(m.commandNames(), arg)
		}
	case argAgentSetting:
		switch nth {
		case 0:
			return start, matching(m.agentSettingNames(), arg)
		case 1:
			return start, matching(m.agentValueNames(fields[1]), arg)
		}
	case argAgentPrompt:
		if nth == 0 && strings.HasPrefix(arg, "/") && m.agent != nil && m.agent.sess != nil {
			var names []string
			for _, c := range m.agent.sess.Commands() {
				names = append(names, "/"+c.Name)
			}
			return start, matching(names, arg)
		}
	}
	return start, nil
}

// matching keeps the names that start with prefix, or failing that
// those that contain it.
func matching(names []string, prefix string) []string {
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	if len(out) == 0 && prefix != "" {
		for _, n := range names {
			if strings.Contains(n, prefix) {
				out = append(out, n)
			}
		}
	}
	return out
}

// dirListing is the folder path completion read last.
type dirListing struct {
	dir     string
	at      time.Time
	entries []fs.DirEntry
	err     error
}

// listDirFor is how long path completion uses a folder's entries again:
// typing a name in a large folder reads it once, not at every key.
const listDirFor = 2 * time.Second

func (m *Model) listDir(dir string) ([]fs.DirEntry, error) {
	l := m.listing
	if l == nil || l.dir != dir || time.Since(l.at) > listDirFor {
		entries, err := os.ReadDir(dir)
		l = &dirListing{dir, time.Now(), entries, err}
		m.listing = l
	}
	return l.entries, l.err
}

// completeFiles lists the entries of the folder arg names that start
// with its last part, folders with a slash; hidden ones only when the
// part starts with a dot. "~" is the home folder. list reads a folder.
func completeFiles(arg string, list func(string) ([]fs.DirEntry, error)) []string {
	dir, base := filepath.Split(arg)
	read := dir
	if read == "" {
		read = "."
	} else if read == "~/" || strings.HasPrefix(read, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			read = filepath.Join(home, read[2:])
		}
	}
	entries, err := list(read)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, base) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		if e.IsDir() {
			n += "/"
		}
		out = append(out, dir+n)
	}
	return out
}

// cutName splits a command line into the command's name and the rest.
func cutName(line string) (name, rest string) {
	line = strings.TrimLeft(line, " \t")
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		return line[:i], strings.TrimLeft(line[i:], " \t")
	}
	return line, ""
}

// variadic are the commands that take any number of paths when typed.
var variadic = map[string]bool{"o": true, "open": true, "e": true, "edit": true}

// commandArgs reads what follows a typed command's name into its
// arguments, one per field the command declares: every field but the
// last is a word, quoted if it has spaces ("a b"), and the last takes
// the rest of the line as written, a path unquoted. A command with no
// fields, or several paths, gets every word.
func (m *Model) commandArgs(name, rest string) []string {
	if rest == "" {
		return nil
	}
	if canonical, ok := commandAliases[name]; ok {
		name = canonical
	}
	n := len(commandFields()[name])
	if pc, ok := m.pluginCommands[name]; ok {
		n = len(pc.Fields)
	}
	if n == 0 || variadic[name] {
		return cmdargs.Split(rest)
	}
	args, last := cmdargs.Cut(rest, n-1)
	if typableCommands[name] == argFile && n == 1 && (last[0] == '"' || last[0] == '\'') {
		last = cmdargs.Split(last)[0]
	}
	return append(args, last)
}

// argAt is args[i], or "" past its end.
func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

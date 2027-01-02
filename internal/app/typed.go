package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// commandAliases are Helix's other names for commands runCommand knows.
var commandAliases = map[string]string{
	"bclose": "bc", "bclose!": "bc!", "bnext": "bn", "bprev": "bp", "hs": "sp",
	"vnew": "vsplit-new", "hnew": "hsplit-new", "n": "new",
	"ear": "earlier", "lat": "later", "g": "goto", "u": "update", "char": "character-info", "tree-sitter-highlight-name": "highlight-name",
	"bco": "buffer-close-others", "bcloseother": "buffer-close-others",
	"bco!": "buffer-close-others!", "bcloseother!": "buffer-close-others!",
	"bca": "buffer-close-all", "bcloseall": "buffer-close-all",
	"bca!": "buffer-close-all!", "bcloseall!": "buffer-close-all!",
	"wbc": "write-buffer-close", "wbc!": "write-buffer-close!",
	"w!": "write!", "wq!": "write-quit!", "x!": "write-quit!", "wa!": "write-all!",
	"wqa!": "write-quit-all!", "xa!": "write-quit-all!", "cq": "cquit", "cq!": "cquit!",
	"cd": "change-current-directory", "pwd": "show-directory",
	"|": "pipe", "sh": "run-shell-command", "!": "run-shell-command", "r": "read",
	"term": "terminal", "lang": "set-language", "diffget": "reset-diff-change", "diffg": "reset-diff-change",
	"set": "set-option", "get": "get-option", "toggle": "toggle-option",
}

// ExitCode is the status the program asked to exit with (:cquit).
func (m *Model) ExitCode() int { return m.exitCode }

// typedCommand runs the typable commands that runCommand does not; false
// if name is none of them.
func (m *Model) typedCommand(name string, args []string) (tea.Cmd, bool) {
	if canonical, ok := commandAliases[name]; ok {
		return m.runArgs(canonical, args), true
	}
	arg := strings.Join(args, " ")
	switch name {
	case "new":
		m.show(m.addBuffer("", ""))
	case "write-buffer-close":
		b := m.b
		return m.willCreate(m.newFiles(b, args), func() tea.Cmd {
			return m.beforeWrite([]*buffer{b}, func() tea.Cmd {
				m.on(b, func() {
					if m.write(args) {
						m.closeBuffer(false)
					}
				})
				return nil
			})
		}), true
	case "vsplit-new", "hsplit-new":
		m.windowCommand(map[string]string{"vsplit-new": "vsplit-new", "hsplit-new": "hsplit-new"}[name], 1)
	case "buffer-close-others", "buffer-close-others!", "buffer-close-all", "buffer-close-all!":
		m.closeBuffers(strings.HasPrefix(name, "buffer-close-all"), strings.HasSuffix(name, "!"))
	case "write!", "write-quit!", "write-all!", "write-quit-all!", "write-buffer-close!":
		return m.forcedWrite(name, args), true
	case "cquit", "cquit!":
		code := 1
		if arg != "" {
			n, err := strconv.Atoi(arg)
			if err != nil {
				m.fail(":cquit takes an exit code")
				return nil, true
			}
			code = n
		}
		if name == "cquit" && !m.checkUnsaved() {
			return nil, true
		}
		for _, b := range m.bufs {
			m.dropRecovery(b)
		}
		m.exitCode = code
		return m.quit(), true
	case "earlier", "later":
		n, d := 1, time.Duration(0)
		if arg != "" {
			v, err := strconv.Atoi(arg)
			if err != nil {
				d, err = parsePeriod(arg)
			}
			if err != nil || v < 0 || v == 0 && d <= 0 {
				m.fail(":" + name + " takes a number of steps or a time period, as 5m or 1h30m")
				return nil, true
			}
			n = v
		}
		switch {
		case d > 0 && name == "earlier":
			m.b.ed.EarlierBy(d)
		case d > 0:
			m.b.ed.LaterBy(d)
		case name == "earlier":
			m.b.ed.Earlier(n)
		default:
			m.b.ed.Later(n)
		}
		m.editorMessage()
	case "goto":
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			m.fail(":goto takes a line number")
			return nil, true
		}
		t := m.b.ed.Text()
		m.b.ed.PushJump()
		pos := t.LineStart(min(n-1, max(t.LenLines()-1, 0)))
		m.b.ed.SetSelection(text.Single(pos, pos))
	case "echo":
		m.message = arg
	case "noop":
	case "redraw":
		return tea.ClearScreen, true
	case "show-directory":
		dir, err := os.Getwd()
		if err != nil {
			m.fail(err.Error())
			return nil, true
		}
		m.message = "Current working directory is " + dir
	case "change-current-directory":
		dir := arg
		if dir == "" {
			dir = "~"
		}
		if dir == "~" || strings.HasPrefix(dir, "~/") {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, dir[1:])
		}
		abs, _ := filepath.Abs(dir)
		if err := os.Chdir(dir); err != nil {
			m.fail("couldn't change the directory: " + err.Error())
			return nil, true
		}
		// As a shell does: the folder by the path it was reached through,
		// symbolic links left in, for the programs hang starts and for
		// os.Getwd, so paths under it keep their names.
		os.Setenv("PWD", abs)
		wd, _ := os.Getwd()
		if m.opts.Root != "" {
			m.opts.Root = wd
		}
		m.message = "Current working directory is now " + wd
	case "update":
		if !m.b.ed.Modified(m.b.saved) {
			return nil, true
		}
		return m.runCommand("write"), true
	case "character-info":
		m.characterInfo()
	case "debug-start":
		return m.debugStart(arg), true
	case "debug-continue", "debug-next", "debug-step-in", "debug-step-out", "debug-pause":
		return m.debugControl(name), true
	case "debug-variables":
		return m.debugVariablesPicker(), true
	case "debug-frames":
		return m.debugFramesPicker(), true
	case "debug-condition", "debug-log", "debug-hits":
		m.debugCondition(name, arg)
	case "debug-watch":
		return m.debugWatch(arg), true
	case "debug-unwatch":
		return m.debugUnwatch(arg), true
	case "debug-exceptions":
		return m.debugExceptions(arg), true
	case "debug-breakpoints":
		m.debugBreakpointsPicker()
		return nil, true
	case "debug-test":
		return m.debugTest(arg), true
	case "debug-threads":
		return m.debugThreadsPicker(), true
	case "debug-restart":
		return m.debugRestart(), true
	case "debug-eval":
		return m.debugEval(arg), true
	case "debug-stop":
		m.debugStop()
	case "session-restore":
		if err := m.restoreSession(); err != nil {
			m.fail(err.Error())
		}
	case "jumplist-clear":
		m.win.jumps.Clear()
		m.message = "jumplist cleared"
	case "highlight-name":
		m.highlightName()
	case "reflow":
		width := m.textWidth
		if arg != "" {
			n, err := strconv.Atoi(arg)
			if err != nil || n < 0 {
				m.fail(":reflow takes a width")
				return nil, true
			}
			width = n
		}
		m.b.ed.ReflowSelections(width)
	case "terminal":
		return m.openTerminal(args), true
	case "prompt":
		m.b.ed.Execute(editor.CommandMode, editor.Ctx{})
		if line := strings.TrimLeft(arg, " "); line != "" {
			m.b.ed.PromptInsert(strings.TrimRight(line, " ") + " ")
		}
	case "commit":
		return m.commit(args), true
	case "stage-hunk", "unstage-hunk":
		return m.stageHunk(name == "unstage-hunk"), true
	case "reset-diff-change":
		m.resetDiffChange()
	case "lsp-stop":
		m.stopBufferServers(args)
	case "color-presentation":
		return m.colorPresentations(), true
	case "config-open":
		if m.opts.ConfigDir == "" {
			m.fail("no config folder")
			return nil, true
		}
		created, err := m.ensureConfig()
		if err != nil {
			m.fail("couldn't create the config: " + err.Error())
			return nil, true
		}
		b, err := m.openFile(filepath.Join(m.opts.ConfigDir, "config.zirr"))
		if err != nil {
			m.fail(err.Error())
			return nil, true
		}
		m.show(b)
		if created {
			m.message = "Created the config in " + m.opts.ConfigDir + "; :config-reload applies your changes"
		}
	case "set-option", "get-option", "toggle-option":
		m.optionCommand(name, args)
	case "sort":
		reverse, insensitive := false, false
		for _, a := range args {
			switch a {
			case "-r", "--reverse":
				reverse = true
			case "-i", "--insensitive":
				insensitive = true
			default:
				m.fail(":sort takes --reverse (-r) and --insensitive (-i)")
				return nil, true
			}
		}
		if err := m.b.ed.SortSelections(reverse, insensitive); err != nil {
			m.fail(err.Error())
		}
	case "pipe", "pipe-to", "insert-output", "append-output":
		if arg == "" {
			m.fail(":" + name + " needs a shell command")
			return nil, true
		}
		m.b.ed.RunShell(arg, name)
		m.editorMessage()
		return m.effects(), true
	case "run":
		return m.runShell(arg), true
	case "run-stop":
		m.stopJob(true)
	case "run-input":
		m.runInput(arg)
	case "run-eof":
		m.runEOF()
	case "agent":
		return m.agentCommand(arg), true
	case "agent-selection":
		return m.agentSelection(arg), true
	case "agent-set":
		return m.agentSet(argAt(args, 0), argAt(args, 1)), true
	case "agent-sessions":
		return m.agentSessions(), true
	case "agent-commands":
		return m.agentCommands(), true
	case "agent-mode":
		return m.agentMode(arg), true
	case "agent-pick":
		m.agentPicker()
	case "agent-cancel":
		m.agentCancel()
	case "agent-stop":
		m.stopAgent(true)
	case "copilot-sign-in":
		return m.copilotSignIn(), true
	case "copilot-sign-out":
		return m.copilotSignOut(), true
	case "lsp-log":
		m.lspLog()
		return nil, true
	case "tutor":
		m.tutor()
		return nil, true
	case "log-open":
		m.logOpen()
		return nil, true
	case "lsp-workspace-command":
		return m.workspaceCommands(argAt(args, 0), argAt(args, 1)), true
	case "rust-runnables":
		return m.runnables(), true
	case "run-shell-command":
		if arg == "" {
			m.fail(":sh needs a shell command")
			return nil, true
		}
		return m.startSh(arg), true
	case "read":
		if arg == "" {
			m.fail(":read needs a file")
			return nil, true
		}
		path := m.resolvePath(m.b, arg)
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			m.fail(fmt.Sprintf(":read: %s does not exist", path))
			return nil, true
		case err != nil:
			m.fail(":read: " + err.Error())
			return nil, true
		case !info.Mode().IsRegular():
			m.fail(fmt.Sprintf(":read: %s is not a file", path))
			return nil, true
		}
		contents, _, err := m.fileText(path)
		if err != nil {
			m.fail(":read: " + err.Error())
			return nil, true
		}
		m.b.ed.InsertAtHeads(contents)
	case "clear-register":
		if arg == "" {
			m.b.ed.ClearRegisters()
			m.message = "All registers cleared"
		} else if utf8.RuneCountInString(arg) != 1 {
			m.fail("Invalid register " + arg)
		} else if m.b.ed.ClearRegister(arg) {
			m.message = "Register " + arg + " cleared"
		} else {
			m.fail("Register " + arg + " not found")
		}
	case "yank-join":
		sep := m.b.ed.LineEnding()
		if len(args) > 0 {
			sep = args[0]
		}
		m.b.ed.YankJoined(editor.DefaultRegister, sep)
	case "clipboard-yank", "primary-clipboard-yank":
		m.b.ed.SetRegister(clipboardOf(name), m.b.ed.Selection().Fragments(m.b.ed.Text()))
		m.editorMessage()
	case "clipboard-yank-join", "primary-clipboard-yank-join":
		sep := m.b.ed.LineEnding()
		if len(args) > 0 {
			sep = args[0]
		}
		m.b.ed.YankJoined(clipboardOf(name), sep)
		m.editorMessage()
	case "clipboard-paste-after", "clipboard-paste-before", "clipboard-paste-replace",
		"primary-clipboard-paste-after", "primary-clipboard-paste-before", "primary-clipboard-paste-replace":
		m.b.ed.PasteRegister(clipboardOf(name), name[strings.LastIndex(name, "-")+1:])
		m.editorMessage()
	case "show-clipboard-provider":
		m.message = clipboardName(m.b.ed.Shared().Clipboard)
	case "yank-diagnostic":
		reg := editor.ClipboardRegister
		if arg != "" {
			if utf8.RuneCountInString(arg) != 1 {
				m.fail("Invalid register " + arg)
				return nil, true
			}
			reg = arg
		}
		r := m.b.ed.Selection().PrimaryRange()
		var msgs []string
		for _, d := range m.b.ed.Diagnostics() {
			if (text.Range{Anchor: d.From, Head: d.To}).Overlaps(r) {
				msgs = append(msgs, d.Message)
			}
		}
		if len(msgs) == 0 {
			m.fail("No diagnostics under primary selection")
			return nil, true
		}
		m.b.ed.SetRegister(reg, msgs)
		plural := "s"
		if len(msgs) == 1 {
			plural = ""
		}
		m.message = fmt.Sprintf("Yanked %d diagnostic%s to register %s", len(msgs), plural, reg)
	case "line-ending":
		m.lineEndingCommand(arg)
	case "indent-style":
		m.indentStyleCommand(arg)
	case "set-language":
		if arg == "" {
			name := "text"
			if m.b.lexer != nil {
				name = m.b.lexer.Config().Name
			}
			m.message = name
			return nil, true
		}
		if arg == "text" {
			m.b.lexer = nil
		} else if l := syntax.LexerFor(arg); l != nil {
			m.b.lexer = l
		} else {
			m.fail("unknown language " + arg)
			return nil, true
		}
		m.b.lexed = -1
		configure(m.b)
		return m.syncHighlights(), true
	case "theme":
		if arg == "" {
			m.message = m.theme
		} else if !m.setTheme(arg) {
			if s := didYouMean(arg, ThemeNames()); s != "" {
				m.fail("unknown theme " + arg + s)
			} else {
				m.fail("unknown theme " + arg + " (" + strings.Join(ThemeNames(), ", ") + ")")
			}
		}
	case "encoding":
		if arg == "" {
			m.message = cmp.Or(m.b.encoding, encUTF8)
			return nil, true
		}
		name := strings.ToLower(arg)
		if name == "utf8" {
			name = encUTF8
		}
		if !knownEncoding(name) {
			m.fail(fmt.Sprintf("unknown encoding %s%s", arg, cmp.Or(didYouMean(name, encodings), " ("+strings.Join(encodings, ", ")+")")))
			return nil, true
		}
		m.b.encoding = name
		m.message = "the next write saves the file in " + name
	case "reopen-encoding":
		name := strings.ToLower(strings.TrimSpace(arg))
		switch {
		case name == "":
			m.fail(":reopen-encoding needs an encoding, as shift_jis")
		case !knownEncoding(name):
			m.fail(fmt.Sprintf("unknown encoding %s%s", arg, cmp.Or(didYouMean(name, encodings), " ("+strings.Join(encodings, ", ")+")")))
		case m.b.path == "":
			m.fail("the buffer has no file to read again")
		case m.b.ed.Modified(m.b.saved):
			m.fail("the buffer has unsaved changes: :write or :reload them first")
		default:
			old := m.b.charset
			m.b.charset = name
			if err := m.reload(m.b); err != nil {
				m.b.charset = old
				m.fail(err.Error())
				return nil, true
			}
			m.message = "read " + filepath.Base(m.b.path) + " as " + name
		}
	default:
		return nil, false
	}
	return nil, true
}

// closeBuffers closes every buffer (all) or every one but the shown one,
// refusing unsaved changes unless forced, as Helix's buffer-close-others
// and buffer-close-all.
func (m *Model) closeBuffers(all, force bool) {
	var targets []*buffer
	var unsaved []string
	for _, b := range m.bufs {
		if b == m.b && !all {
			continue
		}
		if !force && b.ed.Modified(b.saved) {
			unsaved = append(unsaved, b.name())
			continue
		}
		targets = append(targets, b)
	}
	if len(unsaved) > 0 {
		m.fail(fmt.Sprintf("%s remaining: %s", counted(len(unsaved), "unsaved buffer", "unsaved buffers"), strings.Join(unsaved, ", ")))
		return
	}
	for _, b := range targets {
		m.on(b, func() { m.closeBuffer(true) })
	}
}

// forcedWrite is :w! and the like: missing folders are created, read-only
// files are written, and the quitting ones quit whatever other buffers
// hold.
func (m *Model) forcedWrite(name string, args []string) tea.Cmd {
	mkdirs := func(bs []*buffer) {
		for _, b := range bs {
			path := b.path
			if b == m.b && len(args) > 0 {
				path = args[0]
			}
			if path != "" {
				_ = os.MkdirAll(filepath.Dir(path), 0o755)
			}
			b.force = true
		}
	}
	switch name {
	case "write!":
		mkdirs([]*buffer{m.b})
		return m.runArgs("write", args)
	case "write-buffer-close!":
		mkdirs([]*buffer{m.b})
		return m.runArgs("write-buffer-close", args)
	case "write-all!":
		mkdirs(m.modified())
		return m.runCommand("write-all")
	case "write-quit!":
		mkdirs([]*buffer{m.b})
		b := m.b
		return m.willCreate(m.newFiles(b, args), func() tea.Cmd {
			return m.beforeWrite([]*buffer{b}, func() tea.Cmd {
				ok := false
				m.on(b, func() { ok = m.write(args) })
				if !ok {
					return nil
				}
				return m.runCommand("quit!")
			})
		})
	default: // write-quit-all!
		mkdirs(m.modified())
		return m.willCreate(m.newFiles(nil, nil), func() tea.Cmd {
			return m.beforeWrite(m.modified(), func() tea.Cmd {
				if m.writeAll() {
					return m.runCommand("quit-all!")
				}
				return nil
			})
		})
	}
}

// characterInfo describes the character under the primary cursor, as
// Helix's :character-info.
// highlightName shows the highlight class under the cursor: the language
// server's when it gives one, which wins, and the lexer's.
func (m *Model) highlightName() {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	end := max(text.NextGraphemeBoundary(t, pos), pos+1)
	lexer, server := syntax.None, syntax.None
	if s := m.b.hl.In(pos, end); len(s) > 0 && s[0].From <= pos {
		lexer = s[0].Class
	}
	if s := m.b.sem.In(pos, end); len(s) > 0 && s[0].From <= pos {
		server = s[0].Class
	}
	switch {
	case server != syntax.None && lexer != syntax.None && server != lexer:
		m.message = fmt.Sprintf("%s (from the language server; the lexer says %s)", server, lexer)
	case server != syntax.None:
		m.message = fmt.Sprintf("%s (from the language server)", server)
	case lexer != syntax.None:
		m.message = lexer.String()
	default:
		m.message = "no highlight here"
	}
}

func (m *Model) characterInfo() {
	t := m.b.ed.Text()
	pos := m.b.ed.Selection().PrimaryRange().Cursor(t)
	end := text.NextGraphemeBoundary(t, pos)
	g := t.Slice(pos, end)
	if g == "" {
		m.message = "EOF"
		return
	}
	var parts []string
	for _, r := range g {
		parts = append(parts, fmt.Sprintf("U+%04X", r))
	}
	shown := g
	switch g {
	case "\n":
		shown = "\\n"
	case "\r\n":
		shown = "\\r\\n"
	case "\t":
		shown = "\\t"
	case " ":
		shown = "space"
	}
	msg := fmt.Sprintf("%q (%s)", shown, strings.Join(parts, " "))
	if r, _ := utf8.DecodeRuneInString(g); utf8.RuneCountInString(g) == 1 {
		msg += fmt.Sprintf(" Dec %d Hex %x", r, r)
	}
	var bytes []string
	for i := 0; i < len(g); i++ {
		bytes = append(bytes, fmt.Sprintf("0x%02x", g[i]))
	}
	m.message = msg + " UTF-8 " + strings.Join(bytes, " ")
}

// clipboardOf is the register a clipboard command uses.
func clipboardOf(name string) string {
	if strings.HasPrefix(name, "primary-") {
		return editor.PrimaryRegister
	}
	return editor.ClipboardRegister
}

// clipboardName describes the clipboard provider.
func clipboardName(c editor.Clipboard) string {
	switch c := c.(type) {
	case nil:
		return "none"
	case *commandClipboard:
		if len(c.copy) == 0 || len(c.paste) == 0 {
			return "none"
		}
		return c.copy[0] + "+" + c.paste[0]
	default:
		return fmt.Sprintf("%T", c)
	}
}

// lineEndingCommand reports or sets the line break, converting the
// existing ones, as Helix's :line-ending.
func (m *Model) lineEndingCommand(arg string) {
	ed := m.b.ed
	if arg == "" {
		switch {
		case m.b.cr:
			m.message = "cr"
		case ed.LineEnding() == "\r\n":
			m.message = "crlf"
		default:
			m.message = "line feed"
		}
		return
	}
	var nl string
	cr := false
	switch a := strings.ToLower(arg); {
	case strings.HasPrefix(a, "crlf"):
		nl = "\r\n"
	case strings.HasPrefix(a, "lf"):
		nl = "\n"
	case a == "cr":
		// Held as line feeds, written as carriage returns.
		nl, cr = "\n", true
	default:
		m.fail("invalid line ending: lf, crlf or cr")
		return
	}
	if cr != m.b.cr {
		m.b.cr = cr
		m.b.saved = -1 // the file changes on the next write
	}
	ed.SetLineEnding(nl)
	t := ed.Text()
	var edits []text.Edit
	for line := 0; line < t.LenLines()-1; line++ {
		end, next := t.LineEnd(line), t.LineStart(line+1)
		if t.Slice(end, next) != nl {
			edits = append(edits, text.Edit{From: end, To: next, Text: nl})
		}
	}
	if len(edits) > 0 {
		if err := ed.ApplyEdits(edits); err != nil {
			m.fail(err.Error())
		}
		ed.Commit()
	}
}

// indentStyleCommand reports or sets the indent unit: tabs (or 0) or a
// number of spaces, as Helix's :indent-style.
func (m *Model) indentStyleCommand(arg string) {
	ed := m.b.ed
	if arg == "" {
		m.message = indentStyleName(ed.Indent())
		return
	}
	if err := m.setIndentStyle(arg); err != nil {
		m.fail(err.Error())
	}
}

func indentStyleName(unit string) string {
	switch {
	case unit == "\t":
		return "tabs"
	case len(unit) == 1:
		return "1 space"
	}
	return fmt.Sprintf("%d spaces", len(unit))
}

// setIndentStyle sets the indent unit from tabs (or 0) or a number of
// spaces.
func (m *Model) setIndentStyle(arg string) error {
	if arg == "0" || strings.HasPrefix("tabs", strings.ToLower(arg)) {
		m.b.ed.SetIndent("\t")
		return nil
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > 16 {
		return fmt.Errorf("indent style %q is neither tabs nor a number of spaces from 1 to 16", arg)
	}
	m.b.ed.SetIndent(strings.Repeat(" ", n))
	return nil
}

// resetDiffChange replaces the changes under the selections with the diff
// base's lines, as Helix's :reset-diff-change.
func (m *Model) resetDiffChange() {
	b := m.b
	if b.base == nil {
		m.fail("Diff is not available in the current buffer")
		return
	}
	t, base := b.ed.Text(), text.NewRope(*b.base)
	lineAt := func(r text.Rope, line int) int {
		if line >= r.LenLines() {
			return r.Len()
		}
		return r.LineStart(line)
	}
	var edits []text.Edit
	for _, h := range b.ed.Diff() {
		hit := false
		for _, r := range b.ed.Selection().Ranges {
			first, last := r.LineRange(t)
			if h.After.Start == h.After.End {
				hit = hit || (h.After.Start >= first && h.After.Start <= last+1)
			} else {
				hit = hit || (h.After.Start <= last && h.After.End > first)
			}
		}
		if hit {
			edits = append(edits, text.Edit{From: lineAt(t, h.After.Start), To: lineAt(t, h.After.End),
				Text: base.Slice(lineAt(base, h.Before.Start), lineAt(base, h.Before.End))})
		}
	}
	if len(edits) == 0 {
		m.fail("There are no changes under any selection")
		return
	}
	if err := b.ed.ApplyEdits(edits); err != nil {
		m.fail(err.Error())
		return
	}
	b.ed.Commit()
	plural := "s"
	if len(edits) == 1 {
		plural = ""
	}
	m.message = fmt.Sprintf("Reset %d change%s", len(edits), plural)
}

// stopBufferServers stops the shown buffer's language servers (or those
// named), as Helix's :lsp-stop; every buffer loses them.
func (m *Model) stopBufferServers(names []string) {
	var stop []*server
	for _, d := range m.b.docs {
		if len(names) == 0 || slices.Contains(names, d.srv.cfg.Name) {
			stop = append(stop, d.srv)
		}
	}
	if len(stop) == 0 {
		m.fail("no language server to stop")
		return
	}
	for _, srv := range stop {
		if c := srv.client; c != nil {
			srv.client = nil // its exit is expected
			go c.Close(context.Background())
		}
		for _, o := range srv.docs {
			o.b.docs = slices.DeleteFunc(o.b.docs, func(d *document) bool { return d.srv == srv })
			m.applyDiagnostics(o.b)
		}
		srv.docs = nil
		for k, s := range m.servers {
			if s == srv {
				delete(m.servers, k)
			}
		}
	}
}

// optionCommand sets, gets or toggles the options hang has, under
// Helix's names.
func (m *Model) optionCommand(name string, args []string) {
	if len(args) == 0 {
		m.fail(":" + strings.TrimSuffix(name, "-option") + " needs an option")
		return
	}
	key := args[0]
	o, ok := options[key]
	if !ok {
		if s := didYouMean(key, OptionNames()); s != "" {
			m.fail("unknown option " + key + s)
		} else {
			m.fail("unknown option " + key + " (" + strings.Join(OptionNames(), ", ") + ")")
		}
		return
	}
	switch name {
	case "get-option":
		m.message = o.get(m)
	case "toggle-option":
		if !o.isBool {
			m.fail(key + " is not a boolean")
			return
		}
		if err := m.setOption(key, strconv.FormatBool(o.get(m) != "true")); err != nil {
			m.fail(err.Error())
			return
		}
		m.message = o.get(m)
	case "set-option":
		if err := m.setOption(key, argAt(args, 1)); err != nil {
			m.fail(err.Error())
		}
	}
}

// parsePeriod reads a time period for :earlier and :later: Go's
// durations ("90s", "5m", "1h30m") and days ("2d", "1d12h"), spaces
// allowed between the parts ("1h 30m").
func parsePeriod(s string) (time.Duration, error) {
	s = strings.ReplaceAll(s, " ", "")
	var days time.Duration
	if i := strings.Index(s, "d"); i >= 0 {
		n, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, fmt.Errorf("not a time period: %s", s)
		}
		days, s = time.Duration(n)*24*time.Hour, s[i+1:]
		if s == "" {
			return days, nil
		}
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	return days + d, nil
}

// ensureConfig creates the starter config when the config folder has no
// Cavefile, as hang config edit does, and tells whether it did.
func (m *Model) ensureConfig() (bool, error) {
	if _, err := os.Stat(filepath.Join(m.opts.ConfigDir, "Cavefile")); err == nil || !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	initConfig := m.opts.InitConfig
	if initConfig == nil {
		initConfig = config.Init
	}
	return true, initConfig(m.opts.ConfigDir)
}

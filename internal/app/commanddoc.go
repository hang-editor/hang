package app

import (
	"fmt"
	"strings"
)

// commandDoc documents a typable command under all its names, for the
// docs' commands page (CommandsDoc). A test keeps the names in step
// with typableCommands and commandAliases.
type commandDoc struct {
	names []string // the first is the main one
	args  string
	help  string
}

type commandGroup struct {
	title    string
	commands []commandDoc
}

var commandDocs = []commandGroup{
	{"Files", []commandDoc{
		{[]string{"write", "w"}, "[path]", "Write the buffer, to path if given (the buffer is then named after it)."},
		{[]string{"write!", "w!"}, "[path]", "Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders."},
		{[]string{"write-buffer-close", "wbc"}, "[path]", "Write the buffer, then close it."},
		{[]string{"write-buffer-close!", "wbc!"}, "[path]", "Write the buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close it."},
		{[]string{"write-quit", "wq", "x"}, "[path]", "Write the buffer, then close the window."},
		{[]string{"write-quit!", "wq!", "x!"}, "[path]", "Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close the window, even with other buffers unsaved."},
		{[]string{"write-all", "wa"}, "", "Write every modified buffer."},
		{[]string{"write-all!", "wa!"}, "", "Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders."},
		{[]string{"write-quit-all", "wqa", "xa"}, "", "Write every modified buffer, then quit."},
		{[]string{"write-quit-all!", "wqa!", "xa!"}, "", "Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then quit."},
		{[]string{"update", "u"}, "", "Write the buffer only if it has unsaved changes."},
		{[]string{"open", "o", "edit", "e"}, "path", "Open a file (a folder opens the file picker on it)."},
		{[]string{"read", "r"}, "path", "Insert a file's contents at the selections."},
		{[]string{"reload", "rl"}, "", "Read the buffer's file again, dropping unsaved changes."},
		{[]string{"reload-all", "rla"}, "", "Read every buffer's file again."},
		{[]string{"move", "mv"}, "path", "Rename the buffer's file; language servers update what refers to it."},
		{[]string{"delete", "rm"}, "", "Delete the buffer's file and close the buffer."},
		{[]string{"delete!", "rm!"}, "", "Delete the file even with unsaved changes."},
		{[]string{"recover"}, "", "Take back the unsaved changes kept from a crash."},
		{[]string{"recover-discard"}, "", "Drop the unsaved changes kept from a crash."},
		{[]string{"change-current-directory", "cd"}, "path", "Change the working folder."},
		{[]string{"show-directory", "pwd"}, "", "Show the working folder."},
	}},
	{"Buffers and windows", []commandDoc{
		{[]string{"quit", "q"}, "", "Close the window; quit with the last one."},
		{[]string{"quit!", "q!"}, "", "Close the window, dropping unsaved changes."},
		{[]string{"quit-all", "qa"}, "", "Quit."},
		{[]string{"quit-all!", "qa!"}, "", "Quit, dropping unsaved changes."},
		{[]string{"cquit", "cq"}, "[code]", "Quit with an exit code (1 by default)."},
		{[]string{"cquit!", "cq!"}, "[code]", "Quit with an exit code, dropping unsaved changes."},
		{[]string{"new", "n"}, "", "Open a scratch buffer."},
		{[]string{"vsplit", "vs"}, "[path]", "Split the window side by side, with a file if given."},
		{[]string{"hsplit", "sp", "hs"}, "[path]", "Split the window one above the other, with a file if given."},
		{[]string{"vsplit-new", "vnew"}, "", "A scratch buffer in a side-by-side split."},
		{[]string{"hsplit-new", "hnew"}, "", "A scratch buffer in a split below."},
		{[]string{"buffer-next", "bn", "bnext"}, "", "Show the next buffer."},
		{[]string{"buffer-previous", "bp", "bprev"}, "", "Show the previous buffer."},
		{[]string{"buffer-close", "bc", "bclose"}, "", "Close the buffer."},
		{[]string{"buffer-close!", "bc!", "bclose!"}, "", "Close the buffer, dropping unsaved changes."},
		{[]string{"buffer-close-others", "bco", "bcloseother"}, "", "Close every other buffer."},
		{[]string{"buffer-close-others!", "bco!", "bcloseother!"}, "", "Close every other buffer, dropping unsaved changes."},
		{[]string{"buffer-close-all", "bca", "bcloseall"}, "", "Close every buffer."},
		{[]string{"buffer-close-all!", "bca!", "bcloseall!"}, "", "Close every buffer, dropping unsaved changes."},
	}},
	{"Editing", []commandDoc{
		{[]string{"replace"}, "regex text", "Replace matches in the selections, or the buffer when they are cursors, choosing them in a picker."},
		{[]string{"replace-all"}, "regex text", "Replace matches in every workspace file, choosing them in a picker."},
		{[]string{"sort"}, "", "Sort the selections' texts."},
		{[]string{"reflow"}, "[width]", "Rewrap the selections at the text width."},
		{[]string{"goto", "g"}, "line", "Go to a line."},
		{[]string{"earlier", "ear"}, "[n|period]", "Go back n steps in the order the changes were made, across undo branches, or to the text as it was a time period ago, as 5m, 1h30m or 2d."},
		{[]string{"later", "lat"}, "[n|period]", "Go forward n steps in the order the changes were made, or a time period, as 5m."},
		{[]string{"line-ending"}, "[lf, crlf or cr]", "Show or change the buffer's line ending; cr is the classic Mac one."},
		{[]string{"indent-style"}, "[tabs or 1-8]", "Show or change the buffer's indentation."},
		{[]string{"encoding"}, "[name]", "Show or change the encoding the buffer's file is saved in: utf-8, utf-8-bom, latin1, utf-16le, utf-16be or an older one, as windows-1252 or shift_jis."},
		{[]string{"reopen-encoding"}, "<name>", "Read the buffer's file again in another encoding, for a file that opened garbled; :reload keeps it."},
		{[]string{"reset-diff-change", "diffget", "diffg"}, "", "Undo the unstaged changes in the selections' hunks."},
		{[]string{"stage-hunk"}, "", "Stage the changes in the selections' hunks, as the buffer has them, with git add."},
		{[]string{"terminal", "term"}, "[command]", "Run the command, or your shell, in a terminal split below; esc gives the keys back to hang, i types again, esc esc sends esc."},
		{[]string{"commit"}, "[message]", "Commit what is staged: with the message, or in a buffer that commits when written."},
		{[]string{"unstage-hunk"}, "", "Unstage the staged changes in the selections' hunks, keeping them in the file."},
		{[]string{"character-info", "char"}, "", "Show the code points under the cursor."},
		{[]string{"highlight-name", "tree-sitter-highlight-name"}, "", "Show the highlight class under the cursor, which a theme colors: the language server's or the lexer's."},
		{[]string{"jumplist-clear"}, "", "Forget the focused window's jumps."},
		{[]string{"session-restore"}, "", "Reopen the files open when hang last quit in this directory, as hang --restore does."},
	}},
	{"Debugging", []commandDoc{
		{[]string{"debug-start"}, "[program]", "Debug the program, the shown file unless named, with the debugger configured for its kind of file; breakpoints are set first."},
		{[]string{"debug-continue"}, "", "Let the stopped program run on, to the next breakpoint."},
		{[]string{"debug-next"}, "", "Run the stopped program to the next line."},
		{[]string{"debug-step-in"}, "", "Step into the call on the stopped line."},
		{[]string{"debug-step-out"}, "", "Run until the current function returns."},
		{[]string{"debug-pause"}, "", "Stop the running program where it is."},
		{[]string{"debug-restart"}, "", "Debug the last program debugged again, ending its session if it still runs."},
		{[]string{"debug-stop"}, "", "End the debug session and the program."},
		{[]string{"debug-variables"}, "", "Show the variables of the stopped frame as a tree; structured values open with right or enter."},
		{[]string{"debug-frames"}, "", "Pick a frame of the stack to show and inspect with :debug-variables."},
		{[]string{"debug-condition"}, "[condition]", "Make the breakpoint on each cursor's line, set where there is none, stop only when the condition holds; without one, always."},
		{[]string{"debug-log"}, "[message]", "Make the breakpoint on each cursor's line log the message, its {expressions} filled in, instead of stopping; without one, stop again."},
		{[]string{"debug-watch"}, "[expression]", "Watch an expression: it is evaluated at every stop, in the chosen frame, and shown in the [watches] pane. Without one, evaluate the watches again."},
		{[]string{"debug-unwatch"}, "[expression]", "Stop watching an expression, or every one."},
		{[]string{"debug-exceptions"}, "[filter…|all|none]", "Say which exceptions the program stops at; with filters (as the debugger names them), all or none, stop at those, in later sessions too."},
		{[]string{"debug-test"}, "[name]", "Debug one test, the one named or the test function around the cursor, with the debugger of the file shown, if it can run single tests (Delve can)."},
		{[]string{"debug-breakpoints"}, "", "Pick a breakpoint of the open files, with what it waits for, and go to its line."},
		{[]string{"debug-threads"}, "", "Pick a thread of the stopped program to show; steps, continue and :debug-frames then act on it."},
		{[]string{"debug-hits"}, "[count]", "Make the breakpoint on each cursor's line, set where there is none, stop only at the hits given, as the debugger reads them (\"3\", \">= 3\"); without a count, at every hit."},
		{[]string{"debug-eval"}, "[expression]", "Evaluate the expression, or the selected text, in the stopped frame and show its value."},
	}},
	{"Shell", []commandDoc{
		{[]string{"pipe", "|"}, "command", "Replace the selections with what a shell command makes of them."},
		{[]string{"pipe-to"}, "command", "Feed the selections to a shell command, ignoring what it prints."},
		{[]string{"insert-output"}, "command", "Insert what a shell command prints before the selections."},
		{[]string{"append-output"}, "command", "Insert what a shell command prints after the selections."},
		{[]string{"run-shell-command", "sh", "!"}, "command", "Run a shell command and show what it prints."},
		{[]string{"run"}, "[command]", "Run a shell command in the background, its output streaming into a window below; again with no command."},
		{[]string{"run-stop"}, "", "Stop the command :run started, and what it started."},
		{[]string{"agent"}, "[prompt]", "Show the coding agent's pane, starting the agent if none runs, and send it the prompt. In the pane, insert mode types a prompt and enter sends it."},
		{[]string{"agent-selection"}, "[prompt]", "Send the prompt to the agent with the selected text, or the whole file when nothing is selected; without a prompt, the next one typed in the agent's pane takes them."},
		{[]string{"agent-set"}, "[setting [value]]", "Change one of the agent's settings, such as its model; without a value, pick one, without a setting, pick the setting."},
		{[]string{"agent-sessions"}, "", "List the agent's earlier sessions in this folder; picking one continues it in the pane, its conversation shown again."},
		{[]string{"agent-commands"}, "", "List the agent's slash commands, such as /review; picking one starts an :agent prompt with it."},
		{[]string{"agent-mode"}, "[mode]", "Change the agent's way of working to a mode it offers, such as planning without changing files; without a mode, pick one."},
		{[]string{"agent-pick"}, "", "Pick the agent :agent starts from those installed, and start it in place of the one running."},
		{[]string{"agent-cancel"}, "", "Ask the agent to stop working on its prompt."},
		{[]string{"agent-stop"}, "", "Stop the agent; its pane stays."},
		{[]string{"run-input"}, "[text]", "Send a line to the running command, or without text the selections."},
		{[]string{"run-eof"}, "", "Close the running command's input, as ctrl+d in a terminal."},
	}},
	{"Registers and clipboard", []commandDoc{
		{[]string{"yank-join"}, "[separator]", "Yank the selections joined into one."},
		{[]string{"clear-register"}, "[name]", "Empty a register, or every one."},
		{[]string{"clipboard-yank"}, "", "Yank the primary selection to the clipboard."},
		{[]string{"clipboard-yank-join"}, "[separator]", "Yank the selections, joined, to the clipboard."},
		{[]string{"clipboard-paste-after"}, "", "Paste the clipboard after the selections."},
		{[]string{"clipboard-paste-before"}, "", "Paste the clipboard before the selections."},
		{[]string{"clipboard-paste-replace"}, "", "Replace the selections with the clipboard."},
		{[]string{"primary-clipboard-yank"}, "", "Yank the primary selection to the primary selection clipboard."},
		{[]string{"primary-clipboard-yank-join"}, "[separator]", "Yank the selections, joined, to the primary selection clipboard."},
		{[]string{"primary-clipboard-paste-after"}, "", "Paste the primary selection clipboard after the selections."},
		{[]string{"primary-clipboard-paste-before"}, "", "Paste the primary selection clipboard before the selections."},
		{[]string{"primary-clipboard-paste-replace"}, "", "Replace the selections with the primary selection clipboard."},
		{[]string{"show-clipboard-provider"}, "", "Show which program hang uses for the clipboard."},
		{[]string{"yank-diagnostic"}, "[register]", "Yank the diagnostics under the selections, to the clipboard unless a register is given."},
	}},
	{"Language servers", []commandDoc{
		{[]string{"format", "fmt"}, "", "Format the buffer with its language server."},
		{[]string{"lsp-info"}, "", "Show the buffer's servers and what they can do."},
		{[]string{"tutor"}, "", "Open the tutor: a short course in hang's keys, done in place."},
		{[]string{"log-open"}, "", "Show the status line's messages so far, errors marked, in a read-only buffer."},
		{[]string{"lsp-log"}, "", "Show what the buffer's servers logged, and their errors, in a read-only buffer."},
		{[]string{"lsp-workspace-command"}, "[name [arguments]]", "Pick a command the buffer's servers offer for the whole workspace, or run one by name, with JSON arguments (%{buffer_uri} is the file's URI)."},
		{[]string{"lsp-restart"}, "", "Restart the buffer's servers."},
		{[]string{"lsp-stop"}, "[name]", "Stop the buffer's servers, or one of them."},
		{[]string{"inlay-hints"}, "[on or off]", "Turn inlay hints on, off, or around."},
		{[]string{"incoming-calls"}, "", "Pick a caller of the function under the cursor."},
		{[]string{"outgoing-calls"}, "", "Pick a function the one under the cursor calls."},
		{[]string{"supertypes"}, "", "Pick a supertype of the type under the cursor."},
		{[]string{"lsp-moniker"}, "", "Show the monikers of the symbol under the cursor: its names across projects, as \"scheme:identifier\"."},
		{[]string{"subtypes"}, "", "Pick a subtype of the type under the cursor."},
		{[]string{"color-presentation"}, "", "Write the color under the cursor another way, chosen in a picker."},
		{[]string{"copilot-sign-in"}, "", "Sign in to GitHub Copilot: copies a code and opens GitHub to enter it."},
		{[]string{"copilot-sign-out"}, "", "Sign out of GitHub Copilot."},
		{[]string{"rust-runnables"}, "", "Pick what rust-analyzer can run at the cursor (tests, binaries) and run it with :run."},
	}},
	{"Settings and config", []commandDoc{
		{[]string{"set-option", "set"}, "name value", "Change an option."},
		{[]string{"get-option", "get"}, "name", "Show an option."},
		{[]string{"toggle-option", "toggle"}, "name", "Turn an on/off option around."},
		{[]string{"theme"}, "name", "Switch the theme."},
		{[]string{"set-language", "lang"}, "name", "Highlight the buffer as another language."},
		{[]string{"config-open"}, "", "Open the config, creating it if there is none."},
		{[]string{"config-reload"}, "", "Load the config again."},
		{[]string{"config-error"}, "", "Show why the config did not load."},
	}},
	{"Other", []commandDoc{
		{[]string{"prompt"}, "<text>", "Open the command line with text typed, as prompt terminal, for the rest to be typed: what a key binds for a command that needs arguments."},
		{[]string{"echo"}, "text", "Show text in the status line."},
		{[]string{"redraw"}, "", "Draw the screen again."},
		{[]string{"noop"}, "", "Do nothing."},
	}},
}

// CommandsDoc writes the typable commands as a docmd page.
func CommandsDoc() string {
	var b strings.Builder
	b.WriteString(`---
title: "Commands"
description: "Every command you can type after a colon, with its names and arguments."
---

<!-- Generated from hang's command table by go run ./tools/docgen. Do not edit. -->

# Commands

` + "`:`" + ` opens the command line. ` + "`tab`" + ` completes command names, then what
they take (files, options, themes, languages); ` + "`up`" + ` and ` + "`down`" + ` go through
the history. ` + "`space ?`" + ` lists these commands too, after the commands keys
run (see [Keys](/keys)): choosing one runs it, or starts the command line
with its name when it takes arguments.

A command's arguments are separated by spaces, and its last argument is
the rest of the line as written, so ` + "`:run echo \"a  b\"`" + ` runs just that.
An argument before the last that has spaces is quoted:
` + "`:replace \"one two\" 1 2`" + ` replaces "one two" with "1 2". So is a path with spaces:
` + "`:write \"my notes.txt\"`" + `. In ` + "`\"…\"`" + `, ` + "`\\\"`" + ` is a quote and ` + "`\\\\`" + ` a
backslash; ` + "`'…'`" + ` is taken as written.

Some commands ask for what they need when it is not given:
` + "`:replace`" + ` alone asks for the regex and then the text, ` + "`:goto`" + ` for the
line. Commands a key runs that wait for another key take it as an
argument, or wait for it without one: ` + "`:find-next-char o`" + `,
` + "`:surround-replace ( [`" + `.

Every command a key runs can be typed, too, under the name the
[Keys](/keys) page gives it: ` + "`:select-all`" + `, ` + "`:goto-last-line`" + `. Where a
key and a typed command do the same, they share one name, as
` + "`:buffer-next`" + ` (` + "`g n`" + `) and ` + "`:debug-continue`" + ` (` + "`space G c`" + `).
`)
	for _, g := range commandDocs {
		fmt.Fprintf(&b, "\n## %s\n\n| Command | Also | What it does |\n|---|---|---|\n", g.title)
		for _, c := range g.commands {
			use := ":" + c.names[0]
			if c.args != "" {
				use += " " + c.args
			}
			var also []string
			for _, n := range c.names[1:] {
				also = append(also, code(":"+n))
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n", code(use), strings.Join(also, " "), c.help)
		}
	}
	return b.String()
}

// code writes s as inline code inside a Markdown table.
func code(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

---
title: "Commands"
description: "Every command you can type after a colon, with its names and arguments."
---

<!-- Generated from hang's command table by go run ./tools/docgen. Do not edit. -->

# Commands

`:` opens the command line. `tab` completes command names, then what
they take (files, options, themes, languages); `up` and `down` go through
the history. `space ?` lists these commands too, after the commands keys
run (see [Keys](/keys)): choosing one runs it, or starts the command line
with its name when it takes arguments.

A command's arguments are separated by spaces, and its last argument is
the rest of the line as written, so `:run echo "a  b"` runs just that.
An argument before the last that has spaces is quoted:
`:replace "one two" 1 2` replaces "one two" with "1 2". So is a path with spaces:
`:write "my notes.txt"`. In `"…"`, `\"` is a quote and `\\` a
backslash; `'…'` is taken as written.

Some commands ask for what they need when it is not given:
`:replace` alone asks for the regex and then the text, `:goto` for the
line. Commands a key runs that wait for another key take it as an
argument, or wait for it without one: `:find-next-char o`,
`:surround-replace ( [`.

Every command a key runs can be typed, too, under the name the
[Keys](/keys) page gives it: `:select-all`, `:goto-last-line`. Where a
key and a typed command do the same, they share one name, as
`:buffer-next` (`g n`) and `:debug-continue` (`space G c`).

## Files

| Command | Also | What it does |
|---|---|---|
| `:write [path]` | `:w` | Write the buffer, to path if given (the buffer is then named after it). |
| `:write! [path]` | `:w!` | Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders. |
| `:write-buffer-close [path]` | `:wbc` | Write the buffer, then close it. |
| `:write-buffer-close! [path]` | `:wbc!` | Write the buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close it. |
| `:write-quit [path]` | `:wq` `:x` | Write the buffer, then close the window. |
| `:write-quit! [path]` | `:wq!` `:x!` | Write, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then close the window, even with other buffers unsaved. |
| `:write-all` | `:wa` | Write every modified buffer. |
| `:write-all!` | `:wa!` | Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders. |
| `:write-quit-all` | `:wqa` `:xa` | Write every modified buffer, then quit. |
| `:write-quit-all!` | `:wqa!` `:xa!` | Write every modified buffer, replacing a file changed elsewhere, existing or read-only, and creating missing folders, then quit. |
| `:update` | `:u` | Write the buffer only if it has unsaved changes. |
| `:open path` | `:o` `:edit` `:e` | Open a file (a folder opens the file picker on it). |
| `:read path` | `:r` | Insert a file's contents at the selections. |
| `:reload` | `:rl` | Read the buffer's file again, dropping unsaved changes. |
| `:reload-all` | `:rla` | Read every buffer's file again. |
| `:move path` | `:mv` | Rename the buffer's file; language servers update what refers to it. |
| `:delete` | `:rm` | Delete the buffer's file and close the buffer. |
| `:delete!` | `:rm!` | Delete the file even with unsaved changes. |
| `:recover` |  | Take back the unsaved changes kept from a crash. |
| `:recover-discard` |  | Drop the unsaved changes kept from a crash. |
| `:change-current-directory path` | `:cd` | Change the working folder. |
| `:show-directory` | `:pwd` | Show the working folder. |

## Buffers and windows

| Command | Also | What it does |
|---|---|---|
| `:quit` | `:q` | Close the window; quit with the last one. |
| `:quit!` | `:q!` | Close the window, dropping unsaved changes. |
| `:quit-all` | `:qa` | Quit. |
| `:quit-all!` | `:qa!` | Quit, dropping unsaved changes. |
| `:cquit [code]` | `:cq` | Quit with an exit code (1 by default). |
| `:cquit! [code]` | `:cq!` | Quit with an exit code, dropping unsaved changes. |
| `:new` | `:n` | Open a scratch buffer. |
| `:vsplit [path]` | `:vs` | Split the window side by side, with a file if given. |
| `:hsplit [path]` | `:sp` `:hs` | Split the window one above the other, with a file if given. |
| `:vsplit-new` | `:vnew` | A scratch buffer in a side-by-side split. |
| `:hsplit-new` | `:hnew` | A scratch buffer in a split below. |
| `:buffer-next` | `:bn` `:bnext` | Show the next buffer. |
| `:buffer-previous` | `:bp` `:bprev` | Show the previous buffer. |
| `:buffer-close` | `:bc` `:bclose` | Close the buffer. |
| `:buffer-close!` | `:bc!` `:bclose!` | Close the buffer, dropping unsaved changes. |
| `:buffer-close-others` | `:bco` `:bcloseother` | Close every other buffer. |
| `:buffer-close-others!` | `:bco!` `:bcloseother!` | Close every other buffer, dropping unsaved changes. |
| `:buffer-close-all` | `:bca` `:bcloseall` | Close every buffer. |
| `:buffer-close-all!` | `:bca!` `:bcloseall!` | Close every buffer, dropping unsaved changes. |

## Editing

| Command | Also | What it does |
|---|---|---|
| `:replace regex text` |  | Replace matches in the selections, or the buffer when they are cursors, choosing them in a picker. |
| `:replace-all regex text` |  | Replace matches in every workspace file, choosing them in a picker. |
| `:sort` |  | Sort the selections' texts. |
| `:reflow [width]` |  | Rewrap the selections at the text width. |
| `:goto line` | `:g` | Go to a line. |
| `:earlier [n\|period]` | `:ear` | Go back n steps in the order the changes were made, across undo branches, or to the text as it was a time period ago, as 5m, 1h30m or 2d. |
| `:later [n\|period]` | `:lat` | Go forward n steps in the order the changes were made, or a time period, as 5m. |
| `:line-ending [lf, crlf or cr]` |  | Show or change the buffer's line ending; cr is the classic Mac one. |
| `:indent-style [tabs or 1-8]` |  | Show or change the buffer's indentation. |
| `:encoding [name]` |  | Show or change the encoding the buffer's file is saved in: utf-8, utf-8-bom, latin1, utf-16le, utf-16be or an older one, as windows-1252 or shift_jis. |
| `:reopen-encoding <name>` |  | Read the buffer's file again in another encoding, for a file that opened garbled; :reload keeps it. |
| `:reset-diff-change` | `:diffget` `:diffg` | Undo the unstaged changes in the selections' hunks. |
| `:stage-hunk` |  | Stage the changes in the selections' hunks, as the buffer has them, with git add. |
| `:terminal [command]` | `:term` | Run the command, or your shell, in a terminal split below; esc gives the keys back to hang, i types again, esc esc sends esc. |
| `:commit [message]` |  | Commit what is staged: with the message, or in a buffer that commits when written. |
| `:unstage-hunk` |  | Unstage the staged changes in the selections' hunks, keeping them in the file. |
| `:character-info` | `:char` | Show the code points under the cursor. |
| `:highlight-name` | `:tree-sitter-highlight-name` | Show the highlight class under the cursor, which a theme colors: the language server's or the lexer's. |
| `:jumplist-clear` |  | Forget the focused window's jumps. |
| `:session-restore` |  | Reopen the files open when hang last quit in this directory, as hang --restore does. |

## Debugging

| Command | Also | What it does |
|---|---|---|
| `:debug-start [program]` |  | Debug the program, the shown file unless named, with the debugger configured for its kind of file; breakpoints are set first. |
| `:debug-continue` |  | Let the stopped program run on, to the next breakpoint. |
| `:debug-next` |  | Run the stopped program to the next line. |
| `:debug-step-in` |  | Step into the call on the stopped line. |
| `:debug-step-out` |  | Run until the current function returns. |
| `:debug-pause` |  | Stop the running program where it is. |
| `:debug-restart` |  | Debug the last program debugged again, ending its session if it still runs. |
| `:debug-stop` |  | End the debug session and the program. |
| `:debug-variables` |  | Show the variables of the stopped frame as a tree; structured values open with right or enter. |
| `:debug-frames` |  | Pick a frame of the stack to show and inspect with :debug-variables. |
| `:debug-condition [condition]` |  | Make the breakpoint on each cursor's line, set where there is none, stop only when the condition holds; without one, always. |
| `:debug-log [message]` |  | Make the breakpoint on each cursor's line log the message, its {expressions} filled in, instead of stopping; without one, stop again. |
| `:debug-watch [expression]` |  | Watch an expression: it is evaluated at every stop, in the chosen frame, and shown in the [watches] pane. Without one, evaluate the watches again. |
| `:debug-unwatch [expression]` |  | Stop watching an expression, or every one. |
| `:debug-exceptions [filter…\|all\|none]` |  | Say which exceptions the program stops at; with filters (as the debugger names them), all or none, stop at those, in later sessions too. |
| `:debug-test [name]` |  | Debug one test, the one named or the test function around the cursor, with the debugger of the file shown, if it can run single tests (Delve can). |
| `:debug-breakpoints` |  | Pick a breakpoint of the open files, with what it waits for, and go to its line. |
| `:debug-threads` |  | Pick a thread of the stopped program to show; steps, continue and :debug-frames then act on it. |
| `:debug-hits [count]` |  | Make the breakpoint on each cursor's line, set where there is none, stop only at the hits given, as the debugger reads them ("3", ">= 3"); without a count, at every hit. |
| `:debug-eval [expression]` |  | Evaluate the expression, or the selected text, in the stopped frame and show its value. |

## Shell

| Command | Also | What it does |
|---|---|---|
| `:pipe command` | `:\|` | Replace the selections with what a shell command makes of them. |
| `:pipe-to command` |  | Feed the selections to a shell command, ignoring what it prints. |
| `:insert-output command` |  | Insert what a shell command prints before the selections. |
| `:append-output command` |  | Insert what a shell command prints after the selections. |
| `:run-shell-command command` | `:sh` `:!` | Run a shell command and show what it prints. |
| `:run [command]` |  | Run a shell command in the background, its output streaming into a window below; again with no command. |
| `:run-stop` |  | Stop the command :run started, and what it started. |
| `:agent [prompt]` |  | Show the coding agent's pane, starting the agent if none runs, and send it the prompt. In the pane, insert mode types a prompt and enter sends it. |
| `:agent-selection [prompt]` |  | Send the prompt to the agent with the selected text, or the whole file when nothing is selected; without a prompt, the next one typed in the agent's pane takes them. |
| `:agent-set [setting [value]]` |  | Change one of the agent's settings, such as its model; without a value, pick one, without a setting, pick the setting. |
| `:agent-sessions` |  | List the agent's earlier sessions in this folder; picking one continues it in the pane, its conversation shown again. |
| `:agent-commands` |  | List the agent's slash commands, such as /review; picking one starts an :agent prompt with it. |
| `:agent-mode [mode]` |  | Change the agent's way of working to a mode it offers, such as planning without changing files; without a mode, pick one. |
| `:agent-pick` |  | Pick the agent :agent starts from those installed, and start it in place of the one running. |
| `:agent-cancel` |  | Ask the agent to stop working on its prompt. |
| `:agent-stop` |  | Stop the agent; its pane stays. |
| `:run-input [text]` |  | Send a line to the running command, or without text the selections. |
| `:run-eof` |  | Close the running command's input, as ctrl+d in a terminal. |

## Registers and clipboard

| Command | Also | What it does |
|---|---|---|
| `:yank-join [separator]` |  | Yank the selections joined into one. |
| `:clear-register [name]` |  | Empty a register, or every one. |
| `:clipboard-yank` |  | Yank the primary selection to the clipboard. |
| `:clipboard-yank-join [separator]` |  | Yank the selections, joined, to the clipboard. |
| `:clipboard-paste-after` |  | Paste the clipboard after the selections. |
| `:clipboard-paste-before` |  | Paste the clipboard before the selections. |
| `:clipboard-paste-replace` |  | Replace the selections with the clipboard. |
| `:primary-clipboard-yank` |  | Yank the primary selection to the primary selection clipboard. |
| `:primary-clipboard-yank-join [separator]` |  | Yank the selections, joined, to the primary selection clipboard. |
| `:primary-clipboard-paste-after` |  | Paste the primary selection clipboard after the selections. |
| `:primary-clipboard-paste-before` |  | Paste the primary selection clipboard before the selections. |
| `:primary-clipboard-paste-replace` |  | Replace the selections with the primary selection clipboard. |
| `:show-clipboard-provider` |  | Show which program hang uses for the clipboard. |
| `:yank-diagnostic [register]` |  | Yank the diagnostics under the selections, to the clipboard unless a register is given. |

## Language servers

| Command | Also | What it does |
|---|---|---|
| `:format` | `:fmt` | Format the buffer with its language server. |
| `:lsp-info` |  | Show the buffer's servers and what they can do. |
| `:tutor` |  | Open the tutor: a short course in hang's keys, done in place. |
| `:log-open` |  | Show the status line's messages so far, errors marked, in a read-only buffer. |
| `:lsp-log` |  | Show what the buffer's servers logged, and their errors, in a read-only buffer. |
| `:lsp-workspace-command [name [arguments]]` |  | Pick a command the buffer's servers offer for the whole workspace, or run one by name, with JSON arguments (%{buffer_uri} is the file's URI). |
| `:lsp-restart` |  | Restart the buffer's servers. |
| `:lsp-stop [name]` |  | Stop the buffer's servers, or one of them. |
| `:inlay-hints [on or off]` |  | Turn inlay hints on, off, or around. |
| `:incoming-calls` |  | Pick a caller of the function under the cursor. |
| `:outgoing-calls` |  | Pick a function the one under the cursor calls. |
| `:supertypes` |  | Pick a supertype of the type under the cursor. |
| `:lsp-moniker` |  | Show the monikers of the symbol under the cursor: its names across projects, as "scheme:identifier". |
| `:subtypes` |  | Pick a subtype of the type under the cursor. |
| `:color-presentation` |  | Write the color under the cursor another way, chosen in a picker. |
| `:copilot-sign-in` |  | Sign in to GitHub Copilot: copies a code and opens GitHub to enter it. |
| `:copilot-sign-out` |  | Sign out of GitHub Copilot. |
| `:rust-runnables` |  | Pick what rust-analyzer can run at the cursor (tests, binaries) and run it with :run. |

## Settings and config

| Command | Also | What it does |
|---|---|---|
| `:set-option name value` | `:set` | Change an option. |
| `:get-option name` | `:get` | Show an option. |
| `:toggle-option name` | `:toggle` | Turn an on/off option around. |
| `:theme name` |  | Switch the theme. |
| `:set-language name` | `:lang` | Highlight the buffer as another language. |
| `:config-open` |  | Open the config, creating it if there is none. |
| `:config-reload` |  | Load the config again. |
| `:config-error` |  | Show why the config did not load. |

## Other

| Command | Also | What it does |
|---|---|---|
| `:prompt <text>` |  | Open the command line with text typed, as prompt terminal, for the rest to be typed: what a key binds for a command that needs arguments. |
| `:echo text` |  | Show text in the status line. |
| `:redraw` |  | Draw the screen again. |
| `:noop` |  | Do nothing. |

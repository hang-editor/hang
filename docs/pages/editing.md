---
title: "Editing"
description: "Modes, movement, selections, multiple cursors, registers and the mouse."
---

# Editing

hang edits by **select, then act**. A selection is always
there, even if it is a single character under the cursor, and commands
act on every selection at once.

## Modes

| Mode | Enter with | What keys do |
|---|---|---|
| normal | `esc` | move, select and run commands |
| insert | `i` `a` `I` `A` `o` `O` `c` | type text |
| select | `v` | movements extend the selections |

The status line shows the mode (`NOR`, `INS`, `SEL`) and the last
message; `:log-open` lists every message so far, with its time, so an
error that the next key cleared can still be read.

## Moving and selecting

- `h` `j` `k` `l` move by characters and lines. With soft wrap on, `j`
  and `k` move by screen rows. A count moves further: `5j`. With
  `:set line-number relative` the gutter shows the count each line
  needs.
- `w` `b` `e` select words; `W` `B` `E` words separated by spaces only.
- `f` `t` `F` `T` and a character select up to it.
- `x` selects the line, again to add the next; `X` does the same
  upwards. `%` selects everything.
- `gg`, `ge` go to the first and the last line; `5gg` to line 5.
- `mi(` and `ma(` select inside or around brackets, quotes and other
  pairs; `miw` and `mip` a word and a paragraph, `mif` and `mit` a
  function and a type (from the language server's symbols), `mia` an
  argument or list item between commas (`maa` with its comma), `mic`
  the text of a comment and `mac` the whole comment, `miT` a test
  function (`]T` and `[T` go to the next and previous one).
- `alt+n` and `alt+p` select the next and previous sibling: the next
  argument or list item, or the next function or type at the same
  level.
- `ctrl+o` and `ctrl+i` go back and forward through your jumps.

## Many selections

- `C` adds a cursor on the next line; `s` selects matches of a regex
  inside the selections; `S` splits them by a regex.
- `,` keeps only the primary selection; `alt+,` drops it.
- `(` and `)` rotate which one is primary.
- `&` aligns them; `_` trims their whitespace.

## Changing text

| Keys | What they do |
|---|---|
| `d`, `c` | delete, change |
| `y`, `p`, `P`, `R` | yank, paste after, before, replace with what was yanked |
| `>` `<` | indent, unindent |
| `~` `` ` `` `` alt+` `` | switch, lower, upper case |
| `J` | join lines |
| `ctrl+a`, `ctrl+x` | increment, decrement numbers, dates and times |
| `=` | format the selections with the language server |
| `.` | repeat the last change |
| `u` `U` | undo, redo |
| `q`, `Q` | record a macro into a register, play it |

Undoing and then changing the text starts a new branch of the history;
nothing is lost. `:earlier 5m` brings the text back to how it was five
minutes before, across branches, and `:later 5m` goes forward again;
periods are written as `90s`, `5m`, `1h30m` or `2d`. With a number,
`:earlier 3` goes back three changes in the order they were made.

In insert mode, typing `(`, `[`, `{`, `"`, `'` or `` ` `` types its
closer too, unless a letter or digit follows (or, for a quote, comes
before). Typing the closer steps over it, and `backspace` between an
empty pair deletes both. `:toggle auto-pairs` turns this off.

`"` and a letter choose a register for the next yank, paste or macro.
`space y` and `space p` use the system clipboard.

## Folding

`z a` folds the block at the cursor: the language server's block when it
names one there, else the lines indented deeper than its first line.
They hide behind that first line, which shows how many there are (`⋯ 12
lines`). On a folded line `z a` unfolds it again. `z M` folds every
outermost block, for an overview of the file, and `z R` unfolds
everything. `j` and `k` step over a fold as over one line; anything else
that moves the cursor into one, such as a search or `g g` with a count,
opens it. A click on `⋯ 12 lines` opens it too.

## The mouse

- Click to put the cursor there; the window under the pointer gets the
  focus.
- Drag to select.
- `alt` and click to add a cursor.
- The wheel scrolls the window under the pointer by three lines.

`:set mouse false` gives the mouse back to the terminal, for its own
copy and paste.

## Windows and buffers

`ctrl+w` starts the window menu: `v` and `s` split, `h` `j` `k` `l` move
between windows, `q` closes one, `o` keeps only the current one.
`>` and `<` widen and narrow the window, `+` and `-` make it taller and
shorter, a column or row at a time (`10 ctrl+w >` for ten), and `=`
makes all windows the same size again. Sizes keep their proportions when
the terminal resizes.
`:bn` and `:bp` switch buffers, `space b` picks one, and `:bc` closes
it. `:set bufferline multiple` lists the open buffers on the top
row while more than one is open; click one to show it.

## Git

In a git repository the gutter marks the lines with changes you have not
staged: staging a change clears its mark. `] g` and `[ g` jump to the next and previous change, and
`space g` lists the changed files, with whether their changes are
staged, and previews what changed in each since the last commit. There `alt+s` stages the selected file, or unstages it when all
its changes are staged.

- `:reset-diff-change` (or `:diffget`) undoes the unstaged changes
  under the selections.
- `:stage-hunk` stages the changes under the selections, as the buffer
  has them (unsaved edits too), and leaves the rest of the file
  unstaged. Select the whole file with `%` to stage all of it.
- `:unstage-hunk` takes the staged changes under the selections back
  out of the index; the file keeps them.
- `:commit` opens the commit message in a buffer, with what is staged
  listed below it as comments. Write the message and `:w` to commit;
  `:buffer-close!` cancels. `:commit <message>` commits at once.
- The `inline-blame` option shows who last changed the cursor line,
  when and why (`:toggle inline-blame`). In a file whose lines break
  with lone carriage returns (`CR`), git sees one long line, so any
  unsaved change makes every line "Not committed yet".

## Running programs

`:run go test ./...` runs a shell command in the background, in the
workspace folder. What it prints streams into a `[run]` buffer in a
window below, which follows the output while its cursor is at the end;
you keep typing where you were. When the command ends, the buffer's last
line and the status line say how (`[done in 1.2s]`,
`[exit status 1 after 3s]`).

`:run` with no command runs the last one again in the same window, and
`:run-stop` stops it along with what it started.

The output pane is read-only. In insert mode, what you type goes to the
command instead, as in a terminal. It shows at the end of the pane after
`›`, the mark of every line of input you send. `backspace` takes back a
character, `enter` sends the line, `ctrl+d` sends what you typed and
ends the input, and `esc` leaves insert mode. Pasting sends the pasted
lines.

From any window, a command that reads its input gets what you send: `:run-input yes`
sends a line, `:run-input` alone sends the selections (a line each), and
`:run-eof` ends the input, as `ctrl+d` does in a terminal. What you send
shows in the output. Until `:run-eof`, a command that reads all its
input, such as `cat` or `sort`, keeps waiting for more. The output is a normal
buffer: search it, copy from it, or `:w` it to a file. For a command
whose output should replace or go next to the selections, see `:pipe`
and `:insert-output` in [Commands](/commands).

## Terminals

For programs that need a real terminal, such as a shell, `top`, `git add
-p` or another editor, `:terminal` (or `:term`) opens one in a window
below and runs your shell in it; `:terminal htop` runs a command
instead. Colors, the cursor and full-screen programs work, and the
terminal follows its window's size. On Windows (10, version 1809 or
later) terminals run on the system's pseudo-console; the shell is
`%ComSpec%` (usually `cmd.exe`) unless `SHELL` names another, and
commands run with `cmd /C`, as `:run` and the pipe commands do there.

While a terminal has the keys, every key goes to the program, `ctrl+w`
and `esc` too. `ctrl+\` gives the keys back to hang: `ctrl+w` moves to
another window, and `i`, `a` or `enter` type into the terminal again.
Once `ctrl+\` gave the keys back, `k`, `j`, `ctrl+u`, `ctrl+d`,
`ctrl+b`, `ctrl+f` and the page keys scroll back through what the
program printed, and `g` returns to the live screen; the status line
says how far back you are. The mouse wheel scrolls back too. Typing
into the terminal again shows the live screen.

While the terminal has the keys, it has the mouse too: programs that
use it, such as `htop`, `lazygit` or `vim`, get clicks and drags, and
full-screen programs get the wheel (as arrow keys if they do not ask for
the mouse). Otherwise the wheel scrolls back through the history.

To search or copy a terminal's text, press `v` (again after `ctrl+\`):
its text, history included, opens in a read-only buffer, with the
cursor on the line that was at the top. Search, select and yank there as
in any buffer, or `:w` it to a file; `g a` goes back to the terminal.

When the program ends, the status line says how, and the screen stays
until you close the buffer (`:buffer-close`), which also ends a program
still running.

Terminals need macOS, Linux or another Unix for now.

## Debugging

hang drives debug adapters, the programs that speak the Debug Adapter
Protocol. Four are built in and used when installed:

- **Go:** [Delve](https://github.com/go-delve/delve) (`dlv`) builds and
  debugs the package of the shown file. On macOS, debugging needs
  Developer Mode (`sudo DevToolsSecurity -enable`) or approving the
  system's prompt the first time; when starting takes over 15 seconds,
  hang says whether Developer Mode is off. `:debug-stop` gives up.
  Delve has to be as new as your Go; when it is not, hang says how to
  update it.
- **Python:** [debugpy](https://github.com/microsoft/debugpy)
  (`python3 -m pip install debugpy`) runs the shown file in a terminal
  split, so it can read what you type; `space G T` runs one test with
  pytest.
- **Zirric:** `zirric dap` (Zirric 0.2.2 or later) runs the shown file;
  `space G T` debugs the test under the cursor, and the "⚙ Debug tests"
  lens on a test module's `mod` line all of its tests. Expressions to
  evaluate or watch are variables, fields, indexing, literals and
  operators, without calls.
- **C, C++, Rust, Zig and Swift:** `lldb-dap`, which debugs a built
  program: `:debug-start target/debug/app`. On macOS, Xcode's (or its
  command line tools') lldb-dap is used through `xcrun` when none is on
  the `PATH`; it needs Developer Mode as Delve does. rust-analyzer's
  Debug lenses build and debug a test for you.
- **JavaScript and TypeScript:**
  [js-debug](https://github.com/microsoft/vscode-js-debug), VS Code's
  Node debugger, as `js-debug-adapter` (the name Mason installs it
  under; or unpack its `js-debug-dap` release and add it in the config
  with `node …/js-debug/src/dapDebugServer.js`). It runs the shown file
  with Node in a terminal split.

Some debuggers, js-debug among them, run each program in a child
session they ask hang to start. hang starts it in the same debugger
and shows its stops; the debug keys act on the session that stopped
last, and `:debug-stop` ends them all. A breakpoint that is still not
set a moment after the start is said in the `[debug]` pane.

Add other debuggers, or change these, in the config (see
[Debuggers](/configuration#debuggers)). The keys, under `space G`:

| Keys | What they do |
|---|---|
| `space G b` | set or remove a breakpoint on each cursor's line, marked `◉` |
| `space G l` | start debugging the shown file (`:debug-start [program]`) |
| `space G c` | continue to the next breakpoint |
| `space G n`, `i`, `o` | step to the next line, into a call, out of the function |
| `space G h` | pause the running program |
| `space G v` | the variables where it stopped, as a tree: `right` or `enter` opens a structured value |
| `space G f` | the stack: choosing a frame shows its line, and `space G v` then lists its variables |
| `space G s` | the threads: choosing one shows where it is, and the steps, continue and `space G f` then act on it |
| `space G T` | debug the test function around the cursor (`:debug-test Name` names one), with Delve for Go and pytest for Python; needs the language server's symbols to find the test |
| `space G B` | the breakpoints of the open files, with their conditions, messages and hit counts: choosing one goes to its line |
| `space G e` | evaluate the selected text in that frame (`:debug-eval [expression]`) |
| `space G ctrl+c` | give the line's breakpoint a condition (`:debug-condition [condition]`), marked `◆` |
| `space G ctrl+l` | make it log a message instead of stopping (`:debug-log [message]`), marked `▲` |

Stopped, the lines above the stop show the values of the local
variables they name, after their text, as `line = 3`: up to 30 lines
up, without names in comments and strings. `:toggle debug.inline-values`
turns this off.

While debugging, a breakpoint where the program will not stop is marked
`◌`, and the `[debug]` pane says why: the debugger could not set it, or
set it on another line (debugpy moves one on an empty line or a
comment).

A condition is an expression in the program's language, such as
`i > 10`; a log message may hold expressions in braces, such as
`i is {i}`, which the debugger fills in. `:debug-hits 3` makes the
breakpoint stop only the third time it is reached, `:debug-hits >= 3`
from the third time on (debuggers differ in what they accept here).
Without an argument, each command takes its setting away.
| `space G t` | end the session |
| `space G r` | debug the last program again from the start (`:debug-restart`) |

`:debug-watch expression` watches an expression: at every stop, hang
evaluates it in the frame shown and lists it with its value in a
`[watches]` pane; `:debug-unwatch expression` stops that, and
`:debug-unwatch` alone forgets every watch.

Some debuggers run the program in a terminal of the editor, so it can
read what you type (for debugpy, `"console": "integratedTerminal"` in
its launch settings). hang opens such a program in a terminal split
below, as `:terminal` does: it takes the keys, and `ctrl+\` gives them
back. The terminal stays when the session ends, to read what the
program printed.

`:debug-exceptions` says which exceptions the program stops at, by the
debugger's own names for them (such as `raised` and `uncaught`);
`:debug-exceptions raised`, `all` or `none` changes that, for later
sessions too. Until you choose, the debugger's defaults apply. Stopped
at an exception, hang says which, as `stopped (exception) in main at
line 12: ValueError: bad input`.

Breakpoints, with their conditions and messages, are remembered with the
file: they are back when you open it again.

Where the program stops, hang opens the file at that line and marks it
`▶`. What the program prints shows in a `[debug]` pane, as does what the
debugger says when it cannot start. Breakpoints set while debugging take
effect at once. Quitting hang ends the session and the program.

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
- `g g`, `g e` go to the first and the last line; `5 g g` or `g 5 g` to
  line 5.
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

Regexes, here and in searches, are Go's
([RE2 syntax](https://github.com/google/re2/wiki/Syntax)), case-insensitive
unless they have an upper-case letter (escapes such as `\S` don't count). `\w`, `\d` and `\s` match in
Unicode, so `\w+` selects `été` whole; `\b` sees only ASCII letters.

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
| `.` | repeat the last insert, with the key that started it (`A ; esc j .`) |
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
`space y` and `space p` use the system clipboard, through the system's
clipboard tool; one that takes longer than 3 seconds is stopped, and
hang says so.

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
A pane hang opens, such as a command's output, the agent's pane, a
plugin's panel or the debugger's, takes the focus; `ctrl+w k` goes back.
One that opens while you type in insert mode leaves the focus with you.
Commands about the file, such as `:debug-test`, used in such a pane act
on the file it was opened from.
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
`:run-stop` stops it along with what it started. The `space x` menu has
them on keys: `space x x` asks for a command to run, `space x r` runs
the last one again, `space x s` stops it, and `space x !` runs one and
shows what it prints.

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
and `:insert-output` in [Commands](/commands): what the command writes
to its standard output goes in (its errors only when it writes nothing
else), and a command that fails leaves the text as it was and shows
its error.

These commands, their keys (`|`, `alt+|`, `!`, `alt+!`, `$`) and `:sh`
run in the background too. The status line says the command is
running; you can move about and look at other buffers meanwhile, while
the buffer it runs for waits for its output and refuses changes until
then, writing and reloading it included. A replace across files
leaves such a buffer alone and says so, and a language server's edit
that touches it, such as a rename, is refused before it changes any
file. `esc` in normal mode stops the command, along with what it
started, and leaves the text as it was.

## Terminals

For programs that need a real terminal, such as a shell, `top`, `git add
-p` or another editor, `:terminal` (or `:term`) opens one in a window
below and runs your shell in it (`space x t`); `:terminal htop` runs a
command instead (`space x T` asks for it). Colors, the cursor and full-screen programs work, and the
terminal follows its window's size. On Windows (10, version 1809 or
later) terminals run on the system's pseudo-console; the shell is
`%ComSpec%` (usually `cmd.exe`) unless `SHELL` names another, and
commands run with `cmd /C`, as `:run` and the pipe commands do there.

While a terminal has the keys, every key goes to the program,
`ctrl+w` too, except `esc`, which gives the keys back to hang, as it
leaves insert mode: `esc ctrl+w ctrl+w` moves to the next window, and
`i`, `a` or `enter` type into the terminal again. `esc` with the keys
back types again and sends the program `esc`, so `esc esc` sends `esc`
(`ctrl+\` gives the keys back, too). Once the keys are back, `k`, `j`, `ctrl+u`, `ctrl+d`,
`ctrl+b`, `ctrl+f` and the page keys scroll back through what the
program printed, and `g` returns to the live screen; the status line
says how far back you are. The mouse wheel scrolls back too. Typing
into the terminal again shows the live screen.

While the terminal has the keys, it has the mouse too: programs that
use it, such as `htop`, `lazygit` or `vim`, get clicks and drags, and
full-screen programs get the wheel (as arrow keys if they do not ask for
the mouse). Otherwise the wheel scrolls back through the history.

To search or copy a terminal's text, press `v` (after `esc`):
its text, history included, opens in a read-only buffer, with the
cursor on the line that was at the top. Search, select and yank there as
in any buffer, or `:w` it to a file; `g a` goes back to the terminal.

When the program ends, the status line says how, and the screen stays
until you close the buffer (`:buffer-close`), which also ends a program
still running.

Terminals need macOS, Linux or another Unix for now.

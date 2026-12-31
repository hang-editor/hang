---
title: "Options and themes"
description: "The settings hang has, and how to pick and change a theme."
---

# Options and themes

## Options

Change an option while you work with `:set name value`, read it with
`:get name`, flip an on/off one with `:toggle name`. In the config, use
the same names:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Options(["scrolloff": 5, "mouse": false])])
}
```

| Option | Default | What it does |
|---|---|---|
| `soft-wrap.enable` | `true` | wrap long lines at the window's edge; off scrolls sideways instead |
| `cursor-blink` | `false` | let the terminal blink the cursor |
| `mouse` | `true` | clicks, drags and the wheel; off leaves the mouse to the terminal |
| `agent` | (none) | the agent `:agent` starts, by its name in [Agents](/agents); none starts the first one installed |
| `mcp` | `true` | let agents read this hang through `hang mcp` (see [Agents](/agents)); off closes its socket |
| `line-number` | `absolute` | `relative` numbers the lines by their distance from the cursor's, as a count before `j` or `k` takes it (folded lines left out); the cursor's line, insert mode and other windows keep their own numbers |
| `indent-guides.render` | `false` | draw a faint `│` at each indent level in a line's leading whitespace (the theme's `indentGuide` colour); blank lines inside a block keep its guides |
| `whitespace.render` | `none` | `all` shows spaces as `·`, tabs as `→`, line breaks as `⏎` and no-break spaces as `⍽` (the theme's `whitespace` colour). Control characters are always shown as pictures, such as `␛` for escape, so a file can't control the terminal |
| `bufferline` | `never` | list the open buffers on the top row: `always`, or `multiple` when more than one is open; a click shows one |
| `statusline.left` | `mode`, `file-name`, `buffer-index`, `file-modification-indicator` | what the status line shows on its left; see [the status line](#the-status-line) |
| `statusline.center` | none | what it shows in its middle |
| `statusline.right` | `pending-keys`, `spinner`, `diagnostics`, `selections`, `file-encoding`, `position` | what it shows on its right |
| `cursorline` | `false` | give the lines with a cursor a background, in the focused window (the theme's `cursorLine` colour) |
| `auto-pairs` | `true` | typing `(`, `[`, `{` or a quote types its closer too, typing the closer steps over it, and `backspace` between the two deletes both |
| `inline-blame` | `false` | show who last changed the cursor line, when and why, after it (from git) |
| `debug.inline-values` | `true` | while the debugger is stopped, show the local variables' values on the lines above the stop that name them |
| `lsp.display-inlay-hints` | `true` | show the language server's inlay hints |
| `scrolloff` | `3` | lines kept between the cursor and the window's edge |
| `text-width` | `80` | the width `:reflow` wraps at |
| `key-timeout` | `1000` | milliseconds insert mode waits for the rest of a key sequence such as `j k`, before typing what came; `0` waits for ever |
| `rulers` | none | columns to mark with a faint line, as `[80, 120]` in the config or `:set rulers 80,120` |
| `indent-style` | from the file | the buffer's indentation: `tabs` or a number of spaces; only `:set` changes it |

An unknown option or a bad value in the config is a config error; a
mistyped option, theme, color role, command or language server name gets the nearest real one
suggested (`unknown option scrolof (did you mean scrolloff?)`).


### The status line

Each window's status line is made of elements, listed in the
`statusline.left`, `statusline.center` and `statusline.right` options:

| Element | Shows |
|---|---|
| `mode` | the mode, in the focused window |
| `file-name`, `file-base-name`, `file-absolute-path` | the buffer's path as opened, its file name, its full path |
| `buffer-index` | which of the open buffers it is, as `(2/5)` |
| `file-modification-indicator` | `[+]` when changed since saving |
| `pending-keys` | the keys typed so far of a longer sequence |
| `spinner` | that a plugin is running |
| `diagnostics` | the numbers of errors and warnings |
| `selections` | which selection is the primary one, with several |
| `primary-selection-length` | the characters in the primary selection |
| `file-encoding`, `file-line-ending`, `file-type` | the encoding (when not UTF-8), `LF`, `CRLF` or `CR`, the language |
| `position`, `position-percentage`, `total-line-numbers` | line and column, how far down, the number of lines |
| `version-control` | the git branch checked out where the file is (the short commit when none is) |

```zirric
import hang

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Options([
			"statusline.left": ["mode", "file-base-name", "file-modification-indicator"],
			"statusline.right": ["diagnostics", "file-type", "position"],
		]),
	])
}
```

`:set statusline.right diagnostics,position` changes it while you work.

## .editorconfig

hang follows the `.editorconfig` files above each file it opens:
`indent_style`, `indent_size` and `tab_width` set its indentation,
`end_of_line` its line breaks, `trim_trailing_whitespace` and
`insert_final_newline` tidy it on save, `max_line_length` adds a ruler
at that column, and `charset` says how the file is encoded.

Line breaks are line feeds (`lf`), carriage return and line feed
(`crlf`), or the classic Mac carriage returns alone (`cr`), which hang
also recognises in a file that has no line feed at all. `:line-ending`
shows them, and `:line-ending crlf` changes them; the status line names
them. New lines get the file's line break; in a file with `crlf` ones, so do
pasted text, a shell command's output, and the edits and completions
of language servers. What a coding agent writes to a file gets the
file's line breaks either way: the open buffer's, else the ones
`end_of_line` sets, else those the file has.

## Encodings

hang reads and writes `utf-8`, `utf-8-bom`, `latin1`, `utf-16le` and
`utf-16be`, and older encodings: `windows-1250`, `windows-1251`,
`windows-1252`, `iso-8859-2`, `iso-8859-15`, `koi8-r`, `macintosh`,
`shift_jis`, `euc-jp`, `euc-kr`, `gbk`, `gb18030` and `big5`. Without a
`charset` in `.editorconfig` it goes by the file's byte order mark, and
UTF-8 without one. A file is saved in the encoding it was read in; the
status line names it unless it is plain `utf-8`. `:encoding` shows it,
and `:encoding utf-8` changes it for the next write. Text the encoding
cannot hold stops the save with a message naming the character and its
line.

A file in an older encoding opens garbled, since nothing in it says
which one it is. `:reopen-encoding shift_jis` reads it again in the
encoding named (as long as it has no unsaved changes), and saves it in
that encoding too; `:reload` keeps it. hang's own names work as a
`charset` in `.editorconfig` as well.

## Themes

hang has three themes: `tokyonight` (the default), `tokyonight-day`
and `ansi`, which uses the terminal's own 16 colors. Switch with
`:theme name`, start hang with `HANG_THEME=name`, or pick one in the
config, where you can change its colors too:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Theme("tokyonight", ["blue": "#7aa2f7"])])
}
```

Colors are hex (`#7aa2f7`) or ANSI numbers (`"4"`). A theme with changed
colors is called `config` in `:theme`. `HANG_THEME` and `--theme` win
over the config's theme (see [Overriding it](/configuration#overriding-it)).

The roles you can color, with some of what they paint:

| Role | Paints |
|---|---|
| `fg`, `fgDim` | text and the current line number; dimmer text |
| `muted` | line numbers, popup borders, inlay hints |
| `subtle`, `surface` | the status line of windows without focus |
| `statusBg` | the status line |
| `selection` | selections and the lines between windows |
| `menuSelected` | the selected item of a menu |
| `cursor`, `secondary`, `onAccent` | the primary cursor, the other cursors, text on them and on mode labels |
| `blue`, `green`, `orange` | syntax; and the normal, insert and select mode labels |
| `green`, `yellow`, `red` | syntax; and added, changed and deleted lines in the gutter |
| `cyan`, `teal`, `sky`, `magenta`, `pink` | syntax (`pink` also jump labels) |
| `info`, `hint` | info and hint diagnostics |
| `cursorLine` | the lines with a cursor, with the `cursorline` option (`statusBg` unless set) |
| `whitespace` | shown whitespace, with the `whitespace.render` option (`selection` unless set) |
| `indentGuide` | indent guides, with the `indent-guides.render` option (`selection` unless set) |

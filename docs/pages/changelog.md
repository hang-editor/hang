---
title: "Changelog"
description: "What changed in each version of hang and its config API."
---

# Changelog

A version of hang is also the version of its config API: a config pins
it with `@cave.Version("vX.Y.Z")` in its `Cavefile`, and
`hang --version` says which one you have. Until 1.0, a new minor
version may change keys, commands and the API; the changes a config
needs are listed first.

## Unreleased

### Added

- hang runs in the browser: [Try it in the browser](/try) edits a
  small Zirric project with Zirric's language server and debugger
  beside it, without installing anything. `:run` runs Zirric programs
  there, `space p` pastes from the browser's clipboard, and
  [a config](/try#try-a-config) can be tried there too.
- `:config-open` creates the starter config when there is none, as
  `hang config edit` does.
- The docs have an API reference: a page for each of the modules
  `hang` and `hang.commands`, with every declaration and its
  documentation.
- `space A` picks a command the language servers offer for the
  workspace (`:lsp-workspace-command`), beside `space a` for code
  actions.

### Fixed

- A file a language server or debugger names, as `g d` opens it, is
  shown from the working folder, as any other file, rather than by its
  whole path. `:cd` keeps the folder's path as it was given, symbolic
  links left in, so the files under it keep their names.
- What an agent said just before its program ended shows in its pane,
  before the message that it stopped; it was sometimes lost.

## 0.23.0

Released 2026-12-31.

### Changes your config needs

- **Configs change only through `hang.apply`.** `hang.bind`,
  `hang.bindAll`, `hang.theme`, `hang.color`, `hang.set`,
  `hang.setAll`, `hang.serve`, `hang.settings`, `hang.autoFormat`,
  `hang.unserve` and `hang.agent` are gone: `hang.apply` takes the same
  changes as a list (`hang.Options`, `hang.Theme`, `hang.Settings`, …).
- **Commands are types.** Every built-in command is a type in the module
  `hang.commands`, its fields the command's arguments:
  `hang.Key(hang.normal, "space n", commands.BufferNext())` replaces
  `hang.Command` and `hang.execute`, and `hang.Run(command)` replaces
  `hang.Run(name)` and `hang.Execute(line)`. A misspelled command is an
  error when the config compiles.
- **Events are types:** `hang.On(hang.Opened(), …)` and `hang.Saved()`
  replace the strings `hang.opened` and `hang.saved`.
- **`hang.ClientCommand(command, run)`** carries out a language server's
  command in Zirric, in place of `hang.DebugCommand`; the new
  `hang.Debug` effect starts a debugger. `hang.defaults` is gone: the
  Rust and Zirric debug lenses work in every config.
- **Prompt labels** are plain lowercase names, as
  `@hang.Prompt("go to line")`; hang adds the `: `.
- **Zirric 0.3.0.** hang runs configs with it. A `(` or `[` at the start
  of a line now begins a new expression: a call or an index broken
  across lines moves its `(` or `[` up to the line before. A function
  declared inside another is visible only there. Zirric moved to
  [GitHub](https://github.com/zirric-lang/zirric); a standard library
  module named in full is now `github.com.zirric_lang.zirric.strings`
  (`import strings` is unaffected).
- **`:runnables` is `:rust-runnables`.**
- **`:prompt` replaces five commands.** `run-prompt`, `terminal-prompt`,
  `shell-prompt`, `agent-prompt` and `agent-prompt-selection` are gone;
  `:prompt terminal` opens the command line with `terminal ` typed, and
  their keys do the same.

### Keys

- Keys are grouped by what they do. `space a` offers the line's code
  lenses before the code actions, and `space L` is gone. `g c`, `g C`,
  `g t` and `g T` open the call and type hierarchy; jumping to the
  view's top, center and bottom moved to `z T`, `z C` and `z B`.
- The new `space x` menu runs things: `x` asks for a command, `r` runs
  it again, `s` stops it, `t` asks for a command to run in a terminal,
  `T` opens your shell in one, and `!` runs a shell command.
- `esc` in a terminal gives the keys back to hang, so
  `esc ctrl+w ctrl+w` moves to the next window; `esc esc` still
  reaches the program.
- A count can follow a menu's key: `g 10 g` goes to line 10.
- `.` repeats the last insert.

### New

- Every command a key runs can be typed after `:` under the same name,
  and keys bound in a config can give a command its keys or arguments
  up front: `commands.FindNextChar("o")`. Commands that need an
  argument ask for it when it is not given.
- Configs and plugins add commands of their own, with fields hang fills
  in: the next key, a typed line, the count, the register or the
  selection.
- `:replace` replaces in the selections.
- Shell commands (`|`, `alt+|`, `!`, `alt+!`, `$` and `:sh`) run in the
  background: hang keeps working, and `esc` stops them.
- hang comes as packages for Homebrew, Debian, Alpine and Arch; see
  [Getting started](/getting-started#install-hang).

### Fixed

- `:w` no longer overwrites a read-only file, a file changed elsewhere
  or another existing file without `!`; saving a hard link or into a
  locked folder writes the file itself.
- Files keep their CRLF line breaks through pastes, shell output,
  language servers' edits and agents' writes, and agents' writes keep a
  file's encoding.
- Searches match `\w`, `\d` and `\s` in Unicode, `*` and pickers find
  words and names with accents, and `:replace` reads `$1_new` as group
  1 followed by `_new`.
- Opening a named pipe or a device, a hanging clipboard tool, or a stuck
  plugin no longer freezes hang; a file it cannot read says so, and the
  others open.
- A language server that crashes now and then keeps being restarted, an
  agent whose program died starts again with the next prompt, and a
  debug adapter that crashes says how it ended.
- The screen never draws past the terminal's edges, and pickers stay on
  it in small windows.

### Faster

- hang starts with a config in about 40 ms, down from 140, and built-in
  commands written in Zirric run about twice as fast: `~` on a million
  characters takes 160 ms. Both come with Zirric 0.3.0.
- Large files and projects: going to the next and previous match,
  growing the selection by brackets, many cursors, pickers of hundreds
  of thousands of files, long completion and diagnostic lists, and
  moving and typing in very long lines.
- Git, previews and `:replace-all` read in the background.

## 0.22.0

Released 2026-12-30.

- **Agents:** continue an earlier session (`:agent-sessions`,
  `space i h`), change the agent's settings (`:agent-set`, `space i ,`),
  answer its questions, and see how much context it uses, what it
  cost, and its plan as it changes. Agents hang starts read hang through
  MCP.
- **Debugging Zirric** programs and tests, with the debug lenses of
  `zirric lsp`; a config can say how a lens's command debugs. Debugging
  has its own page in the docs.
- Left and right move in a picker's search.
- Control characters in text, names and messages are shown, never sent
  to the terminal.
- A pane that opens takes the focus, and language servers' notices show
  in the message line.
- Built on Zirric 0.2.2.

## 0.21.0

Released 2026-12-30.

- **Coding agents in hang** over the Agent Client Protocol: `:agent`
  opens one in a pane, twenty are built in, and `hang.Agent` adds others
  (API 0.21.0). Agents ask permission in a picker that shows the change
  as a diff; `:agent-selection` gives them what you selected; the
  `space i` menu has the keys, with the agent's modes (`space i m`) and
  slash commands (`space i /`).
- `hang config health` lists what is installed and what is missing.
- Flags and environment variables override the config, and a mode name
  close to one of hang's is a config error.
- Language server commands, such as running tests, say when and how
  they finished.

## 0.20.0

Released 2026-12-30.

- `hang.apply` changes a config with one list of changes.
- `hang.unserve` fails for a name no server has.
- `go install` needs no `GOPRIVATE` any more.

## 0.19.0

Released 2026-12-30. The first release: modal editing with multiple
cursors, language servers, pickers, git, terminals, debugging, sessions
and a config written in Zirric, as the [home page](/) describes.

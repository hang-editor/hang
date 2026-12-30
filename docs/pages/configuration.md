---
title: "The config project"
description: "Where hang's configuration lives, what it looks like, and how to change language servers."
---

# The config project

hang's configuration is a [Zirric](https://zirric.knabel.dev) project
in `~/.config/hang` (or `$XDG_CONFIG_HOME/hang`). It is code, not a list
of settings: you can name things, loop, write functions and test them
with `zirric test`.

## Create it

```bash
hang config init
```

This writes two files and refuses to overwrite an existing config.

- `Cavefile` names the project and depends on the `hang` API, so that
  `zirric test`, `zirric fmt` and the Zirric language server understand
  your config. hang itself compiles the config with its own copy of the
  API. Those tools fetch the API from hang's repository,
  `@cave.Git("https://github.com/hang-editor/hang")`.
- `config.zirr` is the config.

## Edit it

```bash
hang config edit
```

opens `config.zirr` with the config folder as the working folder, so
`space f`, global search and the Zirric language server see the whole
project. It creates the config first if there is none. Inside hang,
`:config-open` opens it and `:config-reload` applies your changes.

## Check what is installed

```bash
hang config health
```

lists what hang uses and whether it is installed: whether the config
loads, the clipboard tool, git, the shell, then every language server
and debugger, installed ones first, with where each was found or what
is missing. Debuggers that are a package of an interpreter, such as
debugpy, are checked by running that check, and the line says how to
install them.

```bash
hang config health go
```

lists only what serves one language, by its id (`go`, `python`), an
extension (`.py`) or a file name (`Cavefile`), with each server's
command, root markers and whether it formats on write. Servers for every
file, such as Copilot, count unless they leave the language out. It
uses your config and the overrides below, so `hang --unserve copilot
config health` shows Copilot gone.

## `configure`

hang calls `configure` when it starts and on `:config-reload`. It gets
hang's defaults and returns the config to use:

```zirric
mod user.config

import hang
import strings

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Theme("tokyonight", [:]),
		hang.Options(["scrolloff": 5, "soft-wrap.enable": false]),
		hang.Command(hang.normal, "space n", "goto_next_buffer"),
		hang.execute(hang.normal, "space v", "commit"),
		hang.Binding(hang.normal, "space u", "Uppercase selections", upper),
	])
}

// Turns every selection to upper case.
fn upper(ctx: hang.Context) -> [hang.Effect] {
	return hang.replaceEach(ctx, strings.toUpper)
}
```

`hang.apply` makes the changes listed, in order; later ones win for the
same keys, server or option. A change is one of these:

| Change | What it does |
|---|---|
| `hang.Theme(name, [role: color, …])` | start from a built-in theme (`""` keeps it) and change colors of its roles |
| `hang.Options([name: value, …])` | set options |
| `hang.Command(…)`, `hang.execute(…)`, `hang.Binding(…)`, `hang.Unbind(…)` | bind keys, or unbind them |
| `hang.On(event, run)` | run a function when a file is opened or saved |
| `hang.Settings(server, [name: value, …])` | change a language server's settings |
| `hang.AutoFormat(server, enabled)` | format before writing with a language server, or not |
| a `hang.server(…)`, `hang.global(…)` or `hang.LanguageServer(…)` | add a language server, or replace one of the same name |
| `hang.Unserve(server)` | remove a language server; a name hang does not know is an error |
| `hang.debugger(…)`, `hang.Debugger(…)`, `hang.DebugTests(…)`, `hang.DebugCommand(…)` | add a debugger, change how one runs tests, or debug with a lens command |
| `hang.Agent(name, command)` | add a coding agent, or replace one of the same name (see [Agents](/agents)) |

A config is a value of `hang.Config`, and each change has a helper that
returns a changed copy, for configs that compute their way there:

| Helper | What it does |
|---|---|
| `hang.theme(config, name)` | start from a built-in theme |
| `hang.color(config, role, color)` | change one color of the theme |
| `hang.set(config, name, value)` | set an option |
| `hang.setAll(config, [name: value, …])` | set several options |
| `hang.bind(config, binding)` | add a key binding |
| `hang.bindAll(config, [binding, …])` | add several, in order |
| `hang.serve(config, server)` | add a language server, or replace one of the same name |
| `hang.unserve(config, name)` | remove a language server; a name hang does not know is an error |
| `hang.bind(config, hang.debugger(…))` | add a debugger, or replace one of the same name |
| `hang.agent(config, agent)` | add a coding agent, or replace one of the same name |

See [Options and themes](/options-and-themes),
[Key bindings](/bindings) and [Plugins](/plugins).

## Overriding it

For one run, or one shell, flags and environment variables change what
the config sets, without editing it. They apply after the config, also
after `:config-reload`, so they win over it; flags win over the
environment.

| Flag | Environment | What it does |
|---|---|---|
| `--set name=value` | `HANG_SET="name=value name=value"` | set an option, as `:set` does |
| `--unserve name` | `HANG_UNSERVE="name,name"` | do not run a language server |
| `--theme name` | `HANG_THEME=name` | use a built-in theme |

Repeat a flag for more; `--unserve` also takes names separated by
commas. To edit without GitHub Copilot, or with fewer distractions:

```bash
hang --unserve copilot main.go
hang --set soft-wrap.enable=false --set rulers=80,120 notes.md
HANG_UNSERVE=copilot hang .
```

A mistake, such as an option or server that does not exist, is
reported as a mistake in the config is, with a suggestion.

## Language servers

`config.servers` holds the built-in servers. Change their settings with
`hang.Settings`, turn formatting before writing on or off with
`hang.AutoFormat`, add a server by listing it, and drop one with
`hang.Unserve`:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Settings("gopls", ["staticcheck": true]),
		hang.AutoFormat("rust-analyzer", false),
		hang.server("lua-language-server", ["lua-language-server"], [".lua": "lua"]),
		hang.Unserve("clangd"),
	])
}
```

`hang.server` takes the name, the command and the files a server is
for, each with its language id. It treats the folder holding `.git` as
the workspace root, does not format before writing, and sends no
settings. For other root markers, build the whole server:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.serve(config, hang.LanguageServer(
		"lua-language-server",      // name
		["lua-language-server"],    // command
		[".lua": "lua"],            // files and their language ids
		[".luarc.json", ".git"],    // root markers
		true,                       // format before writing
		["Lua.hint.enable": true],  // settings
	))
}
```

### Servers for every file

Some servers are for every language: spell checkers, typst's for
documents in any file, GitHub Copilot. `hang.global` serves every file
except those you name, so you do not list each language:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.global("harper", ["harper-ls", "--stdio"], [".lock", "go.sum"]),
		hang.global("typst", ["tinymist"], [".lock"]),
	])
}
```

A server for every file comes after the servers of a file's language,
so they answer hover, definitions and the like, and it gets the
language id they would send (or a common one for the extension). In
`files`, `"*"` is every other file and `"!.env"` leaves `.env` files
out, if you build the server yourself.

GitHub Copilot's language server is built in, like the others, for
every file but `.env` and `.envrc` files: once you install it
(`npm install -g @github/copilot-language-server`), hang uses it. Its
suggestions appear in the completion menu with the others, labelled
`copilot`. It sends your code to GitHub; to keep hang from using it
though it is installed, list `hang.Unserve("copilot")`, or for one run
start hang with `--unserve copilot`.

To sign in, run `:copilot-sign-in` with a file open. hang copies a code
to the clipboard and asks whether to open GitHub, where you paste it;
the status line says when you are signed in. Until then, and whenever
Copilot has a problem, the status line says so. `:copilot-sign-out`
signs out.

Naming a server that does not exist in `hang.Settings`,
`hang.AutoFormat` or `hang.Unserve` (or their helpers) is a config
error, with a suggestion when the name is close to one. The built-in servers' names are in
the first column of the table on [Language servers](/language-servers).

`settings` are sent when the server starts and whenever it asks for
them. On `:config-reload`, running servers whose settings changed get
the new ones; other changes apply to servers started afterwards
(`:lsp-restart`).

## Debuggers

hang has Delve (`dlv`), debugpy, `zirric dap`, `lldb-dap` and js-debug built in (see
[Debugging](/editing#debugging)). A debugger is a program speaking the
Debug Adapter Protocol; add one with `hang.debugger`, bound like a key:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.bind(config, hang.debugger(
		"debugpy",                                // name
		["python3", "-m", "debugpy.adapter"],     // command
		[".py"],                                  // the files it debugs
		["program": "{file}", "console": "internalConsole"], // launch arguments
	))
}
```

The launch arguments are the debugger's own: its documentation lists
them. In strings, `{file}` is the program's path, the file shown unless
`:debug-start` names another, and `{dir}` its folder.

`hang.debugger` makes a debugger that speaks on its standard input and
output and debugs the file shown. For one that listens on a port, or
one that needs a built program, build the whole `hang.Debugger`:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.bind(config, hang.Debugger(
		"dlv",                            // replaces the built-in one
		["dlv", "dap", "--log"],          // command
		[".go"],                          // the files it debugs
		["mode": "debug", "program": "{dir}"], // launch arguments
		"-l 127.0.0.1:{}",                // listen on a port: {} is a free one
		false,                            // true: :debug-start names a built program
	))
}
```

`:debug-test` (`space G T`) debugs one test with the launch arguments
`hang.DebugTests` gives a debugger, `{test}` being the test's name. The
built-in Delve has them; for others, add them:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	const pytest = ["module": "pytest", "args": ["{file}", "-k", "{test}"]]
	return hang.bindAll(config, [
		hang.debugger("debugpy", ["python3", "-m", "debugpy.adapter"], [".py"], ["program": "{file}"]),
		hang.DebugTests("debugpy", pytest),
	])
}
```

Language servers offer lenses and code actions whose command debugs,
such as `zirric lsp`'s "⚙ Debug tests" (`zirric.debugTest`) or
rust-analyzer's "Debug" (`rust-analyzer.debugSingle`). hang carries
those two out itself; `hang.DebugCommand` adds others, or replaces how
hang carries out one of them: it names the command, the debugger, and a
function that makes the launch arguments from the command's arguments.
A `"cwd"` among them is also the folder the debugger runs in.

```zirric
fn configure(config: hang.Config) -> hang.Config {
	// zirric.debugTest's argument is ["test": name, "cwd": folder].
	return hang.bind(config, hang.DebugCommand("zirric.debugTest", "zirric", fn(args) {
		const arg = args[0]
		return ["test": arg["test"], "cwd": arg["cwd"], "stopOnEntry": true]
	}))
}
```

## When the config is wrong

hang still starts, with its defaults, and says what went wrong in the
status line. `:config-error` shows the whole message, `:config-open`
opens the config, and `:config-reload` tries again.

::: callout tip "Test your config"
`zirric test` in the config folder runs the tests next to your config,
such as a test that `upper` turns `"ab"` into `"AB"`.
:::

---
title: "Debugging"
description: "Debugging programs and tests in hang over the Debug Adapter Protocol: breakpoints, stepping, variables, watches, and adding debuggers."
---

# Debugging

hang drives debug adapters, the programs that speak the Debug Adapter
Protocol. A debugger is chosen by the kind of the file shown.

## Built-in debuggers

These are built in and used when installed:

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
- **Zirric:** [`zirric dap`](https://zirric.knabel.dev/tooling/debugger) (Zirric 0.2.2 or later) runs the shown file;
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

[Add other debuggers, or change these](#adding-debuggers) in the config.

## Starting and stepping

The keys are under `space G`:

| Keys | What they do |
|---|---|
| `space G l` | start debugging the shown file (`:debug-start [program]`) |
| `space G T` | debug the test function around the cursor (`:debug-test Name` names one), with Delve for Go, pytest for Python and `zirric dap` for Zirric; needs the language server's symbols to find the test |
| `space G c` | continue to the next breakpoint |
| `space G n`, `i`, `o` | step to the next line, into a call, out of the function |
| `space G h` | pause the running program |
| `space G t` | end the session |
| `space G r` | debug the last program again from the start (`:debug-restart`) |
| `space G v` | the variables where it stopped, as a tree: `right` or `enter` opens a structured value |
| `space G f` | the stack: choosing a frame shows its line, and `space G v` then lists its variables |
| `space G s` | the threads: choosing one shows where it is, and the steps, continue and `space G f` then act on it |
| `space G e` | evaluate the selected text in that frame (`:debug-eval [expression]`) |

Where the program stops, hang opens the file at that line and marks it
`▶`. What the program prints shows in a `[debug]` pane, as does what the
debugger says when it cannot start. Quitting hang ends the session and
the program.

Some language servers offer lenses that debug: rust-analyzer's "Debug"
builds a test or program with cargo and debugs it, and `zirric lsp`'s
"⚙ Debug test" and "⚙ Debug tests" debug one test or a whole test
module (see [Language servers](/language-servers)).

## Breakpoints

| Keys | What they do |
|---|---|
| `space G b` | set or remove a breakpoint on each cursor's line, marked `◉` |
| `space G B` | the breakpoints of the open files, with their conditions, messages and hit counts: choosing one goes to its line |
| `space G ctrl+c` | give the line's breakpoint a condition (`:debug-condition [condition]`), marked `◆` |
| `space G ctrl+l` | make it log a message instead of stopping (`:debug-log [message]`), marked `▲` |

A condition is an expression in the program's language, such as
`i > 10`; a log message may hold expressions in braces, such as
`i is {i}`, which the debugger fills in. `:debug-hits 3` makes the
breakpoint stop only the third time it is reached, `:debug-hits >= 3`
from the third time on (debuggers differ in what they accept here).
Without an argument, each command takes its setting away.

Breakpoints set while debugging take effect at once. One where the
program will not stop is marked `◌`, and the `[debug]` pane says why:
the debugger could not set it, or set it on another line (debugpy moves
one on an empty line or a comment). Breakpoints, with their conditions
and messages, are remembered with the file: they are back when you open
it again.

## Values, watches and exceptions

Stopped, the lines above the stop show the values of the local
variables they name, after their text, as `line = 3`: up to 30 lines
up, without names in comments and strings. `:toggle debug.inline-values`
turns this off.

`:debug-watch expression` watches an expression: at every stop, hang
evaluates it in the frame shown and lists it with its value in a
`[watches]` pane; `:debug-unwatch expression` stops that, and
`:debug-unwatch` alone forgets every watch.

`:debug-exceptions` says which exceptions the program stops at, by the
debugger's own names for them (such as `raised` and `uncaught`);
`:debug-exceptions raised`, `all` or `none` changes that, for later
sessions too. Until you choose, the debugger's defaults apply. Stopped
at an exception, hang says which, as `stopped (exception) in main at
line 12: ValueError: bad input`.

## Programs in a terminal, and child sessions

Some debuggers run the program in a terminal of the editor, so it can
read what you type (for debugpy, `"console": "integratedTerminal"` in
its launch settings). hang opens such a program in a terminal split
below, as `:terminal` does: it takes the keys, and `esc` gives them
back. The terminal stays when the session ends, to read what the
program printed.

Some debuggers, js-debug among them, run each program in a child
session they ask hang to start. hang starts it in the same debugger
and shows its stops; the debug keys act on the session that stopped
last, and `:debug-stop` ends them all. A breakpoint that is still not
set a moment after the start is said in the `[debug]` pane.

## Adding debuggers

A debugger is a program speaking the Debug Adapter Protocol; add one in
the config with `hang.debugger`, bound like a key. One of the same name
replaces a built-in one.

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.debugger(
		"debugpy",                                // name
		["python3", "-m", "debugpy.adapter"],     // command
		[".py"],                                  // the files it debugs
		["program": "{file}", "console": "internalConsole"], // launch arguments
	)])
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
	return hang.apply(config, [hang.Debugger(
		"dlv",                            // replaces the built-in one
		["dlv", "dap", "--log"],          // command
		[".go"],                          // the files it debugs
		["mode": "debug", "program": "{dir}"], // launch arguments
		"-l 127.0.0.1:{}",                // listen on a port: {} is a free one
		false,                            // true: :debug-start names a built program
	)])
}
```

`:debug-test` (`space G T`) debugs one test with the launch arguments
`hang.DebugTests` gives a debugger, `{test}` being the test's name. The
built-in Delve has them; for others, add them:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	const pytest = ["module": "pytest", "args": ["{file}", "-k", "{test}"]]
	return hang.apply(config, [
		hang.debugger("debugpy", ["python3", "-m", "debugpy.adapter"], [".py"], ["program": "{file}"]),
		hang.DebugTests("debugpy", pytest),
	])
}
```

## Commands of language servers

Language servers offer lenses and code actions whose command debugs,
such as `zirric lsp`'s "⚙ Debug tests" (`zirric.debugTest`) or
rust-analyzer's "Debug" (`rust-analyzer.debugSingle`). hang carries
those two out, in Zirric (`hang.builtins`), with or without a config.
`hang.ClientCommand` carries out others, or replaces
how one is carried out: it names the command and a
function that gets the context and the command's arguments, and
answers with effects, as a key binding does. `hang.Debug` starts the
debugger of a name, or the shown file's for `""`, with the launch
arguments given in place of its own; a `"cwd"` among them is also the
folder the debugger runs in. To build first, answer with a
`hang.SpawnInDir` (a `hang.Spawn` in a folder, with environment variables)
whose `done` answers with `hang.Debug`, as the rust-analyzer handler
does in `hang.zirr`.

hang tells language servers it carries out the command, since some
offer a lens only then; a server started before the config changed
learns it when `:lsp-restart` starts it again.

```zirric
fn configure(config: hang.Config) -> hang.Config {
	// zirric.debugTest's argument is ["test": name, "cwd": folder].
	return hang.apply(config, [hang.ClientCommand("zirric.debugTest", fn(ctx, args) {
		const arg = args[0]
		return [hang.Debug("zirric", ["test": arg["test"], "cwd": arg["cwd"], "stopOnEntry": true])]
	})])
}
```

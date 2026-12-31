---
title: hang
description: The configuration and plugin API of the hang editor.
---

# Module `hang`

```zirric
import hang
```

|            |                                                                        |
| ---------- | ---------------------------------------------------------------------- |
| **Module** | `hang`                                                                 |
| **Source** | [`hang.zirr`](https://github.com/hang-editor/hang/blob/main/hang.zirr) |

A config project imports `hang` and changes a [`Config`](#config): its [`Options`](#options) and [`Theme`](#theme), its key bindings, language servers, debuggers and agents. A [`Binding`](#binding) gets a [`Context`](#context) and returns a list of [`Effect`](#effect)s, which hang performs in order; plugins are Zirric code built the same way.

The guides are [The config project](/configuration), [Options and themes](/options-and-themes), [Key bindings](/bindings) and [Plugins](/plugins).

## Dependencies

- `arrays`
- `json`
- `math`
- `strings`

---

## Contents

- **Unions** — [`AnyChoice`](#anychoice), [`Bind`](#bind), [`Effect`](#effect), [`Event`](#event), [`Setup`](#setup)
- **Data** — [`Agent`](#agent), [`AutoFormat`](#autoformat), [`Binding`](#binding), [`Branch`](#branch), [`Change`](#change), [`Choice`](#choice), [`ClientCommand`](#clientcommand), [`Commands`](#commands), [`Config`](#config), [`Context`](#context), [`Debug`](#debug), [`DebugTests`](#debugtests), [`Debugger`](#debugger-data), [`Edit`](#edit), [`Enter`](#enter), [`Key`](#key), [`LanguageServer`](#languageserver), [`Line`](#line), [`Notify`](#notify), [`On`](#on), [`Opened`](#opened), [`Options`](#options), [`Output`](#output), [`Panel`](#panel), [`Pick`](#pick), [`Piece`](#piece), [`Request`](#request), [`Response`](#response), [`Run`](#run), [`Saved`](#saved), [`Select`](#select-data), [`Settings`](#settings), [`Span`](#span), [`Spawn`](#spawn), [`SpawnInDir`](#spawnindir), [`StyledPanel`](#styledpanel), [`Theme`](#theme), [`Unbind`](#unbind), [`Unserve`](#unserve)
- **Attributes** — [`Command`](#command), [`Count`](#count), [`NextKey`](#nextkey), [`Prompt`](#prompt), [`Register`](#register), [`RunEffects`](#runeffects), [`Selection`](#selection)
- **Functions** — [`apply`](#apply), [`choose`](#choose), [`copilot`](#copilot), [`debugger`](#debugger-fn), [`end`](#end), [`global`](#global), [`nothing`](#nothing), [`replaceEach`](#replaceeach), [`server`](#server), [`start`](#start)
- **Constants** — [`builtinCommands`](#builtincommands), [`builtins`](#builtins), [`insert`](#insert), [`normal`](#normal), [`select`](#select-const), [`version`](#version)

---

## Unions

### `AnyChoice` {#anychoice}

<small>`hang.zirr:192`</small>

```zirric
union AnyChoice {
	Choice
	Branch
}
```

What a Pick lists: Choices and Branches.

#### Cases

| Case     | Interpretation                                                                                                                                                                                                                                                                                            |
| -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Choice` | An entry of a Pick: what it shows, how deep it sits in a tree (0 for a list), and what choosing it does.                                                                                                                                                                                                  |
| `Branch` | An entry of a Pick, as a Choice, whose children are not known up front: opening it (right) calls children, once, for the Choices or Branches below it, so a plugin can show a tree too large or slow to build at once, as a folder's files. Their depths are ignored: they go one level below the branch. |

---

### `Bind` {#bind}

<small>`hang.zirr:199`</small>

```zirric
union Bind {
	Binding
	Key
	Unbind
	On
	Debugger
	DebugTests
	ClientCommand
	Commands
}
```

What keys do. A config lists its bindings in Config, along with the
hooks (On) and debuggers (Debugger) it adds.

#### Cases

| Case            | Interpretation                                                                                                                                                                                                                                                                                                                                                       |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Binding`       | Runs a Zirric function when the keys are pressed.                                                                                                                                                                                                                                                                                                                    |
| `Key`           | Binds keys to a command, as hang.Key(hang.normal, "space n", commands.BufferNext()). Pressing them never calls into Zirric.                                                                                                                                                                                                                                          |
| `Unbind`        | Removes what keys are bound to.                                                                                                                                                                                                                                                                                                                                      |
| `On`            | Runs a Zirric function when something happens to a file, as hang.On(hang.Saved(), run). Its effects apply to that file's buffer.                                                                                                                                                                                                                                     |
| `Debugger`      | A debugger: a program speaking the Debug Adapter Protocol, which :debug-start (space G l) starts for the files it debugs. One of the same name replaces it, a built-in one ("dlv", "lldb-dap") too.                                                                                                                                                                  |
| `DebugTests`    | How a debugger runs one test, for :debug-test (space G T): the launch request's arguments, with {test} the test's name besides {file} and {dir}, such as ["mode": "test", "program": "{dir}", "args": ["-test.run", "^{test}$"]] for Delve. It applies to the debugger of that name, a built-in one too.                                                             |
| `ClientCommand` | Carries out a command of lenses and code actions instead of asking the language server, such as zirric lsp's "zirric.debugTest": run gets the context and the command's arguments, and its effects apply, as a Binding's do. hang tells servers it carries out the command, as some offer a lens only then. It replaces how hang carries out a command of that name. |
| `Commands`      | Adds commands of your own, as hang.Commands([Surround]): types marked with @Command(name) and @RunEffects(run). : runs them by name with their fields as the arguments, the last taking the rest of the line; the palette lists them with the comment above the type as their help. A name hang already has is an error.                                             |

---

### `Effect` {#effect}

<small>`hang.zirr:71`</small>

```zirric
union Effect {
	Edit
	Select
	Notify
	Run
	Panel
	StyledPanel
	Enter
	Pick
	Debug
	Spawn
	SpawnInDir
	Request
}
```

What a command asks hang to do. A command returns a list of effects, which
hang performs in order.

#### Cases

| Case          | Interpretation                                                                                                                                                                                                                                                                                                   |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Edit`        | Replaces parts of the document. Selections move along.                                                                                                                                                                                                                                                           |
| `Select`      | Replaces the selections; the first span is the primary one.                                                                                                                                                                                                                                                      |
| `Notify`      | Shows a message in the status line.                                                                                                                                                                                                                                                                              |
| `Run`         | Runs a command, as hang.Run(commands.MoveNextWordStart()) or hang.Run(commands.Terminal("lazygit")).                                                                                                                                                                                                             |
| `Panel`       | Shows text in a read-only pane below the focused window, titled [title]; showing a title again replaces its text.                                                                                                                                                                                                |
| `StyledPanel` | Shows lines in a pane as Panel shows text, each in colors, and enter on a line runs its function in the window the pane was opened from, as choosing in a Pick does.                                                                                                                                             |
| `Enter`       | Enters a mode: a built-in one, or a plugin's, made by binding keys in it. esc leaves a plugin's mode.                                                                                                                                                                                                            |
| `Pick`        | Opens a picker of choices; choosing one runs its function. Choices with a depth above 0 make a tree: each follows its parent, one level deeper, and shows once the parent is opened. Choices may also be Branches, whose children are asked for when they are opened.                                            |
| `Debug`       | Starts debugging with the debugger of that name, a built-in one too, or with the shown file's debugger for "": launch are the launch request's arguments, in place of the debugger's own; in strings, {file} is the shown file and {dir} its folder. A "cwd" among them is also the folder the debugger runs in. |
| `Spawn`       | Runs a program, as ["sort", "-u"], in the workspace's folder without holding up the editor, with input on its standard input. When it ends, done gets the context then and what it printed.                                                                                                                      |
| `SpawnInDir`  | Runs a program as Spawn does, in the folder dir ("" for the workspace's) with env's variables added to hang's, such as ["RUST_BACKTRACE": "1"].                                                                                                                                                                  |
| `Request`     | Sends an HTTP request, as hang.Request("GET", url, [:], "", done), without holding up the editor. When the answer comes, done gets the context then and the response.                                                                                                                                            |

---

### `Event` {#event}

<small>`hang.zirr:284`</small>

```zirric
union Event {
	Opened
	Saved
}
```

What hang.On reacts to.

#### Cases

| Case     | Interpretation                   |
| -------- | -------------------------------- |
| `Opened` | A file shown for the first time. |
| `Saved`  | A file written.                  |

---

### `Setup` {#setup}

<small>`hang.zirr:492`</small>

```zirric
union Setup {
	Bind
	Theme
	LanguageServer
	Agent
	Settings
	AutoFormat
	Unserve
	Options
}
```

One change to a config, for hang.apply: a binding, hook or debugger
(Bind), a theme, a language server, or one of the changes below.

#### Cases

| Case             | Interpretation                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Bind`           | What keys do. A config lists its bindings in Config, along with the hooks (On) and debuggers (Debugger) it adds.                                                                                                                                                                                                                                                                                                                                                                               |
| `Theme`          | The colors: a built-in theme ("tokyonight", "tokyonight-day" or "ansi"; "" for the default) and colors of its roles to change, such as ["blue": "#0000ff", "comment": "8"], as hex colors or ANSI numbers. The roles are fg, fgDim, muted, subtle, surface, statusBg, selection, menuSelected, cursor, secondary, onAccent, blue, cyan, teal, sky, green, orange, yellow, red, magenta, pink, info, hint, cursorLine (statusBg unless set), indentGuide and whitespace (selection unless set). |
| `LanguageServer` | A language server hang starts for the files it serves, once for each workspace root.                                                                                                                                                                                                                                                                                                                                                                                                           |
| `Agent`          | A coding agent :agent runs, speaking the Agent Client Protocol.                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `Settings`       | Merges settings into those of the language server of a name.                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `AutoFormat`     | Turns formatting before writing on or off for the language server of a name.                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `Unserve`        | Removes the language server of a name.                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `Options`        | Sets options by their :set names, as ["scrolloff": 5].                                                                                                                                                                                                                                                                                                                                                                                                                                         |

---

## Data

### `Agent` {#agent}

<small>`hang.zirr:315`</small>

```zirric
data Agent {
	name: String
	command: [String]
}
```

A coding agent :agent runs, speaking the Agent Client Protocol.

#### Fields

| Field     | Description                                                                  |
| --------- | ---------------------------------------------------------------------------- |
| `name`    | The name, for the agent option and :agent-pick. Agents are replaced by name. |
| `command` | The program and its arguments, such as ["opencode", "acp"].                  |

---

### `AutoFormat` {#autoformat}

<small>`hang.zirr:509`</small>

```zirric
data AutoFormat {
	server: String
	enabled: Bool
}
```

Turns formatting before writing on or off for the language server
of a name.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `server`  |             |
| `enabled` |             |

---

### `Binding` {#binding}

<small>`hang.zirr:201`</small>

```zirric
data Binding {
	mode: String
	keys: String
	help: String
	run: fn(Context) -> [Effect]
}
```

Runs a Zirric function when the keys are pressed.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `mode` |             |
| `keys` |             |
| `help` |             |
| `run`  |             |

---

### `Branch` {#branch}

<small>`hang.zirr:162`</small>

```zirric
data Branch {
	label: String
	depth: Int
	run: fn(Context) -> [Effect]
	children: fn(Context) -> [AnyChoice]
}
```

An entry of a Pick, as a Choice, whose children are not known up front:
opening it (right) calls children, once, for the Choices or Branches
below it, so a plugin can show a tree too large or slow to build at
once, as a folder's files. Their depths are ignored: they go one
level below the branch.

#### Fields

| Field      | Description |
| ---------- | ----------- |
| `label`    |             |
| `depth`    |             |
| `run`      |             |
| `children` |             |

---

### `Change` {#change}

<small>`hang.zirr:63`</small>

```zirric
data Change {
	from: Int
	to: Int
	text: String
}
```

One replacement in the document. Offsets refer to the text before the
edit; all changes of one Edit apply together.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `from` |             |
| `to`   |             |
| `text` |             |

---

### `Choice` {#choice}

<small>`hang.zirr:151`</small>

```zirric
data Choice {
	label: String
	depth: Int
	run: fn(Context) -> [Effect]
}
```

An entry of a Pick: what it shows, how deep it sits in a tree (0 for
a list), and what choosing it does.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `label` |             |
| `depth` |             |
| `run`   |             |

---

### `ClientCommand` {#clientcommand}

<small>`hang.zirr:262`</small>

```zirric
data ClientCommand {
	command: String
	run: fn(Context, [Any]) -> [Effect]
}
```

Carries out a command of lenses and code actions instead of asking
the language server, such as zirric lsp's "zirric.debugTest": run
gets the context and the command's arguments, and its effects
apply, as a Binding's do. hang tells servers it carries out the
command, as some offer a lens only then. It replaces how hang
carries out a command of that name.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |
| `run`     |             |

---

### `Commands` {#commands}

<small>`hang.zirr:271`</small>

```zirric
data Commands {
	types: [Any]
}
```

Adds commands of your own, as hang.Commands([Surround]): types
marked with @Command(name) and @RunEffects(run). : runs them by
name with their fields as the arguments, the last taking the rest
of the line; the palette lists them with the comment above the
type as their help. A name hang already has is an error.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `types` |             |

---

### `Config` {#config}

<small>`hang.zirr:339`</small>

```zirric
data Config {
	bindings: [Bind]
	servers: [LanguageServer]
	theme: Theme
	options: Dict
	agents: [Agent]
}
```

The whole configuration. hang passes the defaults to `configure` and uses
what it returns: the built-in bindings are not listed, the built-in
language servers are, and can be changed in place.

#### Fields

| Field      | Description                                                                                                                                                                                             |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `bindings` |                                                                                                                                                                                                         |
| `servers`  |                                                                                                                                                                                                         |
| `theme`    |                                                                                                                                                                                                         |
| `options`  | Settings by their :set names, such as ["soft-wrap.enable": true, "scrolloff": 5]: soft-wrap.enable, cursor-blink, mouse, inline-blame, lsp.display-inlay-hints, scrolloff, text-width and indent-style. |
| `agents`   | The coding agents :agent can start, the built-in ones first; :agent starts the agent option's, else the first one installed.                                                                            |

---

### `Context` {#context}

<small>`hang.zirr:42`</small>

```zirric
data Context {
	selections: fn() -> [Span]
	text: fn(Span) -> String
	mode: String
	count: Int
	register: String
	path: String
	primary: Int
	hasCount: Bool
}
```

What a command may read when it runs. hang fills in the functions; a test
passes its own.

#### Fields

| Field        | Description                                          |
| ------------ | ---------------------------------------------------- |
| `selections` | The selected spans, in document order.               |
| `text`       | The text a span covers.                              |
| `mode`       | The active mode, such as hang.normal or hang.insert. |
| `count`      | The count typed before the keys, or 1.               |
| `register`   | The register chosen with `"`, or "" for the default. |
| `path`       | The file being edited, or "" for a scratch buffer.   |
| `primary`    | The index of the primary selection in selections().  |
| `hasCount`   | Whether a count was typed; count is 1 when not.      |

---

### `Debug` {#debug}

<small>`hang.zirr:101`</small>

```zirric
data Debug {
	debugger: String
	launch: Dict
}
```

Starts debugging with the debugger of that name, a built-in one
too, or with the shown file's debugger for "": launch are the
launch request's arguments, in place of the debugger's own; in
strings, {file} is the shown file and {dir} its folder. A "cwd"
among them is also the folder the debugger runs in.

#### Fields

| Field      | Description |
| ---------- | ----------- |
| `debugger` |             |
| `launch`   |             |

---

### `DebugTests` {#debugtests}

<small>`hang.zirr:252`</small>

```zirric
data DebugTests {
	debugger: String
	launch: Dict
}
```

How a debugger runs one test, for :debug-test (space G T): the
launch request's arguments, with {test} the test's name besides
{file} and {dir}, such as ["mode": "test", "program": "{dir}",
"args": ["-test.run", "^{test}$"]] for Delve. It applies to the
debugger of that name, a built-in one too.

#### Fields

| Field      | Description |
| ---------- | ----------- |
| `debugger` |             |
| `launch`   |             |

---

### `Debugger` {#debugger-data}

<small>`hang.zirr:229`</small>

```zirric
data Debugger {
	name: String
	command: [String]
	files: [String]
	launch: Dict
	portArg: String
	builtProgram: Bool
}
```

A debugger: a program speaking the Debug Adapter Protocol, which
:debug-start (space G l) starts for the files it debugs. One of the
same name replaces it, a built-in one ("dlv", "lldb-dap") too.

#### Fields

| Field          | Description                                                                                                                                                                            |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`         |                                                                                                                                                                                        |
| `command`      | The program and its arguments, such as ["dlv", "dap"].                                                                                                                                 |
| `files`        | The extensions of the files it debugs, such as [".go"].                                                                                                                                |
| `launch`       | The launch request's arguments, which each debugger defines, such as ["program": "{file}"]. In strings, {file} is the program's path and {dir} its folder.                             |
| `portArg`      | For a debugger that listens on a port rather than speaking on its standard input and output: arguments added to command, {} standing for the port, such as "-l 127.0.0.1:{}". Else "". |
| `builtProgram` | True when it debugs a built program that :debug-start must name, not the source file shown.                                                                                            |

---

### `Edit` {#edit}

<small>`hang.zirr:73`</small>

```zirric
data Edit {
	changes: [Change]
}
```

Replaces parts of the document. Selections move along.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `changes` |             |

---

### `Enter` {#enter}

<small>`hang.zirr:90`</small>

```zirric
data Enter {
	mode: String
}
```

Enters a mode: a built-in one, or a plugin's, made by binding keys
in it. esc leaves a plugin's mode.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `mode` |             |

---

### `Key` {#key}

<small>`hang.zirr:209`</small>

```zirric
data Key {
	mode: String
	keys: String
	command: @Command
}
```

Binds keys to a command, as hang.Key(hang.normal, "space n",
commands.BufferNext()). Pressing them never calls into Zirric.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `mode`    |             |
| `keys`    |             |
| `command` |             |

---

### `LanguageServer` {#languageserver}

<small>`hang.zirr:293`</small>

```zirric
data LanguageServer {
	name: String
	command: [String]
	files: Dict
	rootMarkers: [String]
	autoFormat: Bool
	settings: Dict
}
```

A language server hang starts for the files it serves, once for each
workspace root.

#### Fields

| Field         | Description                                                                                                                                                                                                                                           |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`        | The name, shown by :lsp-info. Servers are replaced by name.                                                                                                                                                                                           |
| `command`     | The program and its arguments, such as ["gopls"].                                                                                                                                                                                                     |
| `files`       | File extensions (".go") or file names ("go.mod"), each with the language id sent to the server: [".go": "go"]. "*" stands for every other file and "!.env" or "!name" leaves files out, as global writes them; an empty id is detected from the file. |
| `rootMarkers` | Files whose folder is the workspace root, nearest first, such as ["go.mod", ".git"].                                                                                                                                                                  |
| `autoFormat`  | Formats documents with the server before writing them.                                                                                                                                                                                                |
| `settings`    | Settings sent when the server starts and whenever it asks for its configuration. Values are strings, numbers, booleans, lists and dicts with string keys.                                                                                             |

---

### `Line` {#line}

<small>`hang.zirr:171`</small>

```zirric
data Line {
	pieces: [Piece]
	run: fn(Context) -> [Effect]
}
```

A line of a StyledPanel: its pieces, one after another, and what enter
on it does (hang.nothing for nothing).

#### Fields

| Field    | Description |
| -------- | ----------- |
| `pieces` |             |
| `run`    |             |

---

### `Notify` {#notify}

<small>`hang.zirr:77`</small>

```zirric
data Notify {
	message: String
}
```

Shows a message in the status line.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `message` |             |

---

### `On` {#on}

<small>`hang.zirr:222`</small>

```zirric
data On {
	event: Event
	run: fn(Context) -> [Effect]
}
```

Runs a Zirric function when something happens to a file, as
hang.On(hang.Saved(), run). Its effects apply to that file's
buffer.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `event` |             |
| `run`   |             |

---

### `Opened` {#opened}

<small>`hang.zirr:286`</small>

```zirric
data Opened
```

A file shown for the first time.

---

### `Options` {#options}

<small>`hang.zirr:518`</small>

```zirric
data Options {
	values: Dict
}
```

Sets options by their :set names, as ["scrolloff": 5].

#### Fields

| Field    | Description |
| -------- | ----------- |
| `values` |             |

---

### `Output` {#output}

<small>`hang.zirr:143`</small>

```zirric
data Output {
	code: Int
	stdout: String
	stderr: String
}
```

What a program hang.Spawn ran printed, and its exit code (-1 when it
could not start, with the reason in stderr).

#### Fields

| Field    | Description |
| -------- | ----------- |
| `code`   |             |
| `stdout` |             |
| `stderr` |             |

---

### `Panel` {#panel}

<small>`hang.zirr:83`</small>

```zirric
data Panel {
	title: String
	text: String
}
```

Shows text in a read-only pane below the focused window, titled
[title]; showing a title again replaces its text.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `title` |             |
| `text`  |             |

---

### `Pick` {#pick}

<small>`hang.zirr:95`</small>

```zirric
data Pick {
	title: String
	choices: [AnyChoice]
}
```

Opens a picker of choices; choosing one runs its function. Choices
with a depth above 0 make a tree: each follows its parent, one
level deeper, and shows once the parent is opened. Choices may also
be Branches, whose children are asked for when they are opened.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `title`   |             |
| `choices` |             |

---

### `Piece` {#piece}

<small>`hang.zirr:181`</small>

```zirric
data Piece {
	text: String
	style: String
}
```

Part of a Line: its text, without line breaks, and its color, named as
the theme colors syntax: "keyword", "type", "function", "variable",
"constant", "string", "escape", "number", "comment", "operator",
"punctuation", "attribute", "namespace", "tag", "invalid", or "" for
the text's own color.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `text`  |             |
| `style` |             |

---

### `Request` {#request}

<small>`hang.zirr:123`</small>

```zirric
data Request {
	method: String
	url: String
	headers: Dict
	body: String
	done: fn(Context, Response) -> [Effect]
}
```

Sends an HTTP request, as hang.Request("GET", url, [:], "", done),
without holding up the editor. When the answer comes, done gets the
context then and the response.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `method`  |             |
| `url`     |             |
| `headers` |             |
| `body`    |             |
| `done`    |             |

---

### `Response` {#response}

<small>`hang.zirr:134`</small>

```zirric
data Response {
	status: Int
	headers: Dict
	body: String
	error: String
}
```

The answer to a hang.Request: its status code (0 when there was none,
with the reason in error), headers by lowercase name, and body.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `status`  |             |
| `headers` |             |
| `body`    |             |
| `error`   |             |

---

### `Run` {#run}

<small>`hang.zirr:80`</small>

```zirric
data Run {
	command: @Command
}
```

Runs a command, as hang.Run(commands.MoveNextWordStart()) or
hang.Run(commands.Terminal("lazygit")).

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |

---

### `Saved` {#saved}

<small>`hang.zirr:288`</small>

```zirric
data Saved
```

A file written.

---

### `Select` {#select-data}

<small>`hang.zirr:75`</small>

```zirric
data Select {
	spans: [Span]
}
```

Replaces the selections; the first span is the primary one.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `spans` |             |

---

### `Settings` {#settings}

<small>`hang.zirr:503`</small>

```zirric
data Settings {
	server: String
	values: Dict
}
```

Merges settings into those of the language server of a name.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `server` |             |
| `values` |             |

---

### `Span` {#span}

<small>`hang.zirr:25`</small>

```zirric
data Span {
	anchor: Int
	head: Int
}
```

A selection as byte offsets into the document. The anchor stays where the
selection started; the head moves with the cursor.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `anchor` |             |
| `head`   |             |

---

### `Spawn` {#spawn}

<small>`hang.zirr:105`</small>

```zirric
data Spawn {
	command: [String]
	input: String
	done: fn(Context, Output) -> [Effect]
}
```

Runs a program, as ["sort", "-u"], in the workspace's folder
without holding up the editor, with input on its standard input.
When it ends, done gets the context then and what it printed.

#### Fields

| Field     | Description |
| --------- | ----------- |
| `command` |             |
| `input`   |             |
| `done`    |             |

---

### `SpawnInDir` {#spawnindir}

<small>`hang.zirr:113`</small>

```zirric
data SpawnInDir {
	dir: String
	env: Dict
	command: [String]
	input: String
	done: fn(Context, Output) -> [Effect]
}
```

Runs a program as Spawn does, in the folder dir ("" for the
workspace's) with env's variables added to hang's, such as
["RUST_BACKTRACE": "1"].

#### Fields

| Field     | Description |
| --------- | ----------- |
| `dir`     |             |
| `env`     |             |
| `command` |             |
| `input`   |             |
| `done`    |             |

---

### `StyledPanel` {#styledpanel}

<small>`hang.zirr:87`</small>

```zirric
data StyledPanel {
	title: String
	lines: [Line]
}
```

Shows lines in a pane as Panel shows text, each in colors, and
enter on a line runs its function in the window the pane was
opened from, as choosing in a Pick does.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `title` |             |
| `lines` |             |

---

### `Theme` {#theme}

<small>`hang.zirr:331`</small>

```zirric
data Theme {
	name: String
	colors: Dict
}
```

The colors: a built-in theme ("tokyonight", "tokyonight-day" or
"ansi"; "" for the default) and colors of its roles to change, such as
["blue": "#0000ff", "comment": "8"], as hex colors or ANSI numbers. The
roles are fg, fgDim, muted, subtle, surface, statusBg, selection,
menuSelected, cursor, secondary, onAccent, blue, cyan, teal, sky,
green, orange, yellow, red, magenta, pink, info, hint, cursorLine
(statusBg unless set), indentGuide and whitespace (selection unless
set).

#### Fields

| Field    | Description |
| -------- | ----------- |
| `name`   |             |
| `colors` |             |

---

### `Unbind` {#unbind}

<small>`hang.zirr:215`</small>

```zirric
data Unbind {
	mode: String
	keys: String
}
```

Removes what keys are bound to.

#### Fields

| Field  | Description |
| ------ | ----------- |
| `mode` |             |
| `keys` |             |

---

### `Unserve` {#unserve}

<small>`hang.zirr:514`</small>

```zirric
data Unserve {
	server: String
}
```

Removes the language server of a name.

#### Fields

| Field    | Description |
| -------- | ----------- |
| `server` |             |

---

## Attributes

### `Command` {#command}

<small>`hang.zirr:811`</small>

```zirric
attr Command {
	name: String
}
```

Marks a data type as a command: hang runs the command of that name,
with the type's fields as its arguments, in order ("" leaves one out).
The module hang.commands has every built-in command, as
commands.BufferNext() or commands.Write(path).

#### Fields

| Field  | Description |
| ------ | ----------- |
| `name` |             |

---

### `Count` {#count}

<small>`hang.zirr:842`</small>

```zirric
attr Count
```

The count typed with the keys, an Int, 1 for none (as ctx.count).

---

### `NextKey` {#nextkey}

<small>`hang.zirr:852`</small>

```zirric
attr NextKey
```

The text of the next key pressed; esc or a key that types nothing
cancels the command.

---

### `Prompt` {#prompt}

<small>`hang.zirr:856`</small>

```zirric
attr Prompt {
	label: String
}
```

A line typed in the status line after label, lowercase as hang's own
("go to line"), which hang follows with ": "; esc cancels the command.

#### Fields

| Field   | Description |
| ------- | ----------- |
| `label` |             |

---

### `Register` {#register}

<small>`hang.zirr:845`</small>

```zirric
attr Register
```

The register chosen with ", a String, "" for none.

---

### `RunEffects` {#runeffects}

<small>`hang.zirr:820`</small>

```zirric
attr RunEffects {
	run: fn(Context, Any) -> [Effect]
}
```

Carries out a command of your own, marked with @Command(name) too:
run gets the context and the command, whose fields are its arguments,
and its effects apply, as a Binding's do. hang.Key and hang.Run take
such a command as they take a built-in one; hang.Commands lets : and
the palette run it.

#### Fields

| Field | Description |
| ----- | ----------- |
| `run` |             |

---

### `Selection` {#selection}

<small>`hang.zirr:848`</small>

```zirric
attr Selection
```

The text of the primary selection.

---

## Functions

### `apply` {#apply}

<small>`hang.zirr:527`</small>

```zirric
fn apply(config: Config, changes: [Setup]) -> Config
```

Applies changes to a config in order, as
`hang.apply(config, [hang.Theme("ansi", [:]), hang.Options(["scrolloff": 5]),
hang.Key(hang.normal, "space n", commands.BufferNext())])`: later ones
win for the same keys, server or option.

---

### `choose` {#choose}

<small>`hang.zirr:354`</small>

```zirric
fn choose(label: String, command: @Command) -> Choice
```

A choice of a list that runs a command, as
`hang.choose("Commit", commands.Commit(""))`.

---

### `copilot` {#copilot}

<small>`hang.zirr:425`</small>

```zirric
fn copilot() -> LanguageServer
```

GitHub Copilot's language server (npm @github/copilot-language-server),
for every file but .env files, as hang's built-in "copilot": like every
built-in server it is used when installed. Its suggestions join the
completion menu. Your code is sent to GitHub; hang.Unserve("copilot")
in hang.apply keeps hang from using it.

---

### `debugger` {#debugger-fn}

<small>`hang.zirr:279`</small>

```zirric
fn debugger(name: String, command: [String], files: [String], launch: Dict) -> Bind
```

A debugger speaking on its standard input and output that debugs the
file shown, as `hang.debugger("debugpy", ["python3", "-m", "debugpy.adapter"],
[".py"], ["program": "{file}"])` in hang.apply.

---

### `end` {#end}

<small>`hang.zirr:36`</small>

```zirric
fn end(span: Span) -> Int
```

The end of a span, whichever way it points.

---

### `global` {#global}

<small>`hang.zirr:412`</small>

```zirric
fn global(name: String, command: [String], except: [String]) -> LanguageServer
```

A language server for every file except those named in except
(extensions such as ".env" or file names), such as a spell checker or
GitHub Copilot's. It comes after the servers of a file's language, and
gets the language id they would send.

---

### `nothing` {#nothing}

<small>`hang.zirr:187`</small>

```zirric
fn nothing(ctx: Context) -> [Effect]
```

Does nothing: the run of a Line enter does nothing on.

---

### `replaceEach` {#replaceeach}

<small>`hang.zirr:564`</small>

```zirric
fn replaceEach(ctx: Context, transform: fn(String) -> String) -> [Effect]
```

Replaces the text of every selection with what transform makes of it.

---

### `server` {#server}

<small>`hang.zirr:404`</small>

```zirric
fn server(name: String, command: [String], files: Dict) -> LanguageServer
```

A language server with the usual defaults: the folder holding .git is
the workspace root, documents are not formatted before writing, and no
settings are sent. Change them with Settings and AutoFormat, or build a
LanguageServer for other root markers.

---

### `start` {#start}

<small>`hang.zirr:31`</small>

```zirric
fn start(span: Span) -> Int
```

The start of a span, whichever way it points.

---

## Constants

### `builtinCommands` {#builtincommands}

<small>`hang.zirr:583`</small>

```zirric
const builtinCommands
```

Built-in commands hang carries out in Zirric, by name: their keys and
help are hang's, as for every built-in command, and running one calls
its function here with the context and the command's arguments.

---

### `builtins` {#builtins}

<small>`hang.zirr:575`</small>

```zirric
const builtins
```

What hang applies before configure, so the config gets them in its
bindings: how hang carries out the language servers' commands that
debug, zirric lsp's test lenses and rust-analyzer's debug lens. A
config's hang.ClientCommand of the same name replaces one.

---

### `insert` {#insert}

<small>`hang.zirr:20`</small>

```zirric
const insert
```

---

### `normal` {#normal}

<small>`hang.zirr:19`</small>

```zirric
const normal
```

The built-in modes, for bindings and Context.mode. A mode is a string,
so plugins can bind keys in modes of their own.

---

### `select` {#select-const}

<small>`hang.zirr:21`</small>

```zirric
const select
```

---

### `version` {#version}

<small>`hang.zirr:15`</small>

```zirric
const version
```

The version of this API. hang refuses a config written against another
major version, and names the version to put in the Cavefile instead.

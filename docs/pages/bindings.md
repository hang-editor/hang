---
title: "Key bindings"
description: "Bind keys to built-in commands or to your own Zirric functions, and remove bindings."
---

# Key bindings

A config adds bindings to hang's [default keys](/keys). There are
three kinds:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		// keys → a command, with its arguments if it takes any
		hang.Key(hang.normal, "space n", commands.BufferNext()),
		hang.Key(hang.normal, "space v", commands.Terminal("lazygit")),
		// keys → a Zirric function, with a help text for menus
		hang.Binding(hang.normal, "space u", "Parenthesize selections", parens),
		// keys → nothing
		hang.Unbind(hang.normal, "Z"),
	])
}
```

Every built-in command is a type in the module `hang.commands`
(`import hang.commands`), named after it: `buffer-next` is
`commands.BufferNext()`, `:terminal` is `commands.Terminal(command)`,
`:write!` is `commands.WriteForce(path)`. Its fields are the command's
arguments, all strings, and `""` leaves an optional one out. hang runs
a command value with its fields as they are, so
`commands.Replace("one two", "1")` replaces "one two": the `:` line is
only how a command is typed, with quotes where it needs them (see
[Commands](/commands)). A command that waits for keys takes them as
fields, which it waits for when they are empty:
`commands.FindNextChar("o")` goes to the next `o` at once, as `f o`
does, and `commands.SurroundReplace("(", "[")` turns parentheses into
brackets. Some take a line they ask for when it is empty:
`commands.Replace("", "")` asks for the regex, then the text. The
[Keys](/keys) and [Commands](/commands) pages list the commands. A
misspelled command is an error when the config compiles.

- **Modes** are `hang.normal`, `hang.insert` and `hang.select`. A mode is
  a string: binding keys in a new name makes a mode of your own (see
  below).
- **Keys** are written as hang shows them: `a`, `A`, `ctrl+w`,
  `alt+;`, `space`, `esc`, `tab`. A sequence separates keys with
  spaces: `space g s`. Binding a sequence creates the menus on the way.
- Later bindings win over earlier ones for the same keys.
- **Sequences in insert mode**, as `hang.Key(hang.insert, "j k",
  commands.NormalMode())`, wait for the rest of the keys: if another key comes
  instead, or none within the `key-timeout` option's milliseconds (1000;
  0 waits for ever), the keys are typed as text.

## Commands written in Zirric

A `hang.Binding` runs a function that gets a `hang.Context` and returns
a list of effects, which hang performs in order:

```zirric
// Wraps every selection in parentheses.
fn parens(ctx: hang.Context) -> [hang.Effect] {
	const changes = for span <- ctx.selections() {
		hang.Change(hang.start(span), hang.end(span), "(" + ctx.text(span) + ")")
	}
	return [hang.Edit(changes)]
}
```

What a command can read, in `hang.Context`:

| Field | What it is |
|---|---|
| `selections()` | the selected spans, in document order |
| `text(span)` | the text a span covers |
| `mode` | the active mode |
| `count` | the count typed before the keys, or 1 |
| `register` | the register chosen with `"`, or `""` |
| `path` | the file, or `""` for a scratch buffer |
| `primary` | the index of the primary selection in `selections()` |
| `hasCount` | whether a count was typed |

What it can ask for, as `hang.Effect`:

| Effect | What it does |
|---|---|
| `hang.Edit(changes)` | replace parts of the document, all at once; selections move along |
| `hang.Select(spans)` | replace the selections; the first span is the primary one |
| `hang.Notify(message)` | show a message in the status line |
| `hang.Run(command)` | run a command, as `hang.Run(commands.Write(""))` or `hang.Run(commands.Terminal("htop"))` |
| `hang.Panel(title, text)` | show text in a read-only pane `[title]` below; the same title again replaces it |
| `hang.StyledPanel(title, lines)` | show `hang.Line`s in such a pane, in colors; `enter` on a line runs its function |
| `hang.Enter(mode)` | enter a mode: a built-in one or your own |
| `hang.Debug(debugger, launch)` | debug with the debugger of that name, or the file's for `""`, with these launch arguments (see [Debugging](/debugging#commands-of-language-servers)) |
| `hang.Pick(title, choices)` | open a picker of `hang.Choice` and `hang.Branch` entries; choosing one runs its function |
| `hang.Spawn(command, input, done)` | run a program in the background; `done` gets its output |
| `hang.SpawnInDir(dir, env, command, input, done)` | the same, in the folder `dir` and with the variables of `env` added |
| `hang.Request(method, url, headers, body, done)` | send an HTTP request in the background; `done` gets the response |

Offsets are bytes into the text before the edit. `hang.replaceEach(ctx,
transform)` is the common case: it replaces every selection's text with
what `transform` makes of it.

Counts, registers, `.` and macros work with your commands as with the
built-in ones, and one call is one undo step.

### Modes of your own

Binding keys in a mode hang does not have makes that mode, unless its
name is close to one of hang's (`"nromal"`): that is a config error
asking whether you meant `normal`, rather than keys that never work.
Enter it
with `hang.Enter`; the status line shows its name, only its keys work
(motions select as in normal mode, with counts and registers), and
`esc` leaves it:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space W", "Window mode", fn(ctx) { [hang.Enter("window")] }),
		hang.Key("window", "h", commands.JumpViewLeft()),
		hang.Key("window", "l", commands.JumpViewRight()),
		hang.Key("window", ">", commands.GrowViewWidth()),
		hang.Key("window", "<", commands.ShrinkViewWidth()),
	])
}
```

Entering a built-in mode, as `hang.Enter(hang.insert)`, leaves your
modes first.

### Pickers of your own

`hang.Pick` opens a picker. Each `hang.Choice(label, depth, run)` says
what it shows, how deep it sits, and what choosing it does; a depth
above 0 makes a tree, each choice following its parent one level
deeper, opened with `right`. `hang.choose(label, command)` is a choice that
runs a command. A `hang.Branch(label, depth, run, children)` is
a choice whose entries below it are not listed up front: opening it
calls `children` for them, once, and those may be branches too, for a
tree too large or slow to build at once:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space v", "Git", fn(ctx) {
			[hang.Pick("Git", [
				hang.choose("Commit", commands.Commit("")),
				hang.Choice("Hunks", 0, fn(c) { [hang.Notify("open it with right")] }),
				hang.Choice("Stage", 1, fn(c) { [hang.Run(commands.StageHunk())] }),
				hang.Choice("Unstage", 1, fn(c) { [hang.Run(commands.UnstageHunk())] }),
				hang.Branch("Scroll margin", 0, fn(c) { [] }, fn(c) {
					for n <- ["0", "3", "9"] { hang.choose(n, commands.SetOption("scrolloff", n)) }
				}),
			])]
		}),
	])
}
```

### Running programs

A command that waits for a program holds up the editor. `hang.Spawn`
runs it in the background instead, in the workspace's folder, with
`input` on its standard input. When it ends, `done` gets the context of
that moment and a `hang.Output` with `code`, `stdout` and `stderr` (code
-1 when it could not start):

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space z", "Sort the selection", fn(ctx) {
			const text = ctx.text(ctx.selections()[0])
			return [hang.Spawn(["sort"], text, fn(later, out) {
				hang.replaceEach(later, fn(s) { out.stdout })
			})]
		}),
	])
}
```

`done` runs on the buffer that started the program, as it is when the
program ends.

A program's answer often belongs in a pane: `hang.Panel(title, text)`
shows text there, below the focused window, and focuses it.
Showing the same title again replaces the text in the same pane, and
`:bc` in it closes it:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space T", "Todos", fn(ctx) {
			[hang.Spawn(["git", "grep", "-n", "TODO"], "", fn(later, out) {
				[hang.Panel("todos", out.stdout)]
			})]
		}),
	])
}
```

`hang.StyledPanel(title, lines)` shows lines instead, each a
`hang.Line(pieces, run)`. A `hang.Piece(text, style)` is a run of text in
one of the colors the theme gives syntax: `"keyword"`, `"type"`,
`"function"`, `"variable"`, `"constant"`, `"string"`, `"escape"`,
`"number"`, `"comment"`, `"operator"`, `"punctuation"`, `"attribute"`,
`"namespace"`, `"tag"`, `"invalid"`, or `""` for the text's own color.
`enter` on a line goes back to the window the pane was shown from and
runs the line's function there, as choosing in a picker does;
`hang.nothing` is the function of a line that does nothing. The todos
again, each opening where it is:

```zirric
// A line of git grep -n's answer, file:line:text, as a Line that opens
// the file there.
fn todoLine(found: String) -> hang.Line {
	const parts = strings.split(found, ":")
	if len(parts) < 3 {
		return hang.Line([hang.Piece(found, "")], hang.nothing)
	}
	const file = parts[0]
	const line = parts[1]
	return hang.Line(
		[hang.Piece(file, "string"), hang.Piece(strings.trimPrefix(found, file), "comment")],
		fn(ctx) { [hang.Run(commands.Open(file)), hang.Run(commands.Goto(line))] },
	)
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space T", "Todos", fn(ctx) {
			[hang.Spawn(["git", "grep", "-n", "TODO"], "", fn(later, out) {
				const lines = for found <- strings.split(out.stdout, "\n") {
					if found == "" { continue } else { todoLine(found) }
				}
				return [hang.StyledPanel("todos", lines)]
			})]
		}),
	])
}
```

The list is the function's `return` value here: a line starting with `[`
right after the `for` would be read as an index into it (a Zirric bug).

`hang.Request` does the same for HTTP: `done` gets a `hang.Response`
with `status`, `headers` (by lowercase name), `body`, and `error`, set
when there was no answer (status 0). Requests give up after a minute.

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Binding(hang.normal, "space I", "My IP", fn(ctx) {
			[hang.Request("GET", "https://ifconfig.me/ip", [:], "", fn(later, res) {
				[hang.Notify(res.body)]
			})]
		}),
	])
}
```

### Reacting to files

`hang.On(event, run)` runs a function when something happens to a file,
with the same context and effects as a key's: `hang.Opened()` when a
file is shown for the first time, `hang.Saved()` after it is written. The
effects apply to that file's buffer:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.On(hang.Saved(), fn(ctx) { [hang.Run(commands.Run("go vet ./..."))] }),
	])
}
```

A `:w` a save hook runs does not run the save hooks again.

::: callout tip
A command that fails or panics shows its error with the file and line,
and hang carries on.
:::

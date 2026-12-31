---
title: "Plugins"
description: "What plugins can do, how they stay out of the way, and how to split, share and test them."
---

# Plugins

A plugin is [Zirric](https://zirric.knabel.dev) code your config imports. Plugins have the same
rights as the config: they get a `hang.Context` and return effects.
They may use Zirric's [standard library](https://zirric.knabel.dev/stdlib), as
`strings` and `json`, and packages installed with
[cave](https://zirric.knabel.dev/tooling/package-manager).
The [API reference](/api/hang) lists everything the `hang` module
declares.

## What a plugin can do

A plugin answers with effects; the [Key bindings](/bindings) page
describes each:

| To | Use |
|---|---|
| change the text or the selections | `hang.Edit`, `hang.Select`, `hang.replaceEach` |
| run a command | `hang.Run`, as `hang.Run(commands.Terminal("htop"))` |
| tell the user something | `hang.Notify`, or a pane with `hang.Panel` |
| let the user choose, from a list or a tree | `hang.Pick` with `hang.Choice` and `hang.Branch` |
| run a program or ask a web service | `hang.Spawn`, `hang.Request` |
| have keys of its own | a mode, entered with `hang.Enter` |
| start debugging | `hang.Debug` |
| carry out a language server's command | `hang.ClientCommand` |
| react to files opened and saved | `hang.On` |
| add commands of its own | `@hang.Command`, `@hang.RunEffects`, `hang.Commands` (below) |

A whole plugin, that runs the tests whenever a file is saved and shows
the result in a pane:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.On(hang.Saved(), fn(ctx) {
			[hang.Spawn(["go", "test", "./..."], "", fn(later, out) {
				const result = if out.code == 0 { "ok" } else { "failed" }
				return [hang.Panel("tests", out.stdout + out.stderr), hang.Notify("tests " + result)]
			})]
		}),
	])
}
```

## Commands of your own

A command is a type marked with `@hang.Command(name)`, its fields the
command's arguments; `@hang.RunEffects(run)` says what it does: `run`
gets the context and the command, and answers with effects.
`hang.Commands` adds such types to hang, so `:` runs them by name, the
last field taking the rest of the line, and `space ?` lists them with
the comment above the type as their help. `hang.Key` and `hang.Run`
take them as they take the built-in ones:

```zirric
// Surrounds every selection with a pair.
@hang.Command("surround")
@hang.RunEffects(fn(ctx, cmd) { hang.replaceEach(ctx, fn(s) { cmd.open + s + cmd.close }) })
data Surround {
	open: String
	close: String
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Commands([Surround]),
		hang.Key(hang.normal, "space z", Surround("(", ")")),
	])
}
```

`:surround < >` surrounds with angle brackets. A command named as one
hang has is an error.

### Fields hang fills in

An attribute on a field has hang fill it in when the command runs and
the field is empty (`""`, or `0` for a count); a value the binding or
the `:` line gives is kept. Built-in commands use them too (see
[Key bindings](/bindings)).

| Attribute | The field gets |
|---|---|
| `@hang.NextKey()` | the text of the next key pressed |
| `@hang.Prompt(label)` | a line typed in the status line after `label` (lowercase, as `"go to line"`), which hang follows with `: ` |
| `@hang.Count()` | the count typed with the keys, an `Int`, 1 for none |
| `@hang.Register()` | the register chosen with `"`, `""` for none |
| `@hang.Selection()` | the text of the primary selection |

`esc` at the key or the line cancels the command. Surrounding with the
pair of the next key:

```zirric
@hang.Command("surround-with")
@hang.RunEffects(fn(ctx, cmd) {
	hang.replaceEach(ctx, fn(s) {
		const close = switch cmd.open {
		case "(":
			")"
		case "[":
			"]"
		case _:
			cmd.open
		}
		cmd.open + s + close
	})
})
data SurroundWith {
	@hang.NextKey()
	open: String
}

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Commands([SurroundWith]),
		hang.Key(hang.normal, "space z", SurroundWith("")),
	])
}
```

`space z (` surrounds the selections with parentheses, and so does
`:surround-with` followed by `(`, while `:surround-with [` or a binding
to `SurroundWith("[")` waits for no key.

## Staying out of the way

Plugins have the same rights as you: they may read and write files and
start programs. Two rules keep the editor working:

- **Never print.** Writing to standard output or taking the terminal
  breaks the screen. Show things with `hang.Notify` and `hang.Panel`.
- **Never wait.** A command that waits for a program or the network
  holds up every other plugin. `hang.Spawn` and `hang.Request` run the
  work in the background and call your function with the answer.

A command that takes longer than a moment is shown as running in the
status line, and typing goes on; its answer is dropped when the text
changed meanwhile. `:config-reload` starts plugins afresh and stops
the programs and requests they started, as quitting does. `:log-open`
lists the messages, errors included, that plugins showed.

## A plugin in a subfolder

Every subfolder of the config project is a module. Create
`~/.config/hang/surround/surround.zirr`:

```zirric
mod user.config.surround

import hang

// Wraps every selection in parentheses.
fn parens(ctx: hang.Context) -> [hang.Effect] {
	return hang.replaceEach(ctx, fn(s) { "(" + s + ")" })
}
```

and use it in `config.zirr`:

```zirric
mod user.config

import hang
import surround

fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [hang.Binding(hang.normal, "space u", "Surround", surround.parens)])
}
```

The `mod` line is the config's module, `user.config`, followed by the
folder.

## Packages from elsewhere

Plugins in other places are dependencies in the `Cavefile`, with
`@cave.Local` for a folder or `@cave.Git` for a repository, as the
`hang` API itself is listed there. Import them by the field name they
get in the `Cavefile`.

## Testing plugins

Commands are functions from a `hang.Context` to effects, so a test can
build a context and compare the effects:

```zirric
mod user.config.surround._t

import hang
import surround
import tests
import tests.assert

@tests.Test()
fn testParens() -> Result {
	const ctx = hang.Context(
		fn() { [hang.Span(0, 2)] },
		fn(span) { "ab" },
		hang.normal, 1, "", "", 0, false,
	)
	return assert.equal([hang.Edit([hang.Change(0, 2, "(ab)")])], surround.parens(ctx))
}
```

Run it with `zirric test` in the config folder. A `hang.Spawn`'s or
`hang.Request`'s `done` function is tested the same way, with a
`hang.Output` or `hang.Response` made in the test.

---
title: "Plugins"
description: "Split your config into modules, or use packages from elsewhere."
---

# Plugins

A plugin is Zirric code your config imports. Plugins have the same
rights as the config: they get a `hang.Context` and return effects.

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
	return hang.bind(config, hang.Binding(hang.normal, "S", "Surround", surround.parens))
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
		hang.normal, 1, "", "",
	)
	return assert.equal([hang.Edit([hang.Change(0, 2, "(ab)")])], surround.parens(ctx))
}
```

Run it with `zirric test` in the config folder.

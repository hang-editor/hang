# Zirric bugs found while building hang

Each entry was reproduced with a minimal project. Versions: the `zirric`
CLI reports `devel, go1.27.5`; the sources next to hang were at
`e0955ec chore: update tree-sitter`.

## `@cave.Local` with an absolute path is joined onto the project folder

**Found:** 2026-12-29, while checking the manual's plugin example.

A `Cavefile` dependency with an absolute path:

```zirric
mod user.config

import cave

@cave.Package()
data Config {
	@cave.Local("/Users/me/code/hang/zirric")
	hang
}
```

`zirric test` in that folder fails:

```text
Error: no registry can provide package file:///private/tmp/…/plugcfg/Users/me/code/hang/zirric
```

**Expected:** the absolute path is used as it is (or, if only relative
paths are meant to work, an error that says so).

**Actual:** the absolute path is appended to the project's folder, and
the error names a path that does not exist. The same dependency with a
relative path (`@cave.Local("../../../code/hang/zirric")`) works.

The cave reference only says `@cave.Local(path)` takes "the dependency
from a path on disk", so the docs do not settle which is meant.

## An assignment in an `if` inside a for-expression is reported as missing runtime bindings

**Found:** 2026-12-29, while adding `settings` and `autoFormat` to the
hang API.

`demo.zirr` in a package `demo`, with any test module that imports it:

```zirric
mod demo

fn mark(xs: [Int]) -> [Int] {
	var found = false
	const ys = for x <- xs {
		if x > 1 {
			found = true
			x
		} else {
			x
		}
	}
	return ys
}
```

`zirric test` fails with an error about the standard library, not about
this code:

```text
Error: reflect/packages/packages.zirr:17:1: extern fn has no binding: nothing in the runtime provides _moduleNamed
```

Running it again can name another extern of the same file instead
(`_mainPackageName`, `_mainPackageModule`, `_cavefile`).

**Expected:** a compile error at `found = true`, as Zirric gives when the
assignment is directly in the for-expression's body:

```text
Error: module demo of this package does not compile: demo/demo.zirr:6:9: unexpected "=": expected an expression
```

**Actual:** the error points into `reflect/packages`, so nothing leads to
the line at fault. It took bisecting the module to find it.

## `zirric lsp` crashes on a file that is not on disk yet

**Found:** 2026-12-29, while listing what `zirric lsp` offers for
ZIRRIC_FEATURES.md.

In a package (here hang's API package, whose Cavefile says `mod hang`),
open a document that does not exist on disk, as an editor does for a new
file before its first save:

```json
{"method": "textDocument/didOpen", "params": {"textDocument": {
  "uri": "file:///…/zirric/broken.zirr", "languageId": "zirric", "version": 1,
  "text": "mod hang\n\nfn x() -> Int {\n\treturn undefinedName\n}\n"}}}
```

**Expected:** the diagnostic an existing file gets for the same code:

```json
{"severity": 1, "source": "zirric-analyzer",
 "message": "undefined: undefinedName is not declared anywhere in scope"}
```

**Actual:** one diagnostic at line 1, column 1, whatever the text, also
for valid code or a syntax error:

```json
{"severity": 1, "source": "zirric-parser",
 "message": "internal parser error: runtime error: invalid memory address or nil pointer dereference"}
```

The same text opened under the URI of an existing file (`hang.zirr`) gets
correct diagnostics at the right places, for unknown names and syntax
errors alike. So a new Zirric file shows only this error until it is
written.

## A line starting with `[` indexes the expression on the line before

**Found:** 2026-12-30, while testing `hang.Spawn`.

```zirric
import fmt
import os

fn pair() -> [String] {
	const first = ["a", "b"][0]
	["x", first]
}

fmt.fprintln(os.stdout(), pair()[1])
```

Expected: the second line of `pair` is a list literal, the function's
result, and the program prints `a`.

Actual: the list is read as a subscript of the line before:

```text
Error: nl/nl.zirr:6:2: unclosed [: expected ], found "," at 6:6
```

With a one-element list, `const sel = ctx.selections()[0]` followed by
`[hang.Notify("x")]` on the next line, there is no error at all: the
second line becomes `[0][hang.Notify("x")]`, and the failure only shows
later, far from the cause. A list literal is the natural way to end a
function body in Zirric (`fn(ctx) { [effect] }`), so a subscript should
not continue across a line break, as a call's `(` does not in Go.

Workaround: `return [...]`, or no `const` line directly before it.

## A constant can be used in its own initializer, and printing it crashes

**Found:** 2026-12-30, while writing the manual's styled panel example
(where the `[`-continuation above turned `const lines = for … { … }`
and a `[hang.StyledPanel("todos", lines)]` on the next line into one
initializer naming `lines`).

```zirric
import fmt
import os

data Box { value: Any }

const make = fn() {
	const b = Box(b)
	b
}
fmt.fprintln(os.stdout(), make())
```

Expected: an error before the program runs, that `b` is used before it
has a value, as with any other unknown name.

Actual: the program runs, `b` holds nothing inside its own initializer,
and printing the result crashes zirric:

```text
panic: runtime error: invalid memory address or nil pointer dereference
code.knabel.dev/zirric-lang/zirric/pkg/runtime.(*DataValue).Inspect
	pkg/runtime/value-instance.go:40
```

Reading the field instead (`b.value`) reports `Box has no member
"value"`, which points away from the cause. Error messages that print a
value (`errWrongType`) crash the same way, so a plugin with this mistake
reports only "nil pointer dereference".

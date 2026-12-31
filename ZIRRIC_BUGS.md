# Zirric bugs found while building hang

Each entry was reproduced with a minimal project, first with a
development build (`devel, go1.27.5`, sources at `e0955ec chore: update
tree-sitter`), and all of them again with Zirric v0.2.2 on 2026-12-30.

## `@cave.Local` with an absolute path is joined onto the project folder

**Found:** 2026-12-29, while checking the docs' plugin example.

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

**Found:** 2026-12-30, while writing the docs' styled panel example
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

## `zirric lsp` reports no progress on the client's token

**Found:** 2026-12-30, while running Zirric tests from hang's lenses,
with Zirric v0.2.2 (and the development build).

Initialize with `"window": {"workDoneProgress": true}`, then:

```json
{"id": 2, "method": "workspace/executeCommand", "params": {
  "command": "zirric.test", "arguments": [["proj.calc._t"]],
  "workDoneToken": "tok1"}}
```

**Expected:** `$/progress` notifications on `tok1`: "Running tests",
reports as the tests run, and an end with the summary, as
`runTests` in `pkg/langsrv/test_runs.go` means to send.

**Actual:** the answer (`null`), the TAP output as log messages, and
`window/showMessage` "Tests: 1 passed.", but no `$/progress` at all.

**Cause:** `glsp`'s `protocol.IntegerOrString` (the `ProgressToken`)
implements `UnmarshalJSON` on a value receiver
(`func (self IntegerOrString) UnmarshalJSON`), so decoding sets the
field of a copy: the token arrives with a nil `Value`, and
`progress.notify` returns early for a nil token. Every command that
takes the client's token (`zirric.install`, `zirric.test`, tasks)
reports nothing. Reading `workDoneToken` from the raw parameters, or
creating a token as when the client sends none, would avoid it.

## Two sibling blocks cannot declare the same local name

**Found:** 2026-12-30, while writing `trim-selections` in `hang.zirr`,
with Zirric v0.2.2.

```zirric
import fmt
import os

fn h(xs: [Int]) -> Int {
	var n = 0
	for x <- xs {
		const s = x
		n += s
	}
	if n > 100 {
		const s = 0
		return s
	}
	return n
}

fmt.fprintln(os.stdout(), h([1, 2, 3]))
```

**Expected:** `6`. The two `s` live in separate blocks, neither inside
the other, so neither shadows the other.

**Actual:** `t.zirr:7:3: declaration error: symbol already defined`,
pointing at the first `s`, in the loop, though the clash is with the
one declared later in the `if`. Locals of a function seem to share one
scope however they are nested. (Declaring `s` in an outer block and
again in an inner one gives the same error; that may be intended, as
shadowing.)

## Compiling takes time exponential in how deeply expressions nest

**Found:** 2026-12-31, while looking into why starting hang with a
config slowed from 68 ms to about 140 ms. Zirric v0.2.2.

A file with one nested expression, `n` levels of `[…][0]`:

```zirric
const x = [[[[[[[[[[1][0]][0]][0]][0]][0]][0]][0]][0]][0]][0]
```

`zirric run` takes:

| depth | time |
|---|---|
| 8 | 0.07 s |
| 9 | 0.16 s |
| 10 | 0.53 s |
| 11 | 1.97 s |
| 12 | 7.8 s |
| 14 | 124 s |

**Expected:** time roughly in proportion to the size of the code.

**Actual:** each level takes about four times as long as the one
before. The cause looks to be `walkNode` in
`pkg/analyzer/static_refs.go` (used by `validateStaticRefs`): it calls
itself on every node `EnumerateChildNodes` gives, but
`EnumerateChildNodes` already gives all descendants, not only the
children (`ExprFunc.EnumerateChildNodes` calls `action(node)` and then
`node.EnumerateChildNodes(action)`). So a node at depth d is visited
about 2^d times. Walking each node's direct children only, or visiting
the enumerated descendants without recursing, would make it linear.
Real configs nest less deeply than the example, but functions with
`if` inside `for` inside a call add up: most of hang's config loading
time is spent in this walk.

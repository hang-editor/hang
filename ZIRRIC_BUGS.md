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

In a package (here hang's `zirric/`, whose Cavefile says `mod hang`),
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

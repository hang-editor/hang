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

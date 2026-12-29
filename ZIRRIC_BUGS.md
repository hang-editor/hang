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

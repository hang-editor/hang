# Zirric bugs found while building hang

Each entry was reproduced with a minimal project, and checked again on
2026-12-31 with the Zirric hang uses, `4d30d97` of the branch
`hang-bugs`; the entries it fixed are gone.

## Two sibling blocks cannot declare the same local name

**Found:** 2026-12-30, while writing `trim-selections` in `hang.zirr`,
with Zirric v0.2.2; still there at `4d30d97` (`hang-bugs`).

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

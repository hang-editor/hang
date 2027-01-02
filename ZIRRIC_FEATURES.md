# Zirric features hang could use

Two kinds: language server features `zirric lsp` lacks, and language or
standard library features hang's built-in commands need to move from
Go into Zirric (`hang.builtinCommands` in `hang.zirr`).

## Language server features

hang speaks most of the Language Server Protocol. This lists what it
could show for Zirric files if `zirric lsp` offered it, most useful
first. Checked 2026-12-31 against Zirric v0.3.0, by asking `zirric lsp`
for its capabilities on `initialize`. Verified bugs are in
[ZIRRIC_BUGS.md](ZIRRIC_BUGS.md).

## What `zirric lsp` offers today

Completion (on `@` and `.`), hover, signature help (on `(` and `,`), go
to definition, type definition and implementations, references,
document highlights, rename with prepare, document and workspace
symbols, call and type hierarchies, code actions (quick fixes), code
lenses ("▶ Run test", and with the `debugLenses` setting hang sends,
"⚙ Debug test"), inlay hints, semantic tokens, selection ranges,
document links, formatting of documents and ranges and on typing `}` or
a new line, `workspace/willRenameFiles` for `.zirr` files, pushed
diagnostics (parser and analyzer), and the workspace commands
`zirric.tasks`, `zirric.install` and `zirric.test`
(`:lsp-workspace-command` lists them). Text sync is incremental, with
the text on save.

## Missing, most useful first

| Feature | LSP method | What hang would do with it |
|---|---|---|
| Completion resolve | `completionItem/resolve` | The documentation of the selected item beside the completion menu, without sending it for every item. |
| Pull diagnostics | `textDocument/diagnostic`, `workspace/diagnostic` | Diagnostics of files not open, for the workspace diagnostics picker (`space D`). Pushed diagnostics already work for open files. |
| Running tests and tasks where `zirric lsp` cannot start programs | `workspace/executeCommand` of its test and task lenses | In the browser the lenses' "▶ Run test" fails: the server runs `zirric test` by starting its own executable (`streamZirricCommand`), which a web worker cannot. Running them in its own process there, or a lens whose command names the command line for the client to run (as rust-analyzer's runnables, which hang runs with `:run`), would let the browser run them. `:run zirric test` works there today. |

## Not needed for Zirric

Declaration (`g D`, Zirric has no separate declarations), document
colors, linked editing and inline completion are features hang uses for
other languages that have no clear meaning for Zirric.

## Language and standard library features

Checked 2026-12-31 against Zirric v0.3.0, by running the snippets with
`zirric run` and reading its `strings` and `arrays` modules.

| Feature | What hang would move to Zirric |
|---|---|
| Comparing strings with a function, as `strings.compare(a, b) -> Int` (`<` and `>` stay undefined for `String` and `Char` on purpose), or the code point of a `Char` (`Char(codePoint)` builds one; nothing gives it back) | `:sort`, which orders the selections' texts, optionally ignoring case. |
| The display width of a string, in terminal cells, as `strings.width(s)` (wide East Asian characters and emoji take two, combining marks none) | `:reflow`, which wraps at a width in cells, and `&` (align selections), which pads to a screen column. |
| Faster loops over a string's characters: `~` on a selection of a million characters takes 160 ms, about 0.15 µs per character, with a comparison and a `strings.toLower` per character (340 ms before v0.3.0, which made loops about three times as fast; `BenchmarkSwitchCaseInZirric`) | `~` (switch case) on whole large files without a noticeable pause; other per-character transforms. |
| General sorting helpers: a list sorted by a comparison function, as `arrays.sortBy(list, compare)`, stable | `:sort` without a hand-written merge sort; also `:sort` by a key. |

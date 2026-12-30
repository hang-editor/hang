# Language server features hang uses that `zirric lsp` lacks

hang speaks most of the Language Server Protocol. This lists what it
could show for Zirric files if `zirric lsp` offered it, most useful
first. Checked 2026-12-30 against Zirric v0.2.2, by asking `zirric lsp`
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

## Not needed for Zirric

Declaration (`g D`, Zirric has no separate declarations), document
colors, linked editing and inline completion are features hang uses for
other languages that have no clear meaning for Zirric.

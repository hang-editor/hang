# Language server features hang uses that `zirric lsp` lacks

hang speaks most of the Language Server Protocol. This lists what it
could show for Zirric files if `zirric lsp` offered it, most useful
first. Found 2026-12-29 by asking `zirric lsp` (`zirric` reports
`devel, go1.27.5`) for its capabilities on `initialize`, and by opening
files and watching its notifications. Verified bugs are in
[ZIRRIC_BUGS.md](ZIRRIC_BUGS.md).

## What `zirric lsp` offers today

Completion (on `@` and `.`), hover, go to definition, references,
rename with prepare, signature help (on `(` and `,`), document and
workspace symbols, formatting, pushed diagnostics (parser and analyzer),
and two workspace commands, `zirric.tasks` and `zirric.install`
(`:lsp-workspace-command` lists them). Text sync is incremental, with the
text on save.

## Missing, most useful first

| Feature | LSP method | What hang would do with it |
|---|---|---|
| Code actions | `textDocument/codeAction` | `space a`: quick fixes for diagnostics, such as adding a missing `import`, filling in the cases of a `switch` over a union, or creating a `data` from its use. |
| Code lenses | `textDocument/codeLens` | "▶ Run test" over `@tests.Test()` functions and "▶ Run task" over Cavefile tasks; hang runs them in its output pane (`space L`). rust-analyzer's runnables show how. |
| Inlay hints | `textDocument/inlayHint` | Inferred types after `const`/`var` names and parameter names in calls, as hang shows for Go and Rust. Positional construction (`Person("Alice", 30)`) would gain the most from field names. |
| Completion resolve | `completionItem/resolve` | The documentation of the selected item beside the completion menu; completion items now carry none. |
| Type hierarchy | `textDocument/prepareTypeHierarchy` | `:supertypes` and `:subtypes`: the unions a `data` belongs to, and a union's members. |
| Implementations | `textDocument/implementation` | `g i`: from an attribute to the declarations that apply it, from a union to its members. |
| Type definition | `textDocument/typeDefinition` | `g y`: from a value to its type's declaration. |
| Document highlight | `textDocument/documentHighlight` | Selecting every use of the symbol under the cursor in the file, without a rename. |
| Selection range | `textDocument/selectionRange` | `alt+o`/`alt+i` to grow and shrink the selection by syntax nodes; hang has no other source of syntax nodes for Zirric (no tree-sitter). |
| Semantic tokens | `textDocument/semanticTokens/full`, `/range`, `/full/delta` | Coloring by meaning, over hang's Chroma lexer: types, functions, attributes, parameters and module names apart. |
| Document links | `textDocument/documentLink` | Opening the module of an `import` line, and the repositories of a Cavefile's `@cave.Git` dependencies. |
| Call hierarchy | `textDocument/prepareCallHierarchy` | `:incoming-calls` and `:outgoing-calls`. |
| Range formatting | `textDocument/rangeFormatting` | `=` on a selection; today only the whole file formats. |
| On-type formatting | `textDocument/onTypeFormatting` | Re-indenting after `}` or a new line as you type. |
| File renames | `workspace/willRenameFiles` | Updating `mod` lines and imports when a module's file or folder moves, since a module's path is its directory. |
| Pull diagnostics | `textDocument/diagnostic`, `workspace/diagnostic` | Diagnostics of files not open, for the workspace diagnostics picker (`space D`). Pushed diagnostics already work for open files. |

## Not needed for Zirric

Declaration (`g D`, Zirric has no separate declarations), document
colors, linked editing and inline completion are features hang uses for
other languages that have no clear meaning for Zirric.

---
title: "Language servers"
description: "Which servers hang starts, what they give you, and the keys to use them."
---

# Language servers

hang starts a language server for a file when one serves its type and
is installed (its program is in your `PATH`), once for each workspace
root. The root is the nearest folder with one of the server's root
markers. Installed a server while hang runs? `:lsp-restart` restarts the
buffer's servers and starts any that were installed since.

<!-- built-in servers: written by go run ./tools/docgen -->

| Name | Runs | Files | Root markers | Formats on write |
|---|---|---|---|---|
| `gopls` | `gopls` | `.go`, `go.mod`, `go.work` | `go.work`, `go.mod`, `.git` | yes |
| `zirric` | `zirric lsp` | `.zirr` | `Cavefile`, `.git` | yes |
| `lithia` | `lithia lsp stdio` | `.lithia` | `Potfile`, `.git` |  |
| `rust-analyzer` | `rust-analyzer` | `.rs` | `Cargo.toml`, `.git` | yes |
| `typescript-language-server` | `typescript-language-server --stdio` | `.cjs`, `.js`, `.jsx`, `.mjs`, `.ts`, `.tsx` | `package.json`, `tsconfig.json`, `.git` |  |
| `pyright` | `pyright-langserver --stdio` | `.py` | `pyproject.toml`, `setup.py`, `.git` |  |
| `clangd` | `clangd` | `.c`, `.cc`, `.cpp`, `.h`, `.hpp` | `compile_commands.json`, `.clangd`, `.git` |  |
| `copilot` | `copilot-language-server --stdio` | every file but `.env`, `.envrc` | `.git` |  |

<!-- end of built-in servers -->

Servers marked in the last column format the file before it is
written. To add, change or remove servers, see
[The config project](/configuration#language-servers).

## What you get

| Keys | What they do |
|---|---|
| `gd`, `gD`, `gy`, `gi` | go to definition, declaration, type definition, implementation |
| `gr` | references |
| `space k` | hover documentation |
| `space r` | rename the symbol |
| `space a` | code actions |
| `space h` | select the symbol's references in this file |
| `space s`, `space S` | document and workspace symbols |
| `space d`, `space D` | diagnostics |
| `space L` | code lenses |
| `]d`, `[d` | next, previous diagnostic |
| `=` | format the selections |
| `alt+o`, `alt+i` | expand, shrink the selection by syntax |

While you type, completion opens by itself; `ctrl+space` (or `ctrl+x`
in insert mode) opens it by hand, and in normal mode starts inserting
first. `tab` and `shift+tab` move in it, `enter` accepts, `esc` closes it and
leaves insert mode, `ctrl+c` only closes it. Signature help appears inside a call's
parentheses.

Also shown without asking: diagnostics, inlay hints (`:inlay-hints` or
the `lsp.display-inlay-hints` option turn them off), semantic
highlighting over the built-in colors, color swatches before color
literals, and code lenses, dimmed after the lines they belong to.

`space L` runs the code lens on the cursor's line. rust-analyzer's
"▶ Run" and "▶ Run Test" lenses run with [`:run`](/editing): their cargo
command, in the crate's folder, with its output in the pane below,
where `:run` alone runs it again and `:run-stop` stops it. Lenses such
as rust-analyzer's "3 references" or "2 implementations" list those
places in a picker. Its "Debug" lenses end in an error: hang has no
debugger.
When a server misbehaves, `:lsp-log` shows what the buffer's servers
logged, their errors and whether they run, in a read-only buffer; run
it again to bring it up to date.

`:lsp-workspace-command` lists the commands the buffer's servers offer
for the whole workspace, such as organizing imports or reloading the
project, and runs the one you pick; `:lsp-workspace-command <name>` runs
one directly, and `tab` completes the names. The status line says when it finished, with what the
server answered (the whole answer in a popup when it is long).

Some commands take arguments, such as gopls's `gopls.run_tests`. Give
them after the name as JSON values, separated by spaces; a plain word is
a string, and `%{buffer_uri}` is the file's URI:

```
:lsp-workspace-command gopls.run_tests {"URI": "%{buffer_uri}", "Tests": ["TestHello"]}
```

Without arguments such a command fails, and the error says so.

`:runnables` lists everything rust-analyzer can run at the cursor, the
nearest first, such as the test under it, its module's tests and the
crate's binaries; choosing one runs it the same way.

## Commands

| Command | What it does |
|---|---|
| `:lsp-info` | the servers of the buffer and what they can do |
| `:lsp-restart`, `:lsp-stop` | restart, stop the buffer's servers |
| `:format` | format the whole buffer |
| `:incoming-calls`, `:outgoing-calls` | the call hierarchy |
| `:supertypes`, `:subtypes` | the type hierarchy |
| `:lsp-moniker` | the symbol's monikers, its names across projects |
| `:color-presentation` | other ways to write the color under the cursor |

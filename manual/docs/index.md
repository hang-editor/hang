---
title: "hang"
description: "A modal terminal editor with Helix's keys, language servers built in, and a configuration written in Zirric."
---

# hang

hang is a modal editor for the terminal. It moves and selects as
[Helix](https://helix-editor.com) does: you select first, then act on the
selection. It speaks the Language Server Protocol out of the box, and its
configuration and plugins are one [Zirric](https://zirric.knabel.dev)
project.

![hang opens a folder, edits every match at once, completes with gopls, runs the tests and shows the command palette](assets/demo.gif)

- **Helix's keys.** Normal, insert and select mode, multiple cursors,
  `space` and `g` menus, text objects, registers and macros.
- **Language servers.** Completion, hover, go to definition, references,
  rename, code actions, diagnostics, formatting, inlay hints, semantic
  highlighting and more, for Go, Zirric, Rust, TypeScript, Python and C
  without configuration.
- **Pickers with previews.** Files, buffers, symbols, diagnostics, search
  results and a file explorer, previewed on the right.
- **Search and replace** across the workspace, choosing which matches to
  replace.
- **A configuration you can test.** Bindings, servers, options and themes
  are Zirric values, so `zirric test` checks your config like any other
  code.

::: callout info "Early days"
hang is young. Its keys and commands follow Helix closely; where they do
not yet, this manual says so.
:::

## Where to go next

- [Getting started](/getting-started): build hang and open your first files.
- [Editing](/editing): modes, movement and selections.
- [The config project](/configuration): make hang yours.

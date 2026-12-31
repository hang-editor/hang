---
title: "hang"
description: "A modal terminal editor that selects first, with language servers built in and a configuration written in Zirric."
---

# hang

hang is a modal editor for the terminal: you select first, then act on
the selection, an idea it owes to [Kakoune](https://kakoune.org) and
[Helix](https://helix-editor.com). It speaks the Language Server
Protocol out of the box, and its configuration and plugins are one
[Zirric](https://zirric.knabel.dev) project.

![hang opens a folder, edits every match at once, completes with gopls, runs the tests and shows the command palette](assets/demo.gif)

- **Select, then act.** Normal, insert and select mode, multiple cursors,
  `space` and `g` menus, text objects, registers and macros, folding,
  auto-pairs, the mouse. `hang --tutor` teaches them in a few minutes.
- **Language servers.** Completion, hover, go to definition, references,
  rename, code actions, diagnostics, formatting, inlay hints, semantic
  highlighting, call trees and more. Over 50 servers, from Go, Rust and
  TypeScript to Lithia and Zig, are used as soon as they are installed.
- **Pickers with previews** for files, symbols (as a tree), diagnostics
  and search results, a file tree beside the text, and search and replace
  across the workspace, choosing which matches to replace.
- **Git and programs at hand.** Changes in the gutter, staging hunks,
  committing, inline blame; output panes for the commands you run, and
  terminals in a window.
- **A debugger under `space G`.** Breakpoints, conditional, logging and
  counting ones too, stepping, threads, the stack, variables as a tree,
  watches, evaluating the selection and debugging the test under the
  cursor, over the Debug Adapter Protocol: Delve for Go, debugpy for
  Python, zirric dap, lldb-dap and js-debug for Node are used when installed, and
  the config adds others.
- **Agents can read along.** `hang mcp` lets an AI agent read the files
  you have open, unsaved changes included, your selections and the
  language servers' diagnostics, over the Model Context Protocol.
- **Picks up where you left off.** Files open where the cursor was, with
  their breakpoints, `hang --restore` brings back the files and splits you had, and unsaved
  changes survive a crash.
- **A configuration you can test, and plugins that do things.** Bindings,
  servers, options and themes are Zirric values, so `zirric test` checks
  your config like any other code; the status line, a bufferline,
  relative numbers, indent guides and visible whitespace are options.
  Plugins react to files being opened and saved, run programs and web requests in the background, show
  pickers and panes, and bring modes of their own.

::: callout info "Early days"
These docs describe hang 0.22.0 and what has changed since; the
[changelog](/changelog) lists what each version changed. hang is young:
its keys, commands and config API may still change from one version to
the next.
:::

## Where to go next

- [Getting started](/getting-started): install hang, open your first files, take the tutor.
- [Editing](/editing): modes, movement, selections, git, programs, terminals and debugging.
- [Language servers](/language-servers): what works out of the box, and adding your own.
- [The config project](/configuration): make hang yours.
- [Plugins](/plugins): commands, modes and hooks of your own.

hang is free software under the [Mozilla Public License 2.0](https://mozilla.org/MPL/2.0/).

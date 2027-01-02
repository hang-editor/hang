<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo/hang-logo-dark.svg">
    <img src="assets/logo/hang-logo-light.svg" alt="hang" height="56">
  </picture>
</h1>

hang is a modal editor for the terminal: you select first, then act on
the selection, an idea it owes to [Kakoune](https://kakoune.org) and
[Helix](https://helix-editor.com). It speaks the Language Server
Protocol out of the box, and its configuration and plugins are one
[Zirric](https://zirric.knabel.dev) project.

![hang opens a folder, edits every match at once, completes with gopls, runs the tests and shows the command palette](docs/pages/assets/demo.gif)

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

## Install

With Homebrew, on macOS or Linux:

```bash
brew tap hang-editor/tap
brew install hang
```

To look around first, [try it in your browser](https://hang.knabel.dev/try),
on a small Zirric project.

Debian, Alpine and Arch packages come from a package repository; the
docs' [Getting started](https://hang.knabel.dev/getting-started)
says how to add it. Or download hang for macOS, Linux, Windows or
FreeBSD from the [releases](https://github.com/hang-editor/hang/releases)
and put `hang` on your `PATH`, or build it with Go 1.27 or newer:

```bash
go install github.com/hang-editor/hang/cmd/hang@latest
```

From a checkout, `go build -o ~/.local/bin/hang ./cmd/hang` does the
same.
`hang --version` says which version you have.

Then `hang .` opens the file picker on a folder, and `hang config edit`
opens your config.

## Documentation

The docs are at
[hang.knabel.dev](https://hang.knabel.dev/), built
from [`docs/`](docs/pages/index.md), a [docmd](https://docmd.io) site:
`cd docs && npx @docmd/core dev`. What each version changed is in the
[changelog](docs/pages/changelog.md). The design notes are in
[`DESIGN.md`](DESIGN.md).

The demo above is recorded with [VHS](https://github.com/charmbracelet/vhs)
from [`demo/demo.tape`](demo/demo.tape): `vhs demo/demo.tape`.

## License

hang is licensed under the [Mozilla Public License 2.0](LICENSE).

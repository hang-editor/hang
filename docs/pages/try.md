---
title: "Try hang in your browser"
description: "hang, with Zirric's language server and debugger, running in your browser on a small Zirric project."
---

# Try hang in your browser

<iframe src="/playground/?embed" title="hang in the browser" style="width: 100%; height: 34rem; border: 1px solid #3b4261; border-radius: 6px; background: #1a1b26"></iframe>

This is hang itself, built for WebAssembly, editing a small Zirric
project. Click into it and type: `space f` opens another file, `:w`
writes one, `space k` shows what a name is and `g d` goes to where it
is declared. [Open it in a window of its own](https://hang.knabel.dev/playground/)
for more room, and for the keys this page would take, such as
`ctrl+w`.

Zirric's [language server](https://zirric.knabel.dev/tooling/language-server)
and [debugger](https://zirric.knabel.dev/tooling/debugger) run beside
it, each in a web worker: errors show as you type, and `:debug-start`
runs `main.zirr`, its output in a pane below. `space G b` sets a
breakpoint on the line first, and the debugger stops there, showing
the values of the variables beside the code. See
[Debugging](/debugging) for the rest. `:run zirric run main.zirr` runs
it without the debugger, and `:run zirric test` runs the tests.

The project lives in your browser: your changes are still there when
you come back, and "Reset project" starts again with the sample. The
first visit takes a moment, to download hang and Zirric.

`space y` copies to your clipboard and `space p` pastes from it; the
browser may ask you first whether the page may read it.

## Try a config

hang's [configuration](/configuration) is a Zirric project, and the
browser has one too. [Open the config](https://hang.knabel.dev/playground/?config)
to start with the starter config, or `:config-open` opens it in the
window above. Change it, `:w` and `:config-reload`, and hang works as
you configured it. Zirric's language server knows the hang API there:
`space k` over `hang.Options` shows what it takes. Your config stays in
the browser too, and "Reset config" throws it away.

## What is not there

What needs programs of your computer: git, terminals, shell commands
(`|`, `!`), agents, and language servers other than Zirric's. `:run`
runs `zirric` only. To use all of hang, [install it](/getting-started).

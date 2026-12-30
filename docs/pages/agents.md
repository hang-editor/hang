---
title: "Agents"
description: "Letting an AI agent read what you have open in hang, over the Model Context Protocol."
---

# Agents

An AI agent that speaks the Model Context Protocol (MCP), such as a
coding assistant in another terminal, can read what you have open in
hang: your files as they are in the editor, unsaved changes included,
what you selected, and the language servers' errors and warnings.

Tell the agent to start `hang mcp` as an MCP server. For Claude Code:

```sh
claude mcp add hang -- hang mcp
```

Other agents take the same command, `hang mcp`, in their MCP settings.

## What the agent can do

| Tool | What it reads |
|---|---|
| `list_buffers` | the files open in hang, which one is shown, and which have unsaved changes |
| `read_buffer` | a file's text as hang has it, with line numbers; a range of lines if asked |
| `get_selections` | your selections in the file shown, as line and column ranges with their text |
| `open_file` | shows you a file at a line, to point at what it is talking about; `ctrl+o` takes you back |
| `get_diagnostics` | the language servers' errors, warnings and hints, for one file or all |

The agent cannot change your files through hang: it reads, and at most
moves your view with `open_file`, which hang notes on the status line.

## Which hang it reaches

Each running hang listens on a socket of its own, which only your user
can open, in `$XDG_RUNTIME_DIR/hang` (or a `hang-` folder of yours in
the temporary folder). `hang mcp` asks the hang working in the agent's
folder, or in the nearest folder above it, and otherwise the one
started last. It looks again for every request, so hang may start after
the agent, or restart. When no hang runs, the agent is told to start
one.

To keep agents out, turn the `mcp` option off, for one hang with
`:set mcp false` or always in the config:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.set(config, "mcp", false)
}
```

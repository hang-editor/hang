---
title: "Agents"
description: "Working with a coding agent in hang's agent pane, and letting agents elsewhere read what you have open."
---

# Agents

## An agent in hang

hang runs coding agents that speak the Agent Client Protocol (ACP) in
a pane of their own. It knows these:

| Agent | Name | Command |
|---|---|---|
| Claude Code | `claude` | `claude-agent-acp` (`npm install -g @agentclientprotocol/claude-agent-acp`) |
| Codex | `codex` | `codex-acp` (`npm install -g @agentclientprotocol/codex-acp`) |
| Gemini CLI | `gemini` | `gemini --acp` |
| GitHub Copilot | `copilot` | `copilot --acp` |
| GitHub Copilot through `gh` | `gh-copilot` | `gh copilot --acp` |
| OpenCode | `opencode` | `opencode acp` |
| Cursor | `cursor` | `cursor-agent acp` |
| goose | `goose` | `goose acp` |
| Qwen Code | `qwen` | `qwen --acp` |
| Kimi | `kimi` | `kimi acp` |
| Auggie | `auggie` | `auggie --acp` |
| Mistral Vibe | `vibe` | `vibe-acp` |
| Kiro | `kiro` | `kiro-cli acp` |
| Junie | `junie` | `junie --acp=true` |
| Factory Droid | `droid` | `droid exec --output-format acp-daemon` |
| Cline | `cline` | `cline --acp` |
| Kilo | `kilo` | `kilo acp` |
| Amp | `amp` | `amp-acp` |
| Grok Build | `grok` | `grok agent stdio` |
| OpenHands | `openhands` | `openhands acp` |

Install an agent as its makers say; Claude Code and Codex speak ACP
through adapters, the others by themselves. Other agents of the ACP
registry go into the config with `hang.Agent`.

`:agent` starts the one the `agent` option names, or else the first one
installed in this order. `:agent-pick` lists those installed and starts
the one you pick in place of the one running, and the option keeps it.

The config adds agents, or changes how one starts, by name, and can
choose one for good:

```zirric
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		hang.Agent("goose", ["goose", "acp"]),
		hang.Agent("codex", ["codex-acp", "-c", "model=\"o3\""]),
		hang.Options(["agent": "goose"]),
	])
}
```

An agent signed in as you use it elsewhere is signed in in hang too.
When it wants a sign-in first, hang lists the ways it offers: the agent
signs in by itself (and may open your browser), or, for some ways, hang
runs it in a terminal for you to answer, after which `:agent` starts
it. `esc` leaves it signed out.

`:agent` opens the agent's pane below the window, starting the agent
in hang's working folder. The pane is highlighted as Markdown, which
agents write. `:agent fix the failing test` sends a prompt
from anywhere; in the pane, `i` and typing writes a prompt at its end,
after `›`, and `enter` sends it. The reply streams in, with the agent's
thoughts after `∴`, its plan (a checklist it ticks off in place, or the
plan a planning mode wrote), and its tool calls, each on a line that
follows it: `⚙` while it runs, with what it does as soon as the agent
says (the command it runs, the file it reads) and, after two seconds,
for how long, then `✓` or `✗` when it ends. A command that ended keeps
how long it took and shows the last line of its output below, such as
the summary of a test run. A call still running when the turn ends,
such as the command you cancelled, shows `⊘` and "did not finish". One prompt runs at a time: one given while the
agent works goes when it is done. `:agent-cancel` stops the prompt, and
`:agent-stop` stops the agent, keeping the pane. When the agent's
program ends on its own, the pane says so with what it last wrote to
its error output, and the next prompt starts it again.

`:agent-selection explain this` sends the prompt with what you
selected, each selection with its file and lines, or with the whole
file when nothing is selected; as you have it in hang, unsaved changes
included. Without a prompt, the next one you give takes them along.

Agents may offer modes, ways of working: Claude Code asks before every
change in Manual, plans without changing files in Plan, and decides on
permissions itself in Auto. The pane says the mode the agent starts in;
`:agent-mode plan` changes it, `:agent-mode` alone (or `space i m`)
lists them to pick one, and the pane notes when the agent changes it
by itself.

Agents offer slash commands, such as Claude Code's `/compact` or
`/code-review`: a prompt that starts with one runs it. `:agent /`
completes them with `tab`, and `:agent-commands` (`space i /`) lists them
with what they do; picking one starts an `:agent` prompt with it, for
you to add the rest.

When the agent is done, the status line says how much of its context
the conversation uses and what it cost so far, when the agent tells:
`claude is done (2% of its context, $0.10 so far)`. What the agent
notes about itself, such as a setting it turned off, shows in the pane
as a `!` line.

Agents have settings for the session, such as Claude Code's model,
effort and fast mode, or opencode's model: `:agent-set model sonnet`
changes one (`tab` completes settings and values), `:agent-set model`
lists the values to pick one, and `:agent-set` alone (`space i ,`) lists
the settings. An agent that offers its modes as a setting, as opencode
does, gets them from `:agent-mode` too.

A conversation goes on after hang quits: `:agent-sessions` (`space i h`)
lists the agent's earlier sessions in this folder, the newest first,
and picking one continues it in the pane, the agent telling its
conversation again. Claude Code and opencode keep them.

The agent's keys are under `space i`: `space i i` writes a prompt,
`space i s` one that takes the selections along, `space i o` shows the
pane, `space i p` picks the agent, `space i m` its mode, `space i /` a slash
command, `space i h` an earlier session, `space i ,` a setting, `space i c` stops
the prompt and
`space i q` the agent.

The agent mostly works in your files itself: when one of its tool calls
ends, hang reloads the files that changed, unless you changed them too.
When it asks for permission, to edit a file or run a command, hang asks
you in a picker of its options, such as allow once, always or reject,
with the change beside it as a diff (or the command it would run);
`esc` answers nothing, which the agent takes as no. Which tools need
asking is the agent's own setting.

When the agent asks you a question, as Claude Code does when it wants
you to choose, hang asks each question in a picker of its choices, with
what a choice means beside it. "Other…" lets you type your own answer
instead; for a question that takes several answers, `tab` checks them
and `enter` answers. A question to answer in words takes what you type,
and `enter` alone skips it. `esc` declines the questions, and the agent
goes on without your answers. The pane notes what you answered.

`hang config health` lists the agents hang knows and whether they are
installed.

## Agents elsewhere

An AI agent that speaks the Model Context Protocol (MCP), such as a
coding assistant in another terminal, can read what you have open in
hang: your files as they are in the editor, unsaved changes included,
what you selected, and the language servers' errors and warnings.

An agent you start with `:agent` gets hang as an MCP server by itself,
reading the hang that started it. An agent started elsewhere needs to
be told to start `hang mcp` as an MCP server. For Claude Code:

```sh
claude mcp add hang -- hang mcp
```

Other agents take the same command, `hang mcp`, in their MCP settings.

### What the agent can do

| Tool | What it reads |
|---|---|
| `list_buffers` | the files open in hang, which one is shown, and which have unsaved changes |
| `read_buffer` | a file's text as hang has it, with line numbers; a range of lines if asked |
| `get_selections` | your selections in the file shown, as line and column ranges with their text |
| `open_file` | shows you a file at a line, to point at what it is talking about; `ctrl+o` takes you back |
| `get_diagnostics` | the language servers' errors, warnings and hints, for one file or all |

The agent cannot change your files through hang: it reads, and at most
moves your view with `open_file`, which hang notes on the status line.

### Which hang it reaches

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
	return hang.apply(config, [hang.Options(["mcp": false])])
}
```

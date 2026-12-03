# subagent (PiG, Go)

Runs a subagent in a child session and shows its answer in a floating window.
The parent session keeps its context clean; the subagent gets its own prompt,
tool scope and model.

This is the A-plan from the design discussion: an in-process child session
(`ctx.CreateAgentSession`), with each role declared as one file, so a role
never costs a process or a build.

## The tool

```
task(agent: "reviewer", prompt: "...", cwd?: "...")
```

Returns the subagent's final text plus how long it took and how many tools it
called. Several `task` calls in one turn run in parallel; each is a separate
child session.

## The window

- `/subagents` or `alt+a` opens the log. Rebind it in `keybindings.json` under
  the action `subagents.open`.
- `j`/`k` pick a run, `Enter` pastes that run's summary into the editor,
  `q`/`Esc` closes.
- The window updates while a run is still going.

## Agent files

Same shape as the Pi subagent extension, so the existing files keep working:

```markdown
---
name: reviewer
description: Code review specialist for quality and security analysis
tools: read, grep, find, ls, bash
model: deepseek-flash
thinking: low
---

You are a senior code reviewer...
```

`tools` accepts `read, bash` or `[read, bash]`. `model` is a bare id or
`provider/model`. `thinking` is optional. A file without `name`,
`description` or a body is skipped.

`reuse: true` keeps this agent's child session warm between tasks; see
[Context and cache](#context-and-cache).

`extensions` loads extra extensions into the child session when a role needs a
tool a child does not have by default:

```markdown
---
name: web-scout
description: Searches the web and reports sources
tools: read, web_search
extensions: [./web-search]
---
```

Paths are relative to the child session's working directory. The child binds
these extensions before it is prompted, so their tools are in its registry.

Discovery order, later sources override earlier ones by name:

1. `$PIG_SUBAGENT_AGENTS` (directories, split like `PATH`)
2. `.pig/agents` in the workspace or its nearest ancestor
3. `<config root>/agent/agents` (`~/.config/pig/agent/agents`)
4. `~/.pi/agent/agents` — read for compatibility with an existing Pi setup

Files are re-read on every `task` call, so a new agent works without
`/reload`. If no file is found at all, the built-in read-only agents
(`searcher`, `reviewer`, `tester`, `explorer`) are used.

## Context and cache

A task starts a fresh in-memory child session, so the agent's context is clean:
it sees its own system prompt (the agent file body plus `<cwd>`), the tool
schemas, and the task text. It never sees the parent conversation, and the
parent gets back only the final answer.

Two budgets keep both sides lean:

- **What returns.** The parent receives at most 6000 characters of the summary
  (`maxResultChars`). A longer answer stays whole in the run log; the tool
  result says so, and `Enter` in the window pastes the full text.
- **What a child loads.** Skills, prompt templates, extension discovery and the
  host's `APPEND_SYSTEM.md` are off, so a reviewer does not carry an
  `exa-web` skill it cannot use.

That is the clean-context side. The cache side is `reuse: true` in an agent
file:

- one warm session per agent and working directory, kept for 20 minutes after
  its last task;
- the next task continues that session, so the whole previous transcript is a
  cached prefix instead of being re-explored;
- the session is closed when it reaches 50% of the model's context window or
  60k tokens, whichever comes first, when its agent file changes (the resolved
  configuration is fingerprinted), when its run fails or is aborted, or after
  `reuseIdle` (20 minutes);
- `/subagents clear` closes every warm session now; so does session shutdown.

Reuse is off by default because a follow-up task then reasons over the previous
task's tool output — the opposite of a clean context. Turn it on for roles
where follow-ups are common (`scout`, `searcher`), keep it off for `reviewer`
and `planner` where a stale assumption is expensive.

A fresh child caches only its small stable prefix (agent prompt + tool
schemas); a warm one caches the transcript. The window shows both numbers per
run: cumulative input/output tokens, the cache-read share, and the current
context size.

## What a child session can do

A child session has PiG's built-in tools only: `read`, `bash`, `edit`, `write`,
`grep`, `find`, `ls`. Extension tools, MCP tools, `codemode` and `tool_search`
are not in a child session's registry unless the agent file names them under
`extensions`. That is also why the roles here are read-only by default: the
subagent reports, the parent edits.

Other limits worth knowing:

- child sessions nest at most 8 deep (`ctx.ChildSessionDepth`);
- the log keeps the newest 50 runs per session, in memory;
- child sessions are in-memory, so they write no session file;
- the host's `APPEND_SYSTEM.md` is not appended to a subagent's prompt.

## Build

```bash
pig install ./subagent --validate-only --json   # resolve, build, check identity
pig -e ./subagent                               # try it in one session
```

The directory is loaded automatically once it sits under
`<config root>/agent/extensions`.

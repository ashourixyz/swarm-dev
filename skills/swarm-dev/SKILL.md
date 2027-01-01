---
name: swarm-dev
description: What swarm-dev is (a Claude Code plugin that plans epics, splits them into one-PR stories and builds them in parallel herdr panes) and how to drive it. Use when asked to plan or build an epic with a swarm, how to use swarm-dev, how to set up a project for it, or why /swarm-dev:swarm stopped and what to do next.
---

swarm-dev turns an agreed design into merged PRs. The user agrees an HLD or an epic with a co-author
agent; agents split it into epics and one-PR stories, then build the stories in parallel, each in
its own herdr pane the user can watch. The user approves every level before the next one starts.
This text covers v0.31.0. All state lives in the board, the directory `swarm.sh config board_dir` prints.

## First run in a project

Work from the root of a git repo with a GitHub origin. The slash commands, `swarm.sh conduct` and
every agent run inside herdr (`HERDR_ENV=1`). `init`, `next`, `status`, `config`, `flow`,
`outcomes`, `retro`, `handover`, `wait-pr`, `version` and `update` also work outside it. Agents use your session's provider. A Claude subscription needs nothing passed. Foundry (`CLAUDE_CODE_USE_FOUNDRY`) passes `ANTHROPIC_FOUNDRY_*` and `ANTHROPIC_DEFAULT_*_MODEL`. Bedrock (`CLAUDE_CODE_USE_BEDROCK`) passes `AWS_BEARER_TOKEN_BEDROCK` and `ANTHROPIC_DEFAULT_*_MODEL`.

1. `swarm.sh init` creates the board, `.claude/swarm/`, a CI workflow and a pre-commit hook (both also refuse files under `.swarm/`), and
   names the `Bash(swarm.sh merge *)` allow rule if it is missing. It overwrites no file but an unedited old `Board.base`.
2. The user runs `claude` in that folder once and accepts the trust prompt. Only the user can.
3. `/swarm-dev:hld <title>` (a design that becomes several epics) or `/epic <title>` (one epic)
   opens a co-author pane; the user writes the draft there and agrees it.
4. `/swarm-dev:swarm` runs the rest. The first time it asks once for the brief, which is then
   committed as `.claude/swarm/brief.md`.

## Why /swarm-dev:swarm stopped

It stops only when the user must act: a draft HLD or epic, plans to approve, a `lead` story, a PR
held for them (a protected path, money, or a merge of the base that dropped base lines), an expired
login, an agent waiting on a prompt, a proposed rule, or a `blocked` or `later` item. A PR GitHub will not merge without an approving review is held for them too. An older session stops too once a newer one leads the board: `swarm.sh lead` prints `superseded:`, and the session ends its own loop.
When the user asks for a PR held for money or a protected path to be merged, the lead merges it with `swarm.sh merge --asked-file <file> <PR URL>`, their words in `<file>`.
Only the user agrees a draft epic, through /epic, which writes `agreed:` as it sets `status: active`.
The lead sets a new or draft epic `active` itself only when no agreement is needed: it has a `parent:`, an agreed HLD grants `epics`, or `lead_epics = on`. An `agreed:` already on a draft is
stale and does not count. After the user acts, run `/swarm-dev:swarm` again.
An `escalated <slug>` story (failed on the top model, called impossible, or held) is the lead's: it re-scopes it and runs `swarm.sh reset`, or `swarm.sh drop`, and tells the user why. README's
§ When `/swarm-dev:swarm` stops for you has the full table.

## While it builds

The lead keeps one `swarm.sh wait --lead` running and acts on each line it prints: `stuck:` (an idle
builder, 60 minutes by default), `conflict:`, `unmerged:`, `no-review:`, `main-red:`, `sign-blocked:`,
`planned:` (a plan swarm's agents have all written their output), `plan-missing:` (one of them ended without it), `usage:` (an estimate past `usage_warn_percent`, a warning only) and `idle:` each name their exit. From review round 2 the round cap sends back only regressions and
false statements; the rest is logged as deferred. Each time a person steps in, log it with
`swarm.sh intervene lead-hand|user-caught <cause> "<line>"`. The lead makes routine calls (restarts, reviews, conductors, load, a `--force-with-lease` push to a story branch after its same-diff and signed checks) without asking, and logs each the same way.
Fold story PRs by closing each with the comment `combined into #<n>` (exact, case-sensitive) from the closing login; see `${CLAUDE_PLUGIN_ROOT}/docs/lead-by-hand.md`, § Combining story PRs into one.

## Commands

| Command | Use |
|---|---|
| `/swarm-dev:hld <title>`, `/epic <title>` | write a draft HLD or epic with a co-author |
| `/plan-hld <hld>`, `/plan-epic <epic>` | split an HLD into epics, or an epic into stories |
| `/swarm-dev:swarm` | do the next step and loop until the user must decide |
| `swarm.sh next` / `status` | the next step / agents that need a look and what waits on the user |
| `swarm.sh wait --lead` | block until something needs the lead, then print it with its exit |
| `swarm.sh flow` | the project's numbers, one section per question (cost, start failures, holds, ...) |
| `swarm.sh reset <slug> <reason>` | requeue an escalated story, or lift a held one's hold |
| `swarm.sh version` / `update` | the installed version / fetch the newest (restart after) |

## More detail

- `${CLAUDE_PLUGIN_ROOT}/README.md`: § Getting started and § When `/swarm-dev:swarm` stops for you.
- `${CLAUDE_PLUGIN_ROOT}/docs/method.md`: the method, who does what, and how a project is configured (§ Configuring a project); `swarm.sh config --table` prints every setting.
- `${CLAUDE_PLUGIN_ROOT}/docs/reference*.md`: how each step works; `reference.md` lists which file holds each section.

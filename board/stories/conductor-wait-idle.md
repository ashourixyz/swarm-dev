---
kind: code
status: blocked
fix: true
depends_on: [bg-running-binary]
needs: bg-running-binary: bg_running in Go (panes.py's background-task readers gone), which this changes.
touches: [internal/panes/bgrunning.go:waits, internal/stalls/stalls.go:idle conductor exit, bin/lib/agents.sh:tell deliver, docs/reference-lead.md:tell]
estimate_lines: 200
easy: false
---

# An agent whose only background task is a swarm.sh wait or watch counts as idle, so tell reaches it

https://github.com/ashourixyz/swarm-dev/issues/1502. A conductor that ends its turn with its own `swarm.sh watch` still running in the background stays `working` to swarm.sh, for hours: `status` lists it working, `next` says it "is still working", `tell <conductor> note` prints `noted` but never prompts it, and `close` refuses it. Seen three times on 2026-12-07 (2h22m, 3h44m, 4h05m), and in swarm-dev the same day conductors sat on ready stories for hours. herdr itself reported the pane `done`.

The cause is bg_running (bin/lib/panes.py:145-199, in Go after bg-running-binary): a background task that is only swarm.sh waits (swarm_wait) counts as running with no cap (`k in waits`), so the agent never reads as idle.

The fix, in Go:
- bg_running gains a mode, or a second reader, for "is this agent between turns": a turn that ended with herdr `done` or `idle` and only swarm.sh wait or watch tasks live counts as ended. tell's delivery (bin/lib/agents.sh), status, next's conductor line and close use it, so a note prompts the agent and the wait keeps running. A live task that is not a swarm.sh wait keeps the agent busy as today.
- stalls' `idle: conductor <name> is idle with <slug> startable` gives an exit that reaches it, which after this fix is `tell <name> note`; say so in its test.

It lands in Go where the code it changes is ported (bg-running-binary); the bash caller in tell stays a one-line change and says which port story picks it up (tell-switch).

**Done when:**
- A Go test with a session log whose turn ended with only a background `swarm.sh watch` live reads as between turns; one with a background `make test` live reads as busy.
- A tell test: `tell <agent> note` with herdr reporting `done` and only a swarm.sh watch live prompts the agent (the herdr stub logs the prompt) and prints `noted` and `prompted`.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

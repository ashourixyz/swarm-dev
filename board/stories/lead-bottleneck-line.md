---
kind: code
status: ready
depends_on: []
touches: [internal/leadqueue/, internal/status/, bin/lib/lifecycle.sh:status lead line]
estimate_lines: 180
easy: false
---

# status and next name the lead as the bottleneck

https://github.com/ashourixyz/swarm-dev/issues/1702, asks 1 and 5. On one board the lead did all new work for 90 minutes (208 tool calls, turns of 13 and 25 minutes, 0 builders started in 60 minutes) while 71 agents sat finished and idle on a mostly empty machine, and nothing said so.

`swarm.sh status` and `next` print one line, `lead-bottleneck: the lead has worked <N> min since the last start or hand-off; <M> agents idle; nothing startable`, with the exit `hand the work to an agent: a story through /plan-epic, or a task agent`, when all of: the lead's session has been working for over a set time (a module constant, 20 minutes) with no new builder, review agent or planning pass started; no story is startable; and at least one conductor or agent is idle. Read the lead's activity from events.tsv lines its pane writes and its session's turn times, not from the lead's own scripts. The line goes once anything starts.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a lead busy past the limit, an idle conductor and nothing startable prints the line once; with a builder started in the window it prints nothing.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

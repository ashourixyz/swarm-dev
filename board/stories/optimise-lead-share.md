---
kind: code
status: ready
depends_on: []
touches: [internal/optimise/]
estimate_lines: 140
easy: false
---

# optimise reports the lead's share of the work

https://github.com/ashourixyz/swarm-dev/issues/1702, ask 6. Nothing measures how much of a board's work the lead does itself.

`swarm.sh optimise` adds a row: the lead's working minutes and turns in the window against all agents' working minutes, from the same session and events data the flow report reads. When the lead's share is above a set level (a module constant), the row's fix says to hand non-story work to a task agent and plan stories through /plan-epic.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a window where the lead worked 60 minutes and agents 40 prints the row with the share and the fix; one with a small lead share prints the row without the fix.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

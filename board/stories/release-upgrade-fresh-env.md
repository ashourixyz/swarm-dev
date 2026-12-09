---
kind: code
status: ready
depends_on: []
touches: [bin/lib/merge.sh:release upgrade, bin/lib/lifecycle.sh:upgrade start]
estimate_lines: 100
easy: false
---

# merge --release --upgrade starts the agents' upgrade clean of the lead's old session

On 2026-12-09 `swarm.sh merge --release --upgrade` for v0.41.0 updated the plugin and then started `swarm.sh upgrade` from the lead's own session, which still ran 0.40.0 and asks the user to restart only afterwards. That upgrade inherited the old session's environment and failed every round with `swarm: the binary has no command '_session-state'`; the same command from a fresh 0.41.0 session read sessions fine. Start the detached upgrade with the new version's binary and an environment cleared of the old frame's SWARMDEV_ values (or have merge print the upgrade command for the lead to run after its restart), and say which in the PR.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test where the starting session's environment names an older binary shows the upgrade it starts runs the new version's binary.
- The case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

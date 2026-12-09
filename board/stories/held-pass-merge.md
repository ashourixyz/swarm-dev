---
kind: code
status: ready
depends_on: []
touches: [internal/drive/, internal/leadqueue/]
estimate_lines: 150
easy: false
---

# A review pass held for its parent merges once the parent has merged

Twice in the window a PR that had passed review, held because its stacked parent had not merged, sat unmerged after the parent landed: https://github.com/ashourixyz/swarm-dev/pull/1566 for 9 hours and https://github.com/ashourixyz/swarm-dev/pull/1644 until the lead merged it. When unblock frees a story whose PR has a pass on its current head and is clean against the base, the drive (or wait --lead's unmerged: line) should run review and merge on that head without a new review round.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test with a held pass whose parent merges and whose head is unchanged and clean ends with the PR merged (or the unmerged: line under merge = human), with no new review round.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

---
kind: code
status: ready
depends_on: []
touches: [internal/leadqueue/, bin/lib/merge.sh:main ci wait]
estimate_lines: 120
easy: false
---

# A red required check on main writes its fix-main story even when the job is a shard

On 2026-12-09 main's CI was red on its required `test` check (test-shard (12), tests/upgrade_detached_test.sh) at 387baaa twice and at e05c10a and dbc60b6, yet no `fix-main-<sha>` story was written and no `main-red:` line reached the lead; the user saw it first both times. `swarm.sh merge` printed `test-shard (12) ... is red on main, which does not require it` and `main-ci: ok`, judging by the shard job, which is not required, rather than by `test`, which is. Find where the required check is read and make the aggregate job count: a red required check writes the fix-main story and the main-red line as for any other.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test where main's required `test` job is red only because one non-required shard failed prints `main-red:` and writes the fix-main story, and merge does not print `main-ci: ok`.
- A test where only a non-required, non-aggregated job is red stays quiet, as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

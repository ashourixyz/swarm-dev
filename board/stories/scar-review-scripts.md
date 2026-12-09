---
kind: code
status: ready
depends_on: [upgrade-scar-review]
touches: [internal/scarreview/]
estimate_lines: 140
easy: false
---

# An upgrade's scar review also lists the lead's own scripts

https://github.com/ashourixyz/swarm-dev/issues/1702, ask 7. One lead had written 34 scripts for itself (lock stewards, queue listers, whole-run and timing scripts), most of which swarm-dev now does: board-lock-stale, drive-wire's tick on wait --lead, next and status's queue lines, and optimise.

Extend upgrade-scar-review: besides memory notes and CLAUDE.md, list executable scripts in the folders the lead's config names for its notes (and the board's .swarm/ scratch), and for each one whose name or first comment matches a known job, name the swarm-dev command that now covers it (a table in Go, one row per job), with a prompt to delete it. Unknown scripts are listed without a suggestion.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it touches keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with a notes folder holding a lock-steward script and an unknown script lists both, names board-lock-stale for the first, and suggests nothing for the second.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

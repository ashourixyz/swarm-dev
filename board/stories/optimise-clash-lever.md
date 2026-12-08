---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/optimise/clash.go, internal/optimise/clash_test.go, cmd/swarm/optimise.go:clash input, AGENTS.md:Levers stack_on_clash, docs/reference-lead.md:optimise clash finding]
estimate_lines: 160
easy: false
---

# optimise suggests stack_on_clash from how long clash holds kept stories waiting

The user asked on 2026-12-08 that the levers learned on this run show up in `swarm.sh optimise` and AGENTS.md. `stack_on_clash` is off by default; on 2026-12-08 readonly-folder waited 7 hours on another epic's open PR through one clash, with seven stories behind it, before the lead turned it on for swarm-dev.

In Go (internal/optimise): with `stack_on_clash` off, read the `hold` events whose reason names a clash with one open PR, and how long each story waited before its build started. When the median wait or any single wait passes a threshold (an hour by default, as a named constant), optimise prints a finding: the count of clash holds, the longest, and `fix: set stack_on_clash = on (a story that clashes with one open PR starts stacked on it)`. With it already on, nothing is printed. AGENTS.md's Levers line for `stack_on_clash` adds one sentence: `swarm.sh optimise` suggests it from the repo's clash waits.

**Done when:**
- A Go test over a recorded events log: long clash holds give the finding with its count and longest wait; short ones and a board already on `stack_on_clash` give none.
- AGENTS.md's stack_on_clash Levers line names the optimise suggestion, and docs/reference-lead.md lists the finding.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

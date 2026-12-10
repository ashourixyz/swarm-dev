---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/upgraderound/, cmd/swarm/upgrade_round.go, bin/lib/lifecycle.sh:upgrade_work]
estimate_lines: 200
easy: false
---

# swarm.sh upgrade moves the idle agents it lists

On 2026-12-10 `swarm.sh upgrade` (0.43.0, pid 9327, no epic) printed `will move: conduct-backlog-swarm-dev-72ca67 epic-the-lead-hands-work-off finish-open-prs lead-hold-story review-select-tests-map-fixture`. herdr showed all five `done` at their prompts. It then wrote nothing more to `.swarm/upgrade-0.43.0.log` and moved none of them in 31 minutes. The lead stopped it with TERM at 11:37, and it logged `upgrade stopped: 0 moved, 5 left (exit 143)`. The 0.41.0 upgrade also moved no agent (board/retros/v0.42.0.md), and on 0.42.0 the lead did not run it, so the lead has moved agents by hand on each of the last three releases.

Find where the worker waits after `will move:` (its round over the listed agents and the herdr reads in it), and in Go:
- bound each wait, so an agent that never reads as idle is logged `not moved: <agent> (<why>)` and skipped;
- log one line per agent as it moves;

**Done when:**
- With a stubbed herdr listing three agents done at an empty prompt, upgrade logs a moved line for each and exits 0.
- An agent whose state read never answers is logged `not moved:` with a reason within the bound, and the rest still move.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

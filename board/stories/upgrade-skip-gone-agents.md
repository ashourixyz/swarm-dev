---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/upgraderound/, bin/lib/lifecycle.sh:upgrade_one]
estimate_lines: 80
easy: true
---

# swarm.sh upgrade skips an agent whose story has left the board

On 2026-12-11 the 0.44.0 upgrade (`swarm.sh merge --release --upgrade`) listed `review-epic-guard-reader` under `will move:`. That review agent's story had merged as https://github.com/ashourixyz/swarm-dev/pull/1805 the day before, and its pane was gone. upgrade_one (bin/lib/lifecycle.sh:7337) found no herdr session, resumed the session agents.tsv recorded (:7371), herdr timed out starting it, and the run ended `upgrade done: 3 moved, 1 left (exit 1)`. The lead closed the agent by hand. `swarm.sh tidy` already skips such agents: a done agent whose story or epic left the board is closed, not kept.

In Go (internal/upgraderound): before it lists or resumes an agent, skip one whose story (for a builder or review agent) or epic (for a conductor) is no longer on the board, log `skipped (story gone): <agent>`, and leave it out of the left count, so a run that moves every live agent exits 0.

**Done when:**
- With a fixture agents.tsv naming a review agent whose story file is gone, upgrade logs it as skipped, starts nothing for it, and exits 0 when the rest move.
- An agent whose story is on the board is still moved, as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

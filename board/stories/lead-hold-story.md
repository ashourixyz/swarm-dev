---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/hold/, cmd/swarm/hold.go, bin/swarm.sh:hold, bin/lib/board.sh:unblock, bin/lib/lifecycle.sh:step_up_story]
estimate_lines: 200
easy: false
---

# The lead can hold a story so no conductor starts it, and pause its build without a step-up

On 2026-12-09 the lead ran `swarm.sh hold` on three ready stories to keep them back while an epic was written. `hold` only logs a line, so the backlog conductor started two of them anyway: optimise-lead-share 2 minutes later, and lead-bottleneck-line, which built and merged as https://github.com/ashourixyz/swarm-dev/pull/1734. To stop the running build of next-design-to-hld, the lead ran `swarm.sh close`, which counted a failed attempt and stepped the story up to Fable.

Add a lead hold, in Go: `swarm.sh hold --lead <slug> <why>` keeps the story out of `unblock --startable` and out of every conductor's start until `swarm.sh hold --release <slug>`. Closing the builder of a story under a lead hold counts no attempt and starts no step-up. `next` and `status` list each lead hold with its why. The conductor's own `hold` lines keep their meaning.

**Done when:**
- A story under a lead hold is not printed by `unblock --startable`, and a later conductor `hold` line does not lift it.
- `swarm.sh hold --release` lifts it, and the next `unblock --startable` prints it.
- Closing the builder of a story under a lead hold logs no failed attempt and starts no rung, with `escalate_ladder` set.
- `next` lists the lead hold and its why.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

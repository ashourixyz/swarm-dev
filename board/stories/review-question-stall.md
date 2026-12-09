---
kind: code
status: later
depends_on: []
touches: [internal/leadqueue/, internal/stalls/]
estimate_lines: 150
easy: false
---

# wait --lead flags a review agent that has stopped without a review file

review-drive-wire stopped on 2026-12-08 at 10:39 with a question ('tell me to go on') and sat 19 hours: it wrote no review file and no stop note, so its conductor counted the review as running and nothing surfaced it. In Go: wait --lead and stalls print `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>` once a review agent has been idle past stall_minutes with no review file.

**Done when:**
- A test with a review agent idle past stall_minutes and no review file prints the line once; one with its review file written prints nothing.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

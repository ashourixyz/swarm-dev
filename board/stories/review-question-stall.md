---
kind: code
status: ready
depends_on: []
touches: [internal/leadqueue/, internal/stalls/]
estimate_lines: 150
easy: false
---

# wait --lead flags a review agent that has stopped without a review file

review-drive-wire stopped on 2026-12-08 at 10:39 with a question ('tell me to go on') and sat 19 hours: it wrote no review file and no stop note, so its conductor counted the review as running and nothing surfaced it. In Go: wait --lead and stalls print `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>` once a review agent has been idle past stall_minutes with no review file.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test with a review agent idle past stall_minutes and no review file prints the line once; one with its review file written prints nothing.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

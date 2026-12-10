---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/review_idle.go, internal/stalls/, bin/lib/build.sh:review brief]
estimate_lines: 140
easy: false
---

# review-idle: flags a review agent stopped on a question even when an older round left a findings file

On 2026-12-10 review-epic-guard-reader's background `wait-pr` was killed when the machine ran low on memory (about 16:08). The agent then ended its turn on a question to no one ("1. Resume ... 2. Stop and hand off ..."), and sat there 5 hours while https://github.com/ashourixyz/swarm-dev/pull/1805 stayed green and the stacked epic-guard-switch waited on it. The lead found it by reading panes and told it to resume; it passed and merged within 30 minutes.

Nothing flagged it. The review-idle check from https://github.com/ashourixyz/swarm-dev/pull/1717 fires only for a review agent idle past stall_minutes "with no review file", and it reads that as the file merely existing (cmd/swarm/review_idle.go:96: `Findings: r.exists(... reviews/<slug>.md)`). An earlier round on the same PR had written `.swarm/reviews/epic-guard-reader.md` (and its nudge at 15:19), so the stuck round looked done.

Two parts:
- In Go: count the findings file only when it belongs to the agent's current round, written after the agent last started or for the head in `.swarm/reviews/<slug>.head`, so a stale file from an earlier round no longer hides an idle agent.
- The review brief (bin/lib/build.sh): when the agent's own background wait or merge is killed or exits without its answer, it runs it again once, and if that fails writes its stop note. It never ends its turn on a question, since no one reads its pane.

**Done when:**
- A fixture with a findings file older than the review agent's start, and the agent idle past stall_minutes, gets a `review-idle:` line from `stalls` and `wait --lead`.
- A findings file from the current round still keeps the line away, as now.
- The review brief tells the agent to rerun a killed wait once, then stop with a note, and never to ask a question.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

---
kind: code
status: later
depends_on: []
touches: [internal/merge/, bin/lib/merge.sh:queue wait]
estimate_lines: 150
easy: false
---

# swarm.sh merge stops waiting when GitHub never queued the PR

On 2026-12-09 `swarm.sh merge` on https://github.com/ashourixyz/swarm-dev/pull/1633 printed `queued ... waiting for the merge queue` and waited 26 minutes while GitHub showed the PR DIRTY (a conflict with main) and no merge-queue entry. In Go: while it waits, merge re-reads the PR's mergeQueueEntry and mergeStateStatus, and stops with the conflict refusal the builder acts on when there is no entry and the PR is DIRTY, or with a gh-error line when the entry never appears.

**Done when:**
- A test where the queue has no entry and the PR is DIRTY ends within one poll with the conflict refusal; one with an entry waits as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

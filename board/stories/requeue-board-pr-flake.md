---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/merge/requeue.go, internal/merge/requeue_test.go]
estimate_lines: 80
easy: true
---

# A board PR the queue drops on a flaky test is requeued once

On 2026-12-10 the merge queue dropped the board PR https://github.com/ashourixyz/swarm-dev/pull/1809, which changed only board/stories/, when tests/review_agent_test.sh failed in test-shard 6 of its merge group; main was green at the same base (29905a7e). `swarm.sh merge` printed `not requeued: tests/review_agent_test.sh did not pass on the head 5103342` (internal/merge/requeue.go:356): the requeue from https://github.com/ashourixyz/swarm-dev/pull/1730 needs the failed test to have passed on the PR's own head, and a board-only head runs no tests (CI's board-only gate skips them), so a board PR is never requeued. The lead requeued it by hand.

In Go, in internal/merge/requeue.go: a PR whose changes are all board files (as the board-only gate judges them) counts as touching no test, so a failed_checks dequeue on a test is requeued once, as for a PR that does not touch the test. The once-only limit and every other refusal stay.

**Done when:**
- A board-only PR dropped on a failed test file is requeued once, and a second drop is not.
- A code PR whose failed test did not run on its head is still refused, as now.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

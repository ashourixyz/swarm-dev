---
kind: chore
status: ready
depends_on: []
touches: [cmd/swarm/wait_pr_test.go:TestWaitPrHeldLockEndsAtDeadline, cmd/swarm/wait_pr_test.go:waitPrTestStart]
estimate_lines: 20
easy: true
---

# wait-pr's held lock test leaves nothing writing when its folder is removed

On 2026-12-30 the merge queue dropped #3172 on one red test, and the PR had not changed it. TestWaitPrHeldLockEndsAtDeadline passed its checks, then failed in clean-up: `TempDir RemoveAll cleanup: unlinkat .../proj/.swarm: directory not empty` (go-checks-shard (2), https://github.com/ashourixyz/swarm-dev/actions/runs/52767224916/job/163322584096).

**Scope:**
- Something the test started still wrote under `.swarm` while Go removed the folder. Clean-ups run last first, so the held gh is killed while wait a still runs and can go on to write. waitPrTestStart's clean-up then kills and reaps wait-pr's own process group, but gh may run in a group of its own. Find the writer before you fix it.
- Stop and reap every process the test started, in an order that lets none go on, before the folder goes. Do not retry or ignore the removal.
- If other tests that use waitPrTestStart can fail the same way, fix it in that helper.

**Done when:**
- The PR names the process that wrote, and shows the failure on the old code with that write made slow or late.
- The same change to the timing passes on the new code, and `go test -run TestWaitPr -count=20 ./cmd/swarm` passes.

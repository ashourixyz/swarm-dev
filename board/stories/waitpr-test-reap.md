---
kind: code
status: ready
port: true
depends_on: []
touches: [cmd/swarm/wait_pr_test.go:waitPrTestStart, cmd/swarm/wait_pr_test.go:waitPrTestWait, cmd/swarm/wait_pr_test.go:TestWaitPrHeldLockEndsAtDeadline]
estimate_lines: 30
easy: true
---

# Tests-only: a wait-pr test ends only once the processes it started are gone

Needs nothing. TestWaitPrHeldLockEndsAtDeadline (cmd/swarm/wait_pr_test.go) turned go-checks red on #3056, a PR that changes nothing under cmd/, and failed 3 of 20 local runs under load. Its assertions pass; the failure is the cleanup: "TempDir RemoveAll cleanup: unlinkat .../proj/.swarm: directory not empty".

The likely cause, from reading the test and not yet proven: it sends SIGKILL to wait a's process group and returns without waiting for a to exit, and waitPrTestStart's cleanup does the same, so t.TempDir's removal can run while a process of a's still writes under .swarm. Prove or refute that first. If it holds, fix it once in the shared helper: its cleanup kills the group and then reaps the command, with a bound, and does not call Wait a second time where waitPrTestWait already did. If something outside a's process group does the writing, name it in the PR and end that too. Do not retry or ignore the removal error, and do not loosen the test's 2 s to 10 s bound.

**Done when:**
- The PR quotes the failure reproduced on main (`go test ./cmd/swarm -run TestWaitPrHeldLockEndsAtDeadline -count=20` with other load on the machine) and names what was still writing.
- The same command under the same load passes 40 of 40 with the fix, and the other TestWaitPr tests pass with `-race`.
- No file but cmd/swarm/wait_pr_test.go changes, besides the story's own file.

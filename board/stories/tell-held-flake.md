---
kind: code
status: ready
fix: true
depends_on: []
touches: ["cmd/swarm/moved_tell_test.go:TestMovedTellQueuedMeetsAHeldState"]
estimate_lines: 30
easy: true
---

# The held tell's test passes every time

`TestMovedTellQueuedMeetsAHeldState/waiting` (`cmd/swarm/moved_tell_test.go`) failed once on a PR that changed only Markdown, and passed when run again: attempt 1 of https://github.com/ashourixyz/swarm-dev/actions/runs/53127636934.
A test that fails now and then drops PRs from the merge queue.

Read that run's failure first. The test waits for the second `tell:findings` row, then for an entry in the queue, then reads the entry, its tries file and the pane's prompts as if nothing more were being written. Find which of them it can read too early.
If the code itself can lose the tell or send it twice, fix the code, and say so in the PR.

**Done when:**

1. The PR names what raced, with file:line and the failing line of that run.
2. The test passes 200 times in a row with `-race`, run beside the package's other tests, and the PR shows the command and its end.
3. What the test checks is not weakened: each of its expects stays, or the PR says what now covers it.

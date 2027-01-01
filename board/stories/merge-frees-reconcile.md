---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: ["cmd/swarm/merge_after_steps.go:Reconcile", "cmd/swarm/reconcile.go:the lock", "docs/reference-merging.md:the reconcile lock"]
estimate_lines: 120
easy: false
---

# A merge that waits never keeps a reconcile out

https://github.com/ashourixyz/swarm-dev/issues/3331 reports a `swarm.sh merge` that held `.swarm/reconcile.lock` for over 40 minutes while it waited on a PR's approval, so every other reconcile gave up after 300 s.

On main, merge has a lock of its own (`internal/merge/lock.go`), and takes the reconcile lock only for the reconcile it runs after a merge (`cmd/swarm/merge_after_steps.go`).
So first find how a waiting merge can hold it: a lock that names the merge's pid and is not freed on some path, or a step inside that reconcile that waits. Fix that cause, in the one place all callers use.
If main cannot do it any more, name the change that fixed it, and add only the test.

Out of scope: merge's own lock, and how long a reconcile waits for another.

**Done when:**

1. A test starts a merge that waits on its PR (stubbed gh), then runs a reconcile, which finishes and moves another merged story while the merge still waits. It fails when the merge holds the lock.
2. A test shows the lock is free after the reconcile inside a merge ends by success, by failure and by a signal, while the merge's process lives on.
3. The PR says what held the lock, with file:line, and `Fixes #3331`.

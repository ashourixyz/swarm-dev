---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [release-check-go, release-merge-reads-go, merge-deps-context, ci-gate-switch, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: release-check-go: release.Moved. release-merge-reads-go: release.QueueEmpty. merge-deps-context: Deps.Context. ci-gate-switch: queue_merge as it leaves it.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/enqueue.go, internal/merge/enqueue_test.go]
estimate_lines: 290
easy: false
---

# Go that nothing runs: merge through a merge queue, a release holding the lock to its merge

Needs release-check-go (release.Moved), release-merge-reads-go (release.QueueEmpty), merge-deps-context (Deps.Context) and ci-gate-switch (queue_merge's call of the binary). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: no head may merge unwatched. internal/merge/enqueue.go (queue.go is ci-gate-go-queue's), rule for rule from merge_pr's queue branch, queue_merge, queue_rc and queue_stopped. It prints `merge queue: <base> has one, so #<n> goes through it` and takes the lock (passed in). A release keeps the lock, runs release.Moved, then release.QueueEmpty with `swarm.sh merge --release[ --upgrade] <url>`; any other merge frees the lock right after the enqueue. The enqueue is `gh pr merge <n> --repo <r> --auto --match-head-commit <h>`, giving the `queued:` line, or the `gh pr merge --auto failed (...)` line and a read back. A stop before the wait starts runs ci_gate stop and refuses `unconfirmed (stopped by SIG<name>): ...`; the name comes from the caller's stop. ci_gate queued runs in-process with MERGE_CI_SECONDS and the scaled MERGE_POLL, its stop through the context. queue_rc lets a printed merge beat a signal's status. Each exit maps as bash maps it: 0 (no merge commit is unconfirmed), 1, 4 (two texts), 5 (`...: review the new head`), 6 (a merge line recorded, `merge: #<n> <why>` printed, QUEUE_BAD set) and the rest (unconfirmed, with the auto-merge note). On a merge it records `merge <target> ok`, prints the `merged: #<n> through the merge queue ...` line, keeps the release's own commit for its tag, and reads the batch's commit with ci_gate pushed. tests/merge_queue_test.sh's qrc case (:180-183,254) sources merge.sh to call queue_rc; its four calls become Go cases here, so merge-switch can drop it. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `queue` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go tests through a stub host and stub modes, each want recorded from the bash with the commands in the PR: queued and merged; merged with no commit; dequeued; never queued after a failed and a good enqueue; a new head; another head merged (QUEUE_BAD); a timeout; a stop before the wait and during it; a release keeping the lock and refused by QueueEmpty; the lock freed after the enqueue otherwise.
- queue_rc's four cases from tests/merge_queue_test.sh:254 as Go cases, each want as the bash prints it: 143 with a merged line, 3 with an empty merged line, 143 with a merge at another head, 7 stopped by SIGTERM.
- Each goes red on a worktree copy without .git with one rule broken (the lock freed for a release, queue_rc ignoring a printed merge, QUEUE_BAD not set); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

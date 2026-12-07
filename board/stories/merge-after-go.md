---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [merge-calls-swap, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: merge-calls-swap: merge_pr's tail as it leaves it, each step a binary call in its own shape.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/after.go, internal/merge/after_test.go]
estimate_lines: 250
easy: false
---

# Go that nothing runs: merge's wait for CI on the base, and the story route's tail and merged-elsewhere branch

Needs merge-calls-swap: merge_pr's tail as it leaves it, each step a binary call in its own shape. Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: the wait for CI on the base and what it starts. internal/merge/after.go, rule for rule from merge_pr's tail on the story route and its merged-elsewhere branch; the --board, --release and --lead tails are merge-after-routes-go's. Every step is passed in. The wait (shared by every route, its verdict handed to the route's tail by Run): ci_gate main in-process with MERGE_CI_SECONDS, the scaled MERGE_POLL and MERGE_POLL_MAX, MERGE_CI_GRACE, and .swarm/main-waits on the story route only. ok runs the main notes and records ok; `covered <sha> <pr>` becomes `covered by <s7> (PR #<n>)`, and a covered exit of any other shape becomes rc 3 with `error ci_gate main said ...`; a red's `note:` line is kept for fix-main. It records `main-ci <target> <why>`, prints `main-ci: <ci_data of why>` and, when covered, the `CI on <base> at <o7> is left to ...` line. ok runs the red-main clear and red runs fix-main, each a failure warning only. The story route's tail runs reconcile, its die line from its own die file recorded as `reconcile - <why>`, then the story note with its caveats word for word, then the reconcile, CI and QUEUE_BAD dies. The landed branch records `merged elsewhere`, prints `already merged: ...`, reconciles and notes with its own caveat, and exits 0. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `after` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go tests through stub steps, each want recorded from the bash with the commands in the PR: ok, red, timeout, error, covered and covered of another shape; the waits dir on the story route only; a failed clear and a failed fix-main; reconcile failing on the story route and on landed; each caveat (QUEUE_BAD, CI not green, reconcile failed, the override clause); each final die.
- Each goes red on a worktree copy without .git with one rule broken (the waits dir passed off the story route, a covered wait taken as not green in the note, reconcile skipped after a red main); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

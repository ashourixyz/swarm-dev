---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [merge-calls-swap, lead-pr-merge-route, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: merge-calls-swap: merge_pr's tail as it leaves it, each step a binary call in its own shape. lead-pr-merge-route: the --lead tail.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/afterroutes.go, internal/merge/afterroutes_test.go]
estimate_lines: 200
easy: false
---

# Go that nothing runs: what merge does after a --board, --release or --lead PR has merged

Needs merge-calls-swap (merge_pr's tail as it leaves it, each step a binary call in its own shape) and lead-pr-merge-route (the --lead tail: its own CI wait, no reconcile, https://github.com/ashourixyz/swarm-dev/pull/1416). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: what a merge starts. internal/merge/afterroutes.go, rule for rule from merge_pr's tail on the three other routes, given the wait's verdict (merge-after-go's) by Run. Every step is passed in. On --board, when merged and ok, the ready tell runs with prev as the queue commit or oid ^1, or oid~<commits> for a rebase. A Finish PR's conductor (not finish-backlog) closes when idle in herdr, else the `stays open` line. --release runs release_parent and the upgrade, each line word for word. --lead records and prints its CI verdict as lead-pr-merge-route has it, with no reconcile and no story note. Each route's exit as bash gives it. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `afterRoute` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go tests through stub steps, each want recorded from the bash with the commands in the PR: a board ready tell with each prev form, and none when not ok; a Finish PR in and out of herdr, and finish-backlog; a release with and without --upgrade, and a failed release_parent; a --lead PR on ok and on red, with no reconcile call.
- Each goes red on a worktree copy without .git with one rule broken (prev as oid^1 on a rebase, finish-backlog's conductor closed, reconcile run on --lead); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

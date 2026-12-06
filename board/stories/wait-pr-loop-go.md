---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitpr/loop.go, internal/waitpr/loop_test.go, internal/waitpr/green.go, internal/waitpr/green_test.go, scripts/test-map.tsv:internal/waitpr/loop*.go row]
estimate_lines: 300
easy: false
---

# Go that nothing runs: wait-pr's pass loop, its gh error rules and first-green

Needs nothing from this epic. It takes its reads, the budget, the pauses, the clock, the marker, the events line, the red scan and the transient test as a Deps of its own, as internal/merge's Deps does, and the switch fills it (the transient test with merge.Transient from merge-deps-context, so no copy of the pattern is made and internal/merge is not edited here). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. In internal/waitpr, rule for rule. Each pass: the GraphQL pass unless WAIT_PR_FRESH, else the head read when due and the check read. Pending: the queued back-off doubling to the cap, WAIT_PR_EDGE, the no-check-runs and unstarted-workflow graces, `pending:` only on a change, the `not waited on:` note once, the age note's shorter pause. The budget's stretch or wait, which moves the graces and the default deadline. The error arm: paths stripped; a spent budget read once and waited to its reset, past --timeout an end naming it; a transient error WAIT_PR_TRIES in a row; a rate limit with budget left at the retry pause plus up to half again. The deadline, with no read at or past it. `green:` then first-green: Store.Mkdir of .swarm/first-green/<owner>+<repo>#<n>, the events line, the marker removed when the line cannot be written. `red:`, then the red scan with the time left. Whole seconds, as bash's SECONDS. No pause is scaled: wait-pr's are not today.

**Done when:**
- Go tests through fakes, each case's lines and exit code recorded from the bash: green, red, pending to green, the queued back-off `2 4 8 8`, the edge cut, no check runs past the grace, an unstarted workflow, a spent budget with and without --timeout, three transient errors then a fourth, the deadline with no read after it, WAIT_PR_FRESH with no cache and no back-off, first-green once per PR, the marker removed on an unwritable events.tsv, and the red scan given the time left.
- Each goes red on a worktree copy without .git with one rule broken (the doubling, the edge, the tries, the marker's one-folder mkdir); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.

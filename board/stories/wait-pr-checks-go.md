---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitpr/checks.go, internal/waitpr/checks_test.go, internal/waitpr/bound.go, internal/waitpr/bound_test.go, scripts/test-map.tsv:internal/waitpr/checks*.go row]
estimate_lines: 270
easy: false
---

# Go that nothing runs: wait-pr's check read, its GraphQL pass and one deadline over each

Needs nothing from this epic. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. In internal/waitpr. The check read and the GraphQL pass run ci_gate's head and poll modes through a CIGate function in their Deps, which takes a context, the arguments and a stdout. wait-pr-switch fills it with merge.CIGate in-process (head from ci-gate-go-head, poll from ci-gate-go-poll, Context and Getenv from merge-deps-context). The check read passes the expected-workflow memo, the poll cache's Getenv overlay and age note while the share is on (one under the shorter of poll and retry; 0 under WAIT_PR_FRESH), and the conditional host; its `not waited on:` second line is kept apart. The GraphQL pass returns the head fields, the verdict or none, the budget it read, and why it fell back (cut to 200 characters; a rate limit marks GraphQL spent). The cancellation boundary is the whole call, not each gh run. One context, from the time left with within's one-second floor, covers the CIGate call with its cache-lock wait and every read inside it, and every gh run the wrapped host makes; a cut is 142. It adds no rule to internal/merge (epic constraint).

**Done when:**
- Go tests through a fake CIGate whose replies are recorded from the bash's ci_gate head and poll runs, and a fake CodeHost and Store: green, red and pending verdicts; the memo read once; the overlay only while the share is on; an age note read back; a GraphQL pass that judged, one that judged nothing, one past one page (its budget still returned) and one with a rate limit.
- A fake CIGate that blocks until its context ends returns at the time left as 142, and one called at 0.4 s left gets a second; a hung gh run through the wrapped host is cut the same way.
- Each goes red on a worktree copy without .git with the floor, the share, the 200-character cut or the context passed to CIGate broken; the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.

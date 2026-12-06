---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitpr/args.go, internal/waitpr/args_test.go, internal/waitpr/head.go, internal/waitpr/head_test.go, docs/port/swarm-names.tsv:SWARM_MERGE_CI_SECONDS row, docs/port/swarm-names.tsv:SWARM_MERGE_POLL row, docs/port/swarm-names.tsv:SWARM_WAIT_PR_GRACE row, docs/port/swarm-names.tsv:SWARM_WAIT_PR_RETRY row, docs/port/swarm-names.tsv:SWARM_WAIT_PR_POLL_MAX row, scripts/test-map.tsv:internal/waitpr/head*.go row]
estimate_lines: 280
easy: false
---

# Go that nothing runs: wait-pr's arguments, settings and head read

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. New rules package internal/waitpr, rule for rule from wait_pr. Arguments: --timeout and --head repeat, --head is 7 to 40 hex digits, the URL form, the usage line word for word. Settings: SWARM_MERGE_CI_SECONDS, SWARM_WAIT_PR_GRACE, SWARM_MERGE_POLL, SWARM_WAIT_PR_RETRY and SWARM_WAIT_PR_POLL_MAX, each `is '<v>', not whole seconds` (exit 2), base 10 (09 is 9), the defaults. The head read: gh pr view's six fields, or REST's PR endpoint in PR_REST_HEAD's words (mergeable null is UNKNOWN) through a conditional host the caller passes, its error the last line of gh's stderr. A head that is not --head yet is pending, its grace counted from the first read that found another head. CONFLICTING ends it naming the base; UNKNOWN on an open PR is read again. It returns parsed values; the loop (wait-pr-loop-go) takes them as plain values and the switch joins the two.

**Done when:**
- Go tests, each want recorded from the bash with the commands in the PR: every usage error and bad setting, `--timeout 09`, the head read giving a head, a conflict, UNKNOWN then MERGEABLE, --head behind then reached, --head behind past the grace, the REST form's fields, and a failed read's last stderr line.
- Each test goes red on a worktree copy without .git with its rule broken (octal parsing, the grace from the wrong read, the hex range); the PR quotes the FAIL lines.
- tests/port_swarm_names_test.sh passes with the five rows naming internal/waitpr; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.

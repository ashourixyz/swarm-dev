---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [net-read-go, ci-gate-go-poll, gh-rate-go, merge-deps-context, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: net-read-go: NetRead and NetError. ci-gate-go-poll: the poll mode for one head. gh-rate-go: the budget check and kept budget. merge-deps-context: Deps.Context.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/headgreen.go, internal/merge/headgreen_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs: merge's read of whether its head is green, GraphQL first and REST after

Needs net-read-go (NetRead, NetError), ci-gate-go-poll (the poll mode), gh-rate-go (the GraphQL budget) and merge-deps-context (Deps.Context). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: a red or unknown head must never merge. internal/merge/headgreen.go, rule for rule from head_green and ci_green. It runs one poll for the head through the poll mode in-process, loop `merge`, within MERGE_GRAPHQL_SECONDS (120), with its own memo of expected workflows. The budget check (poll_graphql_due, RATE_STOP_PERCENT) and the kept budget come from internal/ghrate through a func, since this package may not import it. A verdict up to CI_GATE_ERROR that is no network error (NetError) stands, with its lines. A spent budget, a failed query or one cut at its bound falls back to ci_gate head through NetRead with no time bound, read again only on a network error. The first two say so on stderr as wait-pr says them. A network failure on every try refuses `cannot tell whether the head <h7> is green: <why>; run swarm.sh merge again`. A red or pending head refuses `the head <h7> is not green: <lines joined by '; '>`. A green head's second line (`not waited on:`) is printed. tests/merge_graphql_reads_test.sh pins this from outside. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `head` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go tests through a stub host, each want recorded from the bash with the commands in the PR: green, red and pending by GraphQL; a spent budget, a failed query and a cut query each falling back to REST with its stderr line; a REST network error read again, then green; every try on the network; a green head with a not-waited-on line.
- Each goes red on a worktree copy without .git with one rule broken (a GraphQL network error taken as the verdict, the stderr line dropped, a red head read again); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

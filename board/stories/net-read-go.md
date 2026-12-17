---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [merge-deps-context, readers-exit, port-wait-pr]
needs: merge-deps-context: Deps.Context, so each try runs inside the read's deadline.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/netread.go, internal/merge/netread_test.go]
estimate_lines: 230
easy: false
---

# Go that nothing runs: the network retry on merge's reads

Needs Deps.Context (merge-deps-context). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: merge's head check and the dropped-lines reads go through it. internal/merge/netread.go, rule for rule from net_error and net_read (bin/lib/merge.sh:195-234). NetError: the line names one of NET_ERRORS as a whole word in any case and no HTTP status, once every word holding a / is dropped. NetRead takes the run as a func, a deadline (a 1 s floor, or none for -), the code a network failure exits (any but 0 and 142 for -) and a Nap func(seconds) error: every try runs inside the one deadline from the first; a try that fails that way on a network error naps the next of NET_WAITS and runs again, NET_TRIES tries in all; then `the read failed on the network after <n> tries: <line>` and NET_FAILED. A try the deadline cuts exits 142 with that try's output, and a deadline already past exits 142 with no try, as within's 142 reaches every caller's `did not list ... within Ns` line (merge.sh:1264,1319,1454). The nap is the wiring's scaled nap (SWARM_SLEEP_SCALE, as bash nap scales, bin/lib/agents.sh:1248), never Deps.Sleep, which is unscaled (cmd/swarm/cigate.go:32). The patterns and counts are constants. No program starts here.

**Done when:**
- Go tests through a stub run and a recording Nap, each want recorded from the bash with the commands in the PR: NetError over gh's error lines (each NET_ERRORS word, a 404, a 422, a 403 rate limit, a repo named timeout in a URL); one network failure then an answer (exit 0, one nap of 2); three failures (the line, NET_FAILED, naps 2 then 5); a try the deadline cuts (142, that try's output); a deadline already past (142, no try); a non-network failure (no retry).
- Each goes red on a worktree copy without .git with one rule broken (the / words kept, the HTTP check dropped, one try too many, a cut try mapped to 1); the PR quotes the FAIL lines.
- A 403 rate-limit line is no network error to NetError (bin/lib/merge.sh:193, bash's net_error), so NetRead never retries it; the Go merge still waits for the rate limit's reset and keeps the PR queued (internal/merge/queued_rate.go, https://github.com/ashourixyz/swarm-dev/pull/2066), and a Go test shows NetRead returns that line at once.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

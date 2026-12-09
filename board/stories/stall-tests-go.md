---
kind: code
status: ready
port: true
depends_on: []
touches: [tests/events_tail_stall_test.sh, internal/stall/]
estimate_lines: 200
easy: false
---

# The events-tail stall tests run as Go tests, one case per test

`swarm.sh optimise` on 2026-12-09 found `tests/events_tail_stall_test.sh:header` held 1 story for 1,341 minutes in a clash hold in 30 days: every story that adds a stall case edits that file's shared header. The stall rule itself now runs in Go (https://github.com/ashourixyz/swarm-dev/pull/1645).

Move the file's cases to Go tests in `internal/stall`, one `func Test...` per case, so a new case adds a function rather than editing a shared header. Keep in the bash file only what has to run through `swarm.sh` end to end, if anything, and say which cases those are in the PR. No case may be dropped.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- Every case the bash file checks today is checked by a Go test or kept in the bash file, and the PR lists each one with where it went.
- `go test ./internal/stall/` and `scripts/select-tests.sh --run` pass.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.

---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [policy-port, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: policy-port: internal/policy's role table; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/roles_check_test.go, docs/port/tests.tsv:tests/roles_test.sh row]
estimate_lines: 90
easy: true
---

# A Go test fails a role in the Go role table that nothing starts

Uses internal/policy's role table from policy-port. This is tests.tsv's tests/roles_test.sh go_check: a Go test fails a role in the Go role table that no command file's agent line and no Go start call passes. No Go start call exists until port-agent-starts, so for now the test scans commands/*.md agent lines and the bash start_agent callers in bin/lib/*.sh, and says so in a comment; port-agent-starts must extend it. It lives in cmd/swarm, since a rules package reads no file.

**Done when:**
- `go test ./cmd/swarm/` passes. Adding a role to internal/policy's table that nothing starts makes it fail; the PR body shows that FAIL line from a worktree copy. docs/port/tests.tsv's tests/roles_test.sh row names the test.

---
kind: code
status: blocked
epic: port-wait-pr
risk: high
port: true
depends_on: [ci-gate-go-head, ci-gate-go-head-expected, ci-gate-switch, readers-exit]
needs: ci-gate-go-head: the head mode and its checks reader, which poll reuses. ci-gate-go-head-expected: the expected-workflow reads, which poll reuses. ci-gate-switch: tests/ci_gate_cases_test.sh on the binary alone, whose mode list this extends.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/poll.go, internal/merge/poll_test.go, tests/ci_gate_cases/poll.cases, tests/ci_gate_cases_test.sh:mode list, scripts/test-map.tsv:internal/merge/poll row]
estimate_lines: 260
easy: false
---

# ci_gate's poll mode is Go

Needs merge.CIGate's head mode and its checks reader (ci-gate-go-head), the expected-workflow reads (ci-gate-go-head-expected), and tests/ci_gate_cases_test.sh as ci-gate-switch leaves it, binary only. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. risk high: internal/merge is protected, so the user merges it. New internal/merge/poll.go registers `poll`, rule for rule from ci_gate.py's poll_read, poll_checks, poll and POLL_COMMIT (bin/lib/ci_gate.py:700-834, :1101-1103). It reuses the head mode's checks and expected-workflow Go and adds no copy of them. It is the Python's own rule moved, as each helper-epic mode is, and adds no new rule. Add tests/ci_gate_cases/poll.cases. ci_gate.py is gone by the time this builds, so each want is recorded from ci_gate.py's poll at the last tag that holds it, with the commands in the PR. ci_gate_cases_test.sh's list of modes gains poll.

**Done when:**
- tests/ci_gate_cases_test.sh passes with poll.cases covering: a head judged green and red, pending, nothing judged, more than one page of checks (its budget still given), a rate limit, and a GraphQL error; it goes red with poll.cases removed.
- Each poll case goes red on a worktree copy without .git with one rule broken (the page check, the budget line, the head match); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.

---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: report.Phases and MergeTime are on main (internal/report/text.go:24, :327).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesjoin/phases.go, internal/outcomesjoin/phases_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: outcomes_join.py's per-PR times (time in state, green time, minutes), in internal/outcomesjoin

Go that nothing runs yet (P10; oj-switch switches it). New rules package internal/outcomesjoin, with its package comment, holding outcomes_join.py's per-PR time rules, rule for rule:
- NO_PR, Parsed (:12-17: a stub may leave out the last six fields) and PROf (:19-26: with '-' pulls the one PR, else the last named PR the meta holds);
- Secs and Minutes (:28-39): empty for a missing or unparsed time, or an end before the start;
- PRECEDENCE, FixedAt and TimeInState (:41-79): the cuts, each piece's phase by precedence at its middle, rounding from the start so the parts sum to the rounded whole, a run with gh's year-1 start dropped;
- GREEN, RunEnd and GreenAt (:81-104).
Secs reads a time as python3's fromisoformat does, with Z as +00:00 (a naive time is local). Reuse report.MergeTime where its rule is the same, and say so in the PR. outcomes_join.py runs its whole report at import, so its functions cannot be called alone. A Go table pins each case to the value the Python body gives over the same inputs, so the test starts no python3 and outlives the .py; the PR shows how it ran the Python. Cases: a check that ends after the merge, two overlapping phases, a tell before the PR opened, a commit after a tell, a cached record with no conclusion, a commit status with no completedAt, a head green before its PR opened.

**Done when:**
- (1) The Go test passes over those cases, each expected value as the Python gave it; the PR quotes the Python run. (2) In every case, TimeInState's parts sum to Minutes(start, merged). (3) On a worktree copy without .git it goes red when PRECEDENCE puts ci above fixing, when GreenAt counts an entry with no conclusion as green, and when a year-1 start is kept. The PR quotes the FAIL lines. (4) go test ./... and scripts/select-tests.sh --run pass.

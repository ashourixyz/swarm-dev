---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [go-report-findings, helpers-shared-base, helpers-shared-sections]
needs: go-report-findings (helpers-shared-report, https://github.com/redscaresu/swarm-dev/pull/1228): report.FixedRows. report.PRKey is on main (internal/report/text.go:75).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/recurring/recurring.go, internal/recurring/recurring_test.go, internal/recurring/testdata/rules.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: recurring.py's counting rules and retro_recurring.py's list, in internal/recurring

Needs FixedRows from go-report-findings. Go that nothing runs yet: recurring.py, retro_recurring.py and outcomes_join.py switch together in oj-switch (P10). New rules package internal/recurring, with its package comment. It holds recurring.py's rules except the git ones, which recurring-go-git adds, rule for rule:
- FOLD, Fold and FoldGroup (:8-19);
- FindingDay (:52-58): a malformed, impossible (2026-02-30) or future day is none;
- DatedFixes (:60-64), PRsBetween, and Recurring (:66-77): most PRs first, then by kind;
- Block (:79-96), taking the check-story lookup as a function, so it needs no git here.
It also holds RetroRows, retro_recurring.py's body (:10-24) as lines: the window's fixes after folding, each kind on MIN_PRS (3) or more PRs with no check for any name in its group, as `<kind>: <n> PRs, as <names>`, else the one none line. Today is an argument. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/recurring/testdata/rules.json, recorded once from recurring.py's functions (imported with python3 -I) and retro_recurring.py (run with runpy over a board folder with no git, so no kind has a check), and the PR shows that python3 run. Cases: tests/recurring_kinds_test.sh's and tests/retro_recurring_test.sh's rows, a 2026-02-30 day, a future day, a folded group and a tie in PRs. Block's and RetroRows' check handling is pinned with a lookup that names one kind.

**Done when:**
- (1) The Go test passes, byte for byte, over the cases named, each answer as the Python gave it. (2) On a worktree copy without .git it goes red when FindingDay takes a future day, when Recurring sorts a tie by PRs alone, and when RetroRows skips folding. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.

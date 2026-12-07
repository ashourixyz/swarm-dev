---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [loop-exit, port-frame]
needs: the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/clock/compare_test.go:Python runner, internal/clock/compare_test.go:TestCompareUnsetToday, internal/clock/clock_test.go:clock.py cases, internal/clock/testdata/py/, internal/ghcache/compare_test.go:Python runner, internal/ghcache/records_compare_test.go:Python runner, internal/ghcache/testdata/py/, internal/eventsoutcome/compare_test.go:Python runner, internal/eventsoutcome/testdata/py/, internal/layers/time_test.go:clock.py read]
estimate_lines: 240
easy: false
---

# The clock, ghcache and eventsoutcome compare tests check the Go against recorded Python answers

Needs no story. Same pattern as retired-report-goldens: internal/clock/compare_test.go, internal/ghcache/compare_test.go and records_compare_test.go and internal/eventsoutcome/compare_test.go each record their Python side's answers into their package's testdata/py/, once at the base, and compare the live Go with them. Only pinned cases get static answers. TestCompareUnsetToday (internal/clock/compare_test.go:185,203) unsets the pin and compares the real local day with Python's, which no recorded date can stand in for. It becomes a Go-only real-clock check in internal/clock: today with no pin is the local zone's date of the clock's now, also across a midnight the test sets with TZ, and stays right on any later date. internal/clock/clock_test.go and internal/layers/time_test.go name clock.py: on the base, show whether each reads the file; one that does is changed the same way, one that only names it stays. Each test keeps its case count, the unset-pin check aside.

**Done when:**
- (1) No Go test under internal/clock, ghcache, eventsoutcome or layers runs or opens a bin/lib .py. (2) On a worktree copy without .git with bin/lib/clock.py, gh_cache.py and events_outcome.py deleted, go test over those packages passes, each test with its base's case count, listed in the PR. (3) On that copy, one rule broken in each package's Go turns its test red, and the real-clock check goes red with today taken in UTC and with the pin left set; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.

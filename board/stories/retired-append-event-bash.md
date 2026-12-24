---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [frame-events-go, frame-go-wire, loop-exit, port-frame]
needs: frame-events-go: event lines written by the Go. frame-go-wire: bin/swarm.sh sources no agents.sh.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/events/bash_compare_test.go, internal/events/golden_test.go, internal/events/testdata/golden/, docs/port/tests.tsv:internal/events row]
estimate_lines: 160
easy: false
---

# The events compare test checks the Go against recorded bash lines, and runs no bash

Needs frame-events-go (port-frame: every command's event line is the Go's) and frame-go-wire (port-frame: bin/swarm.sh sources only binary.sh), so no bash runs append_event and a live comparison has nothing left to guard. On the base, git grep -n -w append_event over bin/, hooks/, scripts/ and tests/ shows no caller outside bin/lib/agents.sh; a caller stops the story for the lead. Record what bash append_event writes for each case under internal/events/testdata (the events.tsv lines, the files' state, stderr, as bashCase gives them) into testdata/golden/, once at the base. git mv bash_compare_test.go golden_test.go; TestBashCompare becomes TestGolden and compares the Go Appender with those files; runSample, bashCase and runBash go. bin/lib/agents.sh is not edited: retired-bin-lib-gone deletes append_event, EVENT_SEP and EVENT_OUTCOME_AWK with the rest of bin/lib, after retired-py-test-readers stops tests/test_file_timeout_test.sh sourcing agents.sh for EVENT_OUTCOME_AWK (:51-53).

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): lines only. append_event is bin/lib/agents.sh:353, EVENT_SEP :334 and EVENT_OUTCOME_AWK :339; its one bash caller is record_event (:330). On main two tests still call it: tests/events_tail_agents_test.sh (:49, :82), which events-tail-go-checks deletes, and tests/events_test.sh (:364), whose writer cases frame-tests-outside moves. Both are port-frame's, upstream. No scripts/test-map.tsv row names internal/events, at the plan or on main: the catch-all `go.mod go.sum cmd/** internal/**` (:1235) maps it, so that touch is gone.

**Done when:**
- (1) internal/events/bash_compare_test.go is gone, and internal/events' tests run no bash. (2) go test ./internal/events/ passes over every case the compare test ran on the base, the count in the PR. (3) On a worktree copy without .git, the Go dropping version= from a line's tail, and keeping an invalid pair, each turn the golden test red; the PR quotes the FAIL lines. (4) tests/events_test.sh passes; gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.

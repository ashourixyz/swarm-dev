---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/unblock_scan.go:epic-planned, internal/boardstate/planned.go, internal/boardstate/planned_test.go, bin/swarm.sh:dispatch _epic-planned, bin/lib/board.sh:epic_planned, "tests/after_key_test.sh:arm-epic-planned-go cases", "tests/diff_fixtures_unblock_scan.sh:arm-epic-planned-go cases", "tests/events_test.sh:arm-epic-planned-go cases", "tests/swarm_commands.sh:arm-epic-planned-go cases"]
estimate_lines: 160
easy: false
---

# Whether an epic was ever planned is read in process, with no bash arm

`_epic-planned` (cmd/swarm/unblock_scan.go:60, from next_front.go:57 and drive.go:869) runs bash's epic_planned (bin/lib/board.sh:436). Port it: a story counted in the epic on the board, or one finished and gone from the board's history (the binary's `_finished` read), or one deleted here and not committed, or a board with no history to read, which never reads as unplanned.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_epic-planned` is gone from dispatch, and no Go file names it. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.

---
kind: code
status: ready
epic: port-frame
port: true
risk: high
depends_on: []
touches: [cmd/swarm/reconcile_arms.go:close-idle-start, cmd/swarm/reconcile.go:close-idle call, cmd/swarm/review.go:close-idle call, cmd/swarm/merge_after_steps.go:close-idle call, bin/swarm.sh:dispatch _close-idle-start, bin/lib/lifecycle.sh:close_when_idle, "tests/binary_dispatch_test.sh:arm-close-idle-go cases", "tests/conductor_close_test.sh:arm-close-idle-go cases", "tests/diff_fixtures_close_idle.sh:arm-close-idle-go cases", "tests/diff_fixtures_close_idle_start.sh:arm-close-idle-go cases", "tests/nopy_list.txt:arm-close-idle-go cases", "tests/readonly/_close-idle-start:arm-close-idle-go cases", "tests/reconcile_arms_test.sh:arm-close-idle-go cases", "tests/reconcile_pull_test.sh:arm-close-idle-go cases", "tests/swarm_commands.sh:arm-close-idle-go cases"]
estimate_lines: 160
easy: false
---

# The detached close of a finished pane starts from Go, with no bash arm and no python3

`_close-idle-start` (cmd/swarm/reconcile_arms.go:24, from reconcile.go:338, review.go:144 and merge_after_steps.go:165) runs bash's close_when_idle (bin/lib/lifecycle.sh:161), which starts `_close-when-idle` through `python3 -I` for its setsid. Start it from Go in a session of its own, by the detached start upgrade already uses (internal/upgraderun/detach.go) if it fits. Keep: PROJECT_DIR as its folder, stdin closed, its output in CLOSING_DIR/<name>.log and its pid in <name>.pid, the pid it waits on, both `closes once` lines (a review pane's and a conductor's), and the line for a CLOSING_DIR that cannot be made. risk: high, as it closes panes.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_close-idle-start` is gone from dispatch, no Go file names it, and no python3 starts on any of its three callers with a failing python3 first on PATH. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.

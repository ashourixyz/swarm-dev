---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/lead_starts.go, cmd/swarm/lead_starts_test.go, cmd/swarm/no_agent.go:lead-starts call, bin/swarm.sh:dispatch _lead-starts, bin/readonly/_lead-starts, tests/readonly/_lead-starts, bin/lib/lifecycle.sh:lead_bridge_starts, bin/lib/lifecycle.sh:lead_sleep_exit, "tests/diff_fixtures_lead_wait_body.sh:arm-lead-starts-go cases", "tests/diff_fixtures_lines_body.sh:arm-lead-starts-go cases", "tests/diff_fixtures_pane_stop.sh:arm-lead-starts-go cases", "tests/diff_fixtures_prompt_body.sh:arm-lead-starts-go cases", "tests/diff_fixtures_prompt_stops.sh:arm-lead-starts-go cases", "tests/lead_starts_test.sh:arm-lead-starts-go cases", "tests/swarm_commands.sh:arm-lead-starts-go cases"]
estimate_lines: 130
easy: false
---

# The lead's poll resumes an agent after a sleep in process, with no bash arm

`_lead-starts sleep-exit` (cmd/swarm/no_agent.go:315, from prompt_lines.go:391) runs bash's lead_sleep_exit (bin/lib/lifecycle.sh:635). Port that one kind: the resume, its tell:resume line, and the two fields it answers.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_lead-starts` is gone from dispatch and from the read-only set, and no Go file names it. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.

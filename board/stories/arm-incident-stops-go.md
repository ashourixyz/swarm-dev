---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/close.go:record-incident call, cmd/swarm/close.go:api-stopped call, cmd/swarm/tell.go:record-incident call, cmd/swarm/tell.go:api-stopped call, cmd/swarm/tell_check.go:api-stopped call, bin/swarm.sh:dispatch _record-incident, bin/swarm.sh:dispatch _api-stopped, bin/lib/agents.sh:record_incident, bin/lib/agents.sh:api_stopped, "tests/close_arms_test.sh:arm-incident-stops-go cases", "tests/diff_fixtures_close.sh:arm-incident-stops-go cases", "tests/diff_fixtures_tell.sh:arm-incident-stops-go cases", "tests/incidents_test.sh:arm-incident-stops-go cases", "tests/readonly/_api-stopped:arm-incident-stops-go cases", "tests/readonly/_record-incident:arm-incident-stops-go cases", "tests/swarm_commands.sh:arm-incident-stops-go cases", "tests/tell_arms_test.sh:arm-incident-stops-go cases"]
estimate_lines: 140
easy: false
---

# Close and tell log an incident and read an API stop in process, with no bash arm

Two arms. `_record-incident` (called at cmd/swarm/close.go:271 and tell.go:630) runs bash's record_incident (bin/lib/agents.sh:387): the incident event line, with internal/agentnames' slug= and role= fields in its tail. `_api-stopped` (close.go:364, tell.go:243, tell_check.go:193) runs api_stopped (:504), whose answer is already internal/panecheck's StopKind, with any failure read as not stopped. Call both in Go.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_record-incident` and `_api-stopped` are gone from dispatch, and no Go file names them. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.

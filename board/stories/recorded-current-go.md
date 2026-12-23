---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [restart-session-go, session-sites-binary, nopy-expect, readers-exit, port-story, port-close]
needs: restart-session-go: Session; session-sites-binary: the Go recorded_session; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/restart/recorded.go, internal/restart/recorded_test.go, cmd/swarm/recorded_current.go, bin/ported/_recorded-current, bin/lib/lifecycle.sh:recorded_current, tests/diff_fixtures_recorded_current.sh, tests/diff_fixtures_restart_session.sh:header comment, tests/nopy_list.txt:recorded_current_body line, tests/speed_list.txt:recorded_current_body line, docs/port/exit-codes.tsv:_recorded-current rows, scripts/test-map.tsv:cmd/swarm/recorded_current row]
estimate_lines: 120
easy: true
---

# The session an agent is in now is Go, and bash's recorded_current runs the binary for upgrade

Needs restart-session-go's Session. From other epics: session-sites-binary's Go recorded_session (`_session-id`, bin/lib/agents.sh:288) and nopy-expect. internal/restart gains recorded.go: RecordedCurrent (recorded_current, bin/lib/lifecycle.sh:523-529): the recorded session followed through Session to where a /clear moved it, the recorded one when its file is missing or misshapen, nothing when none is recorded. Entry `_recorded-current <name>` in cmd/swarm/recorded_current.go, with its marker. Bash recorded_current becomes one binary_run line for upgrade (lifecycle.sh:3967,4117), which port-upgrade ports (P3). Only that line runs it, so it stays out of READ_ONLY_COMMANDS. Body fixture fx_recorded_current_body in a new tests/diff_fixtures_recorded_current.sh. Its nopy line names python3, awk, sed, perl and curl, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) go test ./internal/restart/ passes with RecordedCurrent's cases recorded from the bash: none recorded, after a /clear, and a misshapen argv. (2) tests/upgrade_test.sh passes; tests/diff_run.sh --base <base> <head> is clean on fx_recorded_current_body; tests/nopy_test.sh passes with the new line; the speed job's log has its row within its bounds. (3) On a worktree copy without .git it goes red with the recorded session given after a /clear; the PR quotes the FAIL line. (4) recorded_current is one binary_run line. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.

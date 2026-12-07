---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstop/verdict.go, internal/leadstop/verdict_test.go, internal/events/events.go:forbidden, internal/events/events_test.go:Forbidden case]
estimate_lines: 140
easy: true
---

# Go words lead-stop's block, logs its verdict and takes its deadline, with no caller yet

Needs nothing from this epic or another. Adds files to internal/leadstop with no package comment. No caller: hook-stop-switch wires it. (1) The deadline: LEAD_STOP_SECONDS (45) times SWARM_SLEEP_SCALE through internal/clock, 1 s at least (:57-58). (2) Block(line): the JSON lead-stop prints (:273-274), byte for byte through pyjson.Encode. (3) The verdict line goes through internal/events' Appender as `lead-stop <step> blocked|allowed` with role=lead (the version from the plugin root), and the Appender already refuses SWARM_FORBID_PROJECT. Export its forbidden check (internal/events/events.go:123) as Forbidden, so the switch passes that one copy's answer to Fresh and Keep.

**Done when:**
- (1) go test ./internal/leadstop/ ./internal/events/ pass, with cases recorded from the bash: the block JSON for a line with a quote, a backslash and an é; the deadline at scale 0.01, 1 and 2; the verdict line for a step and for `-`; Forbidden for the forbidden checkout, a worktree of it and another project. (2) On a worktree copy without .git, the test goes red with the 1 s floor dropped, with ensure_ascii off, and with Forbidden ignoring a worktree; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.

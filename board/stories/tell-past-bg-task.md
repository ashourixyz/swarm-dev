---
kind: code
status: blocked
fix: true
depends_on: [tell-switch]
touches: [internal/tells/state.go:turnIdle, internal/tells/state_test.go:long task case, internal/bgtasks/between.go:new stale-task read, internal/bgtasks/between_test.go:stale task case]
estimate_lines: 70
easy: false
---

# A tell reaches an agent whose turn is over and whose only live task has run past stall_minutes

A queued tell is delivered once the agent reads idle (internal/tells/state.go:57-71, turnIdle). Short of its session log showing an ended turn, that means bgtasks.Between holds, and Between counts any live background task other than a swarm.sh wait, watch or wait-pr as busy, at any age (internal/bgtasks/between.go:35-45). Claude Code takes a prompt while a background shell runs, so the agent could read the tell. The swarm still waits for the task to end, and a hung one never ends. On 2026-12-17 the tells to wait-pr-loop-go and release-check-switch, each ended on a hung background shell, were never delivered, and the lead typed them into the panes with `herdr pane send-text`. Issue #2317's second half is the same case: a review agent's background `gh pr checks --watch`.

Tell delivery runs in bash until tell-switch (port-tell) moves it to Go: today bin/lib/agents.sh:1861-1873 (tell_state and turn_idle) calls between_turns. So this story waits on tell-switch and changes only the Go path that switch wires in. For tell delivery only, also count as idle an agent whose turn has ended and whose every live task is either a wait (as now) or one that started stall_minutes or more ago. Close, tidy and status keep Between as it is (cmd/swarm/bg_running.go:125, internal/drive/tidy.go:155, internal/statusagents/statusagents.go:289), since closing an agent mid-task would kill the task.

**Done when:**
- Go tests cover: a turn over with a non-wait task past stall_minutes (the tell delivers), one under stall_minutes (it waits), a turn still under way with an old task (it waits), and Between itself unchanged for the same old task (busy). Each goes red with its rule broken in a worktree copy without .git, and the PR quotes the FAIL lines.
- With tell-switch merged, a tell queued for an agent in that state is delivered by `swarm.sh tell`'s own path, not by a call from the test, and a Go test through that entry shows it.
- gofmt -l . prints nothing; go vet ./..., go test ./..., the layer checks and scripts/select-tests.sh --run pass.

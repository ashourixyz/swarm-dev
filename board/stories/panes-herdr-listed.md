---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [panes-records-go, agent-state-go-check, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: panes-records-go: internal/panes' herdrState and AgentState, which this splits and wraps. agent-state-go-check: the agent_status allowlist this must pass.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/panes/records.go:herdrState, internal/panes/listed.go, internal/panes/listed_test.go, scripts/test-map.tsv:internal/panes listed row]
estimate_lines: 90
easy: true
---

# internal/panes tells whether herdr lists an agent with a known status, through its one agent_status reader, with no caller yet

Needs panes-records-go: internal/panes and herdrState, the one function that reads herdr's agent_status. agent-state-go-check: the layer check that allows that read only in herdrState and a nil-session AgentState only in tidyPanes. No caller: hook-stop-switch passes it to internal/leadstop's live walk. lead-stop's live() skips an agent whose agent_status is missing, null or 'unknown' and counts every other value live, an empty string or a number included (hooks/lead-stop.sh:144-145). panes.AgentState cannot stand in for it: with no session it reads a -done name with an unknown status as retired, which live() counts live (bin/lib/panes.py:36-46; codex). Export Listed(agent) bool in internal/panes/listed.go, over herdrState. If herdrState folds a missing status into 'unknown' before it returns, split it so it returns herdr's raw value and whether it was there, and AgentState's fallback folds it as panes.py does. The literal agent_status stays in herdrState alone, and no new code calls AgentState with a nil session, in a variable or not.

**Done when:**
- (1) go test ./internal/panes/ passes: Listed is false for a missing, null and 'unknown' status and true for working, blocked, idle, done, an empty string and a number, recorded from live()'s python3; AgentState's cases from panes-records-go pass unchanged. (2) go test -v ./internal/layers/ passes, the agent_status check listing herdrState as the one reader. (3) On a worktree copy without .git, Listed's test goes red with an empty string read as unknown, and the layer check goes red with the literal moved into Listed; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and go test ./... pass.

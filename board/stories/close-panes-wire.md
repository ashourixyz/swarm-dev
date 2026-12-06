---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [close-panes-go, close-tabs-go, close-fields-go, close-records-go, close-archive-go, close-frame-fields, close-agent-go, close-idle-go, close-tidy-go, lead-session-go, workspaces-go, runner-calls-go, wait-adapters, sessions-go, readers-exit, port-agent-starts]
needs: close-panes-go, close-tabs-go, close-fields-go: internal/closepanes; close-records-go: the writers and Tabs; close-archive-go: Archive; close-frame-fields: the frame's fields; close-agent-go: closeagent.Panes; close-idle-go: idleclose.Closers; close-tidy-go: tidy.Closers; lead-session-go: ListAgents; workspaces-go: PaneList; runner-calls-go: PaneClose and TabClose; wait-adapters: ClaudeAgents; sessions-go: SessionState; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/close_panes.go, cmd/swarm/close_panes_test.go, scripts/test-map.tsv:cmd/swarm/close_panes.go row]
estimate_lines: 280
easy: false
---

# The binary's pane closers wired, and the _shut-agent and _close-pane forms, not yet registered

Needs internal/closepanes (close-panes-go, close-tabs-go, close-fields-go), internal/panes' writers and Tabs (close-records-go), internal/sessionarchive (close-archive-go), the frame's fields (close-frame-fields), and the three contracts it builds: closeagent.Panes (close-agent-go), idleclose.Closers (close-idle-go) and tidy.Closers (close-tidy-go). From other epics: lead-session-go's AgentRunner.ListAgents, workspaces-go's PaneList, runner-calls-go's Panes (PaneClose, TabClose), wait-adapters' ClaudeAgents and sessions-go's SessionState. cmd/swarm/close_panes.go fills closepanes' deps from the adapters and the frame, in one place. It builds: newClosePanes(f, all) (closeagent.Panes, error), which reads close's Lists once and gives Shut (with all), Session and Herdr over that one read; newIdleClosers(f) idleclose.Closers; newTidyClosers(f) tidy.Closers; and the run functions runShutAgent (`_shut-agent <name> [all]`) and runClosePane (`_close-pane <pane> <name> [record] [alone]`), each printing what its bash prints and exiting with closepanes' constants: 0 closed, 1 no record, 3 kept, 4 refused, 5 a die with the pane kept. It registers no entry: TestTableMatchesMarkers fails an entry with no marker (cmd/swarm/frame_test.go:142-163), so close-switch, tidy-switch and close-idle-switch register beside their markers. Tests call the run functions and builders directly. Each herdr and gh call has its deadline.

**Done when:**
- (1) cmd/swarm tests with herdr and gh stubs: runShutAgent's output and exit for a closed pane, a kept one, a refused cut name and a die with the pane kept; `_shut-agent x all` closing a tab that holds a live agent, which the same call without all keeps; runClosePane's exit 1 when no record holds the pane and 3 when herdr cannot close it; one newClosePanes value making one herdr agent list call and one Claude Code list read for a Session, a Herdr and a Shut call. (2) On a worktree copy without .git, the kept exit given as 0, all dropped before the tab close, and a second Lists read inside Shut, each go red; the PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.

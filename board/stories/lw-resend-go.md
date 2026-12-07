---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [panes-screen-go, sessions-go, readers-exit, port-wait-agent, port-reconcile]
needs: panes-screen-go: internal/screen's UnsentBrief. sessions-go: internal/sessions' SessionID and TurnSince.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [internal/resend/pass.go, internal/resend/pass_test.go, internal/resend/testdata/pass/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the resend of a brief left unsent in an idle agent's box, in internal/resend

Needs panes-screen-go's internal/screen UnsentBrief and sessions-go's internal/sessions SessionID and TurnSince, called in-process, never through `_resend-box` (P3). These come in as funcs, filled by lw-wire: the pane read and the Enter (panes-runner-methods' ReadPane, wait-agent-runner's SendKeys), resend_busy (lqa-noagent-exit-go's busy matcher in internal/noagent), the upgrade holder (lw-pidlock-go's UpgradeHolder), the poll's process list, own panes and the backlog conductor's name. New internal/resend/pass.go beside rows.go, rule for rule from resend_pass and unsent_marker (bin/lib/lifecycle.sh:5395-5497). Nothing happens without the poll's herdr list, or with no idle agent or events.tsv and no .unsent marker. events.tsv's size is taken as Rows reads it, and Rows runs in-process (internal/resend/rows.go:95). Nothing is read while an upgrade runs or with no process list. Per row: no read past the poll's read deadline; a busy agent skipped; the pane read under RESEND_HERDR_WAIT (10 s), with its text or its failure written to the reads folder (<pane>, <pane>.fail, <pane>.sent). The box and turn check: UnsentBrief, then TurnSince with `-` for a start and the tell's time with RESEND_SLACK for a tell. The marker goes on a clear box or a turn since. Before an Enter: a fresh process read, the busy check again, and events.tsv unchanged in size. The after mode writes the rechecked line and the .unsent marker (`<agent> <pane> <role>`, then `pid <n>`, through a temp file and a rename). The new mode writes pending, sends the Enter, logs the `resend <agent>` event or its `herdr could not send Enter to <pane>` outcome through internal/events' Appender (internal/events/events.go:73,87), then resent, then the done line, each appended to .swarm/lead/resend. It reads no agent_status of its own: Rows gives the idle state (agent-state-go-check's allowlist).

**Done when:**
- (1) Go tests over a fake store, clock, runner and process list: a paste with no turn since gets pending, one Enter, the resend event through the Appender, and resent; a clear box gets the done line and no Enter; a failed read writes <pane>.fail and nothing in .swarm/lead/resend; a delivery started between the reads skips the Enter; events.tsv grown since Rows skips it; a failed Enter logs its outcome and writes pending only; the after read writes rechecked and the marker; a busy agent is not read; no read starts past the deadline. (2) Its testdata holds tests/diff_fixtures_resend.sh's cases as the bash ran them, recorded once in the PR. (3) On a worktree copy without .git, the grown-events case goes red with the size check removed, and the pending case with pending written after the Enter; the PR quotes the FAIL lines. (4) go test ./internal/layers/ passes, the agent-status check among them.

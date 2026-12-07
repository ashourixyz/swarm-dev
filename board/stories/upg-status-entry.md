---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [upg-list-go, upg-agents-log-go, lw-pidlock-go, lead-session-go, agent-field-go, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: upg-list-go: Want and List. upg-agents-log-go: Newest. lw-pidlock-go: UpgradeHolder. lead-session-go: ListAgents. agent-field-go: OwnPanes.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/upgrade_status.go, cmd/swarm/upgrade_status_test.go, docs/port/exit-codes.tsv:_upgrade-status rows, scripts/test-map.tsv:cmd/swarm/upgrade_status row]
estimate_lines: 150
easy: false
---

# Go that nothing runs yet: `_upgrade-status`, status's lines while an upgrade runs

Needs upg-list-go (Want and List), upg-agents-log-go (Newest, which List takes), lw-pidlock-go (UpgradeHolder), lead-session-go (ListAgents under its bound) and agent-field-go (OwnPanes). One read-only entry in cmd/swarm/upgrade_status.go, with no marker yet; upg-switch gives it its marker and points the bash at it (P3). `_upgrade-status` prints status's lines while an upgrade runs (upgrade_status): an empty line, `Upgrade[ of <scope>] running (pid <pid>, log <log>)`, and `  still on an old version: <names>`, or ` none`. The version comes from the log's name, and nothing is printed when none runs. docs/port/exit-codes.tsv gains its rows.

**Done when:**
- (1) cmd/swarm tests: with a live holder of scope e, the three lines with b1 and b2 named, judged by the log's version, not the binary's own; with a dead holder, nothing. (2) On a worktree copy without .git, the case goes red with the version taken from plugin.json in place of the log's name; the PR quotes the FAIL line. (3) go test ./... and the layer checks pass.

---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [upg-flags-go, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: upg-flags-go: Path.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/upgrade_path.go, cmd/swarm/upgrade_path_test.go, docs/port/exit-codes.tsv:_upgrade-path rows, scripts/test-map.tsv:cmd/swarm/upgrade_path row]
estimate_lines: 110
easy: true
---

# Go that nothing runs yet: `_upgrade-path <home>`, for the bash upgrade leaves behind

Needs upg-flags-go (Path). One read-only entry in cmd/swarm/upgrade_path.go, with no marker yet; upg-switch gives it its marker and points the bash at it (P3). `_upgrade-path <home>` prints Path over PATH and the <home> it is given, never SWARM_HOME's: the release's caller passes the new version's root, while the binary resolves from the copy that runs. docs/port/exit-codes.tsv gains its rows.

**Done when:**
- (1) cmd/swarm tests: with a PATH holding an old root's bin, a swarm-dev-pre cache root's bin and a shared folder, `_upgrade-path <new root>` prints <new root>/bin first and keeps only the shared folder, while SWARMDEV_HOME names another root; a missing <home> argument is its usage die. (2) On a worktree copy without .git, the case goes red with the home read from SWARMDEV_HOME in place of the argument; the PR quotes the FAIL line. (3) go test ./... and the layer checks pass.

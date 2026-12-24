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

Needs upg-flags-go (Path). One read-only entry in cmd/swarm/upgrade_path.go, with no marker yet; upg-switch gives it its marker and points the bash at it (P3). `_upgrade-path <home>` prints Path over PATH and the <home> it is given, never SWARM_HOME's: at plan time the release's caller passed the new version's root, while the binary resolves from the copy that runs. docs/port/exit-codes.tsv gains its rows.

Re-read (2026-12-24, reread-port-upgrade, main bd09e38f8): merge --release no longer passes the new root. Its upgrade is Go (`_release-upgrade`, #2363): merge_frame runs upgrade_path in the running copy and exports the PATH it gives (bin/lib/merge.sh:622-632), and internal/plugin's ReleasePath puts the new version's bin first in Go (internal/plugin/paths.go:66-87; cmd/swarm/merge.go:57-63). So after upg-switch every bash caller runs `_upgrade-path` with SWARM_HOME, the copy that runs. The entry still takes <home> and never reads SWARMDEV_HOME for it, so its test holds as written. upgrade_path is bin/lib/lifecycle.sh:2486-2491, unchanged.

**Done when:**
- (1) cmd/swarm tests: with a PATH holding an old root's bin, a swarm-dev-pre cache root's bin and a shared folder, `_upgrade-path <new root>` prints <new root>/bin first and keeps only the shared folder, while SWARMDEV_HOME names another root; a missing <home> argument is its usage die. (2) On a worktree copy without .git, the case goes red with the home read from SWARMDEV_HOME in place of the argument; the PR quotes the FAIL line. (3) go test ./... and the layer checks pass.

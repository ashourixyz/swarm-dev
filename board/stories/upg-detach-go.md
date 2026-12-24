---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [lw-pidlock-go, upgrade-gaps, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: lw-pidlock-go: UpgradeHolder. upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/upgraderun/detach.go, internal/upgraderun/detach_test.go, internal/upgraderun/testdata/detach.json, scripts/test-map.tsv:internal/upgraderun detach row]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: upgrade's detached start and its `will move:` line, in internal/upgraderun

Needs lw-pidlock-go (UpgradeHolder) and upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today. The worker start (upg-signals' startUpgradeWorker), the log's size and tail reads and the clock come in as funcs in its Deps, so it builds beside upg-run-go, which takes Detach as a func. internal/upgraderun/detach.go, rule for rule from bin/lib/lifecycle.sh. Detach (upgrade_detach): the log folder made (its die), the log's size read, the worker started, then up to 300 reads 0.1 s apart until UpgradeHolder names the worker's pid; then the detached line `swarm.sh upgrade runs detached until every agent is moved: pid <pid>, log <log>` and DetachList's line. A worker that exits first has the log's new bytes printed and its code returned. Else `upgrade: its worker (pid <pid>) has not started in 30s; see <log>`. DetachList (upgrade_detach_list): up to UPGRADE_LIST_TENTHS (300) reads 0.1 s apart of the log past the start's size for its first `will move:` line, printed when found; when the worker ends or the reads run out, `will move: not read yet; its log names the agents once it has read herdr's list`. Cases recorded from the bash into internal/upgraderun/testdata/detach.json.

Re-read (2026-12-24, reread-port-upgrade, main bd09e38f8): DetachList changed (#1622, #1711; bin/lib/lifecycle.sh:1338-1357). Once it finds the worker's `will move:` line, it first prints the worker's what-changed blocks from the log past the start's size (upgrade_detach_whats_new): from a `What changed from ` line to its `Release pages: ` line, then from a `Lead notes on swarm-dev, ` line to its `Lead notes: ` line, stopping at `will move:`; nothing when there is none. That awk goes too (P13). Detach is unchanged (:1308-1328), and so are UPGRADE_LIST_TENTHS (300) and the not-read-yet line. The worker runs in its caller's folder: upg-signals' note says why, and what the field saw when that folder had gone.

**Done when:**
- (1) Go tests over fakes and a fake clock, each line equal to the recorded bash's: the detached line once the holder names the worker, then the worker's `will move:` line from past the start's size, never an older run's; the not-read-yet line when the worker ends first and when 300 reads pass; the worker's own lines and code when it exits before holding the lock; the 30 s die. (2) On a worktree copy without .git, the older-run case goes red with the log read from byte 0, and the worker-ends case with the liveness test removed; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.
- Go tests, each line equal to the recorded bash's: the what-changed block and the lead-notes block printed before the `will move:` line, from past the start's size only; neither printed when the log has none; a block that reaches `will move:` before its end line cut there. On a worktree copy without .git, the block case goes red with the blocks read from byte 0; the PR quotes the FAIL line.

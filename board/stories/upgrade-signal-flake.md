---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/release_upgrade_test.go:TestReleaseUpgradeSignalStopsTheUpgradesGroup, cmd/swarm/release_upgrade.go:signal relay]
estimate_lines: 60
easy: false
---

# TestReleaseUpgradeSignalStopsTheUpgradesGroup/hangup passes on every run

`TestReleaseUpgradeSignalStopsTheUpgradesGroup/hangup` (cmd/swarm/release_upgrade_test.go:159) fails on macOS arm64 some of the time. It failed in main's macos-tests at 62f0f46 (run 50072796537, `--- FAIL ... /hangup (2.10s)`), and a rerun of the same commit passed. It also failed the merge queue's cmd/swarm run for board-only PRs #2371 and #2375 on 2026-12-17, and both had to be requeued. It came in with release-upgrade-switch (#2363). Each failure holds every merge until someone reruns the job.

Find why the hangup case races. Likely causes are a fixed sleep or deadline the HUP is sent against, or a check that the group is gone made before the kill has landed. Make it wait for the state it checks, not for a time. If the race is in the code under test, not in the test, fix the code: the Go must stop the upgrade's process group on HUP every time, as bash did. Keep the test's other cases as they are.

**Done when:**
- The PR names the race and quotes the line that had it.
- `go test -run 'TestReleaseUpgradeSignalStopsTheUpgradesGroup' -count=50 ./cmd/swarm/` passes on macOS (the builder's machine) and in CI's go-checks. The PR quotes both counts.
- A mutation proof: with the fix reverted in a copy of the worktree, `-count=50` fails at least once. The PR quotes the FAIL line.

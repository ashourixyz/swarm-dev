---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [conduct-names-go, note-path-go, upgrade-gaps, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: conduct-names-go: conductor.Name. note-path-go: the inbox path. upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/upgradehand/hold.go, internal/upgradehand/conductor.go, internal/upgradehand/hold_test.go, internal/upgradehand/testdata/hold.json, scripts/test-map.tsv:internal/upgradehand hold row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: upgrade holds a conductor's builders and moves the conductor, in internal/upgradehand

Needs conduct-names-go (conductor.Name), note-path-go (the inbox path, for the pause marker) and upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today. The handovers (upg-ask-go's, through an interface this declares: Asked, Ready, Kept), the agent's state, the prompt, the restart, the run's left, moved and closed marks and the agent's version come in as funcs in its Deps, so it builds beside upg-ask-go. Files in internal/upgradehand beside ask.go, rule for rule from bin/lib/lifecycle.sh, its texts word for word. Hold (upgrade_hold): left, wait, `review <reviewer>` or nothing. HeldWhy (upgrade_held_why). ReviewBusy (upgrade_review_busy). Conductor (upgrade_conductor): one already on the version is told to carry on and moved; else restarted with its then-text; a failed restart with claude still in the pane is told to carry on where it is; the pause marker goes after each. CarryOn (upgrade_unwind's and upgrade_stopped's conductor loops): each asked conductor not moved is told `swarm.sh upgrade <phrase> before it moved you. <about> Ignore its request, and carry on as before, on the version you run.`, its marker removed and left `the upgrade <phrase>, told to carry on as before`; one not told in time loses its marker and is left `..., and it could not be told to carry on in time: tell it by hand`. Cases and texts recorded from the bash into internal/upgradehand/testdata/hold.json.

**Done when:**
- (1) Go tests over fakes, each text equal to the recorded bash's: Hold gives left for a left or kept conductor, wait while it is listed and not ready, and `review <r>` for a busy review agent once its conductor is gone; HeldWhy gives each of its three texts; Conductor moves one on the new version, restarts one on the old, tells one whose restart failed with claude still running to carry on, and removes the pause marker each time; CarryOn tells each asked conductor and names the one it could not tell in time. (2) On a worktree copy without .git, the gone-conductor hold goes red with the gone mark ignored, the pause case with the marker's removal dropped, and the not-in-time case with that branch removed; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.

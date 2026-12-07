---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [conduct-names-go, upgrade-gaps, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: conduct-names-go: conductor.Name. upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/upgrade/round.go, internal/upgrade/end.go, internal/upgrade/round_test.go, internal/upgrade/testdata/round.json, scripts/test-map.tsv:internal/upgrade round row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: upgrade's rounds and their end, in internal/upgrade

Needs conduct-names-go (conductor.Name) and upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today. The list and its rereads (upg-list-go's), the record (upg-record-go's), the handovers and holds (upg-ask-go's and upg-hold-go's), one agent's restart (upg-one-go's) and each agent's state (upg-state-go's) come in through interfaces and funcs it declares, which upg-wire fills, so it builds beside them in wave 1. Files added to internal/upgrade, rule for rule from bin/lib/lifecycle.sh. Round (upgrade_round): the reread; the handovers first; a second reread when one is ready; then each old builder's hold, state and restart; the conductors last. A failed reread is a round that waits. RoundEnd (upgrade_round_end) and the round (60 s through clock.Scaled). End (upgrade_end): the last round's list when herdr's cannot be read, the UPGRADE_GRACE_MS wait (SWARM_UPGRADE_GRACE_MS, passed in) for a conductor's last turn through clock.Nap, and its two summary lines. Work (upgrade_work): rounds until none waits or the end, clock.Nap(5) between, then the limit mark and End, then the `already on` lines and the ended mark. Leftovers (upgrade_stopped's first two loops and upgrade_unwind's list loop): each agent of the last list, or of a fresh read in the unwind, still on its old version and not paused, and each agent with a hint still pending, left `the upgrade <phrase>` with its hint. Cases recorded from the bash into internal/upgrade/testdata/round.json.

**Done when:**
- (1) Go tests over fakes and a fake clock, each line equal to the recorded bash's: handovers are asked before any builder is sent a key; a ready conductor's builders restart in that round and the conductor after them; a busy builder holds its conductor; a builder whose review agent is busy waits and is named for it at the end; a failed list read waits and does not end the run; at the end a conductor never asked is left with `not reached before the end of the wait`, and the last round's list stands in when herdr's cannot be read; End waits the grace before its last read; herdr's list is read once a round; Leftovers names a hinted agent with its hint. (2) On a worktree copy without .git, the order case goes red with the handovers asked after the builders, the grace case with the wait removed, and the read-once case with the round's list dropped between agents; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.

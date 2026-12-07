---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [upg-state-go, tell-arms, tell-wire, note-wake-wire, upg-guard, watch-arms, red-scan-switch, rate-backoff-entry, tell-switch, wait-agent-switch, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: upg-state-go: upgradestate.State. tell-arms: the `_upgrade-state` arm and its cases. tell-wire and note-wake-wire: the two fills. upg-guard: its READ_ONLY_COMMANDS and RO_EXPECTED words come first. watch-arms, red-scan-switch, rate-backoff-entry, tell-arms, tell-switch and wait-agent-switch: each edits bin/swarm.sh:READ_ONLY_COMMANDS and tests/events_test.sh:RO_EXPECTED, the lines this edits after them.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/tell.go:upgrade state fill, cmd/swarm/note_wake.go:upgrade state fill, bin/swarm.sh:dispatch _upgrade-state arm, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, tests/tell_arms_test.sh:upgrade_state cases, docs/port/exit-codes.tsv:_upgrade-state row]
estimate_lines: 120
easy: false
---

# The Go tell and note-wake read an agent's state in-process, and the `_upgrade-state` arm goes

Needs upg-state-go (upgradestate.State), tell-arms (the `_upgrade-state` arm and its tests/tell_arms_test.sh cases), tell-wire and note-wake-wire (the two Go fills that bridge it), upg-guard (it edits READ_ONLY_COMMANDS and RO_EXPECTED first) and watch-arms, red-scan-switch, rate-backoff-entry, tell-arms, tell-switch and wait-agent-switch: each edits bin/swarm.sh:READ_ONLY_COMMANDS and tests/events_test.sh:RO_EXPECTED, the lines this edits after them. P3: the Go tell's and note-wake's state fills (cmd/swarm/tell.go, cmd/swarm/note_wake.go) call upgradestate.State in-process in place of the `_upgrade-state` bridge, with the herdr list each already read. The arm goes from bin/swarm.sh's dispatch, with its READ_ONLY_COMMANDS and RO_EXPECTED words, its exit-codes.tsv row and its tests/tell_arms_test.sh cases, whose answers upgradestate's recorded cases hold. Bash upgrade_state stays for the bash upgrade until upg-switch deletes it.

**Done when:**
- (1) tests/tell_note_test.sh, tests/tell_arms_test.sh and tests/events_test.sh pass through make test TESTS=, and git grep finds no `_upgrade-state` under bin/ or cmd/. (2) On a worktree copy without .git, a tell_note_test.sh case goes red with the fill's turn-over read made always false (a finished agent read as busy, so a tell queues where it should send), and another with the fill's session read nil; the PR quotes the FAIL lines. (3) go test ./... and the layer checks pass.

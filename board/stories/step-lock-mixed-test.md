---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [watch-arms, tell-arms, readers-exit, port-story, port-close]
needs: watch-arms: the `_ladder-step` arm; tell-arms: the `_top-rung-hold` arm; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/step_lock_mixed_test.sh, scripts/test-map.tsv:tests/step_lock_mixed_test.sh row]
estimate_lines: 160
easy: false
---

# A step-lock test that pairs the lock's four takers by command, bash or Go

Needs watch-arms' `_ladder-step` arm and tell-arms' `_top-rung-hold` arm, the two takers with no other swarm.sh form. Tests only, on the bash. New tests/step_lock_mixed_test.sh. Four commands take .swarm/locks/step-up-<slug> (bin/lib/lifecycle.sh:935,1171,1405,1685): `swarm.sh restart`, `step-up --resume`, `_ladder-step` and `_top-rung-hold`. Each in turn holds the lock, stalled on a FIFO in a herdr or gh stub, while each other is refused at once with its own text, or exit 5 (STEP_UP_BUSY) for `_ladder-step`. Once the holder ends, the next take succeeds. A lock whose pid is dead is taken over, and one whose pid file is empty is refused. A by-hand step-up takes no lock (lifecycle.sh:845-904): one case runs it while another command holds the lock, so a port that adds a take goes red. The cases name commands, not code, so they keep running as the switches land: bash against Go while some are ported, Go against Go after (P4). step_lock never waits (docs/port/locks.tsv:43).

**Done when:**
- (1) tests/step_lock_mixed_test.sh passes on the bash: every holder-and-taker pair refuses the taker with its text or 5, a take after the holder ends succeeds, a dead pid's lock is taken over, an empty pid file is refused, and a by-hand step-up runs while the lock is held. (2) On a worktree copy without .git it goes red with step_lock taking a lock whose pid is alive, with an empty pid file taken over, and with step_up taking the lock. The PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.

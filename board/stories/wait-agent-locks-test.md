---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [sign-tests-outside, readers-exit]
needs: sign-tests-outside: stall_scene, for the sign lock's builder with unsigned work.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/wait_locks_mixed_test.sh, scripts/test-map.tsv:tests/wait_locks_mixed_test.sh row]
estimate_lines: 210
easy: false
---

# A mixed test of the pane and sign locks that names commands, so it holds as the takers move to Go

Needs sign-tests-outside's stall_scene: a builder with unsigned work. Tests only, on the bash (P4). New tests/wait_locks_mixed_test.sh, after tests/step_lock_mixed_test.sh's pattern: its cases name commands, not code, so they run bash against bash now, bash against Go while wait-agent-pane-wire and wait-agent-stall-wire land, and Go against Go after. Two locks (docs/port/locks.tsv). PANE_DIR/<name>.lock is taken by pane_check under `swarm.sh wait <agent>`; two such runs are the takers. PANE_DIR/<name>.sign.lock is taken by sign_held under `swarm.sh wait --stall <agent>` and under `swarm.sh step-up <slug> stalled` with escalate_ladder set. Each taker in turn holds its lock, stalled on a FIFO in its herdr stub's `agent read` (the pane lock) or its gpg stub (the sign lock). While it holds, the test checks the lock is a directory at that exact path, and the other run writes no PANE_DIR/<name> record, logs no api-error or sign-blocked incident and still ends as it does today. Once the holder ends, the next run writes the record and logs the incident once. A lock directory the test makes itself, as a killed bash reader leaves one, blocks a run while it is fresh and is cleared and taken at two minutes old.

From the plan PR's codex pass: sign_held calls sign_blocked and reads the commit time before it creates PANE_DIR/<name>.sign.lock, so blocking the gpg stub holds nothing. The test waits until the lock file exists, then holds the next step, without moving the probe inside the locked section.

**Done when:**
- (1) tests/wait_locks_mixed_test.sh passes on the bash. (2) On a worktree copy without .git it goes red with pane_check's lock path changed, with sign_held's lock path changed, with the stale clear never firing (find -mmin +100), with sign_held logging while its lock is held, and with pane_check writing its record while another holds the lock. The PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.

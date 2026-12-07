---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [readers-exit, port-wait-agent, port-reconcile]
needs: none; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_tail_lead_test.sh:tell_resend checks, tests/lead_queue_wait_test.sh:poll_ps list check, tests/lead_queue_wait_test.sh:nobin_pass check, tests/wait_lead_test.sh:ln stub cases, tests/wait_lead_fixture.sh:ln stub, tests/wait_lead_fixture.sh:herdr stub slow lever, tests/wait_lead_fixture.sh:fresh, tests/wait_lead_fixture.sh:chmod line, docs/port/tests.tsv:tests/events_tail_lead_test.sh row, docs/port/tests.tsv:tests/lead_queue_wait_test.sh row]
estimate_lines: 190
easy: false
---

# Tests-only: wait --lead's resend, poll and pid-file checks drive swarm.sh from outside

Needs nothing. Tests only, on the bash (P2 step 1). (1) tests/events_tail_lead_test.sh's tell_resend checks (:195-216) source the libs and call resend_pass with own_panes, conductor_name and resend_busy redefined. Run `swarm.sh wait --lead 0` over the plain and tailed projects instead, with a herdr stub that lists zzst idle in w:p1 with a clear box, and compare .swarm/lead/resend between the two and with the tell's row. (2) tests/lead_queue_wait_test.sh's check that a poll's resend_pass drops the last poll's process list sources lifecycle.sh and calls resend_pass and poll_ps. Make it one `wait --lead` of two polls (SWARM_LEAD_POLL=1) with the ps stub logging, and check that each poll reads `ps -A -ww` afresh. nobin_pass's case with the run's binary becomes a `wait --lead 0` that reads the idle builder's pane once (herdr's log). Its missing-binary case guards bash-only wiring and stays until lw-switch. (3) tests/wait_lead_test.sh's ln stub (ln.slow at :27, ln.fail at :78; tests/wait_lead_fixture.sh:100-105) works only on the bash, which links the pid file with ln. Replace ln.slow with a slow first `herdr agent list` (a herdr.slow lever in the fixture's herdr stub) and ln.fail with an unwritable .swarm/lead, keeping each check's expected text. fresh's rm line (:142) drops ln.slow and ln.fail and clears herdr.slow; the chmod line (:117) drops bin/ln. lw-ps-bounds' ps levers stay off fresh, so the two stories share no part. (4) The two tests.tsv rows name only what is still read from inside (a list file: no clash with port-step-up's or port-reports' edits). Break points for the mutation proofs: resend_pass's LEAD_RESENT append, poll_ps's POLL_PS_OK reset, pid_lock's `cannot write` die.

**Done when:**
- (1) None of the rewritten checks sources bin/lib or calls resend_pass, poll_ps or pid_lock, tests/wait_lead_fixture.sh writes no bin/ln, and fresh clears herdr.slow; every case keeps its expected value and passes on the bash through make test TESTS=. (2) On a worktree copy without .git, each rewritten check goes red with its break point broken (the LEAD_RESENT append removed; the POLL_PS_OK reset removed; pid_lock's `cannot write` die skipped), and the PR quotes the FAIL lines.

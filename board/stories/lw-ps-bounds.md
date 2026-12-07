---
kind: code
status: blocked
epic: port-lead-wait
fix: true
depends_on: [readers-exit, port-wait-agent, port-reconcile]
needs: none; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:poll_ps, bin/lib/lifecycle.sh:main_red_fix ps read, bin/lib/lifecycle.sh:lead_holder, bin/lib/lifecycle.sh:POLL_PS block, tests/wait_lead_fixture.sh:ps stub, tests/lead_ps_bounds_test.sh, scripts/test-map.tsv:tests/lead_ps_bounds_test.sh row]
estimate_lines: 130
easy: false
---

# wait --lead's three process-list reads get a 10 s bound

Needs nothing. fix: true, its own story: it changes behaviour on purpose, only when ps hangs (contradictions, user). Bash only, small and in place. Three ps reads on wait --lead's path have no bound: poll_ps's `ps -A -ww -o command=` (bin/lib/lifecycle.sh:5329), main_red_fix's `ps -A -ww -o pid=,command=` (:4128) and lead_holder's `ps -p <pid> -o command=` (:5690). The Go reads processes only through AgentRunner.ProcessesWide (prq-pr-lines-go), which takes a bound and fails past it. Wrap each read in `within "${LEAD_PS_WAIT}"`, one new constant LEAD_PS_WAIT=10 in the POLL_PS block. A cut read is the failure each caller handles today: poll_ps fails and the resend pass reads no pane; main_red_fix keeps every row as it is (psok=0) and starts and stops nothing; lead_holder names no holder, so pid_lock reclaims the file. The port stories that pick the bound up: lw-wire passes it to ProcessesWide for poll_ps' read, lw-fix-run-go's process read takes it, and lw-pidlock-go's holder read takes it, run from bash by lw-pidlock-switch. The cost, said so: within starts perl, and lead_gone's 51 holder reads (:5765-5768) each start one more, which stretches its 5 s window on the KILL path only. The PR times that path before and after, with a stand-in holder that ignores USR1, and quotes both. lw-pidlock-switch makes lead_holder one binary run, which drops that perl start. tests/wait_lead_fixture.sh's ps stub gains three levers, one per read form, each sleeping 60 s: ps.hang.cmd (`-A -ww -o command=`), ps.hang.pidcmd (`-A -ww -o pid=,command=`) and ps.hang.p (`-p`). They stay off fresh's rm line (lw-tests-outside's part): each case of the new tests/lead_ps_bounds_test.sh sets only its own lever and removes it when it ends. No fixture's output changes, so there is no allow-list entry; the PR says so.

**Done when:**
- (1) Through make test TESTS=tests/lead_ps_bounds_test.sh: with ps.hang.cmd, `swarm.sh wait --lead 0` over an idle agent with a brief in its box reads no pane (herdr's log) and leaves .swarm/lead/resend as it was; with ps.hang.pidcmd, a red base row with a live run keeps its fixes row and pid, and no fix-main starts; with ps.hang.p, a pid file naming a live stand-in whose command line holds `swarm.sh wait --lead` is taken over, and the stand-in gets no USR1 and lives. Each run takes at least 10 s and at most 10 s for each cut read the ps stub logged, plus 15 s. (2) With every lever off, tests/wait_lead_test.sh, wait_lead_heads_test.sh and lead_queue_wait_test.sh pass. (3) On a worktree copy without .git, each of the three cases goes red with its own site's within removed; the PR quotes the FAIL lines. (4) The PR quotes the KILL path's time before and after.

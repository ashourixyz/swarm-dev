---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [readers-exit, port-wait-agent, port-reconcile]
needs: none; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [tests/pid_lock_mixed_test.sh, docs/port/exit-codes.tsv:wait 137 row, scripts/test-map.tsv:tests/pid_lock_mixed_test.sh row]
estimate_lines: 250
easy: false
---

# Tests-only: pid_lock's takers from two trees replace each other, and its errors still end the run

Needs nothing. Tests only, on the bash (P4). New tests/pid_lock_mixed_test.sh, after the pattern of tests/step_lock_mixed_test.sh, which is step-lock-mixed-test's (port-step-up) and not on main yet: its cases name commands, not code, so they run bash against bash now, and bash against Go after lw-pidlock-switch and lw-switch. OLD_SWARM names a second tree's bin/swarm.sh and defaults to this tree's. A call through OLD_SWARM runs that tree's own binary: the file builds it once with `go build` from OLD_SWARM's tree into its temp root and passes it as SWARMDEV_BIN on those calls only; this tree's calls keep make test's SWARMDEV_BIN. Each lead case runs both ways (old holds and new takes, then the reverse). (a) A newer run stops the older: the older prints one `replaced: a newer wait --lead watches now` and exits 143; the newer says `stopping the earlier run (pid N)` on stderr and holds .swarm/lead/pid. (b) A holder in a slow read (its own herdr stub whose agent list sleeps past 5 s) is killed: exit 137, no line, and the newer holds the file. (c) A pid file that names a dead pid is taken over at once. (d) A held .swarm/lead/pid.reclaim with a dead holder makes the run die with `stays; remove it if nothing holds` and print one wait-failed: exit 1 line. (e) With .swarm/lead/review-<slug>.restart.lock held, a poll whose no-review: restart is due (the scene tests/wait_lead_lines_test.sh builds) starts no review agent. The upgrade's take of .swarm/upgrade.pid through the same pid_lock, run as `swarm.sh upgrade --foreground` over tests/upgrade_test.sh's scene: (f) an unwritable .swarm makes it exit 1 with `cannot write` on stderr; (g) a held .swarm/upgrade.pid.reclaim with a dead holder's pid file makes it exit 1 with `.reclaim stays; remove it if nothing holds` on stderr. These pin pid_lock's dies for upgrade_lock, whose callers turn a plain 1 into a held lock and exit 0 (bin/lib/lifecycle.sh:6227,5933), so a port that returns the error in place of dying goes red. Exit 137 has no test today (docs/port/exit-codes.tsv's wait 137 row says none), so this file becomes its test.

**Done when:**
- (1) tests/pid_lock_mixed_test.sh passes on the bash with OLD_SWARM unset and with OLD_SWARM naming a copy of the tree run on its own built binary, through make test TESTS=. (2) On a worktree copy without .git, case (a) goes red with lead_lock's kill -USR1 removed, case (b) with its kill -KILL removed, case (e) with review_restart's lock check removed, case (f) with pid_lock's `cannot write` die made a `return 1`, and case (g) with its reclaim die made a `return 1`; the PR quotes the FAIL lines. (3) docs/port/exit-codes.tsv's wait 137 row names the new test.

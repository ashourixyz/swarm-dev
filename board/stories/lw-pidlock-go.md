---
kind: code
status: blocked
epic: port-lead-wait
risk: high
port: true
depends_on: [store-start-methods, readers-exit, port-wait-agent, port-reconcile]
needs: store-start-methods: Store.MakeDir, failing with fs.ErrExist as perl's mkdir does.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [internal/pidlock/pidlock.go, internal/pidlock/holders.go, internal/pidlock/pidlock_test.go, scripts/test-map.tsv:internal/pidlock row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the pid-file lock, its two holders and the lead's take-over, in internal/pidlock

Needs store-start-methods' Store.MakeDir (the perl-mkdir protocol) for the reclaim folder. Link, Signal and the one-pid command-line read come in as funcs in its Deps, which lw-pidlock-switch and lw-wire fill (lw-link-signal's Link and Signal, prq-pr-lines-go's ProcessesWide under lw-ps-bounds' 10 s), so it builds beside them. risk: high: Lead KILLs another run's pid. New rules package internal/pidlock, rule for rule from bin/lib/lifecycle.sh. Take (pid_lock, :5699-5715): the line written to `<file>.<pid>` and linked into <file>. When the name is taken, it asks the holder and reports held while a live one is named. Otherwise it removes the file under `<file>.reclaim`, only while the file still holds what was read before the holder was found dead. The reclaim folder is tried up to 50 times, 0.1 s apart through internal/clock. Take gives taken, held or an error, kept apart, so its callers never read an error as held. The errors are word for word: `cannot write <tmp>`, `cannot write <file>`, `<file>.reclaim stays; remove it if nothing holds <file>`. The temp file is removed on every path. LeadHolder (lead_holder, :5687): the pid in the file when its process's command line holds `swarm.sh wait --lead`. UpgradeHolder (upgrade_holder, :6204): `<scope> pid <pid>, log <log>` when it holds `swarm.sh upgrade`. This is the one Go copy of the upgrade holder: port-lead-queue-agents reads it through lqa-arms' upgrade kind until lw-pidlock-switch. Lead (lead_lock and lead_gone, :5765-5788): Take with LeadHolder. On a live holder: the stderr line `swarm: wait --lead: stopping the earlier run (pid N); this one watches now`, USR1, gone within 5 s in 0.1 s steps, KILL while the same pid still holds, then the error `wait --lead: the earlier run (pid N) did not stop`. Release (lead_exit's removal, :5732): the file goes only while it names this pid. A process read that fails or is cut names no holder, as a failed ps does in the bash.

**Done when:**
- (1) Go tests over a fake store, clock and process read: a free lock is taken, with the line linked; a live lead holder makes Take report held and leaves the file; a dead holder's file is reclaimed, and one another run relinked between the read and the reclaim is left; 50 failed reclaim tries give the exact error, not held, and remove the temp file; an unwritable folder gives `cannot write <tmp>`, not held; Lead signals USR1, waits 5 s of fake time, sends KILL only while the same pid holds, and gives the exact error; Release leaves a file that names another pid; a failed process read names no holder; UpgradeHolder's line matches the bash's on a fixture file. (2) On a worktree copy without .git, the relinked case goes red with the content check removed, the KILL case with the same-pid check removed, and the unwritable case with that error reported as held; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.

---
kind: code
status: blocked
epic: port-lead-wait
risk: high
port: true
depends_on: [codex-stop-go, readers-exit, port-wait-agent, port-reconcile]
needs: codex-stop-go: internal/iface/procs.go's Procs and internal/adapter/herdr/signal.go's Signal, which this extends.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/procs.go:Procs, internal/adapter/herdr/signal.go:Signal, internal/adapter/herdr/signal.go:SignalGroup, internal/adapter/herdr/signal_test.go:USR1 and group cases]
estimate_lines: 120
easy: false
---

# The runner's Signal sends USR1 and signals a group

Needs codex-stop-go's internal/iface/procs.go: Procs, with Alive and Signal (TERM, STOP or KILL to one pid) on herdr.Runner in internal/adapter/herdr/signal.go. This extends it, so the signal send has one copy. Adapter only: nothing calls it until lw-wire. risk: high: a wrong pgid reaches every process. lead_lock sends USR1 and KILL to a pid (bin/lib/lifecycle.sh:1732-1734), and main_red_fix sends TERM to a run's group (:698). (1) Procs.Signal takes USR1 too, and Procs gains SignalGroup(pgid, sig) for TERM and KILL. A pid below 1 or a pgid below 2 is refused and nothing is sent, since kill(-1) would reach every process. signals.go's signalsTermGroup and signalsKillGroup (cmd/swarm/signals.go:160,177, bridge-deadline's) send to a group from wiring and refuse no pgid: they stay the bridge's, and lw-wire fills the fix runs' group TERM with SignalGroup. (2) Dropped at the re-read: pid_lock's link of its temp file into the pid file (:1646-1659), so a reader never sees it half written, is iface.Mover's MoveNew (internal/iface/move.go; store.Files in internal/adapter/store/move.go:16; tellhandoff's, #2393). It hard-links the temp file at the pid file, failing with fs.ErrExist over any file and leaving both, then removes the temp name, as pid_lock's ln and rm -f do. lw-pidlock-go takes MoveNew; no Linker is added.

Re-read (2026-12-23, reread-port-lead-wait, main df2b5b465): codex-stop-go merged (#2677). Procs.Signal sends TERM, STOP or KILL to one pid and refuses a pid that is not positive (internal/iface/procs.go:9-25, internal/adapter/herdr/signal.go:53-75), so (1) stands. (2) is dropped, as above, since a merged story added the link.

**Done when:**
- (1) Adapter tests: Signal USR1 reaches a child that traps it; SignalGroup TERM ends a child and the grandchild it started in its group; a pid of 0 and a pgid of 1 are refused and nothing is sent. (2) On a worktree copy without .git, the group case goes red with SignalGroup sending to the pid alone; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.
- No Linker or Link is added: internal/iface/link.go and internal/adapter/store/link.go do not exist, and lw-pidlock-go's Take moves its temp file with MoveNew.

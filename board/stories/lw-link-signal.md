---
kind: code
status: blocked
epic: port-lead-wait
risk: high
port: true
depends_on: [codex-stop-go, readers-exit, port-wait-agent, port-reconcile]
needs: codex-stop-go: internal/iface/procs.go's Procs and internal/adapter/herdr/signal.go's Signal, which this extends.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/procs.go:Procs, internal/adapter/herdr/signal.go:Signal, internal/adapter/herdr/signal.go:SignalGroup, internal/adapter/herdr/signal_test.go:USR1 and group cases, internal/iface/link.go, internal/adapter/store/link.go, internal/adapter/store/link_test.go]
estimate_lines: 120
easy: false
---

# The store links a file into place, and the runner's Signal sends USR1 and signals a group

Needs codex-stop-go's internal/iface/procs.go: Procs, with Alive and Signal (TERM, STOP or KILL to one pid) on herdr.Runner in internal/adapter/herdr/signal.go. This extends it, so the signal send has one copy. Adapter only: nothing calls it until lw-pidlock-switch and lw-wire. risk: high: a wrong pgid reaches every process. lead_lock sends USR1 and KILL to a pid (bin/lib/lifecycle.sh:5782-5784), and main_red_fix sends TERM to a run's group (:4134). (1) Procs.Signal takes USR1 too, and Procs gains SignalGroup(pgid, sig) for TERM and KILL. A pid below 1 or a pgid below 2 is refused and nothing is sent, since kill(-1) would reach every process. (2) pid_lock links its temp file into the pid file (:5703), so a reader never sees it half written; Store.CreateExclusive (internal/iface/iface.go:121) does not give that, and no planned story adds a link. New internal/iface/link.go, its own file so iface.go's Store is not edited: Linker with Link(old, new) (link(2); an error wrapping fs.ErrExist when new exists, any other error as it is), on store.Files in internal/adapter/store/link.go.

**Done when:**
- (1) Adapter tests: Link makes a second name for the file's inode; a second Link to that name fails with errors.Is(err, fs.ErrExist) and leaves the file as it was; Signal USR1 reaches a child that traps it; SignalGroup TERM ends a child and the grandchild it started in its group; a pid of 0 and a pgid of 1 are refused and nothing is sent. (2) On a worktree copy without .git, the Link case goes red with link swapped for a plain write, and the group case with SignalGroup sending to the pid alone; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.

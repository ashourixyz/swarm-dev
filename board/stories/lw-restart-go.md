---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [store-start-methods, readers-exit, port-wait-agent, port-reconcile]
needs: store-start-methods: Store.MakeDir, failing with fs.ErrExist.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstart/restart.go, internal/leadstart/restart_test.go]
estimate_lines: 160
easy: false
---

# Go that nothing runs yet: wait --lead's restart of a review agent that never started, in internal/leadstart

Needs store-start-methods' Store.MakeDir for the restart lock. review_restart_try's answer comes in as a func (lqa-noagent-events-go's internal/noagent restart-try fold, filled by lw-wire and lw-switch), and so does the detached start (lw-signals-starts' start). New internal/leadstart/restart.go, rule for rule from review_restart (bin/lib/lifecycle.sh:1149-1162), which the binary reaches today through `_lead-starts review-restart` (lead_bridge_starts, :1077-1091). .swarm/lead is made if missing. .swarm/lead/review-<slug>.restart.lock is made once, and false is returned when it is there. Nothing starts while .restart.pid names a live process (Store.Alive), or unless the try func says `restart <try>`. Otherwise the review-agent:restart event `started (try <try> of <STARTS_PER_REVIEW>)` goes first, appended through internal/events' Appender (internal/events/events.go:85,100); then `bash <home>/bin/swarm.sh review-agent <slug> <url>` starts with SWARM_START_TRY and SWARM_PROJECT, its output in .restart (truncated), in its own session, and its pid goes in .restart.pid. The lock is removed on every path once it was made. True only when it started one.

**Done when:**
- (1) Go tests over a fake store and start: a held lock starts nothing and leaves the lock; a live .restart.pid starts nothing and removes the lock; a try func saying `restart 2` for try 2 appends the event through the Appender before the start (the order checked against the start call) and writes the pid; `restart 3` for try 2 starts nothing; the start's argv, variables and output file. (2) On a worktree copy without .git, the order case goes red with the event moved after the start, and the held-lock case with the lock removed on that early return; the PR quotes the FAIL lines.

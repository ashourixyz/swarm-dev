---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [store-start-methods, record-agent-go, readers-exit, port-story, port-close]
needs: store-start-methods: dirlock.Take; record-agent-go: agents.tsv's line format under agents.tsv.lock; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/rung/start.go, internal/rung/start_test.go, docs/port/locks.tsv:agents.tsv.lock internal/rung row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: starting the next rung

Needs record-agent-go's agents.tsv line format and the lock its Record takes, and store-start-methods' store methods. Brief, Late, the start, Shut, the /goal send and the step-up's die come in as funcs, so it builds at once. internal/rung gains start.go: Start (start_rung, bin/lib/lifecycle.sh:259-329). The marker's line: trigger, from, to, role, and a stalled one's reads. The repo dir, env: names and epic. git's absolute git dir; an index.lock, MERGE_HEAD, rebase-merge, rebase-apply, CHERRY_PICK_HEAD or REVERT_HEAD there refused as a failed step-up naming step-up --resume. The base read. The brief written beside the marker, with the findings file. agents.tsv's line count and the time, both before the start. The start, its stderr shown as it comes and kept in memory, so no temp file is left on any exit. When the start failed, or herdr did not show the turn start, and agents.tsv gained the agent's line: the late read. Taken: `took up its brief after all`. Unsure: failed, pane kept. Not taken: the pane shut, and the line taken off agents.tsv under agents.tsv.lock, held from the read to the replace as internal/agentrecord's Record appends under it (P4): the holder lock state_lock takes (mkdir-holder, docs/port/locks.tsv:26,51), through internal/boardlock's Take and Release (internal/boardlock/boardlock.go:77,102), with each message as today. Then the marker and findings removed, the escalate line `ok (<trigger>: <from> -> <to>)` with the reads in its tail, the stdout line, and the /goal written and sent, a failure there said on its own. A stop during the start is returned as the failure, with no late read, no escalate line and the marker kept. docs/port/locks.tsv gains the row for Start's agents.tsv.lock take.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): start_rung takes agents.tsv.lock with state_lock and lets go with state_unlock since the plan (bin/lib/lifecycle.sh:308-311): a `_board-lock` take that writes a holder file, waits SWARM_LOCK_WAIT, else STATE_LOCK_WAIT, breaks a lock whose holder no longer runs, and dies naming the lock after the wait; the release removes only a lock whose holder file names this swarm.sh (bin/lib/board.sh:1225-1250). Start takes it the same way, never a bare mkdir.

**Done when:**
- (1) go test ./internal/rung/ passes through fakes with the bash's recorded outputs: each unfinished git step; the base unread; a start that runs, one that fails before recording, one that fails after and is taken late, one unsure, one not taken (its agents.tsv line gone, another conductor's line kept); a stalled rung's tail; a goal that sets and one that fails; a stop mid-start. (2) On a worktree copy without .git each goes red: the agents.tsv rewrite taking no lock, another agent's line dropped, the reads tail dropped, a stop logged as an escalate. The PR quotes the FAIL lines. (3) tests/port_locks_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
- Go tests cover the agents.tsv drop's lock as state_lock takes it: a live holder fails the drop with state_lock's die text once the wait is over, a gone holder's lock is broken and taken, and Start's take writes a holder file that its release removes. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.

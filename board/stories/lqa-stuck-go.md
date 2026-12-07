---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [foundation-exit, port-lead-queue-prs]
needs: the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadagents/doc.go, internal/leadagents/stuck.go, internal/leadagents/stuck_test.go, internal/leadagents/queue.go, internal/leadagents/queue_test.go, internal/leadagents/testdata/stuck/, scripts/test-map.tsv:internal/leadagents row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the stuck: lines, the order of the lead's queue and each producer's failure rule

Needs nothing from a story. New rules package internal/leadagents (this story writes its doc.go). stuck.go, rule for rule from bin/lib/lifecycle.sh:3964-4044 (stuck_lines and stuck_seen): one fold of events.tsv through eventsoutcome (the perl at :3974-3979: findings tells, build starts, agent starts, the tail cut at the first EVENT_SEP); LEAD_PR_HEADS' first-seen and conflict times kept per head and rewritten with Store.WriteAtomic; the minutes a value (the wiring reads SWARM_STUCK_MINUTES), never the minutes elapsed; the cheap checks first; LEAD_SEEN's line kept for an unreadable PR, an UNKNOWN mergeable, no list or no state; and the stuck PR URLs handed on. The story PR rows, review_pass, the builder's state (session or herdr), the background task check, the claude agents read and the test run check are funcs; the two reads take STUCK_READ_WAIT's 10 s as a constant here. queue.go: lead_queue's own rule (:3898-3941) and each producer's failure rule as lead_queue has it. The holds are read twice and only the second failure fails the queue; a held_for read that fails fails it; then the held: and escalated: loop. Then each producer in today's order, each a func: review lines, idle lines, no-agent with record, stopped, plans, stuck, PR lines, restack, main-red, reported, sign-blocked. A failed idle check warns on stderr and keeps LEAD_SEEN's idle: lines. A no-agent failure of any status (2 when it could not check) adds no line and the queue goes on. Every other producer's failure fails the queue with its status: the checked calls port-lead-queue-prs adds, and a die in the bash. Unexported names start with stuck or queue. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: findings pending at N minutes and one minute short; a conflict first seen on this head and on an earlier one; a tell before the build started; a tailed tell outcome; a passed review; a working builder; a background task; a test run; an UNKNOWN mergeable, no list and no state keeping LEAD_SEEN's line; a PR no longer open dropped from pr-heads; held: and escalated: lines; holds failing once, then read; a failed idle check keeping the last idle: lines with its warning; a no-agent func failing with 2 while a held: line still prints and the queue succeeds; a stop func's failure failing the queue with its status. (2) On a worktree copy without .git it goes red when the line prints the minutes elapsed, when a conflict on a new head keeps its old time, when the tail is not cut, when a no-agent failure fails the queue, and when a failed stop producer is skipped; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.

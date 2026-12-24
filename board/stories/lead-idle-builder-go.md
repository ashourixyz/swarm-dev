---
kind: code
status: blocked
epic: lead-wait-fixes
fix: true
depends_on: [lqa-stuck-go, readers-exit, port-lead-wait, review-idle-grace]
needs: lqa-stuck-go: internal/leadagents, its naming rule, stuck's builder checks and failed-read rule, and LEAD_PR_HEADS' WriteAtomic record as the pattern.; the epics this one waits on (readers-exit, port-lead-wait): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadagents/idlebuilder.go, internal/leadagents/idlebuilder_test.go]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: the idle-builder: line for a builder idle with uncommitted edits and no background task running

Needs lqa-stuck-go: internal/leadagents, its naming rule, the builder checks stuck: makes (whose funcs this producer takes), its rule of keeping LEAD_SEEN's line on a failed read, and LEAD_PR_HEADS as the pattern for a record rewritten with Store.WriteAtomic.
The rule half of lead-idle-builder, split out so neither PR passes about 300 lines. lead-idle-builder wires it, and the user agrees its shape on the board PR (HLD open question 3, HLD:559-561; contradictions). Nothing calls it yet, so no output changes, and it has no allow entry.
New producer internal/leadagents/idlebuilder.go; unexported names start with idlebuilder. Every read is a func or a value: the candidates (each ready story of an agent kind, with its builder's name and worktree); the builder's state; its session's newest own work; whether any background task of the session counts as running; whether a test suite runs in its pane; whether its worktree has uncommitted changes; the slugs a stuck: or unpushed: line named this poll; LEAD_SEEN; queue_minutes; and the time.
The line: `idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: swarm.sh tell <slug> nudge <file>`. N is queue_minutes, never the minutes that passed, so the line reads the same each poll and wakes the lead once, as stuck: does.
The clock is the lead's own sight of the builder, so a task that ended a moment ago never counts as long idle. .swarm/lead/idle-builders holds one line a builder: its slug, its newest own work time (`-` with no session on record) and the first poll that saw it idle with no background task running. It is rewritten each poll with Store.WriteAtomic. A builder seen working, with a task running, or with newer own work loses its line, so its clock starts again.
Checks, cheapest first, for each candidate: live in the poll's herdr list; idle by the state func; not named by a stuck: or unpushed: line this poll; no `prompt: <name> (` line in LEAD_SEEN, as a stop has its own line and exit; then its newest own work; then the background-task check. Only once its record is queue_minutes old: the test-run check, then the uncommitted-changes check. So a builder makes those two process reads only once it is due, one each a poll.
A herdr list, state, own-work, task or git read that fails keeps LEAD_SEEN's idle-builder: line for that builder, adds none and leaves its record as it was, as stuck: does.

Re-read note (lead-loop, https://github.com/ashourixyz/swarm-dev/pull/2056): review-idle-grace gives review-idle: the stop grace (120 s) in place of stall_minutes; this story shares that rule.

Re-read (2026-12-24, reread-lead-wait-fixes, main d607d16f6): review-idle-grace merged (#2087). Under wait --lead, review-idle: now waits the stop grace (SWARM_STOP_GRACE, 120 s by default; cmd/swarm/lead_queue.go:346-363) where it waited stall_minutes, and swarm.sh stalls keeps stall_minutes. This story keeps queue_minutes for idle-builder:, as the lead's 2026-12-07 shape says. The user, agreeing the shape on the board PR, may take the stop grace instead; the story is rewritten then. On main the task func is bgtasks' Tasks.Running (internal/bgtasks/bgtasks.go:462-494): a task whose output file no process holds never counts, and one that is no swarm.sh wait counts only while it was launched less than TestRunStalls times stall_minutes ago. The record's pattern is StuckLines' pr-heads, rewritten with WriteAtomic (internal/leadagents/stuck.go:172-174), and its kept-line rule is stuck's keep (:235-248).

The user's decision (2026-12-24, "u decide"; the lead chose): the line's shape stands as written, and its idle wait is queue_minutes, not review-idle's 120 s stop grace. A builder can sit idle for good reasons, such as waiting on CI or a long test, so the longer wait gives fewer false alarms, and the line already reads `idle <N> min`.

**Done when:**
- (1) Go tests over fakes and a fake clock: a ready story's builder, idle with no background task running and uncommitted changes, gets the line once its record is queue_minutes old, and none on the poll a minute before. Each of these gets none: a task still running; an older live task (a swarm.sh wait, or an async agent) beside a newer ended one, as the task func reports it; a test run in its pane; a clean worktree; a working builder; newer own work; a builder a stuck: or unpushed: line named this poll; one with a prompt: line in LEAD_SEEN. (2) A long background task that ended just now, with own work hours old: no line on that poll, and the line on the poll queue_minutes later. (3) A builder seen working between two idle polls restarts its record. A failed herdr, state, own-work, task or git read keeps LEAD_SEEN's line, adds none and leaves the record as it was. The test-run and git funcs are not called for a builder whose record is younger than queue_minutes. (4) On a worktree copy without .git: with the clock taken from own work, (2) goes red; with the task check dropped, (1)'s task cases go red; with the minutes check off by one, (1)'s minute-short case goes red; the PR quotes the FAIL lines. (5) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.

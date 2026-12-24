---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-lead-wait, reread-lead-wait-fixes]
---

# The four items folded into `wait --lead` land on the Go: lead-stop-wakes, lead-queue-failed-read, no false `conflict:` line, and a builder left idle on an ended background run is noticed

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

- Re-read note (lead-loop, https://github.com/ashourixyz/swarm-dev/pull/2056): stopped-line-told and review-idle-grace rewrite the stopped: and review-idle: arms of commands/swarm.md's wait --lead list; a story here that edits those arms re-reads them.

**Done when:** Four fix: true stories, each with a test that fails on the old behaviour and its named entry in the differential run. lead-stop-wakes and lead-queue-failed-read hold by their own Done when. No `conflict:` line is printed while GitHub has not yet said whether a PR merges, and one is printed once it says the PR conflicts. A builder left idle on an ended background run with uncommitted edits gives a line that names who clears it and how.

**Out of scope:**
- Any other new line
- hooks/lead-stop.sh (port-hooks)

**Constraints:**
- Port rules P1 and P4 to P7.
- The HLD lands each folded item right after its command's port (HLD:314). Two of the four change queue lines that are Go since stage 2; they still wait for wait --lead's port.
- The two deferred items have no story file yet: the plan writes them (2 of 2 `conflict:` lines on 2026-11-18 were false, HLD:323).
- The idle-builder item's shape is open question 3: its story settles it and the user agrees it there (HLD:554-555).
- Every line names its exit (docs/method.md § Who does what), and docs/reference-lead.md § The lead lists it.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-24):** the stories were re-read against main at d607d16f6 (reread-lead-wait-fixes). 0 kept, 0 dropped, 6 re-scoped. The plan was written at 54acef8ce (#1436, on 24511d8b0), and the bash lines it cites resolve at dfcc334cc. Every one of them is gone: lw-switch (#2776) deleted wait_lead and its loop, and bin/lib/panes.py is gone. None is dropped: the plan wrote all six for the Go, and none of the four fixes is on main. The two `-go` pairs stay two stories each. Neither half is bash: each pair is the rule with nothing running it, then its wiring, split so neither PR passes 300 lines (150 and 210; 270 and 200). Every depends_on entry outside this epic has left the board. What changed since the plan, each now in its story:
- The queue runs PRLines through the _pr-lines entry in-process, with the stuck URLs as its arguments (cmd/swarm/lead_queue.go:196, lead_lines.go:70-108). lead-conflict-settle carries the unsettled set through it, and lead-conflict-settle-go adds the set as a field of PRLinesInput (internal/prqueue/prs.go:180-193).
- More tests and fixtures read a conflicting PR once and expect its conflict: line, and fx_lead_prs_merge_event would wait out its timeout: lead-conflict-settle.
- Review-bot threads (#1980, #2151): a threads read that fails in the heads pass makes an item unread too, so lead-queue-failed-read's line names that read.
- The outage kind (#1747): an `API Error:` reply naming a network error is resumed once the network answers. lead-stop-wakes now covers only a network stop with no `API Error:` line, and its kind goes in screen.LeadKind.
- The poll's one claude read is made in the stuck wiring, not the queue builder, and the queue now ends with the note: lines: lead-idle-builder.
- review-idle-grace merged (#2087): lead-idle-builder-go keeps queue_minutes, and the user picks when they agree the shape.
- lead-loop finished on 2026-12-15 (#2195) and lead-heads-run-files merged (#2089). So lead-queue-failed-read shares internal/prqueue/review.go with no open story, and gains no depends_on.

The decisions below cite the plan's lines. On main, lead_head_wakes is HeadWakes (internal/prqueue/review.go:286-291), open_prs_failed's warning is reposFailed (internal/prqueue/repos.go:163-179), the heads pass runs every 300 s (internal/leadwait/loop.go:22), and docs/reference-lead.md:235's line is :438. 'Can't reach the API server' is now one of the outage causes too (internal/leadqueue/outage.go:23).

Carve-out: none. No story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, before or after the edits, and none names env:. So nothing is written `later` for it. lead-stop-wakes stays `later` as the user parked it on 2026-12-13, and the idle-builder shape still waits for your go (Your part).

Re-checks in this gate's scope: none waits on an upstream story. lead-stop-wakes is read again when a screen is pasted under its **Screen**.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- lead-idle-builder's shape is HLD open question 3 (HLD:559-561): `idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: swarm.sh tell <slug> nudge <file>`, N being queue_minutes. Its clock is the lead's own sight of the builder (.swarm/lead/idle-builders), so a task that just ended never reads as long idle; the alternative, time since the session's own work, can fire the moment a long task ends, before its end wakes the builder. It covers any idle builder with uncommitted changes and no background task running, not only one whose background run ended, so the line no longer says the run ended. The lead lists it on the board PR beside the carve-out's and waits for the user's go (the epic's Your part).
- lead-stop-wakes needs the real screen Claude Code shows when a turn ends on a network error. No file in the repo holds it: 'Can't reach the API server' is only in the old story's Done when, and tests/fixtures/panes has no network screen (its api-error.txt is a 529). Before the story unblocks, the user gives the screen from a pane and the lead pastes it under **Screen** in the story file. If its last line is an `API Error:` reply, StuckKind already gives api-error and the gap is a running wait that hides it; the lead then rewrites the story with the user before it builds.
- lead-conflict-settle delays a real conflict: line by one heads pass, up to LEAD_HEADS_EVERY (300 s by default) more. So it comes up to about 10 minutes after the PR changes, not 5 (docs/reference-lead.md:235). The cheaper alternative, no conflict: line for a PR opened under one heads pass ago, misses the same flip after a push.
- lead-queue-failed-read reverses a rule bash chose on purpose: an unread review item wakes no one, 'so a gh error wakes no one' (bin/lib/lifecycle.sh:3226-3228). The plan prints the unread: line on the first pass that cannot read the head, and LEAD_SEEN keeps it to one wake. The alternative is to wait for LEAD_PRS_WARN_AFTER (3) passes in a row, as the open-PR read's warning does (bin/lib/lifecycle.sh:3312-3318).

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You agree the shape of the idle-builder line in its story (open question 3, HLD:554-555). Nobody reads each story under the `stories` grant, so the lead lists this one on the board PR beside the carve-out's and waits for your go.

**Areas:**
- internal/ (lead wait, lead queue)
- board/stories/lead-stop-wakes.md, lead-queue-failed-read.md, two new story files
- tests/
- docs/reference-lead.md

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477). A fix to code still in bash goes into the PR that ports it, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P7: A fix to code still in bash goes into the PR that ports that code, with its own test and an allow entry naming each line it changes. The story is fix: true, or port: true with each tests/ file in its touches. In a two-step port, the fix's logic and test go in the `Go that nothing runs` story, and its allow entry in the switch that makes it live. One exception: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up. A second exception: a one-sentence change to an agent's brief may land in place. The rule is in board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.

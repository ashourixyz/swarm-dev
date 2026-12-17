---
status: active
group: 2
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-agent-starts, reread-port-tell]
---

# Messaging an agent is Go: tell and its queue

Then note-sender-header lands on the Go.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) tell has its marker, and tell_agent and its queue are gone (bin/lib/agents.sh:2070-2927). On every case of tests/tell_note_test.sh, tell_queue_test.sh and tell_blocked_test.sh a findings, nudge, resume or note is delivered, queued or replaced the same, with the same event line, `queued:` and `replaced:` among them. A bash sender and a Go sender never interleave under note_lock. (2) note-sender-header holds by its own Done when, as a fix: true story.

**Out of scope:**
- Starting agents (port-agent-starts)
- A second way to message an agent: messages still go only through tell

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/tell_blocked_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P8.
- note_lock is at bin/lib/agents.sh:2154.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-17):** read against main 62f0f465 (the plan was written at 4c3db7ef): 1 kept (tell-ladder-fixtures), 0 dropped, 18 re-scoped. All tell bash is still on main; agents.sh shrank, so every cite moved, and the re-scoped stories carry the new lines. Three changes on main since the plan, which the port must match: #1657, a conductor busy with only swarm.sh waits live (between_turns) is woken by a note, and the noted line ends `, and prompted it to read its inbox now`; #1835, tell_state reads busy as idle through turn_idle (session log turn over, or between_turns over the caller's list); #1747, a resume to an agent stopped on a network error goes now once the network answers (outage_stopped). No story gains a fix, and no changed story is a carve-out story. tell-fixtures and tell-switch need no depends_on for tests/diff_run.sh: the v0.48.0 stories that changed it, missing-command-skip (#2146) and moved-call-flag (#2155), have merged.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- one chain runs 4 deep: a wave-1 Go story, then tell-wire (or check-wire, note-wake-wire, tell-ladder-fixtures), then tell-switch, then note-sender-header. The cap is 3. Every Go story moved sideways to wave 1, each taking the queue's base as funcs, so no Go story waits on another. What is left cannot fold without a story over 300 lines: the three wiring stories come to about 660 lines and the switch to about 200 added and 900 deleted. P7 puts note-sender-header after the port. The other way: move note-sender-header into port-reconcile, which depends on this epic.
- port-wait-pr is not one of this epic's dependencies (board/epics/port-tell.md:4), and it depends only on readers-exit (board/epics/port-wait-pr.md:4), yet 5 of 19 stories wait on its stories: tell-arms (watch-arms, red-scan-switch, rate-backoff-entry), bridge-starts (bridge-deadline), tell-wire (red-scan-switch, red-scan-reads-go, bridge-deadline), tell-switch (red-scan-switch, rate-backoff-entry) and note-sender-header (red-scan-switch). Each story's depends_on holds them. Add port-wait-pr to the epic's depends_on?
- docs/port/tests.tsv:149 gives tests/review_handoff_gaps_test.sh (510 lines) to port-tell to rewrite from outside. None of what its `lib` harness calls is tell's: review_brief, review_at_head, mark_review, story_conductor, review_agent, review_round_line and conduct_brief (tests/review_handoff_gaps_test.sh:75-506). Its stop-note checks already run `swarm.sh tell` and `wait --lead` from outside (:180-226). The plan leaves it as it is, and tell-switch must keep it passing. Move the row to port-review-agent or port-reconcile? Or add two tests-only stories here?
- docs/port/tests.tsv:162-163 give tests/tell_queue_test.sh and tell_queue_reach_test.sh to port-next, which has no stories yet. Their inside reaches break only with this port: the tell_requeue block (tell_queue_reach_test.sh:87-114) and EVENT_AWK's source (tell_queue_fixture.sh:98-100). tell-tests-outside rewrites them. Move the two rows to port-tell?
- note-sender-header changes only the note's header. The wake prompt still says `the lead left you a note` (agents.sh:2103), whoever sent it. Widen the story to that text too?

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (tell, notes)
- bin/lib/agents.sh (is_tell_kind to findings_told)
- bin/ (marker file)
- board/stories/note-sender-header.md
- tests/
- docs/

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477). A fix to code still in bash goes into the PR that ports it, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P7: A fix to code still in bash goes into the PR that ports that code, with its own test and an allow entry naming each line it changes. The story is fix: true, or port: true with each tests/ file in its touches. In a two-step port, the fix's logic and test go in the `Go that nothing runs` story, and its allow entry in the switch that makes it live. One exception: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up. A second exception: a one-sentence change to an agent's brief may land in place. The rule is in board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.

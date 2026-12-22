---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-story, port-close, port-merge, reread-port-step-up]
---

# Handing a build on is Go: step-up, restart and the ladder with its holds

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** step-up and restart have markers, and step_trigger to clear_build are gone (bin/lib/lifecycle.sh:748-1741). On the fixtures of tests/escalate_ladder_test.sh, escalate_triggers_test.sh, ladder_top_rung_test.sh, step_up_slow_start_test.sh and restart_test.sh: step-up moves a build to the next model on the same branch without counting an attempt; `step-up --resume` starts a rung whose start failed; a top-rung round goes to the lead; restart logs its own ok line naming how it started the builder. Event lines and exit codes are the same, STEP_UP_PARTWAY among them. Two step-ups of one story take step_lock one at a time, bash against Go included. name-clash's fixtures stay green for step-up, --resume and restart.

**Out of scope:**
- close (port-close)
- upgrade (port-upgrade)
- Changing the ladder or what triggers a step

**Constraints:**
- Port rules P1 to P6 and P8.
- step_lock is at bin/lib/lifecycle.sh:1356.
- A step-up closes the old builder and starts the next, so it depends on port-close and port-story.
- About 1,000 lines: four port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-22):** the stories were re-read against main at 8c4f22409 (reread-port-step-up). 4 kept, 0 dropped, 35 re-scoped. The plan was written at df1ce7f40. The step-up block's bash still runs on main, about 730 lines up (bin/lib/lifecycle.sh:93-993), its bodies mostly as the plan read them, so no story is dropped. Kept as written: handover-brief-switch, ladder-fixtures, lead-block-fixtures and rung-late-switch. What changed since the plan, each now in its story:
- the lead's hold (hold --lead, #1776): step_up_story and restart_build refuse a held story: step-up-story-go, step-up-fixtures, restart-go, restart-fixtures.
- restart_build's check mode and restart_fresh_ready (#1425), which upgrade_one runs: restart-go, restart-starts-go, and restart-switch, where restart_build stays a one-line check for upgrade until port-upgrade.
- step_role fails on a policy read (#1803): step-up-go.
- start_rung takes agents.tsv.lock as state_lock's holder lock: rung-start-go.
- restart_resume's starts and report are Go (`_resume-start restart`): restart-starts-go.
- policy-port put a Go copy of the ladder's models in internal/policy: ladder-go reads it and adds no frame field.
- impossible_block is Go and clear_build has no bash caller: lead-block-go leaves escalated_file in lifecycle.sh, and step-up-retire deletes both.
- herdr_idle and no_agent_exit have left bash, and three Go sites bridge `_restart-session`: restart-session-go, builder-model-go, restart-switch, step-up-retire.
- the .step-up marker's readers are Go (internal/noagent): step-up-failed-go, step-up-wire, ladder-step-switch.
- a read-only command is a file under bin/readonly/: stall-reads-arm, which adds tests/readonly/_stall-reads and no longer edits tests/events_test.sh.
- close-arms added no `_conductor-report` arm: step-up-note-wire reads the conductor's report in process.
- reset_at and stacked_parents are Go: escalate-hold-switch, impossible-hold-switch and handover-brief-go call them.
- fx_start_step_up and fx_start_restart_fresh (#2275) run step-up and restart: step-up-fixtures, step-up-switch, restart-switch.
- the rest are line moves only.

The epic's own Done when and Constraints keep the lines they were written with; on main step_trigger to clear_build are bin/lib/lifecycle.sh:94-1000, and step_lock is at :706.

No depends_on line changed. Every story stays port: true, and none carries a fix. Each port story's touches name every tests/ file it changes or adds, by a grep of tests/ for each name it deletes or turns into a binary_run line; the one tests/ change the re-read brings is stall-reads-arm's tests/readonly/_stall-reads.

Carve-out: none. No story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or has an env: key. rung-start-go and step-up-go only read a story's env: names through story_env, as at plan.

Re-checks in this gate's scope. The gate's own, ladder-go and restart-go on conduct-brief-go, was read now: conduct-brief-go is still open, and its touches name no frame.go or binary.sh line, so neither story builds on what it edits. Both keep it in depends_on. Once it merges, the lead reads them again only if it added a frame field after all. No other story here waits on an open story outside this epic.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- size. The epic says about 1,000 lines in four port stories after one tests-only story (board/epics/port-step-up.md:22). This plan is 39 stories, about 8,000 estimated lines with tests and fixtures. Wave 1 has 22: 3 tests-only, 4 fixture stories, 1 bash arm and 14 Go stories. Wave 2 has 14, wave 3 the 2 command switches, and wave 4 one clean-up. The first plan had 23. The reviewers' fixes added the rest: one new command per story (the ladder, holds, restart and ladder-read splits), a bounded git read under the brief, the interrupt path, and removing the helper entries. Each story is about 300 lines or less. Accept, or raise the cap?
- dependency gaps. Stories here wait on stories of epics outside this epic's depends_on: port-tell, port-wait-pr, port-board-writers, port-review-agent and port-agent-starts, and now port-reconcile (reconcile-arms), port-conduct (conduct-brief-go) and port-merge-base (adapter-group-kill), whose stories edit the same lines. None of those epics depends on this one, so no story waits in a loop. Each story's depends_on names them. Add those epics to this epic's depends_on? port-close's plan asks the same.
- port-wait-agent's order. It has no order with this epic (board/epics/port-wait-agent.md: depends_on [readers-exit]), and its Done when covers stall_reads (bin/lib/agents.sh:1584-1812). This plan assumes it comes after: stall-reads-arm always adds the `_stall-reads` bridge, and port-wait-agent replaces it with its Go stall_reads under the same name and calls stepup.LadderStep directly. Add port-step-up to port-wait-agent's depends_on? If not, the lead re-plans stall-reads-arm before it builds.
- one 4-deep chain, step-up-retire, the only story at depth 4 (for example step-up-go, step-up-wire, step-up-switch, step-up-retire). The shared wrappers and the five helper entries can go only once step-up-switch and restart-switch have both removed their bash callers. restart-switch is at depth 3 because the brief's entry is a wave-2 story: with the bounded git read in (codex), the brief no longer fits one story of about 300 lines. step-up-switch is at depth 3 behind step-up-wire. Folding the clean-up into either switch puts it far past 300 lines. Accept the one 4-deep chain?

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (step-up, restart, ladder)
- bin/lib/lifecycle.sh (step_trigger to clear_build)
- bin/ (marker files)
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
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.

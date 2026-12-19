---
status: active
group: 3
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-tell, reread-port-reconcile]
---

# What follows a merge is Go: review, reconcile, the notes to conductors, and fix-main's writer

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) review and reconcile have markers; mark_review, reconcile, story_note, ready_tell, fix_main, clear_red_main and main_red_run are gone from bash (bin/lib/board.sh:3178-3650; bin/lib/merge.sh:1638-2242; bin/lib/lifecycle.sh:3796), and merge_pr and wait --lead, still bash, run the binary for them, `_fix-main` among them. (2) Every case of tests/review_test.sh, review_handoff_gaps_test.sh, reconcile_pull_test.sh, epic_reconcile_test.sh, merge_note_test.sh and retire_fixes_ancestry_test.sh gives the same lines, files and event lines. (3) Two reconciles at once take reconcile's lock one at a time, and two fix-main writers fix_lock, bash against Go and Go against bash. (4) A red main still gets one fix-main story and a green one clears it, from merge and from wait --lead.

**Out of scope:**
- merge_pr itself (port-merge)
- wait --lead's detached start of the fix-main run (port-lead-wait)
- Starting conductors for ready work, ported with next (port-next)

**Constraints:**
- Port rules P1 to P6 and P8.
- The notes go through tell (bin/lib/merge.sh:1686), which is why this depends on port-tell.
- fix-main has two callers, merge and wait --lead's `_fix-main` (bin/swarm.sh:721; bin/lib/merge.sh:1417). This epic owns all of it, so it never runs half in Go.
- Locks: reconcile's (bin/lib/board.sh:3528-3535) and fix_lock's file (bin/lib/merge.sh:2035,2195).
- reconcile, the notes and ready_tell run in the background of a merge (bin/lib/merge.sh:1359,1370,1429): the differential run compares their stub calls per step.
- About 1,370 lines: five port stories after two tests-only stories.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-19):** the stories were re-read against main at 19ba193f (reread-port-reconcile). 0 kept, 0 dropped, 29 re-scoped. The plan was written at b617c67a. Every bin/lib line it cited has moved, and each story ports or tests bash that main still runs, so none is dropped. What changed since the plan, each now in its story:
- fix-main: the repo: line on a board outside its repo, and the move of an open story into a newer red's (fix_open, fix_movable, fix_carry): mainfix-go, red-log-go, mainfix-fixtures, mainfix-switch. drop_story now calls fix_unstarted, which stays as a shim (mainfix-switch).
- the red-base freeze (red_base) is a new caller of the red readers: red-log-go, fix-reads-switch.
- review: the thread gate, the held-review record and review_state's die: review-mark-go, review-fixtures, review-switch.
- reconcile: a closed PR combined into another (`_combined-into`): reconcile-board-go, reconcile-switch, reconcile-fixtures.
- story_note's epic depends_on and its failed-read line: story-note-go. merge_landed is a second caller of reconcile and story_note: merge-calls-swap, merge-after-fixtures, story-note-switch.
- tell is Go: conductor-note-port calls it in process.
- next and lead_bases are Go and reach the red readers and clear_red_main through bash: fix-reads-switch, merge-calls-swap.
- locks: state_lock is internal/dirlock, so a test holds a lock with a holder file: merge-after-fixtures, reconcile-fixtures, reconcile-switch, mainfix-switch, reconcile-read-bounds.
- `_fetch-branch` is Go and a read-only command is a file of its own: reconcile-arms, mainfix-switch.
- port-next's rules are on main, so the stories that took them as funcs name where they are.
- tests/ files and bin/readonly/ markers that a port story changes and its touches missed: fix-reads-switch, merge-calls-swap, reconcile-arms, reconcile-switch, review-switch.

The gate's fixes: mainfix-go keeps issue 2036's repo: line and its Done when line. review-mark-go gains a line for review's note on a costs: money story, and reconcile-reads-go one for the rate-limited read; both stay port: true with Go tests. reconcile-read-bounds stays, as a loop exception. No depends_on line changed.

Carve-out: no story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. merge-calls-swap changes merge_pr and merge_landed (bin/lib/merge.sh), so it stays the story this epic lists under Your part.

Re-checks in this gate's scope. The lead reads each story against main once its upstream merges:
- merge-calls-swap, on close-idle-switch.
- reconcile-arms, reconcile-switch and review-switch, on close-switch. close-arms, which all three also name, has merged (#2444) and was read.
- review-fixtures, on review-gaps-outside.
- review-heads-go and review-mark-go, on review-rounds-go. This gate cannot wait for it: port-review-agent waits, through port-story, port-board-writers and port-board-pr, on reconcile-arms.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- how the 300-line cap counts. This plan's estimate_lines counts the lines a story adds; the bash a switch deletes is said in its scope (reconcile-switch about 470, review-switch about 265, mainfix-switch about 230, merge-calls-swap about 250), as sibling plans count it (close-switch: 260, deleting about 35 functions, board/stories/close-switch.md:9). The four skeptics and codex counted deletions. If the cap counts them, reconcile-switch cannot fit in 3 deep: the reads and the loop share the shell globals PR_STATES and BRANCH_ASKED (bin/lib/board.sh:3651-3655,3681-3682), so they cannot switch apart, and moving merged_build and drop_gone_state out first leaves two live copies (P3) unless reconcile-switch waits on that story. That is the one 4-deep chain: reconcile-board-go -> reconcile-merged-switch -> reconcile-switch -> merge-calls-swap. Accept counting added lines, or take that chain?
- size. The epic says about 1,370 lines in five port stories after two tests-only ones (board/epics/port-reconcile.md:27). The bash is about 1,510 lines (bin/lib/board.sh:3329-4089, bin/lib/merge.sh:2072-2676, bin/lib/lifecycle.sh:4223-4275). The plan is 29 stories: 5 tests-only, 2 bash (reconcile-arms, and the fix reconcile-read-bounds), 15 Go stories in wave 1 (13 with nothing running yet, conductor-note-port and pr-words-port full ports), 6 switches and the carve-out.
- add port-close to the epic's depends_on? port-close asked the same (board/epics/port-close.md:37). reconcile-arms, review-switch and reconcile-switch name close-switch and close-arms in their own depends_on, and review-switch and reconcile-switch edit close-switch's cmd/swarm/close_entries.go (close's Go then calls review state and FMGone in-process, and close-arms' `_review-state` and `_fm-gone` arms go). The same holds for port-board-writers (state-writer-go, state-writer-switch, state-drop-port), port-story (overlap-go), port-review-agent (review-rounds-go, review-gaps-outside), port-merge-base (merges-only-switch, base-reads-switch) and port-agent-starts (store-start-methods). The lead tells port-close's planner about the close_entries.go edits.
- close_when_idle's starter stays bash, as v1 said and port-close asked (board/epics/port-close.md:35): it needs a setsid start, and the layer rules allow syscall only in cmd/swarm/signals.go. reconcile-arms adds `_close-idle-start <name> <pane> <pid>` and one Go func that bridges it; close_when_idle gains an optional pid argument. Agree?

**Your part:**
- Carve-out (HLD:480-485): one story is listed, the one that swaps merge_pr's own calls to review, reconcile, the notes and fix-main. The rest run after a merge and check none.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (review, reconcile, notes, fix-main)
- bin/lib/board.sh (mark_review to costs_diff)
- bin/lib/merge.sh (at_rev to main_red)
- bin/lib/lifecycle.sh (main_red_run)
- bin/ (marker files)
- tests/
- docs/reference-merging.md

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

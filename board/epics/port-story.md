---
status: active
group: 4
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-agent-starts, reread-port-story]
---

# Building a story is Go: the story command, the builder's brief and the rules its text is made of

Then board-worktree-guard lands on the Go.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** story has its marker, and build_story, story_brief, the stacked start and the brief's rules are gone (bin/lib/build.sh:10-751,1850-1973). The builder's brief is byte-identical on fixtures (`_brief`), plain, --strict and stacked. A story starts in its own worktree and pane with the same event lines, and name-clash's fixtures stay green. The review and conduct briefs, still bash, get the shared rules' text from the binary. Then board-worktree-guard holds by its own Done when, as a fix: true story with a test that fails on the old behaviour.

**Out of scope:**
- review-agent and conduct (port-review-agent, port-conduct)
- agent and tell (port-agent-starts, port-tell)
- Changing a brief's text

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/epic_goal_test.sh, tests/fail_lines_test.sh, tests/next_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P8.
- The briefs are prompts: a changed byte changes what agents do, so they are compared as text.
- The rules' text (merge_rule, guard_rule and the like, bin/lib/build.sh:21-407) is shared by the three briefs. It is ported once, here.
- Starts go through port-agent-starts' package. The environment allowlist is not copied.
- board-worktree-guard names bin/swarm.sh's board-reading commands, and the frame stays bash until port-frame: its story says where the check sits.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-18):** the stories were re-read against main at 158a6edc (reread-port-story). 4 kept, 1 dropped, 21 re-scoped. Dropped: build-exists-go. build_exists is already one binary_run line, `_reader build-exists` (bin/lib/board.sh:1267), whose Go is internal/unblock's Board.BuildExists (cmd/swarm/reader_unblock.go, https://github.com/ashourixyz/swarm-dev/pull/1878). story-port keeps its depends_on entry, which closes now the file is gone, and its needs line names Board.BuildExists. The same PR made open_pr `_reader open-pr` (bin/lib/board.sh:1277), so stack-go no longer ports it: its touches lose internal/stack/openpr.go, cmd/swarm/open_pr.go, bin/ported/_open-pr and bin/lib/board.sh:open_pr, Start reads the open PR through Board.OpenPR, and its issue 2068 line names tests/stacked_test.sh (https://github.com/ashourixyz/swarm-dev/pull/2105) in place of a tests/stack_on_clash_test.sh that never landed. The plan's note below that stack-go, overlap-go and build-exists-go switch helpers merge.sh runs now holds for overlap-go alone. Every other re-scoped story has only its cited lines moved to main (bin/lib/build.sh by +11 to +303, bin/swarm.sh by -93 to -193, bin/lib/board.sh:builder_state to :1896), with each range's end checked against the same text. story-readers-go names internal/sections/conductor_wakes.go, as internal/sections/sections.go is gone. brief-go gains Done when (2): it carries over byte for byte the text https://github.com/ashourixyz/swarm-dev/pull/2123 (brief-push-after-codex) rewrote in place: CLEAN_ROUND, codex_rule's loop, review_tests_rule's order and stop_run_rule. conduct-stop-rules-go's range is bin/lib/build.sh:62-165, as review_rule already ended at :165 when it was planned, and it gains Done when (5): no PR has rewritten review_rule, stop_rule, fix_running or base_stop since issues-2032-recheck (https://github.com/ashourixyz/swarm-dev/pull/2165), so (4), that recheck's line, is the one it carries over, and it stays.

No story gains a fix: board-worktree-guard is the epic's one fix: true story, and it already lists tests/board_worktree_guard_test.sh and its allow entry in touches. The rest are port: true and port bash only. No changed story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:, so the carve-out lists none. No depends_on line changed, so each line order-board added is still there.

Walks on this tree: no `ready` story has an open depends_on; and, with port-merge's file there, no code, docs or chore story under the Go rewrite HLD is `ready` outside port-merge's closure, groups 1 to 4 and port-board-pr.

**Re-scoped (2026-12-20):** story-port was re-read against main at 5038f55a, with every other story of the epic but board-worktree-guard merged. It no longer waits on port-board-writers: all it needed was the Go front-matter writer, which is on main (internal/frontmatter/writer.go). build_story also does six things the story never named: the fix-main slug refusal, the lead's hold, the load hold, stack_on_clash, the old build's checks and the emptied stack record. Its Done when now names a fixture or a test for each.

It is also split, as recent ports with the same estimate landed at 290 to 500 lines of code before tests. story-refusal-fixtures covers the refusals no test reaches. old-build-go and story-build-go add the Go with nothing running it. story-port then wires it, switches and deletes the bash. The first three build at once, so the longest chain left is three: one of them, story-port, board-worktree-guard.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- the chain is 4 deep, one over the 3-deep rule, and it is the only one: board-worktree-guard (4) waits on story-port (3), which waits on brief-go and goal-preflight-go (2), which wait on story-tests-outside and the fixtures (1). Each step is forced. P7 puts the fix after the port. P2 puts the test rewrites (fail_lines, next_agents, epic_goal read the rule text brief-go and goal-preflight-go delete) in their own PR first. P3 makes the PR that makes the Go brief live switch the bash still calling it (handover_brief, review_brief, conduct_brief), so story-port cannot call a Go brief before brief-go. Reaching 3 needs brief-go folded into story-port, a story of about 600 lines, or story-port running bash's story_brief and goal_preflight through the bridge, which needs new bash dispatch arms the Go-first rule forbids. Every split this revision made went sideways: builder-rules-go, project-rules-go, goal-send-go, start-unclear-go, tab-pane-go, touches-rows-go, build-exists-go and the three fixture stories are wave 1, and nothing else reaches 4.
- touches_rows.py's main mode (touches_rows.py:209-217) has no stage-2 owner, but readers-exit's Done when wants no .py file under bin/lib (board/epics/readers-exit.md:13), and this epic waits on readers-exit. Left here, readers-exit can never finish. touches-rows-go is written with no dependency on stage 3, so it can move unchanged into port-next (unplanned; it owns idle_now's --idle mode, the file's other mode, board/epics/port-next.md:13). Recommended: move it there. The other way: readers-exit's Done when excepts touches_rows.py's main mode until this epic. overlap-go and story-port depend on it either way.
- set_status (bin/lib/board.sh:3212) is port-board-writers' (its Done when: one Go copy of the front-matter writer, bash's state_set running the binary), a sibling epic with no stories yet, and nothing on main writes front matter in Go (internal/frontmatter.go:4). story-port needs it for a stacked story whose parent has no PR. The first plan ran bash's set_status through the bridge with a new `_set-status` arm: the Go-first rule forbids the new bash command, and that nested swarm.sh logged an events.tsv line bash never wrote (bin/swarm.sh:948,1512). Recommended: add port-board-writers to this epic's depends_on, and story-port writes through its Go writer. The other way, a bridge arm made event-neutral, needs your waiver of the Go-first rule.
- docs/port/tests.tsv (agreed 2026-11-20) gives tests/epic_codex_test.sh and tests/pr_removes_story_test.sh to port-conduct, with go_checks on finding_rule's and the conductor brief's epic-end text. This epic moves those rules (finding_rule, build.sh:195; conduct_merge_rule, :277), so their checks would break before port-conduct. rule-tests-outside moves both rows to port-story and review-rules-go and conduct-merge-rules-go build the Go checks, each go_check kept as written. The other way: leave finding_rule and conduct_merge_rule in bash until port-conduct, against this epic's Done when range.
- board-worktree-guard's own Done when says story --strict run from a _board-x worktree, by cwd. A cwd inside one already resolves to the main checkout (bin/swarm.sh:377-386), so no test of that case fails on the old behaviour, as P7 needs. The story is rewritten to the SWARM_PROJECT case, which reproduces #739; that changes a Done when you filed, so it needs your yes. Its title's other board-reading commands get the check when find_project moves (port-frame, stage 4): the story adds that to port-frame's Constraints, as nothing else would carry it.
- worktree_for (bin/swarm.sh:613, `<repo>-wt/<slug>`) has about 40 bash callers, many in loops in next, status and merge. brief-go and story-port need the path in Go. Switching every caller to the binary would add a process start per loop pass, so the Go has its own one-line copy until bash-retired: a fourth exception to one implementation (HLD goal 3). The same holds for agent_kind's membership test over AGENT_KINDS; the list itself comes through the frame.
- stack-go (open_pr), overlap-go (builder_state) and build-exists-go (build_exists) switch helpers that merge's stacked_on and stacked_child run (bin/lib/merge.sh:4521,4738,4740), with no line of merge.sh changed. The epic says the carve-out is none. The plan lists these three for you on the board PR anyway. The other way is to keep the three in bash, two copies, until port-merge.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (build, briefs)
- bin/lib/build.sh (findings_goal to build_story, stack_start to touches_rows)
- bin/ (marker file)
- board/stories/board-worktree-guard.md
- tests/
- docs/reference-building.md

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

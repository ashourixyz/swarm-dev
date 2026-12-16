---
status: active
group: 1
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, reread-port-board-pr]
---

# board-pr and init are Go

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** Both have markers and their bash is gone (board_pr and its helpers at bin/lib/lifecycle.sh:4-476, init_project and its helpers at :2224-2539). On the fixtures of tests/board_pr_test.sh and board_pr_kinds_test.sh, board-pr start, open and done give the same worktree, commit, PR and event lines, and open still refuses a split with no split-critic file. init leaves the same board, config, .gitignore lines, CI workflow and pre-commit hook in a fresh project, byte for byte, and `init --auto-mode-done` the same settings. The harness shows neither starts python3, awk, sed or perl.

**Out of scope:**
- The other writers (port-board-writers)
- Removing any setting, field or brief form (HLD:463)

**Constraints:**
- Port rules P1 to P6 and P8.
- init writes templates/ into other projects (bin/lib/lifecycle.sh:2264-2323): what it writes does not change.
- board-pr commits and pushes through the repo interface, signed when sign_commits is on.
- About 790 lines: three or four port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-16), against main f5cdfc9b, by reread-port-board-pr:** the method of board/epics/stage3-order.md § Decided (2026-12-13): a script pass over the 21 stories' cited files, line ranges, functions and touches, then a read of each one it flagged. No story's bash is gone: board_pr, pull_board_repo, init_project and their helpers are all still in bin/lib/lifecycle.sh. Kept as written: 7 (board-pr-start-go, brief-trailers-go, init-board-go, init-checks-go, merge-onboard-export, pull-switch, split-critic-seconds). Re-scoped: 14. Dropped: 0.
- Lines moved since the plan (2026-12-07): config_trailers to pull_board_repo is now bin/lib/lifecycle.sh:4-507 (was 4-476 in the Done when above), board_pr :124-319, and init_check to init_project :2657-2931 (was 2224-2539; init's text is unchanged, only its place). within is bin/lib/merge.sh:3085, in_board :2811, merge_rule_stop :2173; the frame's BOARD line is bin/swarm.sh:575; Repo.Run's Bound rule is internal/iface/iface.go:106-108; the store package comment is internal/adapter/store/store.go:1-7 and now names three programs. Each citation was re-pointed in board-pr-bounds, board-pr-checks-go, board-pr-done-go, board-pr-publish-go, board-pr-switch, board-pr-tests-outside, bound-env-go, init-bounds, init-store-methods, init-switch, init-tests-outside, pull-board-go, pull-bounds and pull-keys-go.
- Rules added to board-pr open since the plan, folded into the port stories that own those lines, no new behaviour: board-pr-checks-go takes the fix-main story refusal (fix_main_slug_why, internal/fixmain), the story repo check (_story-repos) and the plan PR's story_taken refusal (bin/lib/board.sh:942-962, whose comment already names that story), and the reader form epic_unticketed and stage_gate now take; its estimate goes from 290 to 360 lines. board-pr-switch takes the planless-stories warning after Publish (lifecycle.sh:250-252, already Go).
- The four in-place bash fixes stay loop exceptions, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2: board-pr-bounds, init-bounds and pull-bounds put a time bound on git and gh calls that today can hang board-pr, reconcile's pull (both in the lead's loop) and init for ever, and the Go cannot keep 'no bound' (iface.Repo.Run refuses a Bound that is not positive), so each bound lands in bash first and its port keeps it; and split-critic-seconds fixes the critic's whole-second compare that board-pr-checks-go records its wants from, so it lands in bash first.
- Carve-out: no re-scoped story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. merge-onboard-export (internal/merge) is unchanged, so it is not listed again; it stays the user's merge, as decided above.
- Re-checks, each read against main once its upstream merges and fixed in a board PR if a line is stale: board-pr-switch on writer-frame-fields, story-frame-fields and adapter-group-kill; brief-trailers-go on story-frame-fields and brief-go; init-switch on adapter-group-kill, handover-report-go and review-rules-go; init-store-methods on handover-report-go and wait-adapters; pull-switch on adapter-group-kill and reconcile-arms.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- The epic says 'Carve-out: none', but merge-onboard-export changes internal/merge (protected): it exports onBoard as OnBoard (internal/merge/globs.go:256-283), the one Go copy of the board-path rule that board-pr open and reconcile's pull need for a board at the root. A protected package imports only the other protected ones, internal/iface and internal/clock, so the rule cannot move to an ordinary package. A second copy would break P3. It is now its own 30-line story, the alternative v1 offered, so the user reviews a small PR and board-pr-checks-go no longer touches a protected package. The user merges it.
- make -n check (init_hook) has no adapter. init-store-methods adds Store.HasMakeTarget, since the store adapter already runs one program (python3, for doctor). The other routes break a rule: a fifth adapter breaks the layer table (internal/layers/classes_test.go), and reading the Makefile ourselves changes behaviour (includes, GNUmakefile, pattern rules).
- board-pr-switch waits on story-frame-fields; brief-trailers-go waits on brief-go and story-frame-fields; init-switch waits on review-rules-go. All four are port-story's, and port-story is not in this epic's depends_on. board/epics/port-story.md:38 suggests giving port-story the epic dependency port-board-writers. That edge makes a cycle: board-pr-switch -> brief-trailers-go -> brief-go -> port-board-writers -> finish-port -> port-board-pr. port-story must not take it. story-port already waits on port-board-writers at story level (board/stories/story-port.md:7). Moving config_trailers' port from brief-go into brief-trailers-go does not close the cycle alone, since story-frame-fields and review-rules-go are port-story's too. A cycle check over the board on main dfcc334c, with this plan's edges, finds none today. With that one edge added, it finds cycles through board-pr-switch, brief-trailers-go, init-switch and pull-switch.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (board PR, init)
- bin/lib/lifecycle.sh (config_trailers to pull_board_repo, init_check to init_project)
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

---
status: active
group: 2
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-wait-pr, reread-port-merge-base]
---

# The two checks merge runs on a PR's merges of its base are Go: the base update and dropped lines

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) dropped-lines has its marker; base_moved to base_accepted_from and dropped_lines to dropped_note are gone from bash (bin/lib/merge.sh:516-1081), and merge_pr, still bash, runs the binary for each. (2) Every case of tests/merge_base_update_test.sh, merge_base_update_wait_test.sh, merge_base_accept_test.sh, merge_base_moved_test.sh, merge_pull_forward_test.sh and dropped_lines_test.sh gives the same line and exit code.

**Out of scope:**
- merge_pr itself (port-merge)
- wait-pr (port-wait-pr)
- Any change to what is held
- The fix for a story PR's own story file: story dropped-lines-own-story-file, in bash before the freeze, outside this plan (HLD:76-78)

**Constraints:**
- Port rules P1 to P6 and P8.
- The Go sits in the protected merge package: the user merges every PR here.
- These functions read merge_pr's locals (bin/lib/merge.sh:698,1004). Each `_` entry takes what it needs as arguments.
- The base update waits for CI on the head it made, which is why this depends on port-wait-pr.
- About 570 lines: two port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-17):** the stories were re-read against main at 62f0f465 (reread-port-merge-base). 0 kept, 1 dropped, 23 re-scoped. Dropped: adapter-group-kill. Both adapters already kill a call's whole process group when Group is set (internal/adapter/gh/gh.go:55-57,138-143; internal/adapter/git/git.go:59-62,115-119; https://github.com/ashourixyz/swarm-dev/pull/1920 and https://github.com/ashourixyz/swarm-dev/pull/2011), and its depends_on entries stay, closed. Each re-scoped story has its merge.sh lines moved (+32 to +60 since 9340dfa5), and some pick up bash that changed since: gh_answer, the repo-names memory, the moved-repo read, red_base's net_read and merge_gh calls, and base_ci's binary wait-pr with MERGE_LEFT. Common edits:
- C1: a new read-only entry is a file bin/readonly/<name> with an empty tests/readonly/<name> (bin/swarm.sh:770-778), no longer a `READ_ONLY_COMMANDS+=` line.
- C2: "the group kill (adapter-group-kill)" now names the adapters' `Group: true`, which is on main.
- C3: the internal/merge/** test-map row is scripts/test-map.tsv:270, not :75.

No story carries a fix: each is port: true and ports bash only. The user reworded net-read-switch's Done when line "`_net-read 5 3 ci_gate ...` exits 1 with the usage" on 2026-12-17 to "a ci_gate form cut by its deadline exits 142", since red_base now runs the ci_gate form with a number (bin/lib/merge.sh:2893). The 16 stories that touch internal/merge are carve-out stories; the user approved every carve-out the stage-3 re-read gates list (HLD line 539), so they and net-read-switch are `blocked` until their depends_on close.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- Done when (1) says everything from base_moved to base_accepted_from is gone from bash, which takes in base_rounds and base_wait. They free and retake merge_lock around each wait, under merge_pr's EXIT trap, and merge_lock is port-merge's. A Go round cannot free and retake a lock that bash holds under its own trap. So this plan keeps both as the bash loop and lock hand-off, calling one entry per step. But port-merge's Done when range (board/epics/port-merge.md:13: merge.sh:135-516,1081-1479) leaves out base_rounds and base_wait, which still hold rules: the round cap and its refusal (merge.sh:983) and the no-workflow-run case (merge.sh:1014). The user adds both functions to port-merge's epic on the board PR, or has this epic port merge_lock, which is port-merge's ground.
- Done when (1)'s 'gone from bash' is read as 'no rule left in bash'. merge_fail, protected_note and merge_pr stay bash until port-merge. So base_moved, merge_base_update, base_ci, base_pr_now, dropped_hold and pull_forward keep their names as a few lines of glue that run one entry and pass its answer to merge_fail, protected_note or swarm.sh tell. base_merged_from, base_accepted_from, base_merges_only, pull_first, net_read, net_error and origin_repo are one binary_run line each, because other bash still calls them (P3). base_merged stays red-scan-switch's one binary_run line. The user agrees this reading on the board PR.

**Your part:**
- Carve-out (HLD:480-485): every story is listed: both checks are merge's. You clear them on the board PR.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge every PR in this epic.

**Areas:**
- internal/merge (base update, dropped lines)
- bin/lib/merge.sh (base_moved to dropped_note)
- bin/ (marker file)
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

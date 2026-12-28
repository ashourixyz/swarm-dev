---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [reread-port-frame]
---

# What runs around every command is Go: the project lookup, the settings, the shim on PATH, the workspace label, the dispatch, the usage text and the outcome line

bin/swarm.sh only finds the binary and runs it.

Stage 4 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** bin/swarm.sh has no dispatch and no main and sources nothing: it finds the binary, fetches it if missing and runs it. Every command logs the same event line as before on the cases of tests/events_test.sh and the events_tail tests, a read-only command logs none, and an unknown command prints the same usage text and exits 2. SWARM_FORBID_PROJECT is refused with the same line, named directly and through a worktree. The lead's first command still labels its herdr workspace. status, next and dash still append their run-times row. doc_check and skill_test take the commands and settings from the Go, with the full count, and fail on none. The differential run is clean for every command, and CI's speed fixture shows none slower. The frame starts no awk to check SWARM_SLEEP_SCALE (bin/swarm.sh:120) or anything else outside the binary.

**Out of scope:**
- Deleting the three in-process bash helpers and the last scanners of bash text (bash-retired)
- Any new command or setting

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/events_tail_agents_test.sh, tests/events_tail_test.sh, and from binary-wrapper (agreed by the user on 2026-11-22) tests/events_test.sh, the command half of tests/doc_check_test.sh, tests/port_names_test.sh and tests/skill_test.sh. Each keeps the assertion its go_check column names.
- hooks/lead-session.sh goes here, with the bash that sources it (bin/lib/lifecycle.sh, lead_project and lead_rename's workspace label), not in port-hooks (codex).
- Port rules P1 to P6 and P8. No stage: line.
- This is the last seam between the two languages. The frame stayed bash, in one copy, while any command was bash (contradiction 15).
- About 600 lines of bin/swarm.sh are left by now (the header and usage, find_project, load_config's callers, dispatch, timed, main): two or three port stories after one tests-only story.
- The marker files go in the last story, with the lookup that read them.
- SWARM_SLEEP_SCALE keeps its check and message (bin/swarm.sh:120-121).
- The wrapper still runs on bash 3.2.
- Port rules P13 and P14.
- When find_project moves to Go, the board worktree check that `swarm.sh story` runs (internal/story's WorktreeGuard, from board-worktree-guard) goes into the frame, so every command that reads the board refuses a SWARM_PROJECT naming a `<repo>-wt/_board-*` worktree, naming the main checkout: next, status, conduct, unblock, watch, wait, review-agent, review, tidy and board-pr among them. The story entry's own call then goes.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-24):** the stories were re-read against main at dba9f730f (reread-port-frame). 1 kept, 0 dropped, 18 re-scoped. The plan was written at 3f2bebbc2 (#1446). bin/swarm.sh is 895 lines now, down from 1616. Every story still ports or tests bash that main runs, and no merged story did one's work (none of the files this epic adds exists), so none is dropped. frame-fixtures is kept: it cites no line, and the frame stops it records are unchanged. What changed since the plan, each now in its story:
- the read-only set is READ_ONLY_COMMANDS plus bin/readonly/'s files (readonly-folder, bin/swarm.sh:706-714): readonly-set-go reads the folder, frame-tests-outside rewrites the folder checks that read bin/swarm.sh (tests/events_test.sh:199-227), and frame-events-go deletes the glob.
- main gained CALL_LINE (#1641) and the close arm's cut, `_close-cut` then `_close-cause` (#1480, #1650): event-rules-go, frame-events-go. `_close-cut`, `_close-cause` and `_stepped-up-since` go with main, with the tests and read-only files that name them (frame-events-go).
- dispatch's ported path passes status two bash constants, gives `_findings-goal` its reply sentence and runs merge_frame (bin/swarm.sh:627-639): frame-events-go keeps them, run-times-go keeps status's arguments, frame-go-wire stops on any left.
- the gh block also exports SWARM_WORKFLOW_CACHE (#2090, :318-321), which no story moved: gh-env-go.
- binary_run gained the backlog conductor's name, the signal relay and binary_exec's argv[0] swarm.sh (bin/lib/binary.sh:403-416, :466-539): frame-fields-go, frame-go-wire.
- board-worktree-guard put its refusal in internal/story's WorktreeGuard, not find_project (#2590): frame-build-go.
- internal/nextpane's LeadStarts gates on hooks/lead-session.sh being a file (lead_agents.go:32-34, :52): frame-label-wire moves the gate.
- tests/diff_run.sh's stage run reads swarm_commands for an older tree (#2146): commands-entry falls back to the old read.
- 138 diff fixture files gate on a marker, where the plan knew four: marker-readers lists each in touches.
- events_tail_test.sh drives `wait --lead` from outside (#2776), and three of events_tail_agents_test.sh's contracts are Go tests already: events-tail-go-checks.
- frame-fields-go hands eight more names; the store's load read is a file of its own (run-times-go); AGENTS.md's signals.go text is a line per form (frame-stop-go).

This epic's own cites have moved too: the SWARM_SLEEP_SCALE awk (Done when, Constraints, P13) is bin/swarm.sh:128-129, and P5's forbid block is :291-305.

No depends_on line changed. order-board's one edge here, reread-port-frame on this epic, is still on this tree. The re-scoped stories stay port: true, and each lists the tests/ files it changes, tests/readonly/ markers among them.

The lead's (2026-12-07) third decision is stale. The Constraints line it found missing was added by #2590: every command that reads the board refuses a SWARM_PROJECT naming a `_board-*` worktree, once find_project is Go. No story here carries it, as it changes those commands' behaviour, and frame-build-go changes no rule. Decide: file a fix: true story after frame-build-wire that moves WorktreeGuard into the frame, or drop the Constraints line.

Carve-out: none. No story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:, before or after the re-read.

Re-checks. This gate waits on loop-exit, so every upstream story will have merged before it readies. But this re-read ran while port-upgrade, port-guard, port-hooks and lead-wait-fixes were open. The lead reads each story below against main again once its upstream merges:
- marker-readers, on each story that adds a tests/diff_fixtures_*.sh file (upg-body-nopy, upg-diff-fixtures, pg-guard-fixtures, ghshim-fixtures, hook-state-fixtures, hook-stop-fixtures, lead-conflict-settle, lead-idle-builder, lead-queue-failed-read, lead-stop-wakes): the gate list in its touches is dba9f730f's.
- frame-tests-outside, readonly-set-go and frame-events-go, on upg-switch (READ_ONLY_COMMANDS, RO_EXPECTED, EXEC_PORTED, the upgrade arm), upg-guard (EXEC_PORTED, bin/readonly/_upgrade-guard) and upg-tell-fills (the `_upgrade-state` arm).
- event-rules-go and frame-stop-go, on upg-switch (upgrade's run in Go under upgradeSignals).
- frame-go-wire, on upg-path-entry and upg-switch (merge_frame's upgrade path), upg-tell-fills, and stage3-exit (the `_` arms it lists).
- frame-label-wire, on hook-session-dir-go, hook-session-dir-drop, hook-stop-switch and hook-reminder-switch (the hooks' tests that copy hooks/lead-session.sh).
- frame-build-go, on pg-switch (bin/swarm.sh's SWARM_FORBID_PROJECT comment).

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- the Done when says bin/swarm.sh 'sources nothing'. Finding, fetching and checking the binary is bin/lib/binary.sh (816 lines), and the hook wrappers use its binary_find too. Inlining it would make a second copy (P3) or move 800 lines into the wrapper. The plan keeps one source of bin/lib/binary.sh, and bash-retired ('bin/lib holds no .sh') settles where it ends up. Agree, or have frame-go-wire inline it.
- the Done when says the frame starts nothing outside the binary. In a git checkout, binary_path runs find on every call and go build when the binary is stale (bin/lib/binary.sh:244-316); on macOS binary_present runs xattr (:420-434); an installed copy with no binary runs the fetch's programs. Dropping them would leave a dev checkout on a stale binary or an unchecked download. frame-go-wire keeps them and drops only dirname; with SWARMDEV_BIN set, as make test sets it, the wrapper starts nothing. Agree, or name which to drop.
- board-worktree-guard (board/stories/board-worktree-guard.md:8,15,18) asks for a Constraints line here naming the other board-reading commands that get its _board-* worktree check when find_project moves. The epic has no such line. frame-build-go carries the check exactly as bash's find_project has it at its base. Reaching more commands would change behaviour, so it would be its own fix: true story, which the plan does not include. Say which commands should get it, if any.
- store-forbid-worktree (status later, no epic) wants the Go events Appender to refuse a worktree of SWARM_FORBID_PROJECT. The Done when's 'refused with the same line, named directly and through a worktree' is the frame's check, which frame-build-go and frame-build-wire carry for every run, a handed frame included. So the plan leaves that story at later. Agree, or pull it in as a fix: true story.

**Opened early (2026-12-27):** on the user's go, the epic and its 14 stories that waited only on loop-exit no longer wait on it, since each adds Go that nothing runs until a wire lands. frame-build-wire, frame-label-wire, frame-go-wire, frame-events-go and marker-readers keep loop-exit, so the live frame changes nothing before stage3-exit's v0.49.0 trial.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- bin/swarm.sh
- bin/ (marker files, deleted)
- internal/ (frame)
- tests/doc_check_test.sh
- tests/skill_test.sh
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

**Opened after stable moved (2026-12-28):** stable is on v0.49.1, so no story here waits on loop-exit or, as a whole epic, on port-frame. Each story keeps the dependencies it names in needs.

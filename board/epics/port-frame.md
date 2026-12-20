---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [loop-exit, reread-port-frame]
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

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- the Done when says bin/swarm.sh 'sources nothing'. Finding, fetching and checking the binary is bin/lib/binary.sh (816 lines), and the hook wrappers use its binary_find too. Inlining it would make a second copy (P3) or move 800 lines into the wrapper. The plan keeps one source of bin/lib/binary.sh, and bash-retired ('bin/lib holds no .sh') settles where it ends up. Agree, or have frame-go-wire inline it.
- the Done when says the frame starts nothing outside the binary. In a git checkout, binary_path runs find on every call and go build when the binary is stale (bin/lib/binary.sh:244-316); on macOS binary_present runs xattr (:420-434); an installed copy with no binary runs the fetch's programs. Dropping them would leave a dev checkout on a stale binary or an unchecked download. frame-go-wire keeps them and drops only dirname; with SWARMDEV_BIN set, as make test sets it, the wrapper starts nothing. Agree, or name which to drop.
- board-worktree-guard (board/stories/board-worktree-guard.md:8,15,18) asks for a Constraints line here naming the other board-reading commands that get its _board-* worktree check when find_project moves. The epic has no such line. frame-build-go carries the check exactly as bash's find_project has it at its base. Reaching more commands would change behaviour, so it would be its own fix: true story, which the plan does not include. Say which commands should get it, if any.
- store-forbid-worktree (status later, no epic) wants the Go events Appender to refuse a worktree of SWARM_FORBID_PROJECT. The Done when's 'refused with the same line, named directly and through a worktree' is the frame's check, which frame-build-go and frame-build-wire carry for every run, a handed frame included. So the plan leaves that story at later. Agree, or pull it in as a fix: true story.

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

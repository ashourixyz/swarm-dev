---
status: active
group: 1
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, reread-port-board-writers]
---

# The remaining small writers are Go: finish, reset, drop, hold, unblock, dialog, plan-unasked, log-finding, intervene and handover

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** Each of the 10 commands has its marker and its bash is gone. On fixtures each writes the same files: front matter edits byte for byte, the same event lines, the same findings.tsv rows (differential run clean). handover writes the same folder. Writing front matter has one copy, in Go: bash that still writes it (set_fm, state_set, state_write) runs the binary. A bash writer and a Go writer on one story file never interleave under state_lock. The harness shows none starts python3, awk, sed or perl.

**Out of scope:**
- board-pr and init (port-board-pr)
- story, review and reconcile (port-story, port-reconcile)
- Removing any setting, field or brief form (HLD:463)

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/intervene_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P6 and P8.
- These are the stage list's 'remaining writers' (HLD:368). They do not run the loop, so they build beside the first loop ports.
- state_lock is at bin/lib/board.sh:3108; set_fm, state_set and state_write at :3073-3147.
- intervene's list of causes and log-finding's list of reviewers stay as they are.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-16, reread-port-board-writers):** read against main at 34eaea25. Of 13 stories, 2 kept as they were (finish-drop-go, finish-port), 11 re-scoped, 0 dropped: every bash function this epic ports is still on main, so no story's bash is gone. Ten re-scopes only move line cites that drifted as board.sh, handover.sh, swarm.sh and merge.sh changed (dialog-port, handover-port, handover-report-go, hold-port, intervene-port, log-finding-port, plan-unasked-port, reset-port, state-drop-port, writer-frame-fields). drop-port's note that unblock reads only a story's own depends_on was stale (main's internal/unblockscan/unblockscan.go:195-201 reads the epic's too) and now says so. The two issue carriers keep their Done when lines and list their allow entries: drop-port (issue 2036) and state-drop-port (issue 2035), each port: true with its tests in touches and scripts/allow/stage-3/<slug>.md. No changed story touches a carve-out path or names env:, so none waits on the user's go. Re-checks the lead runs once each upstream merges, reading the story against main and fixing a stale line in a board PR: drop-port and finish-port, on the port-board-pr epic; handover-report-go, on wait-adapters; writer-frame-fields, on frame-start-fields.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- finish-port and drop-port reach the board PR through port-board-pr's Go board_pr start and open, so neither adds a bash arm (Go-first). port-board-pr is a sibling epic with no stories yet. So finish and drop wait for it. The way to say so is an epic depends_on on port-board-pr, which is yours to set; the lead adds the story slugs to both stories when port-board-pr is planned. The other way, v1's `_board-pr` bash arm reached through the bridge, adds a command in bash.
- writer-bounds is a fix: true story. It adds time bounds, in bash, to the writers' gh, herdr and git calls that have none today, because the Go ports must bound every call: iface.Repo.Run refuses a Bound that is not positive (internal/iface/iface.go:50-63), and internal/layers fails a gh or herdr start with no deadline. Each port then keeps the bounds, with no difference. It adds three SWARM_ names (SWARM_UNBLOCK_WAIT, SWARM_REMOVE_WAIT, SWARM_HANDOVER_WAIT), one per family, so its test need not wait, and so one later story removes each family's bash use. Every bound is 60 s, as handover's gh pr list already has; that value is this plan's. within starts perl per call, so unblock and finish may get slower until their ports land. The other way is v1's: the bounds ride with the ports as port: true, as lead-session-go's herdr bound did.
- state-writer-switch and state-drop-port are risk: high because merge.sh calls into them: protected_record (bin/lib/board.sh:2771) calls state_write under the item's lock, and fix_main's retire_fixes (bin/lib/merge.sh:2497) calls delete_item. Each changes only those functions' bodies in board.sh, not protected_record or merge.sh. That is this plan's reading of the carve-out 'no story touches merge'. Please confirm it. A missing binary then fails merge's protected hold and fix-main's retire.
- port-next has no stories on the board (origin/main 9f40661c), but it is an ancestor of readers-exit, so it lands before this epic. Its Go next needs next_step's helpers, and P3 then makes bash's copies run the binary. This plan reuses those Go copies: reset_at (reset-port), board_ready, last_event and worktree_for (unblock-go), worktree_for, hld_pr_open and is_escalated (finish-drop-go), and last_event (hold-port). No story here adds a copy of any of them. When port-next is planned, the lead names its slugs in these stories' needs before they are written. If port-next's plan leaves one in bash, the lead plans one owner story for it here, and every consumer depends on it.
- FINDING_KIND_RE and FINDING_KIND_MAX (bin/swarm.sh:465-466) and board_paths (bin/lib/merge.sh:2585) each keep a bash reader: load_config's demote_kinds check until port-frame, and merge's board gates. writer-frame-fields keeps bash's one copy and passes them through the frame, as frame-report-fields does FINDING_REVIEWERS. The kind pattern then reaches a regexp compile as a variable, with a `// loose-match: ok` note (log-finding-port). The other way is a Go constant beside bash's copy: two copies until port-frame.
- two small values get a Go copy while bash still uses its own: NO_KIND_LINE (reset-port; escalate_story writes it) and the .swarm/escalated/<slug> path (state-drop-port's EscalatedFile; lifecycle.sh:1597, port-step-up's). Each is a value, not a rule, and the PRs name them. The other way is a binary start at each bash call.
- docs/port/tests.tsv assigns three tests here whose reaches this epic does not change: epic_reconcile_test.sh (:57, board.sh's get_fm), events_tail_merge_test.sh (:66; 8 of its 10 readers are merge.sh's, and last_event and reset_at are port-next's) and restart_test.sh (:132; build_started and review_round, which red-scan-switch in port-wait-pr moves). No story here rewrites them. Moving the rows to the epics that port those readers is a board PR of the lead's. The epic's one Go check, intervene_test.sh's (:87), is in intervene-port.
- port-status's Areas name bin/lib/merge.sh 'ref_in to stacked_on', but stacked_on's one caller is unblock (bin/lib/board.sh:2994); status_report never calls it. This plan ports it in unblock-go and deletes it in unblock-switch. port-status's plan should leave it out.
- two planned stories add one Store method twice: store-start-methods' MakeDir (port-agent-starts) and wait-adapters' Mkdir (port-wait-pr), both mkdir of one folder failing with fs.ErrExist. Whichever lands second should reuse the first. handover-report-go reuses store-start-methods' MakePrivateDir for a new out folder and adds only Chmod and MkdirTemp.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (board writers, findings log, handover)
- bin/lib/board.sh (plan_unasked, unblock to state_write)
- bin/lib/handover.sh
- bin/lib/reports.sh (finding_flags, record_finding)
- bin/swarm.sh (intervene, hold)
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

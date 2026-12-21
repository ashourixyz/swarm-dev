---
status: active
group: 3
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr, reread-port-merge]
---

# merge is Go, on all three routes: a story PR, --board and --release

Then merge-refuse-red-base and protected-hold-grant land on the Go.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) merge has its marker, and merge_pr with its checks, its lock and the merge queue is gone from bash (bin/lib/merge.sh:135-516,1081-1479,2242-2336). (2) On every case of tests/merge_test.sh, merge_rules_test.sh, merge_queue_test.sh, merge_protected_hold_test.sh, protected_hold_queue_test.sh, merge_lock_test.sh and merge_board_root_test.sh the Go refuses, holds or merges the same PR with the same line and exit code, on each route. (3) The differential run shows the same gh calls in order on the foreground path and within each background step, and no merge call on a held fixture. (4) Two merges at once take merge_lock one at a time, bash against Go included. (5) merge-refuse-red-base holds by its own Done when, as a fix: true story. (6) protected-hold-grant, as a fix: true story: under merge = human with a merge grant, a PR that changes hooks/, each other protected path, and each of the four Go package paths in the plugin's own repo is held, one case per path, which answers open question 1 with a fixture. (7) The lead has cut one real v0.32.x patch with `merge --release` in Go, and checked its files and the ref by hand.

**Out of scope:**
- The base update and dropped lines (port-merge-base)
- review, reconcile, the notes and fix-main (port-reconcile)
- The release checks (port-release)
- wait-pr (port-wait-pr)
- Changing what is held or refused, beyond the two items

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/merge_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P8.
- merge's Go package is protected: the user merges every port here and every later change to it (HLD:297).
- merge_pr is one body for the three routes. It parses --board and --release itself, and the money hold, the head's CI check and the epic guard run on all of them (bin/lib/merge.sh:1194,1228-1290). So one port takes the name and all three routes, after everything it calls is Go: port-merge-base, port-reconcile, port-release, port-wait-pr and tell.
- merge_pr is about 290 lines in one function, at the story cap: it is one port story, with the checks before it in their own.
- It keeps every hold: the pinned head, green checks on the head, the base merged in when it moved, money, protected paths (protected_hold at bin/lib/merge.sh:418), dropped lines, the merge queue.
- protected-hold-grant's own Done when tests only a hooks/ fixture (board/stories/protected-hold-grant.md:15): the plan rewrites it with a case per path.
- merge_lock is at bin/lib/merge.sh:1081.
- The guard still refuses every merge but `swarm.sh merge`, in the form it accepts today.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-21):** the stories were re-read against main at bbcd54de1 (reread-port-merge). 23 stories, not the gate's 22: merge-rows-go was filed later by order-status-rows-port. 2 kept, 21 re-scoped, 0 dropped. The plan was written at 4b9f25122 (#1430), and merge-rows-go at c6a367027. merge_pr and nearly all the bash it calls are still on main (bin/lib/merge.sh:139-1111, :1207-1599, :1715-1951), so no story's bash is gone and none is dropped. The lines this epic's Done when and Constraints cite (merge.sh:135-516, :418, :1081, :1194, :1228-1290) are 4b9f25122's. Kept: merge-head-go (head_green, ci_green and poll_graphql_due unchanged; pr_poll_graphql lost watch's kind, which merge never used) and merge-after-routes-go (the --board, --release and --lead tails as it reads them). What changed since the plan, each now in its story:
- #1736, a merge that ends once its PR merges or closes, one merge of a PR at a time and a limit on the whole wait. The claim (merge-route-go), the looks from the lock's wait (merge-lock-go), from base_wait's clock (merge-rounds-go) and before the queue's lock, with the queue's time limit (merge-queue-go), merge_landed (merge-after-go) and the claim's release on every end (merge-run-go, merge-after-go). No story named any of it.
- New steps in merge_pr: port_unlisted (#2525, merge-holds-go and merge-wire-holds), the draft check `_pr-ready --merge` (#1971, merge-run-go), the method read through `ci_gate methods` with net_read's tries (#1950, merge-run-go), review_required's hold=review (#2158, merge-direct-go), queue_flake's one requeue and queue_term (#1730, #1834, #2501, merge-queue-go), and queue_main (#1573, merge-after-go).
- red_base and red_required are bash on main (#2099, #2494). merge-refuse-red-base now ports them, at bash's three places under the lock, with the open fix-main story and unreadable events.tsv refusals. It waits on merge-switch, which deletes merge_pr, so merge-switch keeps them behind a `_red-base` arm until it lands. The lead confirms this; the other way is to port them in merge-switch and drop merge-refuse-red-base.
- protected_hold fails closed when its check cannot run (#1816, merge-protected-go). The epic guard's reader is in the binary, and merge_read, merge_files, merge_gone and merge_from are gone (merge-guard-go, merge-wire-board, merge-switch).
- Where upstream Go is on main: ReviewPane is cmd/swarm/red_scan.go's, OwnPanes internal/agentnames', and the raw money walk cmd/swarm/reader_graph.go's (merge-wire-holds drops its internal/graph touch). The after-merge steps are all Go (merge-wire-after). The item lock is internal/boardlock's (merge-protected-record-go).
- tests/ files a port changes and its touches missed: merge-switch (merge_queue_test.sh's gate-merge case, merge_base_moved_test.sh's sh_on case, tests/readonly/_net-read and _net-error) and merge-refuse-red-base (the same two markers). merge-tests-outside has fourteen tests.tsv rows, not ten.

The gate's fixes: merge-refuse-red-base keeps issue 2034's and red-base-required-only's Done when lines and gains Go cases for main's rules. merge-protected-go gains the Done when line for the fix stage3-order gave it (board/epics/stage3-order.md:159): on a PR the grant read holds for a protected path, merge names Find's reason, as `swarm.sh grants` does, in place of `no HLD grants merge for it`. Its allow entry goes in merge-switch's PR (P7). merge-rows-go keeps its awaiting-your-merge lines; only its line numbers moved. merge-fixtures gets no depends_on on a v0.48.0 story: the stages-and-releases stories that changed diff-run.yml (stage-run-from-stable, stage-from-file, moved-call-flag, fixture-tag-run) have merged. Its tag run against v0.47.2 may show red_base's, review_required's and port_unlisted's calls, which the PR must name against those stories' allow entries. No depends_on line changed.

Carve-out: 15 changed stories touch internal/merge, internal/release or both, and are written `later`: merge-after-go, merge-caller-go, merge-direct-go, merge-guard-go, merge-holds-go, merge-lock-go, merge-protected-go, merge-queue-go, merge-refuse-red-base, merge-rounds-go, merge-route-go, merge-run-go, merge-switch, merge-wire-holds and protected-hold-grant. None names env:. merge-head-go and merge-after-routes-go touch internal/merge but did not change, so they stay `blocked`. The six other changed stories touch none of the four packages or hooks/merge-guard.sh, and stay `blocked`.

Re-checks: none waits on an upstream story. Every depends_on entry outside this epic has merged (ci-gate-go-poll was dropped, #1619, its poll mode already Go), and the only open entries are this epic's own stories and this gate.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- base_rounds and base_wait are ported here (merge-rounds-go) and deleted by merge-switch, as port-merge-base's plan asked (board/epics/port-merge-base.md:34): they free and retake merge_lock, which is this epic's, and hold the round cap and the no-workflow-run rule. The epic's Done when (1) range leaves them out; agree they are this epic's.
- protected-under-grant (ready, fix: true, v0.39.0) lets merge_protected = on lift the protected hold under an HLD grant. That narrows protected-hold-grant's `whatever the merge mode or grant`. The plan reads them together: held under merge_protected = off (the default), lifted under on. Confirm.
- lead-pr-merge-route (ready, v0.39.0) adds a fourth route, `merge --lead`; the epic names three. The plan ports all four, and merge-route-go, merge-run-go, merge-caller-go and merge-fixtures depend on it. If that story is dropped, remove it from those depends_on.
- merge-refuse-red-base reads the base's head live (ci_gate base's Go), as its story says (board/stories/merge-refuse-red-base.md:12), not the swarm's red-main record. So it catches a red the swarm never logged and does not hold a base gone green. The cost: one or two more gh reads on every story-route merge, and an allow entry that names the changed calls of every story-route fixture. The other way is the recorded red (no gh call), which narrows the story; say if you want that.

**Your part:**
- Carve-out (HLD:480-485): every story is listed, the two fixes among them. You clear them on the board PR.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge every port and fix in this epic (protected merge package).
- Lead: after the patch with merge's port, watch the first merges on the prerelease before more ports merge.
- Lead: cut the first patch with the Go release arm, and check its files and the ref by hand.

**Areas:**
- internal/merge
- bin/lib/merge.sh (ci_gate to merge_fail, merge_lock to merge_pr, queue_merge to within)
- bin/ (marker file)
- board/stories/merge-refuse-red-base.md, protected-hold-grant.md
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
- P7: A fix to code still in bash goes into the PR that ports that code, with its own test and an allow entry naming each line it changes. The story is fix: true, or port: true with each tests/ file in its touches. In a two-step port, the fix's logic and test go in the `Go that nothing runs` story, and its allow entry in the switch that makes it live. One exception: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up. A second exception: a one-sentence change to an agent's brief may land in place. The rule is in board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.

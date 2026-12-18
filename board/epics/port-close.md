---
status: active
group: 4
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-agent-starts, reread-port-close]
---

# Ending an agent is Go: close, tidy and the detached close of an idle pane

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** close and tidy have markers, and close_agent, the pane and tab closers, tidy_panes and close_idle_wait are gone (bin/lib/lifecycle.sh:476-748,1741-2224,2539-2633). On the fixtures of tests/close_test.sh, close_exact_tab_test.sh and conductor_close_test.sh each closes the same panes with the same event lines and exit codes. close still archives the session log, holds a story whose build ended with no PR, and fails with the same line when no pane closes. tidy lists before it closes. `_close-when-idle` still closes a retired review pane after its merge or handover. The harness shows none starts python3, awk, sed or perl.

**Out of scope:**
- step-up and restart (port-step-up)
- upgrade (port-upgrade)
- Changing what tidy closes

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/close_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P6 and P8.
- close logs a `close:<cause>` line through the frame's main, whose arm moves to Go with this port (bin/swarm.sh:1287).
- A close that a step-up took the place of logs no line (stepped_up_since): port-step-up, still bash then, answers that through the binary's caller as today.
- About 850 lines: three port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-18):** the stories were re-read against main at 158a6edc (reread-port-close). 2 kept (close-frame-fields, close-idle-switch), 0 dropped, 28 re-scoped. Every bin/lib line the plan cited at 64e19a7d has moved, by 100 to 1,700 lines. Most bodies are unchanged, and the re-scoped stories carry their new lines. Bash that changed or landed since the plan, each now in its story:
- close_agent's lead hold (under_lead_hold, `_hold --why`): close-agent-go, close-fixtures.
- conductor_busy's and close_idle_wait's between-turns read (`_bg-running --between`): close-keep-go, close-idle-go, close-idle-wire, close-fixtures, close-idle-fixtures.
- close_pane through `_pane-gone` (#1656) and close_cut's `_close-cut` (#1650), which put internal/closepanes and internal/closeagent on main, so neither story adds a doc.go: close-panes-go, close-agent-go, close-agent-wire, close-fixtures, close-switch.
- internal/agentnames' Cut (#1601) and Conductors.Full (#2366), on main, so close-fields-go adds no Cut and no TabConductor.
- tidy_panes through `_tidy-panes` with keep lines, tidy_worktrees' board-PR keep reason, and tidy_board's batched depends_on read and decided list: close-tidy-go, close-tidy-fixtures, close-board-go, tidy-switch.
- report_collected and conductor_report are Go (internal/next, internal/boardstate), so close-arms drops `_conductor-report` and `_report-collected`, and close-idle-go and close-idle-wire call them in process.
- epic_built, worktree_for and heads_green are Go (internal/boardstate, cmd/swarm/lead_heads.go), so the contradictions that named their port's slug are settled: close-board-go, close-tidy-wire, close-clear-wire, close-agent-wire.
- A read-only entry is a file bin/readonly/<name> with an empty tests/readonly/<name> (bin/swarm.sh:785), not a READ_ONLY_COMMANDS and RO_EXPECTED line: close-arms, close-switch.
- has_records' and label_record's callers outside close are now lead_bridge_reads and next_bridge_reads: close-records-go, close-switch.

No story carries a fix: each is `port: true` and ports bash only. No depends_on line changed. No changed story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:, so this gate lists no carve-out. Every story stays `blocked` on this gate, through the epic's depends_on, until `swarm.sh finish reread-port-close`.

Re-checks in this gate's scope:
- close-agent-wire and close-idle-wire, on bridge-starts and tell-arms: both have merged (#2391, #2390), and this re-read read the two stories against them.
- close-arms and close-switch, on tell-arms and tell-switch: tell-arms has merged and was read. tell-switch (#2424) is open, and the lead reads both stories against main once it merges.
- close-frame-fields, on story-frame-fields (port-story): still on the board, and the lead reads the story against main once it merges.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- size. The epic says about 850 lines, three port stories after one tests-only story (board/epics/port-close.md:23). The bash is about 1,050 lines plus 90 of tidy_panes.py, and close calls rules from five later epics. After the reviews, the plan is 30 stories: 1 tests-only, 4 fixture stories, 1 bash arms story, 1 frame story, 14 Go rules stories, 6 wiring stories and 3 switch stories. Each is near 300 lines or less, since stories like these landed at 2.6 to 3.4 times their estimate. Accept, or raise the cap?
- failed_build, clear_build and impossible_refused move from port-step-up's range (lifecycle.sh:748-1741) into close-decide-go and close-clear-go. failed_build and impossible_refused have only close's callers; clear_build's others are board.sh's merged_build and reconcile, which run `_clear-build`. port-step-up's Done when still holds: they are gone. The other way is to bridge them through close-arms, and then no close that counts a build could pass the harness.
- close_when_idle, the starter (lifecycle.sh:2389-2401), stays bash, with its nohup python3 setsid start. The epic's Areas range 'close_panes to close_idle_wait' takes it in, but its Done when names only close_idle_wait. Its callers are merge_pr (port-merge) and merged_review and handed_review (port-reconcile). Porting it needs a setsid detached start no story plans: bridge-starts' detached start has no setsid. Leave it to port-reconcile?
- the plan waits on stories of sibling epics that are not in this epic's depends_on: port-tell (tell-arms, tell-switch, bridge-starts), port-wait-pr (watch-arms, red-scan-switch, rate-backoff-entry, wait-adapters), port-board-writers (state-writer-switch, writer-frame-fields) and port-story (story-frame-fields). Each story's depends_on holds them. Add port-tell, port-wait-pr, port-board-writers and port-story to the epic's depends_on?
- port-reconcile does not wait on port-close (board/epics/port-reconcile.md: depends_on [readers-exit, port-tell]). Its merged_build and reconcile call close_agent and clear_build (board.sh:3596-3603,3870), which close-switch turns into binary_run lines. If the two epics build at once, either can break the other's callers. Make port-reconcile depend on port-close?

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (close, tidy)
- bin/lib/lifecycle.sh (archive_session to close_agent, close_panes to close_idle_wait, close_tabs to close_tab)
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

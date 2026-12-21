---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-story, reread-port-conduct]
---

# conduct and codex-review are Go

Then calls-with-deadlines lands on the Go.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** Both have markers, and conduct_brief to start_conductor and codex_review with its fallback are gone (bin/lib/build.sh:1973-2496; bin/swarm.sh:777-1252). The conductor's brief is byte-identical on fixtures for an epic and for --backlog. A second conductor for one epic is still refused. On the cases of tests/codex_test.sh, codex_retry_test.sh, codex_rate_limit_test.sh and codex_unavailable_test.sh codex-review gives the same findings file, retries, limit and fallback lines, and it stops codex's process tree on a signal. On the lead's machine one story is built, reviewed and merged from the prerelease with story, review-agent and conduct in Go. Then calls-with-deadlines, as a fix: true story with three checks that each fail when their part is removed: a hung `claude agents`, `herdr agent list` or `herdr workspace list` stub returns within its bound; poll_while's grace is elapsed seconds, so a slow poll that keeps succeeding ends on time; and release_stage's gh calls end inside lead-stop's budget.

**Out of scope:**
- story and review-agent (port-story, port-review-agent)
- Changing a brief's text, or how codex is called

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/epic_codex_test.sh, tests/pr_removes_story_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P8.
- codex stays a subprocess found on PATH.
- codex-review kills by PID only the tree it started (kill_tree, bin/swarm.sh:784).
- It uses the brief rules port-story ported, which is why it depends on it.
- About 1,000 lines: four port stories after one tests-only story.
- calls-with-deadlines spans three ports: claude_agents (bin/lib/agents.sh:891, port-agent-starts), poll_while, whose one caller is codex-review's stop (bin/swarm.sh:833), and release_stage (port-release-gates). It lands here, after the last of them, not right after agent starts as the HLD's table has it (HLD:324).
- Its own Done when tests only the hung calls (board/stories/calls-with-deadlines.md:15). poll_while counts polls today and ignores how long each takes (bin/lib/agents.sh:1823-1828), and its release_stage part (#970) has no test: the plan rewrites the story with all three.
- It names tests/timeouts_test.sh, which scans bash text. Its list of bounded calls moves to the Go check the agreed list names (port-inventory).
- Its release_stage part changes the protected release package: the user merges that PR.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-21):** the stories were re-read against main at a77cdb52 (reread-port-conduct). 2 kept, 0 dropped, 17 re-scoped. The plan was written at d0577dd0. None is dropped: each still ports or tests bash that main runs. codex_review and its fallback are bin/swarm.sh:799-1317, conduct_brief to start_conductor bin/lib/build.sh:1475-2004 and poll_while bin/lib/agents.sh:1159-1166. release_stage is Go, but its two 60 s gh waits still stand (internal/release/nonfix.go:19, fixes.go:33). The epic's Done when and Constraints keep the plan's line numbers. Kept: codex-exec-check and codex-run-go, whose citations still hold. What changed since the plan, each now in its story:
- codex-review's own events.tsv line carries findings=<n> for a run that reviewed (codex_findings, CODEX_FINDING_RE): codex-review-fixtures, codex-output-go, codex-after-go, codex-fallback-go, codex-review-go.
- fallback_brief carries guard_rule's cd sentence: codex-review-fixtures, codex-fallback-go.
- pane_name_of, record_name and security_story lost every caller but codex-review's, so codex-review-go deletes them. More fixtures reach codex-review (the fallback's brief and rules, the story prompt), which codex-review-fixtures names and codex-review-go must keep clean.
- wait_conductor's Go is internal/waitagent's Conductor, and pane_name_of's is agentnames.Holder: codex-fallback-go.
- the conductor's brief gained max_load_rule's sentence, the to-lead inbox paragraph (to-lead-notes, issue 2033) and the prefix clash sentence. STEP_UP_RED_HEADS has a Go copy in internal/redscan, so conduct-brief-go reads it there and adds no frame field.
- clash_rule and stacked_rule print internal/stacktext's push line, and clash_rule's part rule changed: conduct-rules-go.
- start_conductor's clash check is free_agent_name's own (agentnames.FreeNameUnclashed): conduct-start-go.
- conductor_name's two halves are Go (next.FrontConductor, drive.BacklogConductor), and seven Go callers reach `_conductor` or `_conduct-epic` through bash: conduct-names-go joins the halves and moves those callers in process.
- port-next's epic file is gone, and next starts `swarm.sh conduct` from cmd/swarm/next.go: conduct-go.
- rule-fixtures added fx_rules_conduct_ladder, with no step_up_findings, and docs/port/tests.tsv's pr_removes_story row says the board-pr lines are read out of build.sh: conduct-tests-outside.
- two Go claude starts (claude.go, plugin.go) have no deadline of their own, so listing claude in the deadline check reaches them: calls-with-deadlines, which also lists its allow entry.
- lead-stop's 45 s is internal/leadstop's: release-calls-in-budget.
- lines only: codex-prompt-go, codex-stop-go, codex-stop-grace, conduct-env-go.
- tests/ files and comments that a port story changes and its touches missed: codex-review-go, conduct-brief-go, conduct-go, conduct-tests-outside.

No depends_on, fix, port, kind or epic line changed. Carve-out: release-calls-in-budget changes internal/release, so it is listed and written `later` until the go. No other changed story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. Your part names calls-with-deadlines, from before the plan moved that story's release part into release-calls-in-budget.

Re-checks in this gate's scope. The lead reads each story against main once its upstream merges:
- codex-review-go, codex-fallback-go and codex-prompt-go, on review-shared-rules-go.
- conduct-brief-go, on merge-frame-fields. It adds no frame field now, so the edge only orders it.
- codex-fallback-go, on the port-wait-agent epic (wait-agent-switch makes waitagent's Conductor the one that runs).
- the 18 stories on port-merge (all but conduct-names-go).

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- add port-close, port-wait-agent, port-tell and port-board-writers to this epic's depends_on. codex's fallback needs archive_session, the tab close and the per-byte name cut (close-archive-go, close-tabs-go, close-fields-go) and wait_conductor (port-wait-agent, bin/lib/agents.sh:2059, called at bin/swarm.sh:1404). conduct needs the inbox path and the `_conduct-epic` arm (note-path-go, tell-arms) and the board-state writer (state-writer-switch). Each of the four depends only on readers-exit and port-agent-starts, so no cycle forms. Without them the Go would run bash through the bridge, which the Go-first rule forbids. port-wait-agent has no stories, so codex-fallback-go names wait_conductor's Go in its scope and has no needs line or depends_on for it: the epic blocker is what holds it. port-review-agent stays a story-level dependency (review-shared-rules-go), never an epic one: port-review-agent's own stories will wait on story-readers-go, and two epic edges between these epics could deadlock.
- release-calls-in-budget changes a bound. With no report deadline, release_stage's two gh calls share one 30 s deadline in place of 60 s each, so `_step` ends inside lead-stop's 45 s. Recommended: 30 s, the report's own default. The other way is a deadline taken from lead-stop's budget, which the Go cannot read. Its PR is the user's to merge (protected internal/release).

**Your part:**
- Carve-out (HLD:480-485): calls-with-deadlines is listed, since it touches release_stage's bounds in the release gates. The rest are not.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge calls-with-deadlines' PR where it touches the release package.

**Areas:**
- internal/ (conduct, codex review, polling)
- internal/release (release_stage's bounds)
- bin/lib/build.sh (board_pr_merge_rule to start_conductor)
- bin/swarm.sh (is_command to fallback_brief)
- bin/lib/agents.sh (poll_while)
- bin/ (marker files)
- board/stories/calls-with-deadlines.md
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

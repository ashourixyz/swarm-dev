---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, lead-wait-fixes, port-board-pr, port-board-writers, reread-port-hooks]
---

# The other four hooks and the gh shim are thin wrappers that run the binary: the lead's stop rule, the agent-state reports, the user-caught reminder and the gh call log

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) hooks/hooks.json is unchanged. Every case of tests/lead_stop_test.sh, agent_state_test.sh, user_caught_reminder_test.sh, gh_calls_test.sh and hooks_json_test.sh gives the same exit code, stdout, event lines and herdr and gh stub calls, and the hook differential run is clean for each on JSON-stdin fixtures. (2) lead-stop refuses a stop while next names a step not started, and allows it on any error and with no binary. agent-state reports each state to herdr in the background, SWARM_RESUME included. The reminder prints its context only in the lead's session. (3) The gh shim keeps exit codes, stdin, signals (INT gives 130), its log line and its log trim, and a failed log write never fails the call. With no binary it runs the real gh and never downloads, so the wrapper's own `gh release download` works through it. (4) No hook downloads or builds. From a worktree of a forbidden project the hooks write no event line. (5) The harness shows no hook and no gh call starts python3, awk, sed or perl, and each hook ends inside its timeout on CI's fixture.

**Out of scope:**
- The guard (port-guard)
- Changing hooks.json, or what any hook does
- Signing the binaries

**Constraints:**
- Go checks to build, from docs/port/tests.tsv (agreed by the user on 2026-11-20): tests/lead_stop_test.sh. Each keeps the assertion its go_check column names.
- Port rules P1 to P6 and P8.
- hooks/ is protected: the user merges every PR that changes a hook file.
- lead-stop.sh allows the stop on any error (hooks/lead-stop.sh:26,34) and calls `swarm.sh _step`, Go since port-next. agent-state.sh runs under sh and backgrounds `herdr pane report-agent` (hooks/agent-state.sh:6-24).
- hooks/lead-session.sh is a wrapper since port-agent-starts. It stays after this epic: bin/lib/lifecycle.sh still sources it for lead_project, which lead_rename checks before it labels the lead's workspace, and that stays bash until port-frame. port-frame deletes it (codex).
- The shim is first on PATH for every swarm.sh call and every agent (bin/swarm.sh:229-233), and it becomes a process start of the binary per gh call: CI's speed fixture counts it. Its log trim is at bin/gh-shim/gh:113-121.
- Hooks load when a session starts, so an old session keeps the bash hooks until it restarts. Both write the same event lines.
- The wrappers run on bash 3.2, and agent-state's under sh.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-24):** the stories were re-read against main at dba9f730f (reread-port-hooks). 3 kept, 1 dropped, 16 re-scoped. The plan was written at 53a34efb4. After the plan, v041-fixes-speed's stories moved half of two hooks into Go, so most of this epic's stories now port the other half:
- lead-stop: lead-stop-switch (#1601) runs the stop rule in the binary's `_lead-stop` (cmd/swarm/lead_stop.go, internal/leadstop), with herdr from PATH. Left in bash is the gate before it: the python3 read of the input's cwd, session_dir, the lead lookup and the binary lookup (hooks/lead-stop.sh:54-85). hook-stop-switch ports that gate, and with hook-herdr-calls puts HERDR_BIN_PATH's herdr back, as the lead decided. hook-stop-tests-outside keeps the events read and live_logs' positive control: #1601 did its name check.
- agent-state: hook-idle-switch (#1586) reports working, idle and blocked through `_agent-idle` (internal/agentstate's Report). Left in sh are the /clear marker and move, release, and the fall-through with no binary (hooks/agent-state.sh:55-93). hook-state-go decides those, hook-state-switch ends the sh path in `_agent-idle`, and hook-state-fixtures builds the tree's binary first, as the merged fixtures do.
- the gh shim gained its refusal of itself and of a 4-deep chain (#1721) and the unset of three agent variables (#1836): ghshim-log-go, ghshim-fixtures and ghshim-switch carry them.
- the hook fixtures build the binary in their own bodies (tests/diff_fixtures_hooks.sh, diff_fixtures_hook_stop.sh, diff_fixtures_hook_idle.sh): diff-run-tree-build is now needed for the gh shim, which every fixture's gh call runs through, and hook-fixture-timeout covers the two new fixture files.
- tests/diff_run_hooks_test.sh mutates lead-stop.sh's and agent-state.sh's text (:152, :158-164), so hook-stop-switch and hook-state-switch list it in touches.

Dropped: hook-stop-fixtures. The bash it fixtured (started() and the lookups, hooks/lead-stop.sh:248-259 at the plan) is gone, and lead-stop-switch did its work: internal/leadstop's tests are recorded from that bash (internal/leadstop/testdata/started/record.sh), and tests/diff_fixtures_hook_stop.sh ran across the switch. The gate it leaves has cases in tests/lead_stop_test.sh (:168-188, :268-275). hook-stop-switch's depends_on still names it, and three bash-retired stories (retired-bin-lib-gone, retired-binary-home, retired-nopy-fixtures) name its tests/diff_fixtures_lead_stop.sh, which will not exist: reread-bash-retired reads them.

One output changes on purpose: with the sh path gone, agent-state with no binary or a stale one reports nothing, where on main it still reports through python3. hook-state-switch names fx_hook_idle_no_binary's and fx_hook_idle_stale's lines in scripts/allow/stage-3/hook-state-switch.md.

Carve-out: no story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. hook-stop-switch, hook-reminder-switch and ghshim-switch read internal/agentenv's constants and change none of it. Each PR that changes hooks/ is still the user's to merge (Your part).

Re-checks: none waits on a story outside this gate's reach. Every story-level depends_on outside this epic has merged but pg-switch (port-guard), which the gate's port-guard entry holds.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- with no binary, the shim runs the real gh with no log line and no conditional read, so flow's gh_calls undercounts until a swarm.sh call fetches the binary. agent-state then reports nothing, as it does today with no python3 (hooks/agent-state.sh:26-36, `|| exit 0`). lead-stop allows and the reminder prints nothing, as the HLD's wrapper contract says.
- agent-state's wrapper repeats binary_find's two-line rule in sh (SWARMDEV_BIN when set, else <root>/swarm), since bin/lib/binary.sh is bash and the epic keeps this wrapper under sh. That is a second copy of a small rule. The only way to avoid it is a bash wrapper, which the epic rules out.
- the shim's wrapper treats a binary older than bin/ported/_gh-shim as none (`-nt`, a builtin), so a git checkout's binary built before the switch runs the real gh plainly and does not fail every gh call with exit 2. This is a time check, not an exact one. An exact check (run the binary, read its no-command line, as pg-switch does) would mean the wrapper cannot exec, so it would keep bash's signal forwarding, or it costs one more process start on every gh call. Say if you want the exact check instead.
- the hooks run the herdr HERDR_BIN_PATH names (hooks/lead-stop.sh:128, hooks/agent-state.sh:25), but every Go herdr start runs herdr from PATH. hook-herdr-calls passes the program to the agent list call, whose start line carries a `// no-timeout:` reason, since the layer check cannot name a variable program. The other choice, herdr from PATH in the hooks as everywhere else, is a behaviour change: tests/lead_stop_test.sh:51 and tests/resume_report_test.sh:290 set HERDR_BIN_PATH to a stub that is not on PATH.
- each gh call starts one more program than today. Go cannot start gh with INT and QUIT ignored while it catches INT itself, so gh starts through one sh that ignores them, forks the watcher and execs gh (ghshim-run-go). Today's bash shim starts bash and gh; the Go one starts bash, the binary, sh and gh. ghshim-switch's speed rows show the cost.
- the epic's Your part asks for a live check after each hook's patch before the next hook merges. The epic's Done when does not, so the plan has one lead story at the end, hook-live-checks, that walks the four switches in merge order. The board cannot hold a merge on a lead step, so you hold the next hooks PR until the lead quotes the last check. The brief's last line says to write no kind: lead story; the lead's override for this epic adds this one.

**Opened early (2026-12-25):** on the user's go, the epic and its 13 non-switch port stories no longer wait on port-guard, since each adds Go that nothing runs until a switch lands. The four switch stories (ghshim-switch, hook-reminder-switch, hook-state-switch, hook-stop-switch), hook-session-dir-drop and hook-live-checks keep port-guard in their depends_on, so nothing changes what the live swarm runs before pg-live-check passes on the patch.

**One release (2026-12-26):** on the user's choice, stage 3 cuts no more patches. The switches merge without a patch each, hook-live-checks is off the board, and its four live checks run in stage3-exit's trial on the stage's one release. So the epic is done once its switches and hook-session-dir-drop have merged.

**Your part:**
- Carve-out (HLD:480-485): none by its wording: the other four hooks and the gh shim are not the guard. You merge every PR that changes hooks/ anyway.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge every PR here that changes hooks/.
- Lead: after each hook's patch, restart the sessions and check it in a live session before the next hook merges.

**Areas:**
- hooks/lead-stop.sh
- hooks/agent-state.sh
- hooks/user-caught-reminder.sh
- hooks/lead-session.sh
- bin/gh-shim/gh
- internal/ (lead stop, agent state, reminder, gh log)
- tests/
- docs/reference-lead.md (the stop hook)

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

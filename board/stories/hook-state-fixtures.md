---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_agent_state.sh]
estimate_lines: 170
easy: true
---

# Body fixtures cover agent-state's clear, release, own-session and padded-field paths

Needs nothing from this epic or another. Tests only, on the bash (P2 step 1). tests/diff_fixtures_hooks.sh runs agent-state only for working and idle (:68-78), and tests/diff_fixtures_hook_idle.sh (hook-idle-switch, #1586) adds idle's own Stop, a nested session's Stop, a cleared SessionStart with its marker, and the no-binary and stale cases (:34-53). New tests/diff_fixtures_agent_state.sh, each fixture run as hooks.json runs the hook (through sh, its JSON on stdin) in a builder's pane (SWARM_AGENT, HERDR_PANE_ID, a SWARM_RESUME argv file), each printing the argv file and whether the .clearing marker is there after the hook, with builtins only. Cases: blocked on a permission Notification; the pane's own SessionEnd with reason clear (marker left, no herdr call); a nested session's SessionEnd clear (nothing); SessionStart with source clear and no marker; release on reason logout and on prompt_input_exit, and none on reason clear or other; an unknown state word; a SWARM_RESUME that is not a file; input that is not JSON; a resume file whose last line has no LF; and padded fields (codex): session_id ' sess-1 ' and a tab-padded hook_event_name, source and reason, which the hook's read strips, so each reports as its unpadded twin. tests/diff_run.sh masks the 19-digit --seq (:177). The herdr call is the hook's own `&` job, so each fixture that makes it names it in FX_CALLS as a background call.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): agent-state.sh asks the binary's `_agent-idle` first for working, idle and blocked, and takes its sh path only for release, a /clear, or no binary (hooks/agent-state.sh:39-55). So each fixture first runs binary_path in a tree with _agent-idle's marker and hands a tree with no .git its binary in FX_ENV, as idle_agent does (tests/diff_fixtures_hook_idle.sh:19-32); without that the head tree's hook takes its no-binary path and the fixtures test the sh path alone. The plan's SessionStart clear with a fresh marker and its session-not-the-pane's case are fx_hook_idle_cleared and fx_hook_idle_nested on main, so they are not repeated.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on every fixture in tests/diff_fixtures_agent_state.sh, each built through binary_path as idle_agent builds. (2) On a worktree copy without .git, a copy of hooks/agent-state.sh that releases on any reason, one that moves --resume with no marker, and one that reads session_id with IFS= each make a fixture differ in a diff run against the unbroken tree; the PR quotes the lines. (3) scripts/select-tests.sh --run passes.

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

Needs nothing from this epic or another. Tests only, on the bash (P2 step 1). tests/diff_fixtures_hooks.sh runs agent-state only for working and idle (:62-72). New tests/diff_fixtures_agent_state.sh, each fixture run as hooks.json runs the hook (through sh, its JSON on stdin) in a builder's pane (SWARM_AGENT, HERDR_PANE_ID, a SWARM_RESUME argv file), each printing the argv file and whether the .clearing marker is there after the hook, with builtins only. Cases: blocked on a permission Notification; the pane's own SessionEnd with reason clear (marker left, no herdr call); a nested session's SessionEnd clear (nothing); SessionStart with source clear and a fresh marker (--resume moved to the new id, reported with it); the same with no marker; release on reason logout and on prompt_input_exit, and none on reason clear or other; a session that is not the pane's; an unknown state word; a SWARM_RESUME that is not a file; input that is not JSON; a resume file whose last line has no LF; and padded fields (codex): session_id ' sess-1 ' and a tab-padded hook_event_name, source and reason, which the hook's read strips, so each reports as its unpadded twin. tests/diff_run.sh masks the 19-digit --seq (:136). The herdr call is the hook's own `&` job, so each fixture that makes it names it in FX_CALLS as a background call.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on every fixture in tests/diff_fixtures_agent_state.sh. (2) On a worktree copy without .git, a copy of hooks/agent-state.sh that releases on any reason, one that moves --resume with no marker, and one that reads session_id with IFS= each make a fixture differ in a diff run against the unbroken tree; the PR quotes the lines. (3) scripts/select-tests.sh --run passes.

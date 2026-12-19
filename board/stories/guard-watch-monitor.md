---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [hooks/hooks.json:PreToolUse matcher, hooks/merge-guard.sh:gh pr checks loop rule, tests/merge_guard_test.sh:checks watch cases]
estimate_lines: 40
easy: false
---

# The merge guard refuses an agent's `gh pr checks --watch` from every tool that runs a shell command

Issue https://github.com/ashourixyz/swarm-dev/issues/2317. On 2026-12-16 a review agent on 0.48.1 ran `gh pr checks <url> --watch --interval 30` and `--interval 60` in the background (both through `bin/gh-shim/gh`). Both hung for about 20 minutes on one check run GitHub still reported `in_progress`. The guard's rule should have refused both (hooks/merge-guard.sh:393-394: an agent's `gh pr checks` in a loop or with `--watch` is refused and pointed at `swarm.sh wait-pr`).

The hook runs only for the Bash tool (hooks/hooks.json:6, `"matcher": "Bash"`), so a command run another way, the Monitor tool for one, never reaches the guard. Confirm which tool ran the agent's commands (its session log under ~/.claude/projects names the tool_use), then make the guard see that tool's command. Widening the matcher is enough only if the hook reads that tool's input field for the command. If the cause is something else, name it in the PR and fix that.

A fix to code that's not ported yet, under AGENTS.md's exception for a bug that breaks the swarm's own loop: a hung review agent holds its PR with no stall line. The PR names merge-guard-go as the port story that picks it up. #2317's second half, an idle review agent whose only live task is a background poll, is tell-past-bg-task's.

**Done when:**
- The PR names the tool that ran the unrefused command, from the session log, and quotes the line.
- tests/merge_guard_test.sh has a case per tool the matcher now covers: an agent's (SWARM_AGENT set) `gh pr checks <url> --watch` is refused with the `gh pr checks loop` reason, and the lead's same command (no SWARM_AGENT) still passes. The cases go red with the fix reverted in a worktree copy without .git, and the PR quotes the FAIL lines.
- shellcheck, make check and scripts/select-tests.sh --run pass.

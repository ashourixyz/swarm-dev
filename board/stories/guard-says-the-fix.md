---
kind: code
status: ready
fix: true
touches: [hooks/merge-guard.sh:cd refusal, hooks/merge-guard.sh:pattern-kill refusal, bin/lib/build.sh:guard_rule, docs/reference-merging.md:guard, tests/merge_guard_test.sh]
estimate_lines: 140
easy: false
---

# The guard's refusal for `cd <dir>;` prints the command rewritten, and the briefs say to kill by PID

Between 2026-11-05 and 2026-12-05 the guard hook (hooks/merge-guard.sh) blocked agents 103 times: 84 for `cd <dir>; <command>` and 18 for a pattern kill (`pkill`, `killall`). Each one costs the agent a retry turn. The briefs already ask for `cd <dir> || exit 1 && <command>` (guard_rule in bin/lib/build.sh), and agents still write the `;` form. guard_rule says nothing about kills. The user asked on 2026-12-05 to cut this friction, for v0.35.0.

When the guard refuses `cd <dir>; <rest>`, its message ends with the command rewritten in the allowed form on a line of its own, `cd <dir> || exit 1 && <rest>`, for the agent to run as it is. That only covers a simple case: a leading `cd` with one argument and a single `;` after it. Anything more complex keeps today's message. When it refuses a pattern kill, its message says to kill by the PID it started, or by `stop_test_group` in a test. guard_rule gains one sentence: never `pkill` or `killall`; kill by PID. What the guard refuses does not change.

**Done when:**
- The guard's refusal of `cd /tmp/x; make test TESTS=a` ends with a line holding exactly `cd /tmp/x || exit 1 && make test TESTS=a`.
- A refusal of `cd a; b; c` keeps today's message, with no rewrite line.
- A refusal of `pkill -f foo` names killing by PID.
- A builder's brief contains the kill-by-PID sentence.
- Each case is in tests/merge_guard_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).

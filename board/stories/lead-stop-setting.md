---
kind: code
status: ready
fix: true
touches: [hooks/lead-stop.sh, bin/swarm.sh:CONFIG_KEYS, bin/swarm.sh:CFG_lead_stop, docs/method.md:lead_stop, docs/reference-lead.md:lead-stop, tests/lead_stop_test.sh]
estimate_lines: 180
easy: false
---

# A `lead_stop = on|off` setting, and the lead's Stop hook reuses a step it read in the last minute

The user found on 2026-12-05 that the lead's sessions spend a long time on "running Stop hooks" (1 minute 42 seconds seen on one turn). hooks/lead-stop.sh runs `swarm.sh _step` (next_step) at the end of every lead turn, within LEAD_STOP_SECONDS (45). On a busy board that read takes 30 to 60 seconds, and some of it is GitHub API calls. In the last 500 lead turns in .swarm/events.tsv it blocked 16 and allowed 483. A lead driven by `/loop` wakes on its own schedule, so the hook adds little there.

Add a config key `lead_stop`, `on` by default. With `lead_stop = off` the hook allows the stop at once and reads nothing (it logs no event line). With it on, the hook keeps the step it read, and the time it read it, in .swarm/lead/stop-step, and reuses it for LEAD_STOP_CACHE_SECONDS (60) instead of reading again. The board and the panes it checks for "started" are read as today. A cached step older than that, or one whose board has changed since (any story or epic file newer than the cache file), is read again.

Docs move with this PR: the setting's row in docs/method.md's settings table, and its line in docs/reference-lead.md. AGENTS.md and README.md are being rewritten by agents-md-for-agents and readme-for-people, which name this setting. Leave those two files to them.

**Done when:**
- `swarm.sh config lead_stop` prints `on` with no setting, and an unknown value fails config loading, naming the key.
- With `lead_stop = off`, the hook allows the stop without running `swarm.sh _step` (a stub on PATH logs no call).
- With it on, two stops within 60 seconds run `_step` once, and a story file written between them makes the second run it again.
- Each case is in tests/lead_stop_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).

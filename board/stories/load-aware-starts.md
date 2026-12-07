---
kind: code
status: ready
touches: [bin/settings/max_load, bin/lib/build.sh:start check, docs/method.md:max_load, tests/backlog_test.sh:load]
estimate_lines: 130
easy: false
---

# Conductors start no new build while the machine is overloaded

On 2026-12-06 the machine reached load 40 on 14 cores with 23 builds, 9 port conductors and 3 plans at once, and every build slowed. The lead paused new port builds by hand. Filed for v0.39.0 on 2026-12-06, at the user's request.

Add `max_load`, a load average per core (off by default). Above it, a conductor holds new builds with a `hold` line naming the load, and starts them once the load drops. Builds already running go on.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- With max_load set and a stand-in load above it, story --strict holds with the load named; below it, it starts. This is in tests/backlog_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

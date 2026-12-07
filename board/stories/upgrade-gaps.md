---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:upgrade, tests/upgrade_test.sh:gaps]
estimate_lines: 160
easy: false
---

# swarm.sh upgrade handles agents with no session id, skips closed agents, and asks before a release starts it

`swarm.sh upgrade` moves agents with no herdr session id nowhere, lists closed agents, and starts from `merge --release` with no confirm (issue https://github.com/ashourixyz/swarm-dev/issues/694). Its time limit and TERM handling were fixed in v0.35.0. Filed for v0.39.0 on 2026-12-06, at the user's request.

An agent with no session id is restarted fresh from its brief, a closed agent is left out of the list, and merge --release starts the upgrade only with `--upgrade` (as today) and prints the agents it will move first.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A stand-in agent with no session id is started fresh; a closed one is not listed. This is in tests/upgrade_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

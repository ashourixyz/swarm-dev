---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/lifecycle.sh:watch merged line, tests/watch_test.sh:merged line, docs/reference-lead.md:watch]
estimate_lines: 120
easy: false
---

# swarm.sh watch returns when a PR it watches merges

https://github.com/ashourixyz/swarm-dev/issues/1502, ask 2. A conductor waits on its `swarm.sh watch` for PRs it holds other stories behind. watch prints no line when one of them merges, so a conductor whose next story waits on that merge sleeps through it (3h44m for conduct-deps-automerge on 2026-12-07).

watch prints `merged: <slug> <pr-url>` and returns when a story PR it watches has merged since its last poll, the way it returns for an opened PR with `--epic`. Once per PR. A merge the same watch already reported prints nothing again.

This is a small fix to bash not yet ported; watch-switch (port-wait-pr) carries it into Go, and the PR says so.

**Done when:**
- tests/watch_test.sh has a case where a watched PR merges between polls: watch prints the merged: line once and returns; the next watch run prints nothing for it.
- docs/reference-lead.md's watch entry lists the new line, its own item.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/reconcile/board.go:reopen, internal/reconcile/testdata/board/cases.tsv, internal/reconcile/testdata/board/expected.tsv, docs/reference-merging.md:back to ready]
estimate_lines: 40
easy: true
---

# An epic whose listed PR closed unmerged goes back to active, not ready

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2582. The PR body has `Fixes #2582`, so the merge closes it.

`reopen` sends any item in review whose PR closed unmerged to `ready`. `ready` is no status of an epic, so `next` then neither conducts nor finishes it. For an epic, set `active`, clear its PRs as now, and print `back to active: <epic> (closed without merging: <PR URL>)`. `swarm.sh review` keeps taking an epic, since the conductor's brief uses it.

**Done when:**
- The recorded `closed-epic` case prints the new line and sets `active`; a new case has one PR merged and one closed.
- A story's PR closing is unchanged.

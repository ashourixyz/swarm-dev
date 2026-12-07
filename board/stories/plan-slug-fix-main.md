---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/board.sh:story strict]
---

# A planner's story slug cannot start with fix-main-

From the v0.39.0 retro (2026-12-07). `ignore_fixes` git-ignores `board/stories/fix-main-*.md` in the main checkout, since swarm.sh writes its own fix-main stories there. port-reconcile's plan named three stories fix-main-go, fix-main-fixtures and fix-main-switch, so `git add` skipped them, twice, and nobody saw until the loop-exit plan's review (https://github.com/ashourixyz/swarm-dev/pull/1445 renamed them).

`swarm.sh story --strict` and the plan writer refuse a planner's slug that starts with `fix-main-`. It lands in Go where story is ported (port-story).

**Done when:**
- The plan writer refuses a story slug that starts with `fix-main-`, and its message names the slug and says why.
- `swarm.sh story --strict` refuses such a slug when swarm.sh did not write it as a fix-main story.
- A `fix-main-<short sha>` story that `swarm.sh merge` wrote still starts with `swarm.sh story --strict`.
- Tests cover the refused planner slug and the fix-main story that still starts, and each goes red with the fix broken.

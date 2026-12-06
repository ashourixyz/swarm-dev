---
kind: code
status: later
touches: [docs/features.tsv:goal row, docs/features.tsv:stall_minutes row, bin/lib/flow_features.py, tests/features_test.sh]
estimate_lines: 140
easy: false
---

# flow features measures what goal and stall_minutes do, not how many builds they close

`swarm.sh flow`'s features section marked `goal` and `stall_minutes` `delete?` on 2026-12-06, from 0 builds closed `met` and 0 closed `stalled`. Both are wrong verdicts. `stall_minutes` drives the stall detection, nudges and `stuck:` lines that keep builders moving, which closes never count. `goal` is `off` on this board, so 0 uses is expected and says nothing. The lead nearly proposed deleting both.

Give each feature row a metric of what the feature does:
- `stall_minutes`: stalls caught and nudges sent per 100 builds, and the builds that moved again within one stall window of a nudge.
- `goal`: when it is on, the builds that met their goal within their extra turns. When it is off on every board flow reads, the verdict is `off`, never `delete?`.

A row prints `delete?` only when its feature is on and its own metric shows no effect over the window.

`later` until the user starts it: they asked to file it on 2026-12-06.

**Done when:**
- With stand-in events of stalls, nudges and builds that moved after them, the stall_minutes row prints those counts and no `delete?`. With `goal = off`, its row prints `off`. These are in tests/features_test.sh.
- A feature that is on with no effect in its metric still prints `delete?`.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).

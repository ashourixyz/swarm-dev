---
kind: code
status: ready
fix: true
touches: [bin/lib/dropped_lines.py:scan, tests/dropped_lines_test.sh]
estimate_lines: 120
easy: false
---

# dropped-lines keeps a PR's own edit when a later commit only moves the edited line

From the v0.34.0 retro (deferred correctness finding on https://github.com/ashourixyz/swarm-dev/pull/1215). The PR's own edits to a base line are not held. But when a later commit of the PR only moves that edited line, without changing its text, the edit counts as retired, and the dropped base line is held again. A move of the PR's own new line must leave the edit standing.

**Done when:**
- A fixture PR that rewords a base line in one commit, then moves the reworded line in a later commit, passes dropped-lines.
- A fixture PR whose merge of the base drops a base line no commit of its own touched is still held.
- Both are in tests/dropped_lines_test.sh and fail when the fix is removed.

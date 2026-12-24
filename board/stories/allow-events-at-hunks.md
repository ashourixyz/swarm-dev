---
kind: chore
status: ready
depends_on: []
touches: ["scripts/allow/stage-3/lead-queue-failed-read.md:the two events-at hunks"]
estimate_lines: 15
easy: true
fix: true
---

# Drop lead-queue-failed-read's two events-at allow hunks, which the offset mask now covers

diff-run-events-at (#2824) made the differential run compare `.swarm/lead/events-at` as `<offset> <inode>`. The diff run dispatched for v0.48.10 on main c91d0d478 (run 51625567441) then failed with two ALLOW-FAIL lines.

scripts/allow/stage-3/lead-queue-failed-read.md:30 (`## review_unread file:<root>/proj/.swarm/lead/events-at`) and :65 (`## review_unread_again file:...events-at`) each allow `-0 <inode>` / `+75 <inode>`. Both sides of those files now read `<offset> <inode>`, so the hunks' lines are in neither stream and "do not apply". The event they stood for is still compared in the fixtures' events.tsv.

Delete those two sections (heading, fence and hunk) from the allow entry, and change nothing else in it.

**Done when:**
- `tests/diff_run.sh --base v0.48.9` (or the diff-run workflow dispatched from v0.48.9) reports lead-queue-failed-read with every remaining hunk applied and no ALLOW-FAIL line. The PR quotes the line.
- The entry's other seven sections are byte for byte as on main.

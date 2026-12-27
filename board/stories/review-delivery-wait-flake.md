---
kind: code
status: ready
depends_on: []
touches: ["tests/review_agent_test.sh:the brief's delivery wait case"]
estimate_lines: 40
easy: true
fix: true
---

# review_agent_test.sh's delivery-wait case never reads a mark still on its way under load

`the brief's delivery wait ends within 30 s of the delivery, exit 0, listing the sent mark and no mark still on its way` (tests/review_agent_test.sh:828) failed on main at ccb5b08 (#2951, run 52053967829, test-shard 12). It wanted `0|yes|no` and got `0|yes|yes`, and it passed on rerun. #2951 changes the lead's workspace label and not the review agent's delivery. Load was 50-77 on 10 cores that hour.

The third field is `yes`, so the delivery wait's output still named a `.sending` or `.claimed` mark (or the bare `f1.findings`). Either the wait printed its queue before those marks cleared, or it ended once its own bound ran out under load. The test only waits for `delivered_f1` and for the wait's pid to end (:823-827).

Find which. If the brief's delivery wait can end, or print, while a mark is still on its way, that is a real bug in the wait the brief writes: fix the wait so it ends only once the marks have cleared, or prints the queue after they have. Otherwise, make the test read the delivery wait's output only after `delivered_f1` holds, and keep the 30 s bound as the product's.

**Done when:**
- The PR says which it was, from a run that reproduces it, for example under `stress` on 4 CPUs or with a sleep before the marks clear in a local copy.
- tests/review_agent_test.sh passes 15 runs in a row under load, and the PR quotes the count.
- On a worktree copy without .git, undoing the fix makes the case fail again, and the PR quotes the FAIL line.

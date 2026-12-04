---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:unpushed_work, tests/close_test.sh]
estimate_lines: 100
easy: false
---

# Before close drops a worktree, fetch every origin head it compares against

From the v0.33.0 retro (out-of-scope correctness finding on https://github.com/redscaresu/swarm-dev/pull/1211, which keeps a worktree and branch on close when they hold unpushed work). The unpushed check fetches only `story/<slug>`. A branch whose work was pushed to another origin head (a stacked child's, or a step-up's) reads as unpushed or pushed wrongly when that head is stale. Fetch every origin head the check compares against before it decides.

**Done when:**
- A fixture where the work is on another origin head that the local clone has not fetched: close keeps or drops the worktree as it would with that head fetched.
- The case is in tests/close_test.sh and fails when the fetch is narrowed back to story/<slug>.

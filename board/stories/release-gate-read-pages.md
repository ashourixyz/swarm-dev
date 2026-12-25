---
kind: code
status: ready
touches: [internal/merge]
---

# Bound release-gate-wait's check-run reads when the base passes 100 check runs

Filed by the v0.48.0 retro from an out-of-scope finding on PR #2191 (release-gate-wait). The gate's wait keeps to 14 reads of the base's checks, but once the base has more than 100 check runs during the wait, paginating them adds reads past the bound. The verdict stays right, since paginate reads every page; only the read count grows. Bounding the pages needs a change in internal/merge, which #2191's story ruled out, and internal/merge is a protected path the user merges.

**Done when:**
- A test: a base with 250 check runs during the wait makes the gate read no more than its bound, and its verdict matches the unbounded read. Falsified by reverting.

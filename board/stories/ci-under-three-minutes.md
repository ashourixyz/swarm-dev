---
kind: code
status: ready
touches: [.github/workflows/ci.yml]
---

# Check whether a PR's CI runs under 3 minutes, and make it if not

Left from the safer-faster-swarm epic (finished 2026-12-15, written 2026-10-17), whose Done when asked for CI under 3 minutes. Nobody checked it against main when the epic was cleared. Read the median CI time for story PRs over the last 30 days (`swarm.sh optimise` names the slowest jobs and test files). If it is over 3 minutes, find the largest cut and make it.

**Done when:**
- The PR quotes the measured median CI time before and after, with the window and its source.

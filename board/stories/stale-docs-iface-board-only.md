---
kind: docs
status: ready
fix: true
touches: [AGENTS.md:internal/iface, scripts/board-only.sh:header]
estimate_lines: 20
easy: true
---

# Correct AGENTS.md's internal/iface line and scripts/board-only.sh's header

From the v0.33.0 retro. Two lines state something false:
- AGENTS.md's `internal/iface/` line leaves out CodeHost's Run and GhResult (out-of-scope finding on https://github.com/redscaresu/swarm-dev/pull/1221).
- scripts/board-only.sh's header names 3 gated jobs, but 7 call it (out-of-scope finding on https://github.com/redscaresu/swarm-dev/pull/1200).

**Done when:**
- AGENTS.md's internal/iface line names CodeHost's Run and GhResult.
- board-only.sh's header names each workflow job that runs it, matching `grep -l board-only.sh .github/workflows/*.yml`.

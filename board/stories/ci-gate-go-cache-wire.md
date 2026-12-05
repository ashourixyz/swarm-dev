---
kind: code
status: blocked
port: true
epic: helpers-ci-gate-cache
depends_on: [ci-gate-go-cache-lock]
needs: ci-gate-go-cache-lock (the poll cache's lock and its read through the cache)
touches: [internal/merge/pages.go:pages, internal/merge/pages_test.go]
estimate_lines: 150
easy: false
---

# Read pages through the Go poll cache, and test that call path

From the v0.33.0 retro (deferred finding on https://github.com/redscaresu/swarm-dev/pull/1232: its Done when 2). ci-gate-go-cache-lock adds the poll cache and its read, but nothing calls them yet. Wire the cache into the Go reader of pages, as ci_gate.py does, and test the call path.

**Done when:**
- A Go test reads a page twice through the cache and the stub code host sees one call; with the cache bypassed it sees two.
- The test fails when the wiring is removed.

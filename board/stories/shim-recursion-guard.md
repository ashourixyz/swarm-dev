---
kind: code
status: ready
touches: [bin/gh-shim/gh]
estimate_lines: 60
easy: true
---

# The gh shim refuses to call itself

From the v0.32.0 retro (2026-11-20 incident). A temp copy's gh shim found itself as the next gh on PATH and recursed to 2,800 processes, hitting the per-user cap. Before it runs the real gh, the shim checks that the gh it found is not itself (or another shim, by a marker variable) and fails with a message naming the PATH entry.

**Re-check first (lead, 2026-12-09):** this story was filed on 2026-11-23, and the Go port has moved since. Before changing anything, confirm on origin/main that the gap it names still exists. If it no longer does, say so in a PR that deletes this story, quoting the code or test that closes it.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test that puts the shim's own directory twice on PATH gets an error and exit 1 within a second, not a recursion.
- The shim's existing tests (tests/gh_calls_test.sh) pass.

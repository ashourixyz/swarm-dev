---
kind: code
status: ready
touches: [internal/adapter/store]
estimate_lines: 80
easy: true
---

# The Go store refuses a worktree of the forbidden checkout

From the v0.32.0 retro (#1142). The Go Appender under internal/adapter/store refuses SWARM_FORBID_PROJECT's own path but not a worktree of it; bash refuses both. Resolve a worktree to its main checkout before the compare, as bash does.

**Re-check first (lead, 2026-12-09):** this story was filed on 2026-11-23, and the Go port has moved since. Before changing anything, confirm on origin/main that the gap it names still exists. If it no longer does, say so in a PR that deletes this story, quoting the code or test that closes it.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A test appends through a worktree of the forbidden checkout and is refused, and fails with the fix removed.
- An append to an unrelated project still works.
